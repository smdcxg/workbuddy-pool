package qoder

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"workbuddy-pool/core/qoder/gateway"
	"workbuddy-pool/core/store"
	"workbuddy-pool/core/wb"
)

// Manager 管理 Qoder 账号、积分、领取、代理与本地 COSY 网关。
type Manager struct {
	mu       sync.Mutex
	dataDir  string
	path     string
	st       *store.Store
	logf     func(string, ...any)
	accounts []Account
	quotas   map[string]Quota
	claims   map[string]claimState
	active   string
	saveErr  string

	rr       int
	cooling  map[string]time.Time
	dead     map[string]bool
	tokCache map[string]gwToken
	affinity map[string]string
	clients  map[string]*http.Client

	gw *gateway.Server
}

// platformQoder 是本地状态库里 Qoder 账号/领取记录所在的平台键。
const platformQoder = "qoder"

// NewManager 加载/创建 Qoder 号池（账号与领取记录都落在本地状态库里）。
func NewManager(dataDir string, logf func(string, ...any), st *store.Store) (*Manager, error) {
	if logf == nil {
		logf = func(string, ...any) {}
	}
	if st == nil {
		opened, err := store.Open(dataDir)
		if err != nil {
			return nil, err
		}
		st = opened
	}
	m := &Manager{
		dataDir:  dataDir,
		path:     filepath.Join(dataDir, "qoder-accounts.json"),
		st:       st,
		logf:     logf,
		quotas:   map[string]Quota{},
		claims:   map[string]claimState{},
		cooling:  map[string]time.Time{},
		dead:     map[string]bool{},
		tokCache: map[string]gwToken{},
		affinity: map[string]string{},
		clients:  map[string]*http.Client{},
	}
	if err := m.load(); err != nil {
		logf("加载 Qoder 号池失败: %v", err)
	}
	m.loadClaims()
	m.gw = gateway.NewServer(m)
	m.gw.Logf = logf
	return m, nil
}

// readLegacyAccounts 只读旧版 qoder-accounts.json（仅用于首次导入状态库）。
func (m *Manager) readLegacyAccounts() ([]Account, error) {
	raw, err := os.ReadFile(m.path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var list []Account
	if err := json.Unmarshal(raw, &list); err != nil {
		var wrap struct {
			Accounts []Account `json:"accounts"`
		}
		if err2 := json.Unmarshal(raw, &wrap); err2 != nil {
			return nil, fmt.Errorf("qoder-accounts.json 解析失败: %w", err)
		}
		list = wrap.Accounts
	}
	return list, nil
}

func accountRows(list []Account) ([]store.Row, error) {
	rows := make([]store.Row, 0, len(list))
	for _, a := range list {
		raw, err := json.Marshal(a)
		if err != nil {
			return nil, err
		}
		rows = append(rows, store.Row{ID: a.ID, Data: raw})
	}
	return rows, nil
}

func (m *Manager) importLegacyAccounts() error {
	return m.st.ImportOnce("accounts:qoder", func() error {
		list, err := m.readLegacyAccounts()
		if err != nil {
			return err
		}
		if len(list) == 0 {
			return nil // 没有旧数据可导
		}
		for i := range list {
			m.normalize(&list[i])
		}
		rows, err := accountRows(list)
		if err != nil {
			return err
		}
		if err := m.st.SaveAccounts(platformQoder, rows); err != nil {
			return err
		}
		m.logf("已从旧版 JSON 迁移 %d 个账号", len(list))
		return nil
	})
}

func (m *Manager) load() error {
	if m.st == nil {
		return fmt.Errorf("本地状态库未就绪")
	}
	if err := m.importLegacyAccounts(); err != nil {
		return err
	}
	rows, err := m.st.Accounts(platformQoder)
	if err != nil {
		return err
	}
	list := make([]Account, 0, len(rows))
	for _, r := range rows {
		var a Account
		if err := json.Unmarshal(r.Data, &a); err != nil {
			return err
		}
		m.normalize(&a)
		list = append(list, a)
	}
	m.accounts = list
	return nil
}

// Reload 从本地状态库重新加载 Qoder 号池。
func (m *Manager) Reload() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.accounts = nil
	return m.load()
}

func (m *Manager) saveLocked() error {
	if m.st == nil {
		return fmt.Errorf("本地状态库未就绪")
	}
	rows, err := accountRows(m.accounts)
	if err != nil {
		return err
	}
	if err := m.st.SaveAccounts(platformQoder, rows); err != nil {
		return err
	}
	m.saveErr = ""
	return nil
}

