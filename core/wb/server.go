package wb

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"workbuddy-pool/core/store"
)

type Config struct {
	ListenAddr   string // 默认 127.0.0.1:8799
	SecretsPath  string // 旧的单份凭据（迁移用）
	AccountsPath string // 旧版号池文件路径（仅首次导入状态库时读取）
	UpstreamBase string // 默认 https://www.workbuddy.cn
	APIKey       string // 非空时要求 Authorization: Bearer <key> 或 X-Api-Key（/healthz 除外）
	Logf         func(format string, args ...any)
	Store        *store.Store // 本地状态库（账号/签到/设置）；为空时按 AccountsPath 所在目录打开
}

type Status struct {
	Running        bool             `json:"running"`
	Addr           string           `json:"addr"`
	BaseURL        string           `json:"baseURL"`
	LanAccess      bool             `json:"lanAccess"`
	LanToken       string           `json:"lanToken,omitempty"`
	LanURLs        []string         `json:"lanURLs,omitempty"`
	RequireKey     bool             `json:"requireKeyLoopback"`
	Version        string           `json:"version,omitempty"`
	UpdateLatest   string           `json:"updateLatest,omitempty"`
	UpdateURL      string           `json:"updateURL,omitempty"`
	Upstream       string           `json:"upstream"`
	SecretsPath    string           `json:"secretsPath"`
	AccountsPath   string           `json:"accountsPath"`
	StorePath      string           `json:"storePath,omitempty"`
	SecretsOK      bool             `json:"secretsOK"`
	TokenExp       string           `json:"tokenExp,omitempty"`
	TokenTTLDays   float64          `json:"tokenTTLDays"`
	RefreshExp     string           `json:"refreshExp,omitempty"`
	RefreshTTLDays float64          `json:"refreshTTLDays"`
	LastRefreshAt  string           `json:"lastRefreshAt,omitempty"`
	LastRefreshErr string           `json:"lastRefreshErr,omitempty"`
	Requests       int64            `json:"requests"`
	RequestErrors  int64            `json:"requestErrors"`
	RequestsByAcct map[string]int64 `json:"requestsByAccount,omitempty"`
	LastRequestAt  string           `json:"lastRequestAt,omitempty"`
	LastChatError  string           `json:"lastChatError,omitempty"`
	ModelCount     int              `json:"modelCount"`
	AutoRefresh    bool             `json:"autoRefresh"`
	StartedAt      string           `json:"startedAt,omitempty"`
	LastError      string           `json:"lastError,omitempty"`

	// 号池
	AccountCount   int           `json:"accountCount"`
	EnabledCount   int           `json:"enabledCount"`
	CoolingCount   int           `json:"coolingCount"`
	CreditsTotal   float64       `json:"creditsTotal"` // 已查询账号的剩余积分之和
	CreditsKnown   int           `json:"creditsKnown"` // 查到积分的账号数
	AutoCheckin    bool          `json:"autoCheckin"`  // 每日自动领取积分
	CheckedInToday int           `json:"checkedInToday"`
	Accounts       []AccountView `json:"accounts"`
	ActiveAccount  string        `json:"activeAccountId,omitempty"` // 固定消耗账号；空=自动轮询
}

type Bridge struct {
	mu        sync.Mutex
	cfg       Config
	addr      string
	srv       *http.Server
	ln        net.Listener
	running   bool
	startedAt time.Time
	requests  int64
	lastErr   string
	pool      *Pool
	stopCh    chan struct{}

	requestErrors int64
	reqByAccount  map[string]int64
	lastRequestAt time.Time
	lastChatErr   string

	autoCheckin bool
	checkinStop chan struct{}

	creditsStop      chan struct{}
	lastCreditsTotal float64
}

func storePath(st *store.Store) string {
	if st == nil {
		return ""
	}
	return st.Path()
}

