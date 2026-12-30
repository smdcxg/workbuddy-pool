package wb

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"workbuddy-pool/core/store"
)

// Pool 是多账号号池：负责选号（轮询 + 冷却 + 排除集）、每号代理出站、
// 按号续期与持久化。请求在 handleChat 里「选一个号 → 用它出站 → 失败换下一个」，
// 于是多个 WorkBuddy 账号的额度被同一把本地 API 共用。
type Pool struct {
	mu      sync.Mutex
	path    string
	st      *store.Store
	baseURL string
	logf    func(string, ...any)

	accounts []Account
	cool     map[string]time.Time
	invalid  map[string]bool
	rr       int
	pinned   string // 当前固定消耗的账号 ID；空=自动轮询
	clients  map[string]*http.Client
	credits  map[string]creditState
	checkins map[string]checkinState
}

func NewPool(path, baseURL string, logf func(string, ...any), st *store.Store) *Pool {
	if logf == nil {
		logf = func(string, ...any) {}
	}
	if st == nil {
		opened, err := store.Open(filepath.Dir(path))
		if err != nil {
			logf("打开本地状态库失败: %v", err)
		} else {
			st = opened
		}
	}
	return &Pool{
		path:     path,
		st:       st,
		baseURL:  strings.TrimRight(baseURL, "/"),
		logf:     logf,
		cool:     map[string]time.Time{},
		invalid:  map[string]bool{},
		clients:  map[string]*http.Client{},
		credits:  map[string]creditState{},
		checkins: map[string]checkinState{},
	}
}

func (p *Pool) Path() string { return p.path }

// Reload 从本地状态库加载账号；首次启动时把旧版 accounts.json（缺失时回退
// 同目录 secrets.json）一次性导入库，之后只读库。
func (p *Pool) Reload() error {
	p.importLegacyAccounts()
	list, err := p.loadAccounts()
	if err != nil {
		p.logf("加载账号池失败: %v", err)
		list = nil
	}
	p.mu.Lock()
	p.accounts = list
	// 清理指向已删除账号的运行时状态。
	keep := map[string]bool{}
	for _, a := range p.accounts {
		keep[a.ID] = true
	}
	for k := range p.cool {
		if !keep[k] {
			delete(p.cool, k)
		}
	}
	for k := range p.invalid {
		if !keep[k] {
			delete(p.invalid, k)
		}
	}
	if p.pinned != "" && !keep[p.pinned] {
		p.pinned = ""
	}
	p.mu.Unlock()
	p.loadCheckins()
	return nil
}

// importLegacyAccounts 把旧版 accounts.json / secrets.json 导入状态库（只做一次）。
func (p *Pool) importLegacyAccounts() {
	if p.st == nil {
		return
	}
	err := p.st.ImportOnce("accounts:wb", func() error {
		list, err := loadAccountsFile(p.path)
		if err != nil {
			migrated, ok := migrateFromSecrets(filepathJoin(p.path, "secrets.json"))
			if !ok {
				return nil // 没有旧数据可导
			}
			list = migrated
			p.logf("账号池：已从 secrets.json 迁移 1 个账号")
		}
		if len(list) == 0 {
			return nil
		}
		rows, err := accountRows(list)
		if err != nil {
			return err
		}
		if err := p.st.SaveAccounts(platformWB, rows); err != nil {
			return err
		}
		p.logf("已从旧版 JSON 迁移 %d 个账号", len(list))
		return nil
	})
	if err != nil {
		p.logf("导入旧版账号失败: %v", err)
	}
}

// loadAccounts 从状态库读取全部账号（保持入库顺序）。
func (p *Pool) loadAccounts() ([]Account, error) {
	if p.st == nil {
		return nil, fmt.Errorf("本地状态库未就绪")
	}
	rows, err := p.st.Accounts(platformWB)
	if err != nil {
		return nil, err
	}
	return accountsFromRows(rows)
}