func makeAccountID(uid, email string) string {
	key := strings.TrimSpace(uid)
	if key == "" {
		key = strings.ToLower(strings.TrimSpace(email))
	}
	sum := sha1.Sum([]byte("qoder|" + key))
	return "q" + hex.EncodeToString(sum[:])[:11]
}

func (m *Manager) normalize(a *Account) {
	a.Email = strings.TrimSpace(a.Email)
	a.Name = strings.TrimSpace(a.Name)
	a.UID = strings.TrimSpace(a.UID)
	a.Proxy = strings.TrimSpace(a.Proxy)
	a.Region = NormalizeRegion(a.Region)
	if a.ID == "" {
		a.ID = makeAccountID(a.UID, a.Email)
	}
	if a.AddedAt == "" {
		a.AddedAt = time.Now().Format(time.RFC3339)
	}
	if a.Source == "" {
		a.Source = "qoder"
	}
}

func (m *Manager) findLocked(uid, email string) int {
	for i := range m.accounts {
		if uid != "" && m.accounts[i].UID == uid {
			return i
		}
		if email != "" && strings.EqualFold(m.accounts[i].Email, email) {
			return i
		}
	}
	return -1
}

// Add 新增或更新账号（按 UID/邮箱去重）。
func (m *Manager) Add(a Account) (wb.AccountView, bool, error) {
	m.normalize(&a)
	if a.UID == "" && a.Email == "" {
		return wb.AccountView{}, false, fmt.Errorf("Qoder 账号缺少 uid/email")
	}
	if a.Proxy != "" {
		np, err := wb.NormalizeProxy(a.Proxy, "")
		if err != nil {
			return wb.AccountView{}, false, err
		}
		a.Proxy = np
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	created := false
	if i := m.findLocked(a.UID, a.Email); i >= 0 {
		cur := &m.accounts[i]
		if a.UID != "" {
			cur.UID = a.UID
		}
		if a.Email != "" {
			cur.Email = a.Email
		}
		if a.Region != "" {
			cur.Region = NormalizeRegion(a.Region)
		}
		if a.Name != "" {
			cur.Name = a.Name
		}
		if a.MachineID != "" {
			cur.MachineID = a.MachineID
		}
		if a.MachineToken != "" {
			cur.MachineToken = a.MachineToken
		}
		if a.MachineType != "" {
			cur.MachineType = a.MachineType
		}
		if a.UserType != "" {
			cur.UserType = a.UserType
		}
		if a.JobToken != "" {
			cur.JobToken = a.JobToken
		}
		if a.RefreshToken != "" {
			cur.RefreshToken = a.RefreshToken
		}
		if a.PersonalAccessToken != "" {
			cur.PersonalAccessToken = a.PersonalAccessToken
		}
		if a.TokenExpireAt > 0 {
			cur.TokenExpireAt = a.TokenExpireAt
		}
		if a.Proxy != "" {
			cur.Proxy = a.Proxy
		}
		delete(m.dead, cur.ID)
		delete(m.tokCache, cur.ID)
		_ = m.saveLocked()
		return m.viewLocked(*cur), false, nil
	}
	a.Disabled = false
	created = true
	m.accounts = append(m.accounts, a)
	_ = m.saveLocked()
	return m.viewLocked(a), created, nil
}

// Update 修改启用/代理/昵称。
func (m *Manager) Update(id string, patch wb.Patch) error {
	var proxy string
	if patch.Proxy != nil {
		np, err := wb.NormalizeProxy(*patch.Proxy, "")
		if err != nil {
			return err
		}
		proxy = np
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.accounts {
		if m.accounts[i].ID != id {
			continue
		}
		if patch.Enabled != nil {
			m.accounts[i].Disabled = !*patch.Enabled
			if *patch.Enabled {
				delete(m.dead, id)
			}
		}
		if patch.Proxy != nil {
			m.accounts[i].Proxy = proxy
			delete(m.clients, proxy)
		}
		if patch.Nickname != nil {
			m.accounts[i].Name = strings.TrimSpace(*patch.Nickname)
		}
		return m.saveLocked()
	}
	return fmt.Errorf("Qoder 账号不存在: %s", id)
}

func (m *Manager) Delete(ids []string) error {
	del := map[string]bool{}
	for _, id := range ids {
		del[id] = true
	}
	m.mu.Lock()
	kept := m.accounts[:0]
	dropped := make([]string, 0, len(del))
	for _, a := range m.accounts {
		if !del[a.ID] {
			kept = append(kept, a)
			continue
		}
		dropped = append(dropped, a.ID)
		delete(m.quotas, a.ID)
		delete(m.claims, a.ID)
		delete(m.cooling, a.ID)
		delete(m.dead, a.ID)
		delete(m.tokCache, a.ID)
	}
	m.accounts = kept
	if m.active != "" && del[m.active] {
		m.active = ""
	}
	err := m.saveLocked()
	m.mu.Unlock()
	if err != nil {
		return err
	}
	// 账号与它的领取记录一起删除（同一事务）。
	for _, id := range dropped {
		if derr := m.st.DeleteAccount(platformQoder, id); derr != nil {
			return derr
		}
	}
	m.saveClaims()
	return nil
}

func (m *Manager) SetActive(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if id == "" {
		m.active = ""
		return nil
	}
	for _, a := range m.accounts {
		if a.ID == id {
			m.active = id
			return nil
		}
	}
	return fmt.Errorf("Qoder 账号不存在: %s", id)
}

func (m *Manager) ActiveID() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.active
}

func (m *Manager) Count() (total, enabled int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, a := range m.accounts {
		total++
		if !a.Disabled {
			enabled++
		}
	}
	return
}

func (m *Manager) Get(id string) (Account, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, a := range m.accounts {
		if a.ID == id {
			return a, true
		}
	}
	return Account{}, false
}

func (m *Manager) ExportAccountJSON(id string) (string, error) {
	a, ok := m.Get(id)
	if !ok {
		return "", fmt.Errorf("Qoder 账号不存在: %s", id)
	}
	raw, err := json.MarshalIndent(a, "", "  ")
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func (m *Manager) viewLocked(a Account) wb.AccountView {
	reg := NormalizeRegion(a.Region)
	v := wb.AccountView{
		ID: a.ID, Platform: "qoder", Region: reg, Nickname: a.Name, UserID: a.UID,
		Domain: regionDomain(reg), Proxy: a.Proxy, Enabled: !a.Disabled,
		HasRefreshToken: a.RefreshToken != "" || a.PersonalAccessToken != "",
		HasDeviceToken:  a.MachineToken != "",
		Source:          a.Source, AddedAt: a.AddedAt,
		Active:  a.ID == m.active,
		Credits: -1,
	}
	if a.TokenExpireAt > 0 {
		v.AccessTTLDays = round1(time.Until(time.UnixMilli(a.TokenExpireAt)).Hours() / 24)
	} else if a.PersonalAccessToken != "" || a.RefreshToken != "" || a.JobToken != "" {
		v.AccessTTLDays = 30
	}
	if a.JobToken == "" && a.RefreshToken == "" && a.PersonalAccessToken == "" {
		v.Invalid = true
	}
	if q, ok := m.quotas[a.ID]; ok {
		v.Credits = float64(q.Remaining)
		v.QuotaTotal = float64(q.Total)
		v.QuotaUsed = float64(q.Used)
		v.Plan = q.UserType
		if q.PlanTier != "" {
			v.Plan = strings.Trim(strings.Join([]string{q.UserType, q.PlanTier}, "/"), "/")
		}
		v.IsPaid = q.UserType != "" && !strings.Contains(strings.ToLower(q.UserType), "free")
		v.CreditsErr = q.Message
		if q.UpdatedAt > 0 {
			v.CreditsAt = time.Unix(q.UpdatedAt, 0).Format(time.RFC3339)
		}
	}
	if ck, ok := m.claims[a.ID]; ok && !ck.At.IsZero() {
		v.CheckinAt = ck.At.Format(time.RFC3339)
		v.TodayCheckedIn = sameDay(ck.At, time.Now()) && (ck.Result == "ok" || ck.Result == "replayed")
		if v.TodayCheckedIn {
			v.StreakDays = ck.Streak
		}
		v.DailyCredit = ck.Amount
	}
	if until, ok := m.cooling[a.ID]; ok {
		if s := int(time.Until(until).Seconds()); s > 0 {
			v.CoolingSeconds = s
		}
	}
	v.Invalid = v.Invalid || m.dead[a.ID]
	return v
}

// Views 返回统一号池视图（平台=qoder）。
func (m *Manager) Views() []wb.AccountView {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]wb.AccountView, 0, len(m.accounts))
	for _, a := range m.accounts {
		out = append(out, m.viewLocked(a))
	}
	return out
}