func New(cfg Config) *Bridge {
	if cfg.ListenAddr == "" {
		cfg.ListenAddr = "127.0.0.1:8799"
	}
	if cfg.SecretsPath == "" {
		cfg.SecretsPath = DefaultSecretsPath()
	}
	if cfg.AccountsPath == "" {
		cfg.AccountsPath = DefaultAccountsPath()
	}
	if cfg.UpstreamBase == "" {
		cfg.UpstreamBase = "https://www.workbuddy.cn"
	}
	if cfg.Logf == nil {
		cfg.Logf = log.Printf
	}
	cfg.UpstreamBase = strings.TrimRight(cfg.UpstreamBase, "/")
	if cfg.Store == nil {
		st, err := store.Open(filepath.Dir(cfg.AccountsPath))
		if err != nil {
			cfg.Logf("打开本地状态库失败: %v", err)
		} else {
			cfg.Store = st
		}
	}
	pool := NewPool(cfg.AccountsPath, cfg.UpstreamBase, cfg.Logf, cfg.Store)
	if err := pool.Reload(); err != nil {
		cfg.Logf("加载账号池失败: %v", err)
	}
	b := &Bridge{cfg: cfg, pool: pool, reqByAccount: map[string]int64{}}
	b.loadSettings()
	return b
}

func (b *Bridge) Start() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.running {
		return nil
	}
	ln, err := net.Listen("tcp", b.cfg.ListenAddr)
	if err != nil {
		b.lastErr = err.Error()
		return fmt.Errorf("监听 %s 失败: %w", b.cfg.ListenAddr, err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", b.handleHealth)
	mux.HandleFunc("/v1/models", b.handleModels)
	mux.HandleFunc("/v1/chat/completions", b.handleChat)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		openAIError(w, http.StatusNotFound, "not found: "+r.URL.Path, "not_found")
	})
	var handler http.Handler = mux
	if strings.TrimSpace(b.cfg.APIKey) != "" {
		handler = requireAPIKey(strings.TrimSpace(b.cfg.APIKey), mux)
	}
	b.srv = &http.Server{Handler: handler, ReadHeaderTimeout: 15 * time.Second}
	b.ln = ln
	b.addr = ln.Addr().String()
	b.running = true
	b.startedAt = time.Now()
	b.lastErr = ""
	b.stopCh = make(chan struct{})
	go func(srv *http.Server, ln net.Listener) {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			b.cfg.Logf("WorkBuddy 桥服务退出: %v", err)
		}
	}(b.srv, ln)
	go b.autoRefreshLoop(b.stopCh)
	if b.autoCheckin {
		// 异步启动，避免与 Start 持有的锁相互等待
		go b.startCheckinLoop()
	}
	go b.startCreditsLoop()
	b.cfg.Logf("WorkBuddy 桥已启动：http://%s  上游 %s", b.cfg.ListenAddr, b.cfg.UpstreamBase)
	return nil
}

func (b *Bridge) Stop(ctx context.Context) error {
	b.mu.Lock()
	if !b.running {
		b.mu.Unlock()
		return nil
	}
	srv := b.srv
	stopCh := b.stopCh
	b.running = false
	b.srv = nil
	b.mu.Unlock()
	if stopCh != nil {
		close(stopCh)
	}
	b.stopCheckinLoop()
	b.stopCreditsLoop()
	if srv != nil {
		return srv.Shutdown(ctx)
	}
	return nil
}

func (b *Bridge) Running() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.running
}

func (b *Bridge) Addr() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.addr != "" {
		return b.addr
	}
	return b.cfg.ListenAddr
}

func (b *Bridge) SecretsPath() string { return b.cfg.SecretsPath }

func (b *Bridge) AccountsPath() string { return b.cfg.AccountsPath }

func (b *Bridge) Models() []ModelInfo { return LoadCatalog() }

// ---- 号池操作（供 Wails 绑定层转调） ----

func (b *Bridge) Accounts() []AccountView { return b.pool.Views() }

