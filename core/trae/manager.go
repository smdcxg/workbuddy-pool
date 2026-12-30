package trae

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

	"workbuddy-pool/core/store"
	"workbuddy-pool/core/trae/gateway"
	"workbuddy-pool/core/wb"
)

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

	rr       int
	cooling  map[string]time.Time
	dead     map[string]bool
	tokCache map[string]gwToken
	clients  map[string]*http.Client
	wireFn   map[string]string

	quotaTouched map[string]time.Time
	creditsStop  chan struct{}
	lastCredits  float64

	gw *gateway.Server
}

type gwToken struct {
	token string
	exp   int64
}

// platformTrae 是本地状态库里 Trae 账号/签到记录所在的平台键。
const platformTrae = "trae"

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
		path:     filepath.Join(dataDir, "trae-accounts.json"),
		st:       st,
		logf:     logf,
		quotas:   map[string]Quota{},
		claims:   map[string]claimState{},
		cooling:  map[string]time.Time{},
		dead:     map[string]bool{},
		tokCache: map[string]gwToken{},
		clients:  map[string]*http.Client{},
		wireFn:   map[string]string{},

		quotaTouched: map[string]time.Time{},
	}
	if err := m.load(); err != nil {
		logf("加载 Trae 号池失败: %v", err)
	}
	m.loadClaims()
	m.gw = gateway.NewServer(m)
	m.gw.Logf = logf
	return m, nil
}