func round1(v float64) float64 {
	return float64(int(v*10+0.5)) / 10
}

func sameDay(a, b time.Time) bool {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	return ay == by && am == bm && ad == bd
}

// clientFor 返回每号代理专用客户端。
func (m *Manager) clientFor(proxyURL string) (*http.Client, error) {
	key := strings.TrimSpace(proxyURL)
	if key == "" {
		return directClient, nil
	}
	m.mu.Lock()
	if c, ok := m.clients[key]; ok {
		m.mu.Unlock()
		return c, nil
	}
	m.mu.Unlock()
	u, err := url.Parse(key)
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("代理地址无效: %q", key)
	}
	tr := &http.Transport{
		Proxy:                 http.ProxyURL(u),
		MaxIdleConns:          16,
		IdleConnTimeout:       60 * time.Second,
		ResponseHeaderTimeout: 120 * time.Second,
		ForceAttemptHTTP2:     false,
	}
	c := &http.Client{Timeout: 180 * time.Second, Transport: tr}
	m.mu.Lock()
	m.clients[key] = c
	m.mu.Unlock()
	return c, nil
}

type gwToken struct {
	jt  string
	jrt string
	exp int64
}

// resolveToken 解析账号当前可用的会话 token。
func (m *Manager) resolveToken(a *Account) (*gwToken, error) {
	now := time.Now().UnixMilli()
	m.mu.Lock()
	if t, ok := m.tokCache[a.ID]; ok && (t.exp == 0 || t.exp-now > 5*60*1000) && t.jt != "" {
		m.mu.Unlock()
		return &t, nil
	}
	m.mu.Unlock()

	t := &gwToken{}
	reg := NormalizeRegion(a.Region)
	switch {
	case a.JobToken != "" && (a.TokenExpireAt == 0 || a.TokenExpireAt-now > 5*60*1000):
		t.jt, t.jrt, t.exp = a.JobToken, a.RefreshToken, a.TokenExpireAt
	case a.RefreshToken != "" && strings.HasPrefix(a.RefreshToken, "drt-"):
		tok, nrt, exp, err := RefreshDeviceToken(reg, a.RefreshToken)
		if err != nil || tok == "" {
			return nil, err
		}
		t.jt, t.jrt, t.exp = tok, nrt, exp
		if t.jrt == "" {
			t.jrt = a.RefreshToken
		}
	case a.RefreshToken != "":
		tok, nrt, exp, err := RefreshJobToken(reg, a.RefreshToken)
		if err != nil || tok == "" {
			return nil, err
		}
		t.jt, t.jrt, t.exp = tok, nrt, exp
	case a.PersonalAccessToken != "":
		tok, nrt, exp, err := ExchangeJobToken(reg, a.PersonalAccessToken)
		if err != nil || tok == "" {
			return nil, err
		}
		t.jt, t.jrt, t.exp = tok, nrt, exp
	default:
		return nil, fmt.Errorf("账号没有可用凭据")
	}

	m.mu.Lock()
	for i := range m.accounts {
		if m.accounts[i].ID == a.ID {
			m.accounts[i].JobToken = t.jt
			if t.jrt != "" {
				m.accounts[i].RefreshToken = t.jrt
			}
			m.accounts[i].TokenExpireAt = t.exp
			_ = m.saveLocked()
			break
		}
	}
	m.tokCache[a.ID] = *t
	if a.UID == "" {
		if ui, err := FetchUserInfo(reg, t.jt); err == nil {
			for i := range m.accounts {
				if m.accounts[i].ID == a.ID {
					m.accounts[i].UID = ui.ID
					m.accounts[i].Email = firstNonEmpty(m.accounts[i].Email, ui.Email)
					m.accounts[i].Name = firstNonEmpty(m.accounts[i].Name, ui.Name)
					_ = m.saveLocked()
					break
				}
			}
		}
	}
	m.mu.Unlock()
	return t, nil
}