// ExportAccountJSON 返回单个账号的完整 JSON（含凭据与代理），用于换机迁移导入码。
func (b *Bridge) ExportAccountJSON(id string) (string, error) {
	a, ok := b.pool.getByID(id)
	if !ok {
		return "", fmt.Errorf("账号不存在: %s", id)
	}
	raw, err := json.MarshalIndent(a, "", "  ")
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func (b *Bridge) ImportLocal() (ImportResult, error) { return b.pool.ImportLocal() }

func (b *Bridge) AddAccount(a Account) (AccountView, error) {
	added, err := b.pool.Add(a)
	if err != nil {
		return AccountView{}, err
	}
	for _, v := range b.pool.Views() {
		if v.ID == added.ID {
			return v, nil
		}
	}
	return AccountView{ID: added.ID}, nil
}

func (b *Bridge) UpdateAccount(id string, patch Patch) error { return b.pool.Update(id, patch) }

func (b *Bridge) DeleteAccounts(ids []string) error { return b.pool.Delete(ids) }

func (b *Bridge) ReloadAccounts() error { return b.pool.Reload() }

// PasteImport 解析粘贴文本并入池（secrets.json / 面板导出 / 手机号:AT:RT 等）。
func (b *Bridge) PasteImport(text string) (ImportResult, error) { return b.pool.ImportPaste(text) }

func (b *Bridge) Status() Status {
	b.mu.Lock()
	running, startedAt, reqs, lastErr := b.running, b.startedAt, b.requests, b.lastErr
	reqErrs, lastChatErr, lastReq := b.requestErrors, b.lastChatErr, b.lastRequestAt
	byAcct := make(map[string]int64, len(b.reqByAccount))
	for k, v := range b.reqByAccount {
		byAcct[k] = v
	}
	b.mu.Unlock()

	views := b.pool.Views()
	total, enabled := b.pool.Count()
	cooling := 0
	var creditsTotal float64
	creditsKnown, checkedIn := 0, 0
	for _, v := range views {
		if v.CoolingSeconds > 0 {
			cooling++
		}
		if v.Credits >= 0 {
			creditsTotal += v.Credits
			creditsKnown++
		}
		if v.TodayCheckedIn {
			checkedIn++
		}
	}
	autoCheckin := b.AutoCheckinEnabled()

	st := Status{
		Running: running, Addr: b.Addr(),
		BaseURL:     "http://" + b.Addr() + "/v1",
		Upstream:    b.cfg.UpstreamBase + "/v2/chat/completions",
		SecretsPath: b.cfg.SecretsPath, AccountsPath: b.cfg.AccountsPath,
		StorePath: storePath(b.cfg.Store),
		Requests: reqs, RequestErrors: reqErrs, RequestsByAcct: byAcct, LastChatError: lastChatErr,
		ModelCount: len(LoadCatalog()), AutoRefresh: true,
		LastError: lastErr, SecretsOK: enabled > 0,
		AccountCount: total, EnabledCount: enabled, CoolingCount: cooling, Accounts: views,
		ActiveAccount: b.pool.PinnedID(),
		CreditsTotal:  creditsTotal, CreditsKnown: creditsKnown,
		AutoCheckin: autoCheckin, CheckedInToday: checkedIn,
	}
	if !lastReq.IsZero() {
		st.LastRequestAt = lastReq.Format(time.RFC3339)
	}
	if running {
		st.StartedAt = startedAt.Format(time.RFC3339)
	}
	// 用「剩余最久」的账号展示 Token 视图。
	for _, v := range views {
		if v.AccessTTLDays > st.TokenTTLDays {
			st.TokenTTLDays = v.AccessTTLDays
		}
		if v.RefreshTTLDays > st.RefreshTTLDays {
			st.RefreshTTLDays = v.RefreshTTLDays
		}
	}
	return st
}

// RefreshToken 续期全池账号，返回最新状态。
func (b *Bridge) RefreshToken(ctx context.Context) (Status, error) {
	n, err := b.pool.RefreshAll(ctx)
	if err == nil && n == 0 {
		err = fmt.Errorf("号池里没有可续期的账号")
	}
	return b.Status(), err
}

// RefreshCredits 逐号查询剩余积分（只读），返回每个账号的结果。
func (b *Bridge) RefreshCredits(ctx context.Context) []AccountCredit {
	return b.pool.RefreshCredits(ctx)
}

// SetActiveAccount 固定「当前消耗」的账号；id 为空则恢复自动轮询。
// 固定号停用/失效/冷却时仍会自动回退到其他可用账号，避免请求直接失败。
func (b *Bridge) SetActiveAccount(id string) error {
	if err := b.pool.SetPinned(id); err != nil {
		return err
	}
	if err := b.saveSettings(); err != nil {
		return err
	}
	if id == "" {
		b.cfg.Logf("号池：已切换为自动轮询")
	} else {
		b.cfg.Logf("号池：当前固定账号 %s（优先消耗该号积分）", shortID(id))
	}
	return nil
}

// EnsureToken 仅在剩余有效期低于 minTTL 时续期（逐号）。
func (b *Bridge) EnsureToken(ctx context.Context, minTTL time.Duration) error {
	for _, a := range b.pool.snapshot() {
		if _, err := b.pool.Ensure(ctx, a.ID, false, minTTL); err != nil {
			b.cfg.Logf("账号 %s 续期失败: %v", shortID(a.ID), err)
		}
	}
	return nil
}

func round1(v float64) float64 {
	if v > 0 {
		return float64(int(v*10+0.5)) / 10
	}
	return float64(int(v*10-0.5)) / 10
}

func shortID(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

func (b *Bridge) autoRefreshLoop(stop <-chan struct{}) {
	tick := time.NewTicker(6 * time.Hour)
	defer tick.Stop()
	for {
		select {
		case <-stop:
			return
		case <-tick.C:
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			if _, err := b.pool.RefreshAll(ctx); err != nil {
				b.cfg.Logf("WorkBuddy 自动续期失败: %v", err)
			} else {
				b.cfg.Logf("WorkBuddy 自动续期检查完成")
			}
			cancel()
		}
	}
}

// ---------- HTTP ----------

func (b *Bridge) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (b *Bridge) handleModels(w http.ResponseWriter, r *http.Request) {
	models := LoadCatalog()
	data := make([]map[string]any, 0, len(models))
	for _, m := range models {
		data = append(data, map[string]any{
			"id": m.ID, "object": "model", "created": 0, "owned_by": "workbuddy",
			"context_window": m.MaxInput, "supports_images": m.SupportsImage, "supports_tools": m.SupportsTool,
		})
	}
	writeJSON(w, 200, map[string]any{"object": "list", "data": data})
}

func (b *Bridge) handleChat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		openAIError(w, http.StatusMethodNotAllowed, "method not allowed", "method_not_allowed")
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 64<<20))
	if err != nil {
		openAIError(w, 400, "read body: "+err.Error(), "bad_request")
		return
	}
	var payload map[string]json.RawMessage
	if err := json.Unmarshal(body, &payload); err != nil {
		openAIError(w, 400, "invalid json: "+err.Error(), "bad_request")
		return
	}
	clientStream := false
	if raw, ok := payload["stream"]; ok {
		_ = json.Unmarshal(raw, &clientStream)
	}
	payload["stream"] = json.RawMessage("true")
	if _, ok := payload["stream_options"]; !ok {
		payload["stream_options"] = json.RawMessage(`{"include_usage":true}`)
	}
	var modelID string
	_ = json.Unmarshal(payload["model"], &modelID)
	upBody, _ := json.Marshal(payload)

	total, _ := b.pool.Count()
	if total == 0 {
		b.recordRequest("", false, "号池为空")
		openAIError(w, http.StatusServiceUnavailable,
			"号池为空：请到 WorkBuddy 页「从本机导入」或添加账号", "no_account_available")
		return
	}

	tried := map[string]bool{}
	lastErr := ""
	for attempt := 0; attempt < total; attempt++ {
		a, ok := b.pool.pick(tried)
		if !ok {
			break
		}
		tried[a.ID] = true

		acc, eerr := b.pool.Ensure(r.Context(), a.ID, false, 24*time.Hour)
		if eerr != nil {
			lastErr = eerr.Error()
			b.pool.cooldown(a.ID, 2*time.Minute)
			continue
		}
		client, cerr := b.pool.ClientFor(acc.Proxy)
		if cerr != nil {
			lastErr = cerr.Error()
			b.pool.cooldown(a.ID, time.Minute)
			continue
		}
		resp, derr := b.doUpstream(r.Context(), client, acc, upBody)
		if derr != nil {
			lastErr = "upstream unreachable: " + derr.Error()
			b.pool.cooldown(a.ID, 30*time.Second)
			continue
		}
		// 401/403：强制续期后重试一次。
		if resp.StatusCode == 401 || resp.StatusCode == 403 {
			drainClose(resp)
			acc2, rerr := b.pool.Ensure(r.Context(), a.ID, true, 0)
			if rerr == nil {
				resp, derr = b.doUpstream(r.Context(), client, acc2, upBody)
				if derr != nil {
					lastErr = "upstream unreachable: " + derr.Error()
					b.pool.cooldown(a.ID, 30*time.Second)
					continue
				}
			}
		}
		if resp.StatusCode == 401 || resp.StatusCode == 403 {
			drainClose(resp)
			b.pool.invalidate(a.ID)
			lastErr = fmt.Sprintf("账号 %s 凭据失效", shortID(a.ID))
			continue
		}
		if resp.StatusCode == 429 || resp.StatusCode == 402 {
			snippet := drainSnippet(resp)
			b.pool.cooldown(a.ID, 10*time.Minute)
			lastErr = fmt.Sprintf("账号 %s 额度不足/限流（HTTP %d）", shortID(a.ID), resp.StatusCode)
			if snippet != "" {
				lastErr += "：" + snippet
			}
			continue
		}
		if resp.StatusCode >= 500 {
			snippet := drainSnippet(resp)
			b.pool.cooldown(a.ID, 30*time.Second)
			lastErr = fmt.Sprintf("账号 %s 上游 %d", shortID(a.ID), resp.StatusCode)
			if snippet != "" {
				lastErr += "：" + snippet
			}
			continue
		}
		if resp.StatusCode != 200 {
			msg, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<10))
			resp.Body.Close()
			b.recordRequest("", false, fmt.Sprintf("WorkBuddy %d: %s", resp.StatusCode, strings.TrimSpace(string(msg))))
			openAIError(w, resp.StatusCode,
				fmt.Sprintf("WorkBuddy %d: %s", resp.StatusCode, strings.TrimSpace(string(msg))),
				"upstream_error")
			return
		}

		b.recordRequest(a.ID, true, "")

		if clientStream {
			w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
			w.Header().Set("Cache-Control", "no-cache")
			w.Header().Set("X-Accel-Buffering", "no")
			w.Header().Set("X-WorkBuddy-Account", a.ID)
			w.WriteHeader(200)
			streamThrough(r.Context(), w, resp.Body)
			resp.Body.Close()
			return
		}
		agg, aerr := aggregate(resp.Body)
		resp.Body.Close()
		if aerr != nil {
			b.recordRequest("", false, "aggregate stream: "+aerr.Error())
			openAIError(w, 502, "aggregate stream: "+aerr.Error(), "upstream_stream_error")
			return
		}
		agg.Model = modelID
		w.Header().Set("X-WorkBuddy-Account", a.ID)
		writeJSON(w, 200, agg)
		return
	}

	if lastErr == "" {
		lastErr = b.noAccountReason()
	}
	b.recordRequest("", false, lastErr)
	openAIError(w, http.StatusServiceUnavailable, lastErr, "no_account_available")
}