func filepathJoin(base, name string) string {
	if i := strings.LastIndexAny(base, `/\`); i >= 0 {
		return base[:i+1] + name
	}
	return name
}

func (p *Pool) saveLocked() error {
	if p.st == nil {
		return fmt.Errorf("本地状态库未就绪")
	}
	rows, err := accountRows(p.accounts)
	if err != nil {
		return err
	}
	return p.st.SaveAccounts(platformWB, rows)
}

// save 在持锁状态下无副作用地持久化（调用方已持锁时用 saveLocked）。
// Add 入池；同一 userId+domain 视为同一账号，只更新凭据。
func (p *Pool) Add(a Account) (Account, error) {
	acc, _, err := p.add(a)
	return acc, err
}

// add 返回 created=true 表示新建了一行；false 表示更新已有账号。
func (p *Pool) add(a Account) (Account, bool, error) {
	a.normalize()
	if !a.valid() {
		return a, false, fmt.Errorf("账号缺少 authorization 或 x-user-id")
	}
	if a.Proxy != "" {
		np, err := NormalizeProxy(a.Proxy, "")
		if err != nil {
			return a, false, err
		}
		a.Proxy = np
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for i := range p.accounts {
		if p.accounts[i].ID == a.ID {
			// 同号再导入：更新凭据；开关保留，代理仅在导入码里带了才覆盖。
			p.accounts[i].Authorization = a.Authorization
			if a.RefreshToken != "" {
				p.accounts[i].RefreshToken = a.RefreshToken
			}
			if a.DeviceToken != "" {
				p.accounts[i].DeviceToken = a.DeviceToken
			}
			if a.Nickname != "" {
				p.accounts[i].Nickname = a.Nickname
			}
			// 再导入带了代理才覆盖；没带则保留本机已配的代理。
			if a.Proxy != "" {
				p.accounts[i].Proxy = a.Proxy
			}
			p.accounts[i].Domain = a.Domain
			p.accounts[i].UserAgent = a.UserAgent
			p.accounts[i].Product = a.Product
			p.accounts[i].TokenRefreshedAt = ""
			delete(p.invalid, a.ID)
			_ = p.saveLocked()
			return p.accounts[i], false, nil
		}
	}
	a.Enabled = true
	p.accounts = append(p.accounts, a)
	delete(p.invalid, a.ID)
	_ = p.saveLocked()
	return a, true, nil
}

// Patch 更新账号的可编辑字段（开关 / 代理 / 昵称）。
type Patch struct {
	Enabled  *bool   `json:"enabled,omitempty"`
	Proxy    *string `json:"proxy,omitempty"`
	Nickname *string `json:"nickname,omitempty"`
}

func (p *Pool) Update(id string, patch Patch) error {
	var proxy string
	if patch.Proxy != nil {
		np, err := NormalizeProxy(*patch.Proxy, "")
		if err != nil {
			return err
		}
		proxy = np
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for i := range p.accounts {
		if p.accounts[i].ID != id {
			continue
		}
		if patch.Enabled != nil {
			p.accounts[i].Enabled = *patch.Enabled
		}
		if patch.Proxy != nil {
			p.accounts[i].Proxy = proxy
		}
		if patch.Nickname != nil {
			p.accounts[i].Nickname = strings.TrimSpace(*patch.Nickname)
		}
		if patch.Enabled != nil && *patch.Enabled {
			delete(p.invalid, id)
		}
		return p.saveLocked()
	}
	return fmt.Errorf("账号不存在: %s", id)
}

func (p *Pool) Delete(ids []string) error {
	drop := map[string]bool{}
	for _, id := range ids {
		drop[id] = true
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	out := p.accounts[:0]
	for _, a := range p.accounts {
		if drop[a.ID] {
			continue
		}
		out = append(out, a)
	}
	p.accounts = out
	for id := range drop {
		delete(p.cool, id)
		delete(p.invalid, id)
		if p.pinned == id {
			p.pinned = ""
		}
	}
	return p.saveLocked()
}

// SetPinned 固定「当前消耗」的账号；id 为空则恢复自动轮询。
func (p *Pool) SetPinned(id string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if id != "" {
		found := false
		for _, a := range p.accounts {
			if a.ID == id {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("账号不存在: %s", id)
		}
	}
	p.pinned = id
	return nil
}

// PinnedID 返回当前固定的账号 ID（空=自动轮询）。
func (p *Pool) PinnedID() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.pinned
}

func (p *Pool) Count() (total, enabled int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, a := range p.accounts {
		total++
		if a.Enabled && !p.invalid[a.ID] && a.valid() {
			enabled++
		}
	}
	return
}

// snapshot 返回账号快照副本（用于遍历而不持锁）。
func (p *Pool) snapshot() []Account {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]Account, len(p.accounts))
	copy(out, p.accounts)
	return out
}

// Views 返回脱敏账号视图（含冷却/失效/剩余天数）。
func (p *Pool) Views() []AccountView {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]AccountView, 0, len(p.accounts))
	for _, a := range p.accounts {
		plat := a.Platform
		if plat == "" {
			plat = "workbuddy"
		}
		phone, username := a.identity()
		v := AccountView{
			ID: a.ID, Platform: plat, Nickname: a.Nickname, Phone: phone, Username: username,
			UserID: a.UserID, Domain: a.Domain,
			Proxy: a.Proxy, Enabled: a.Enabled,
			HasDeviceToken: a.DeviceToken != "", HasRefreshToken: a.RefreshToken != "",
			Source: a.Source, AddedAt: a.AddedAt, TokenRefreshedAt: a.TokenRefreshedAt,
			AccessTTLDays: a.accessTTLDays(), RefreshTTLDays: a.refreshTTLDays(),
			Invalid: p.invalid[a.ID],
			Active:  p.pinned != "" && a.ID == p.pinned,
		}
		if until, ok := p.cool[a.ID]; ok {
			if s := int(time.Until(until).Seconds()); s > 0 {
				v.CoolingSeconds = s
			}
		}
		v.Credits = -1
		if cs, ok := p.credits[a.ID]; ok {
			v.Credits = cs.credits
			v.BaseCredits, v.BonusCredits, v.AddonCredits, v.BenefitCredit = cs.base, cs.bonus, cs.addon, cs.benefit
			v.QuotaTotal = cs.total
			if cs.total > 0 && cs.credits >= 0 && cs.total > cs.credits {
				v.QuotaUsed = cs.total - cs.credits
			}
			v.Plan, v.IsPaid, v.CreditsErr = cs.plan, cs.paid, cs.err
			if !cs.at.IsZero() {
				v.CreditsAt = cs.at.Format(time.RFC3339)
			}
		}
		if ck, ok := p.checkins[a.ID]; ok {
			v.TodayCheckedIn = checkedToday(ck)
			v.StreakDays = ck.streak
			v.DailyCredit = ck.dailyCredit
			v.CheckinErr = ck.err
			if !ck.at.IsZero() {
				v.CheckinAt = ck.at.Format(time.RFC3339)
			}
		}
		out = append(out, v)
	}
	return out
}

// pick 选一个可用账号（固定号优先，否则轮询 + 跳过停用/冷却/失效/排除集）。返回副本。
func (p *Pool) pick(exclude map[string]bool) (Account, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	n := len(p.accounts)
	if n == 0 {
		return Account{}, false
	}
	now := time.Now()
	eligible := func(idx int) bool {
		a := p.accounts[idx]
		if !a.Enabled || p.invalid[a.ID] || !a.valid() || exclude[a.ID] {
			return false
		}
		if until, ok := p.cool[a.ID]; ok && now.Before(until) {
			return false
		}
		return true
	}
	// 1) 用户固定的「当前账号」优先；不可用时回退轮询，避免直接失败。
	if p.pinned != "" {
		for i := range p.accounts {
			if p.accounts[i].ID == p.pinned && eligible(i) {
				p.rr = (i + 1) % n
				return p.accounts[i], true
			}
		}
	}
	for i := 0; i < n; i++ {
		idx := (p.rr + i) % n
		if !eligible(idx) {
			continue
		}
		p.rr = (idx + 1) % n
		return p.accounts[idx], true
	}
	return Account{}, false
}

func (p *Pool) cooldown(id string, d time.Duration) {
	p.mu.Lock()
	p.cool[id] = time.Now().Add(d)
	p.mu.Unlock()
}

func (p *Pool) invalidate(id string) {
	p.mu.Lock()
	p.invalid[id] = true
	p.mu.Unlock()
}

func (p *Pool) getByID(id string) (Account, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, a := range p.accounts {
		if a.ID == id {
			return a, true
		}
	}
	return Account{}, false
}

func (p *Pool) applyRefreshed(id string, a Account) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for i := range p.accounts {
		if p.accounts[i].ID == id {
			p.accounts[i].Authorization = a.Authorization
			p.accounts[i].RefreshToken = a.RefreshToken
			p.accounts[i].Domain = a.Domain
			p.accounts[i].TokenRefreshedAt = a.TokenRefreshedAt
			_ = p.saveLocked()
			return
		}
	}
}

// ClientFor 返回按代理缓存的 HTTP 客户端（每号可走不同出口 IP）。
func (p *Pool) ClientFor(proxy string) (*http.Client, error) {
	proxy = strings.TrimSpace(proxy)
	p.mu.Lock()
	if c, ok := p.clients[proxy]; ok {
		p.mu.Unlock()
		return c, nil
	}
	p.mu.Unlock()

	tr := &http.Transport{
		MaxIdleConnsPerHost:   16,
		IdleConnTimeout:       90 * time.Second,
		ResponseHeaderTimeout: 120 * time.Second,
	}
	if proxy != "" {
		u, err := url.Parse(proxy)
		if err != nil || u.Host == "" {
			return nil, fmt.Errorf("代理地址无效: %q", proxy)
		}
		switch strings.ToLower(u.Scheme) {
		case "http", "https", "socks5", "socks5h":
		default:
			return nil, fmt.Errorf("代理协议不支持: %q（用 http/https/socks5）", proxy)
		}
		tr.Proxy = http.ProxyURL(u)
	}
	c := &http.Client{Transport: tr}
	p.mu.Lock()
	p.clients[proxy] = c
	p.mu.Unlock()
	return c, nil
}

// Ensure 保证账号的 access 足够新：临近过期时用 refresh token 续期并写回。
func (p *Pool) Ensure(ctx context.Context, id string, force bool, minTTL time.Duration) (Account, error) {
	a, ok := p.getByID(id)
	if !ok {
		return Account{}, fmt.Errorf("账号不存在: %s", id)
	}
	if !force {
		if exp, ok := JWTExpiry(a.Authorization); ok && time.Until(exp) > minTTL {
			return a, nil
		}
		if a.RefreshToken == "" {
			return a, nil // 无 refresh token：交给上游 401 分支处理
		}
	}
	updated, err := p.refresh(ctx, a)
	if err != nil {
		return a, err
	}
	p.applyRefreshed(id, updated)
	return updated, nil
}

// RefreshAll 逐号强制续期，返回成功数。
func (p *Pool) RefreshAll(ctx context.Context) (int, error) {
	p.mu.Lock()
	ids := make([]string, 0, len(p.accounts))
	for _, a := range p.accounts {
		ids = append(ids, a.ID)
	}
	p.mu.Unlock()
	ok, lastErr := 0, error(nil)
	for _, id := range ids {
		if _, err := p.Ensure(ctx, id, true, 0); err != nil {
			lastErr = err
			continue
		}
		ok++
	}
	return ok, lastErr
}

func (p *Pool) refresh(ctx context.Context, a Account) (Account, error) {
	if a.RefreshToken == "" {
		return a, fmt.Errorf("账号没有 refresh token，需重新导入或登录")
	}
	client, err := p.ClientFor(a.Proxy)
	if err != nil {
		return a, err
	}
	domain := a.Domain
	if domain == "" {
		domain = "www.workbuddy.cn"
	}
	product := a.Product
	if product == "" {
		product = "SaaS"
	}
	ua := a.UserAgent
	if ua == "" {
		ua = "WorkBuddy/5.11.3 WorkBuddy/5.11.3 CLI/2.176.0"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		p.baseURL+"/v2/plugin/auth/token/refresh", bytes.NewReader([]byte("{}")))
	if err != nil {
		return a, err
	}
	h := req.Header
	h.Set("Content-Type", "application/json")
	h.Set("Accept", "application/json, text/plain, */*")
	h.Set("X-Refresh-Token", a.RefreshToken)
	h.Set("X-Auth-Refresh-Source", "plugin")
	h.Set("X-Device-Token", a.DeviceToken)
	h.Set("X-User-Id", a.UserID)
	h.Set("X-Domain", domain)
	h.Set("X-Product", product)
	h.Set("X-Client-Version", "5.11.3")
	h.Set("X-Client-Platform", "windows")
	h.Set("X-Client-Product", "WorkBuddy")
	h.Set("User-Agent", ua)
	if a.Authorization != "" {
		h.Set("Authorization", a.Authorization)
	}
	resp, err := client.Do(req)
	if err != nil {
		return a, fmt.Errorf("刷新请求失败: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	var out struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
		Data *struct {
			AccessToken  string `json:"accessToken"`
			RefreshToken string `json:"refreshToken"`
			Domain       string `json:"domain"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return a, fmt.Errorf("刷新响应解析失败 HTTP %d", resp.StatusCode)
	}
	if resp.StatusCode != 200 || out.Code != 0 || out.Data == nil || out.Data.AccessToken == "" {
		return a, fmt.Errorf("刷新被拒绝 HTTP %d code=%d", resp.StatusCode, out.Code)
	}
	a.Authorization = "Bearer " + strings.TrimPrefix(out.Data.AccessToken, "Bearer ")
	if out.Data.RefreshToken != "" {
		a.RefreshToken = out.Data.RefreshToken
	}
	if out.Data.Domain != "" {
		a.Domain = out.Data.Domain
	}
	a.TokenRefreshedAt = time.Now().Format(time.RFC3339)
	return a, nil
}