// EnsureAllTokens 提前续期所有启用账号的凭据。
func (m *Manager) EnsureAllTokens(ctx context.Context) {
	m.mu.Lock()
	list := append([]Account(nil), m.accounts...)
	m.mu.Unlock()
	for i := range list {
		if list[i].Disabled {
			continue
		}
		if ctx.Err() != nil {
			return
		}
		_, _ = m.resolveToken(&list[i])
	}
}

// --- gateway.Pool 适配 ---

func (m *Manager) Size() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, a := range m.accounts {
		if !a.Disabled && !m.dead[a.ID] {
			n++
		}
	}
	return n
}

func (m *Manager) eligibleLocked(a *Account, exclude map[string]bool) bool {
	if a.Disabled || m.dead[a.ID] || exclude[a.ID] {
		return false
	}
	if t, ok := m.cooling[a.ID]; ok && time.Now().Before(t) {
		return false
	}
	return true
}

func (m *Manager) Pick(sessionKey string, exclude map[string]bool) *gateway.Account {
	for {
		m.mu.Lock()
		n := len(m.accounts)
		if n == 0 {
			m.mu.Unlock()
			return nil
		}
		var candidate *Account
		if sessionKey != "" {
			if id, ok := m.affinity[sessionKey]; ok {
				for i := range m.accounts {
					if m.accounts[i].ID == id && m.eligibleLocked(&m.accounts[i], exclude) {
						candidate = &m.accounts[i]
						break
					}
				}
			}
		}
		if candidate == nil {
			start := 0
			if m.active != "" {
				for i := range m.accounts {
					if m.accounts[i].ID == m.active && m.eligibleLocked(&m.accounts[i], exclude) {
						candidate = &m.accounts[i]
						break
					}
				}
			}
			if candidate == nil {
				for i := 0; i < n; i++ {
					idx := (m.rr + i) % n
					if m.eligibleLocked(&m.accounts[idx], exclude) {
						candidate = &m.accounts[idx]
						m.rr = (idx + 1) % n
						start = idx
						break
					}
				}
				_ = start
			}
		}
		if candidate == nil {
			m.mu.Unlock()
			return nil
		}
		cp := *candidate
		m.mu.Unlock()

		tok, err := m.resolveToken(&cp)
		if err == nil && tok != nil && tok.jt != "" {
			return &gateway.Account{UID: cp.UID, Email: cp.Email, Name: cp.Name, UserType: cp.UserType, AccessToken: tok.jt, RefreshToken: tok.jrt, Proxy: cp.Proxy, Region: NormalizeRegion(cp.Region)}
		}
		m.Cooldown(cp.ID, 30*time.Second)
		exclude[cp.ID] = true
	}
}