// noAccountReason 解释为什么一个可用账号都选不出来：优先指出全部冷却中及其最早恢复时间。
func (b *Bridge) noAccountReason() string {
	views := b.pool.Views()
	if len(views) == 0 {
		return "号池为空：请到 WorkBuddy 页「从本机导入」或添加账号"
	}
	cooling, minCool := 0, 0
	for _, v := range views {
		if v.CoolingSeconds > 0 {
			cooling++
			if minCool == 0 || v.CoolingSeconds < minCool {
				minCool = v.CoolingSeconds
			}
		}
	}
	if cooling == len(views) {
		return fmt.Sprintf("号池里没有可用账号：%d 个账号冷却中，约 %d 秒后恢复", cooling, minCool)
	}
	return "号池里没有可用账号（全部停用/冷却/失效），请检查 WorkBuddy 页"
}

// drainSnippet 读完并关闭响应体，截取一小段用于错误提示（优先取 JSON 里的 message）。
func drainSnippet(resp *http.Response) string {
	if resp == nil || resp.Body == nil {
		return ""
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<10))
	resp.Body.Close()
	return errSnippet(raw)
}

// errSnippet 从上游错误响应里取可读摘要：JSON 的 error.message / message / msg，否则压平原文。
func errSnippet(raw []byte) string {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return ""
	}
	var env struct {
		Error   json.RawMessage `json:"error"`
		Message string          `json:"message"`
		Msg     string          `json:"msg"`
	}
	if json.Unmarshal(raw, &env) == nil {
		if m := strings.TrimSpace(env.Message); m != "" {
			return clipHint(m)
		}
		if m := strings.TrimSpace(env.Msg); m != "" {
			return clipHint(m)
		}
		if len(env.Error) > 0 {
			var obj struct {
				Message string `json:"message"`
				Code    any    `json:"code"`
			}
			if json.Unmarshal(env.Error, &obj) == nil {
				if m := strings.TrimSpace(obj.Message); m != "" {
					return clipHint(m)
				}
			}
			var s string
			if json.Unmarshal(env.Error, &s) == nil && strings.TrimSpace(s) != "" {
				return clipHint(s)
			}
		}
	}
	return clipHint(strings.Join(strings.Fields(string(raw)), " "))
}