// readLegacyAccounts 只读旧版 trae-accounts.json（仅用于首次导入状态库）。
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
			return nil, fmt.Errorf("trae-accounts.json 解析失败: %w", err)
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
	return m.st.ImportOnce("accounts:trae", func() error {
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
		if err := m.st.SaveAccounts(platformTrae, rows); err != nil {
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
	rows, err := m.st.Accounts(platformTrae)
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
	return m.st.SaveAccounts(platformTrae, rows)
}

func makeAccountID(uid, email string) string {
	key := strings.TrimSpace(uid)
	if key == "" {
		key = strings.ToLower(strings.TrimSpace(email))
	}
	sum := sha1.Sum([]byte("trae|" + key))
	return "t" + hex.EncodeToString(sum[:])[:11]
}

func (m *Manager) normalize(a *Account) {
	a.Email = strings.TrimSpace(a.Email)
	a.Name = strings.TrimSpace(a.Name)
	a.UID = strings.TrimSpace(a.UID)
	a.Proxy = strings.TrimSpace(a.Proxy)
	a.Region = NormalizeRegion(a.Region)
	a.Token = NormalizeToken(a.Token)
	if a.ID == "" {
		a.ID = makeAccountID(a.UID, a.Email)
	}
	if a.AddedAt == "" {
		a.AddedAt = time.Now().Format(time.RFC3339)
	}
	if a.Source == "" {
		a.Source = "trae"
	}
	if a.TokenExpireAt == 0 && a.Token != "" {
		a.TokenExpireAt = jwtExpiry(a.Token)
	}
	if a.UID == "" && a.Token != "" {
		a.UID = jwtUID(a.Token)
	}
	if a.IDEVersion == "" {
		a.IDEVersion = ideVersion()
	}
	if a.IDEVersionCode == "" || a.IDEVersionCode == "20250325" {
		a.IDEVersionCode = defaultIdeCode
	}
}

func (m *Manager) findLocked(uid, email, token string) int {
	for i := range m.accounts {
		if uid != "" && m.accounts[i].UID == uid {
			return i
		}
		if email != "" && strings.EqualFold(m.accounts[i].Email, email) {
			return i
		}
		if token != "" && m.accounts[i].Token == token {
			return i
		}
	}
	return -1
}

// Add 新增或更新账号（按 UID/邮箱/Token 去重）。
func (m *Manager) Add(a Account) (wb.AccountView, bool, error) {
	m.normalize(&a)
	if a.UID == "" && a.Email == "" && a.Token == "" && a.RefreshToken == "" {
		return wb.AccountView{}, false, fmt.Errorf("Trae 账号缺少 uid/email/token")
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
	if i := m.findLocked(a.UID, a.Email, a.Token); i >= 0 {
		cur := &m.accounts[i]
		if a.UID != "" {
			cur.UID = a.UID
		}
		if a.Email != "" {
			cur.Email = a.Email
		}
		if a.Name != "" {
			cur.Name = a.Name
		}
		if a.Token != "" {
			cur.Token = a.Token
			cur.TokenExpireAt = a.TokenExpireAt
		}
		if a.RefreshToken != "" {
			cur.RefreshToken = a.RefreshToken
			cur.RefreshExpireAt = a.RefreshExpireAt
		}
		if a.MachineID != "" {
			cur.MachineID = a.MachineID
		}
		if a.DeviceID != "" {
			cur.DeviceID = a.DeviceID
		}
		if a.SQMID != "" {
			cur.SQMID = a.SQMID
		}
		if a.DevDeviceID != "" {
			cur.DevDeviceID = a.DevDeviceID
		}
		if a.IDEVersion != "" {
			cur.IDEVersion = a.IDEVersion
		}
		if a.IDEVersionCode != "" {
			cur.IDEVersionCode = a.IDEVersionCode
		}
		if a.UserInfoJSON != "" {
			cur.UserInfoJSON = a.UserInfoJSON
		}
		if a.Proxy != "" {
			cur.Proxy = a.Proxy
		}
		if a.Source != "" {
			cur.Source = a.Source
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
	return fmt.Errorf("Trae 账号不存在: %s", id)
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
	// 账号与它的签到记录一起删除（同一事务）。
	for _, id := range dropped {
		if derr := m.st.DeleteAccount(platformTrae, id); derr != nil {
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
	return fmt.Errorf("Trae 账号不存在: %s", id)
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
		return "", fmt.Errorf("Trae 账号不存在: %s", id)
	}
	raw, err := json.MarshalIndent(a, "", "  ")
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func (m *Manager) viewLocked(a Account) wb.AccountView {
	reg := NormalizeRegion(a.Region)
	phone, username := contactFromUserInfo(a.UserInfoJSON)
	if username == "" {
		username = strings.TrimSpace(a.Email)
	}
	v := wb.AccountView{
		ID: a.ID, Platform: "trae", Region: reg, Nickname: a.Name,
		Phone: phone, Username: username, UserID: a.UID,
		Domain: domainFor(reg), Proxy: a.Proxy, Enabled: !a.Disabled,
		HasRefreshToken: a.RefreshToken != "",
		Source:          a.Source, AddedAt: a.AddedAt,
		Active:  a.ID == m.active,
		Credits: -1,
	}
	now := time.Now().UnixMilli()
	if a.TokenExpireAt > now {
		v.AccessTTLDays = round1(time.Until(time.UnixMilli(a.TokenExpireAt)).Hours() / 24)
	} else if a.Token != "" {
		v.AccessTTLDays = 0
	}
	if a.RefreshExpireAt > now {
		v.RefreshTTLDays = round1(time.Until(time.UnixMilli(a.RefreshExpireAt)).Hours() / 24)
	}
	if a.Token == "" && a.RefreshToken == "" {
		v.Invalid = true
	}
	if q, ok := m.quotas[a.ID]; ok {
		v.Credits = float64(q.Remaining)
		v.QuotaTotal = float64(q.Total)
		v.QuotaUsed = float64(q.Used)
		v.Plan = q.Plan
		v.IsPaid = q.IsPaid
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

func (m *Manager) Views() []wb.AccountView {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]wb.AccountView, 0, len(m.accounts))
	for _, a := range m.accounts {
		out = append(out, m.viewLocked(a))
	}
	return out
}

func round1(v float64) float64 { return float64(int(v*10+0.5)) / 10 }

// contactFromUserInfo 从 GetUserInfo 的缓存里取 Trae 展示用的联系信息。
// Trae 服务端只下发打码手机号（如 182******05）和打码邮箱，但足够在列表里区分账号。
func contactFromUserInfo(raw string) (phone, username string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", ""
	}
	var u struct {
		NonPlainTextMobile string `json:"NonPlainTextMobile"`
		NonPlainTextEmail  string `json:"NonPlainTextEmail"`
	}
	if json.Unmarshal([]byte(raw), &u) != nil {
		return "", ""
	}
	return strings.TrimSpace(u.NonPlainTextMobile), strings.TrimSpace(u.NonPlainTextEmail)
}

func sameDay(a, b time.Time) bool {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	return ay == by && am == bm && ad == bd
}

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
		ResponseHeaderTimeout: 180 * time.Second,
		ForceAttemptHTTP2:     false,
	}
	c := &http.Client{Timeout: 300 * time.Second, Transport: tr}
	m.mu.Lock()
	m.clients[key] = c
	m.mu.Unlock()
	return c, nil
}

var directClient = &http.Client{Timeout: 180 * time.Second, Transport: &http.Transport{
	Proxy:                 nil,
	MaxIdleConns:          32,
	IdleConnTimeout:       90 * time.Second,
	ForceAttemptHTTP2:     false,
	ResponseHeaderTimeout: 120 * time.Second,
}}

func (m *Manager) resolveToken(a *Account) (*gwToken, error) {
	now := time.Now().UnixMilli()
	m.mu.Lock()
	if t, ok := m.tokCache[a.ID]; ok && t.token != "" && (t.exp == 0 || t.exp-now > 5*60*1000) {
		m.mu.Unlock()
		return &t, nil
	}
	m.mu.Unlock()

	t := &gwToken{token: NormalizeToken(a.Token), exp: a.TokenExpireAt}
	if t.token == "" || (t.exp > 0 && t.exp-now < 5*60*1000) {
		if a.RefreshToken == "" {
			return nil, fmt.Errorf("账号没有可用 Token，且缺少 refreshToken")
		}
		client, err := m.clientFor(a.Proxy)
		if err != nil {
			return nil, err
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		res, err := Refresh(ctx, client, a.RefreshToken)
		cancel()
		if err != nil || res.Token == "" {
			if err == nil {
				err = fmt.Errorf("刷新返回空 Token")
			}
			return nil, err
		}
		t.token = NormalizeToken(res.Token)
		t.exp = res.ExpireAt
		if t.exp == 0 {
			t.exp = jwtExpiry(t.token)
		}
		m.mu.Lock()
		for i := range m.accounts {
			if m.accounts[i].ID == a.ID {
				m.accounts[i].Token = t.token
				if res.RefreshToken != "" {
					m.accounts[i].RefreshToken = res.RefreshToken
				}
				m.accounts[i].TokenExpireAt = t.exp
				if res.RefreshAt > 0 {
					m.accounts[i].RefreshExpireAt = res.RefreshAt
				}
				if m.accounts[i].UID == "" {
					m.accounts[i].UID = jwtUID(t.token)
				}
				_ = m.saveLocked()
				break
			}
		}
		m.tokCache[a.ID] = *t
		m.mu.Unlock()
		return t, nil
	}

	m.mu.Lock()
	m.tokCache[a.ID] = *t
	m.mu.Unlock()
	return t, nil
}

func (m *Manager) EnsureAllTokens(ctx context.Context) {
	m.mu.Lock()
	list := append([]Account(nil), m.accounts...)
	m.mu.Unlock()
	for i := range list {
		if list[i].Disabled || ctx.Err() != nil {
			continue
		}
		_, _ = m.resolveToken(&list[i])
	}
}

// CaptureAccount 接收抓号/粘贴/导入的凭据，补齐用户信息与本机设备信息后入池。
func (m *Manager) CaptureAccount(in CaptureInput) (wb.AccountView, bool, error) {
	token := NormalizeToken(in.Token)
	refresh := strings.TrimSpace(in.RefreshToken)
	region := NormalizeRegion(in.Region)
	if token == "" && refresh == "" {
		return wb.AccountView{}, false, fmt.Errorf("Trae 凭据缺少 token/refreshToken")
	}
	if token == "" && refresh != "" {
		client, err := m.clientFor("")
		if err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
			res, rerr := Refresh(ctx, client, refresh)
			cancel()
			if rerr == nil && res.Token != "" {
				token = NormalizeToken(res.Token)
				if res.RefreshToken != "" {
					refresh = res.RefreshToken
				}
			}
		}
	}
	uid := firstNonEmpty(in.UID, jwtUID(token))
	email := strings.TrimSpace(in.Email)
	name := strings.TrimSpace(in.Name)
	userJSON := strings.TrimSpace(in.UserInfoJSON)
	if (uid == "" || name == "" || email == "") && token != "" {
		client, err := m.clientFor("")
		if err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			ui, uerr := FetchUserInfo(ctx, client, token, region)
			cancel()
			if uerr == nil {
				uid = firstNonEmpty(uid, ui.UserID)
				name = firstNonEmpty(name, ui.Name)
				email = firstNonEmpty(email, ui.Email)
				userJSON = firstNonEmpty(userJSON, ui.Raw)
			}
		}
	}
	machineID := strings.TrimSpace(in.MachineID)
	deviceID := strings.TrimSpace(in.DeviceID)
	sqmID := strings.TrimSpace(in.SQMID)
	devDevice := strings.TrimSpace(in.DevDeviceID)
	if machineID == "" || sqmID == "" || deviceID == "" {
		if ls, err := readLocalAuth(region); err == nil {
			machineID = firstNonEmpty(machineID, ls.MachineID)
			sqmID = firstNonEmpty(sqmID, ls.SQMID)
			devDevice = firstNonEmpty(devDevice, ls.DevDevice)
			deviceID = firstNonEmpty(deviceID, ls.DeviceID)
		}
	}
	if deviceID == "" {
		deviceID = firstNonEmpty(devDevice, hashDeviceID(machineID))
	}
	tokenExp := in.TokenExpireAt
	if tokenExp == 0 {
		tokenExp = jwtExpiry(token)
	}
	a := Account{
		Email: email, Name: name, UID: uid, Region: region,
		Token: token, RefreshToken: refresh,
		TokenExpireAt:   tokenExp,
		RefreshExpireAt: in.RefreshExpireAt,
		DeviceID:        deviceID, MachineID: machineID, SQMID: sqmID, DevDeviceID: devDevice,
		IDEVersion: firstNonEmpty(in.IDEVersion, ideVersion()), IDEVersionCode: firstNonEmpty(in.IDEVersionCode, defaultIdeCode),
		UserInfoJSON: userJSON, Source: firstNonEmpty(in.Source, "trae:"+firstNonEmpty(in.Host, "import")),
	}
	return m.Add(a)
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
					break
				}
			}
		}
		if candidate == nil {
			m.mu.Unlock()
			return nil
		}
		cp := *candidate
		m.mu.Unlock()

		tok, err := m.resolveToken(&cp)
		if err == nil && tok != nil && tok.token != "" {
			return &gateway.Account{
				ID: cp.ID, UID: firstNonEmpty(cp.UID, cp.Email), Email: cp.Email, Name: cp.Name,
				Token: tok.token, RefreshToken: cp.RefreshToken,
				DeviceID: deviceIDFor(cp), MachineID: cp.MachineID, SQMID: cp.SQMID, DevDeviceID: cp.DevDeviceID,
				IDEVersion: firstNonEmpty(cp.IDEVersion, ideVersion()), IDEVersionCode: firstNonEmpty(cp.IDEVersionCode, defaultIdeCode), Proxy: cp.Proxy,
			}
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

func (m *Manager) StartGateway(addr string) error        { return m.gw.Start(addr) }
func (m *Manager) StopGateway(ctx context.Context) error { return m.gw.Stop(ctx) }
func (m *Manager) GatewayRunning() bool                  { return m.gw.Running() }
func (m *Manager) GatewayAddr() string                   { return m.gw.Addr() }
func (m *Manager) GatewayModels() []gateway.ModelEntry   { return gateway.Catalog() }
func (m *Manager) ResolveModelKey(model string) string {
	k, _ := gateway.ResolveModelKey(model)
	return k
}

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

func (m *Manager) trunc(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