func (m *Manager) Cooldown(id string, d time.Duration) {
	m.mu.Lock()
	m.cooling[id] = time.Now().Add(d)
	m.mu.Unlock()
}

func (m *Manager) Invalidate(id string) {
	m.mu.Lock()
	m.dead[id] = true
	delete(m.tokCache, id)
	m.mu.Unlock()
}

func (m *Manager) BindAffinity(key, id string) {
	if key == "" {
		return
	}
	m.mu.Lock()
	m.affinity[key] = id
	m.mu.Unlock()
}

// --- 网关生命周期 ---

func (m *Manager) StartGateway(addr string) error {
	return m.gw.Start(addr)
}

func (m *Manager) StopGateway(ctx context.Context) error {
	return m.gw.Stop(ctx)
}

func (m *Manager) GatewayRunning() bool { return m.gw.Running() }

func (m *Manager) GatewayAddr() string { return m.gw.Addr() }

// GatewayModels 返回 Qoder 可路由的模型（Display 即客户端可用 ID）。
func (m *Manager) GatewayModels() []gateway.ModelEntry { return gateway.Catalog() }

// ResolveModelKey 把显示名解析为 Qoder 上游 key。
func (m *Manager) ResolveModelKey(model string) string { return gateway.ResolveModelKey(model) }

// CreditSummary 返回最近一次积分快照汇总。
func (m *Manager) CreditSummary() CreditSummary {
	m.mu.Lock()
	defer m.mu.Unlock()
	var s CreditSummary
	for _, a := range m.accounts {
		if a.Disabled {
			continue
		}
		s.Accounts++
		if q, ok := m.quotas[a.ID]; ok && q.OK {
			s.Known++
			s.Total += float64(q.Remaining)
		}
	}
	return s
}

// SortedIDs 便于稳定输出。
func (m *Manager) SortedIDs() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	ids := make([]string, 0, len(m.accounts))
	for _, a := range m.accounts {
		ids = append(ids, a.ID)
	}
	sort.Strings(ids)
	return ids
}