func clipHint(s string) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) > 120 {
		return string(r[:120]) + "…"
	}
	return string(r)
}

// recordRequest 记录一次网关对话结果：成功按账号计数，失败记录次数与最近原因。
func (b *Bridge) recordRequest(accountID string, ok bool, errMsg string) {
	b.mu.Lock()
	b.lastRequestAt = time.Now()
	if ok {
		b.requests++
		if accountID != "" {
			b.reqByAccount[accountID]++
		}
	} else {
		b.requestErrors++
		if errMsg != "" {
			b.lastChatErr = errMsg
		}
	}
	b.mu.Unlock()
}

func drainClose(resp *http.Response) {
	if resp == nil || resp.Body == nil {
		return
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 8<<10))
	resp.Body.Close()
}

func (b *Bridge) doUpstream(ctx context.Context, client *http.Client, a Account, body []byte) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, b.cfg.UpstreamBase+"/v2/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	setUpstreamHeaders(req, a)
	return client.Do(req)
}

func setUpstreamHeaders(req *http.Request, a Account) {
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
	convID, reqID := uuid(), randID(16)
	h := req.Header
	h.Set("Authorization", a.Authorization)
	h.Set("X-Device-Token", a.DeviceToken)
	h.Set("X-User-Id", a.UserID)
	h.Set("X-Domain", domain)
	h.Set("X-Product", product)
	h.Set("X-Conversation-Id", convID)
	h.Set("X-Conversation-Request-Id", reqID)
	h.Set("X-Conversation-Message-Id", randID(16))
	h.Set("X-Request-Id", reqID)
	h.Set("X-Root-Request-Id", reqID)
	h.Set("X-Agent-Intent", "craft")
	h.Set("X-Agent-Runtime", "local-agent")
	h.Set("X-Agent-Type", "main")
	h.Set("X-Agent-Purpose", "conversation")
	h.Set("X-Ide-Type", "WorkBuddy")
	h.Set("X-Ide-Name", "WorkBuddy")
	h.Set("X-Ide-Version", "5.11.3")
	h.Set("X-Client-Version", "5.11.3")
	h.Set("X-Client-Platform", "windows")
	h.Set("X-Client-Product", "WorkBuddy")
	h.Set("X-Private-Data", "false")
	h.Set("X-Requested-With", "XMLHttpRequest")
	h.Set("Content-Type", "application/json")
	h.Set("Accept", "text/event-stream, application/json")
	h.Set("User-Agent", ua)
}

func errString(err error) string {
	if err == nil {
		return "unknown"
	}
	return err.Error()
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func openAIError(w http.ResponseWriter, status int, msg, code string) {
	writeJSON(w, status, map[string]any{
		"error": map[string]any{"message": msg, "type": "upstream_error", "code": code},
	})
}

// requireAPIKey 对除 /healthz 外的请求校验 API Key（Bearer 或 X-Api-Key）。
func requireAPIKey(key string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			next.ServeHTTP(w, r)
			return
		}
		got := strings.TrimSpace(r.Header.Get("X-Api-Key"))
		if got == "" {
			a := strings.TrimSpace(r.Header.Get("Authorization"))
			if len(a) > 7 && strings.EqualFold(a[:7], "bearer ") {
				got = strings.TrimSpace(a[7:])
			} else {
				got = a
			}
		}
		if subtle.ConstantTimeCompare([]byte(got), []byte(key)) != 1 {
			openAIError(w, http.StatusUnauthorized, "invalid api key", "invalid_api_key")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func randID(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func uuid() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func streamThrough(ctx context.Context, w http.ResponseWriter, body io.Reader) {
	flusher, _ := w.(http.Flusher)
	buf := make([]byte, 8192)
	for {
		if ctx.Err() != nil {
			return
		}
		n, err := body.Read(buf)
		if n > 0 {
			if _, werr := w.Write(buf[:n]); werr != nil {
				return
			}
			if flusher != nil {
				flusher.Flush()
			}
		}
		if err != nil {
			return
		}
	}
}
