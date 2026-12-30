package hub

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"workbuddy-pool/core/qoder"
	"workbuddy-pool/core/store"
	"workbuddy-pool/core/trae"
	"workbuddy-pool/core/wb"
)

// Hub 是 8800 统一网关：合并平台模型、按置顶账号平台路由。
type Hub struct {
	mu      sync.Mutex
	dataDir string
	path    string
	st      *store.Store
	wb      *wb.Bridge
	qd      *qoder.Manager
	tr      *trae.Manager
	logf    func(string, ...any)

	ln        net.Listener
	srv       *http.Server
	running   bool
	startedAt time.Time
	onRequest func()
	addr      string

	active     string
	aliases    []ModelAlias
	lanAccess  bool
	lanToken   string
	requireKey bool // 本机回环也要求访问 Key

	modelPrices map[string]ModelPrice
	usage       *usageStore

	requests int64
	errors   int64
	lastErr  string
	lastAt   time.Time

	client *http.Client
}

const recordsMax = 200

type diskSettings struct {
	ActiveAccount      string                `json:"activeAccount,omitempty"`
	ModelAliases       []ModelAlias          `json:"modelAliases,omitempty"`
	LanAccess          bool                  `json:"lanAccess,omitempty"`
	LanToken           string                `json:"lanToken,omitempty"`
	RequireKeyLoopback bool                  `json:"requireKeyLoopback,omitempty"`
	ModelPrices        map[string]ModelPrice `json:"modelPrices,omitempty"`
}

// settingKeyHub 是网关设置在状态库 settings 表里的键。
const settingKeyHub = "hub"

func NewHub(dataDir string, st *store.Store, wbBridge *wb.Bridge, qd *qoder.Manager, tr *trae.Manager, logf func(string, ...any)) *Hub {
	if logf == nil {
		logf = func(string, ...any) {}
	}
	if st == nil {
		if opened, err := store.Open(dataDir); err != nil {
			logf("打开本地状态库失败: %v", err)
		} else {
			st = opened
		}
	}
	h := &Hub{
		dataDir:     dataDir,
		path:        filepath.Join(dataDir, "hub.json"),
		st:          st,
		wb:          wbBridge,
		qd:          qd,
		tr:          tr,
		logf:        logf,
		modelPrices: map[string]ModelPrice{},
		usage:       newUsageStore(dataDir, st),
		client: &http.Client{Timeout: 0, Transport: &http.Transport{
			Proxy:              nil,
			MaxIdleConns:       64,
			IdleConnTimeout:    90 * time.Second,
			DisableCompression: false,
			ForceAttemptHTTP2:  false,
		}},
	}
	h.load()
	return h
}

func (h *Hub) load() {
	if h.st == nil {
		return
	}
	// 旧版 hub.json 只在首次启动时导入状态库，之后只读库。
	if err := h.st.ImportOnce("settings:hub", func() error {
		raw, err := os.ReadFile(h.path)
		if err != nil {
			return nil // 没有旧数据可导
		}
		var s diskSettings
		if json.Unmarshal(raw, &s) != nil {
			return nil
		}
		return h.st.SetSetting(settingKeyHub, s)
	}); err != nil {
		h.logf("导入旧版网关设置失败: %v", err)
	}
	var s diskSettings
	if ok, err := h.st.SettingInto(settingKeyHub, &s); err != nil || !ok {
		return
	}
	h.active = s.ActiveAccount
	h.aliases = s.ModelAliases
	h.lanAccess = s.LanAccess
	h.lanToken = strings.TrimSpace(s.LanToken)
	h.requireKey = s.RequireKeyLoopback
	if s.ModelPrices != nil {
		h.modelPrices = s.ModelPrices
	}
}

func (h *Hub) saveLocked() error {
	if h.st == nil {
		return fmt.Errorf("本地状态库未就绪")
	}
	return h.st.SetSetting(settingKeyHub, diskSettings{
		ActiveAccount:      h.active,
		ModelAliases:       h.aliases,
		LanAccess:          h.lanAccess,
		LanToken:           h.lanToken,
		RequireKeyLoopback: h.requireKey,
		ModelPrices:        h.modelPrices,
	})
}

// ApplyActive 把持久化的置顶账号应用到对应平台。
func (h *Hub) ApplyActive() {
	h.mu.Lock()
	id := h.active
	h.mu.Unlock()
	if id == "" {
		return
	}
	switch {
	case strings.HasPrefix(id, "q"):
		_ = h.qd.SetActive(id)
	case strings.HasPrefix(id, "t"):
		if h.tr != nil {
			_ = h.tr.SetActive(id)
		}
	default:
		_ = h.wb.SetActiveAccount(id)
	}
}

// Active 返回置顶账号 ID。
func (h *Hub) Active() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.active
}

// SetActive 设置置顶账号；空字符串恢复自动轮询。
func (h *Hub) SetActive(id string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if id == "" {
		h.active = ""
		_ = h.wb.SetActiveAccount("")
		_ = h.qd.SetActive("")
		if h.tr != nil {
			_ = h.tr.SetActive("")
		}
		return h.saveLocked()
	}
	if strings.HasPrefix(id, "q") {
		if err := h.qd.SetActive(id); err != nil {
			return err
		}
		_ = h.wb.SetActiveAccount("")
		if h.tr != nil {
			_ = h.tr.SetActive("")
		}
	} else if strings.HasPrefix(id, "t") {
		if h.tr == nil {
			return fmt.Errorf("Trae 模块未初始化")
		}
		if err := h.tr.SetActive(id); err != nil {
			return err
		}
		_ = h.wb.SetActiveAccount("")
		_ = h.qd.SetActive("")
	} else {
		if err := h.wb.SetActiveAccount(id); err != nil {
			return err
		}
		_ = h.qd.SetActive("")
		if h.tr != nil {
			_ = h.tr.SetActive("")
		}
	}
	h.active = id
	return h.saveLocked()
}

// Aliases 返回模型映射副本。
func (h *Hub) Aliases() []ModelAlias {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]ModelAlias(nil), h.aliases...)
}

// SetAliases 覆盖模型映射并落盘。
func (h *Hub) SetAliases(list []ModelAlias) error {
	seen := map[string]bool{}
	out := make([]ModelAlias, 0, len(list))
	for _, a := range list {
		a.ID = strings.TrimSpace(a.ID)
		if a.ID == "" || seen[strings.ToLower(a.ID)] {
			continue
		}
		seen[strings.ToLower(a.ID)] = true
		a.Name = strings.TrimSpace(a.Name)
		a.WorkBuddy = strings.TrimSpace(a.WorkBuddy)
		a.Qoder = strings.TrimSpace(a.Qoder)
		a.Trae = strings.TrimSpace(a.Trae)
		a.Platform = strings.ToLower(strings.TrimSpace(a.Platform))
		switch a.Platform {
		case "workbuddy", "qoder", "trae":
		default:
			a.Platform = ""
		}
		out = append(out, a)
	}
	h.mu.Lock()
	h.aliases = out
	err := h.saveLocked()
	h.mu.Unlock()
	return err
}

// Models 返回合并后的模型列表：同显示名跨平台合并；自定义别名覆盖同名项。
func (h *Hub) Models() []ModelView {
	type entry struct {
		view   ModelView
		source modelSource
	}
	table := map[string]*entry{}
	order := []string{}

	add := func(key, id, display, platform, native string) {
		if key == "" {
			return
		}
		e, ok := table[key]
		if !ok {
			e = &entry{view: ModelView{ID: nonEmpty(display, id), Object: "model", OwnedBy: "workbuddy-pool"}}
			table[key] = e
			order = append(order, key)
		}
		if platform == "workbuddy" {
			if e.source.wbID == "" {
				e.source.wbID = native
			}
		} else if platform == "qoder" {
			if e.source.qdID == "" {
				e.source.qdID = native
			}
		} else if platform == "trae" {
			if e.source.traeID == "" {
				e.source.traeID = native
			}
		}
		for _, p := range e.view.Platforms {
			if p == platform {
				return
			}
		}
		e.view.Platforms = append(e.view.Platforms, platform)
	}

	for _, m := range wb.LoadCatalog() {
		display := m.Name
		if display == "" {
			display = m.ID
		}
		add(normalizeModelName(display), m.ID, display, "workbuddy", m.ID)
	}
	for _, m := range h.qd.GatewayModels() {
		display := nonEmpty(m.Display, m.Key)
		add(normalizeModelName(display), m.Key, display, "qoder", m.Key)
	}
	if h.tr != nil {
		for _, m := range h.tr.GatewayModels() {
			display := nonEmpty(m.Display, m.Key)
			add(normalizeModelName(display), m.Key, display, "trae", m.Key)
		}
	}

	h.mu.Lock()
	aliases := append([]ModelAlias(nil), h.aliases...)
	h.mu.Unlock()

	out := make([]ModelView, 0, len(order)+len(aliases))
	seenID := map[string]bool{}
	for _, a := range aliases {
		platforms := []string{}
		if a.Platform != "" {
			// 固定平台：只展示实际会路由到的平台。
			switch a.Platform {
			case "workbuddy":
				if a.WorkBuddy != "" {
					platforms = append(platforms, "workbuddy")
				}
			case "qoder":
				if a.Qoder != "" {
					platforms = append(platforms, "qoder")
				}
			case "trae":
				if a.Trae != "" {
					platforms = append(platforms, "trae")
				}
			}
		} else {
			if a.WorkBuddy != "" {
				platforms = append(platforms, "workbuddy")
			}
			if a.Qoder != "" {
				platforms = append(platforms, "qoder")
			}
			if a.Trae != "" {
				platforms = append(platforms, "trae")
			}
		}
		out = append(out, ModelView{ID: a.ID, Object: "model", OwnedBy: "workbuddy-pool", Name: nonEmpty(a.Name, a.ID), Platforms: platforms})
		seenID[strings.ToLower(a.ID)] = true
	}
	for _, k := range order {
		e := table[k]
		if seenID[strings.ToLower(e.view.ID)] {
			continue
		}
		out = append(out, e.view)
	}
	return out
}

// resolveModel 把客户端模型名解析为平台 + 原生模型 ID。
func (h *Hub) resolveModel(model string) (platform, native string, err error) {
	raw := strings.TrimSpace(model)
	if raw == "" {
		return "", "", fmt.Errorf("缺少 model")
	}
	h.mu.Lock()
	aliases := append([]ModelAlias(nil), h.aliases...)
	active := h.active
	h.mu.Unlock()

	// 1) 自定义别名精确匹配
	for _, a := range aliases {
		if strings.EqualFold(a.ID, raw) || strings.EqualFold(nonEmpty(a.Name, a.ID), raw) {
			src := modelSource{wbID: a.WorkBuddy, qdID: a.Qoder, traeID: a.Trae}
			if a.Platform != "" {
				native := ""
				switch a.Platform {
				case "workbuddy":
					native = src.wbID
				case "qoder":
					native = src.qdID
				case "trae":
					native = src.traeID
				}
				if native == "" {
					return "", "", fmt.Errorf("模型 %s 固定到 %s，但未配置该平台的原生模型", a.ID, platformLabel(a.Platform))
				}
				return a.Platform, native, nil
			}
			return h.pickPlatform(src, active, raw)
		}
	}

	// 2) 合并后的原生模型（按显示名）
	type cand struct {
		src   modelSource
		views []string
	}
	table := map[string]*cand{}
	add := func(key, platform, native string) {
		if key == "" {
			return
		}
		c, ok := table[key]
		if !ok {
			c = &cand{}
			table[key] = c
		}
		if platform == "workbuddy" && c.src.wbID == "" {
			c.src.wbID = native
		}
		if platform == "qoder" && c.src.qdID == "" {
			c.src.qdID = native
		}
		if platform == "trae" && c.src.traeID == "" {
			c.src.traeID = native
		}
	}
	for _, m := range wb.LoadCatalog() {
		display := nonEmpty(m.Name, m.ID)
		add(normalizeModelName(display), "workbuddy", m.ID)
	}
	for _, m := range h.qd.GatewayModels() {
		display := nonEmpty(m.Display, m.Key)
		add(normalizeModelName(display), "qoder", m.Key)
	}
	if h.tr != nil {
		for _, m := range h.tr.GatewayModels() {
			display := nonEmpty(m.Display, m.Key)
			add(normalizeModelName(display), "trae", m.Key)
		}
	}
	if c, ok := table[normalizeModelName(raw)]; ok {
		return h.pickPlatform(c.src, active, raw)
	}

	// 3) 直接命中平台原生 ID / 显示名
	for _, m := range wb.LoadCatalog() {
		if strings.EqualFold(m.ID, raw) || strings.EqualFold(m.Name, raw) {
			return h.pickPlatform(modelSource{wbID: m.ID}, active, raw)
		}
	}
	for _, m := range h.qd.GatewayModels() {
		if strings.EqualFold(m.Key, raw) || strings.EqualFold(m.Display, raw) {
			return h.pickPlatform(modelSource{qdID: m.Key}, active, raw)
		}
	}
	if h.tr != nil {
		for _, m := range h.tr.GatewayModels() {
			if strings.EqualFold(m.Key, raw) || strings.EqualFold(m.Display, raw) {
				return h.pickPlatform(modelSource{traeID: m.Key}, active, raw)
			}
		}
	}
	return "", "", fmt.Errorf("未知模型: %s", raw)
}

func (h *Hub) pickPlatform(src modelSource, active, model string) (string, string, error) {
	pinned := ""
	if active != "" {
		switch {
		case strings.HasPrefix(active, "q"):
			pinned = "qoder"
		case strings.HasPrefix(active, "t"):
			pinned = "trae"
		default:
			pinned = "workbuddy"
		}
	}
	has := func(p string) bool {
		if p == "workbuddy" {
			return src.wbID != ""
		}
		if p == "qoder" {
			return src.qdID != ""
		}
		if p == "trae" {
			return src.traeID != ""
		}
		return false
	}
	native := func(p string) string {
		if p == "workbuddy" {
			return src.wbID
		}
		if p == "trae" {
			return src.traeID
		}
		return src.qdID
	}
	if pinned != "" && has(pinned) {
		return pinned, native(pinned), nil
	}
	// 未置顶或置顶平台没有该模型：选唯一平台，否则优先有账号的平台。
	choices := []string{}
	for _, p := range []string{"workbuddy", "qoder", "trae"} {
		if has(p) {
			choices = append(choices, p)
		}
	}
	if len(choices) == 1 {
		return choices[0], native(choices[0]), nil
	}
	if len(choices) == 0 {
		return "", "", fmt.Errorf("模型 %s 没有配置任何平台映射", model)
	}
	for _, p := range choices {
		if h.platformAvailable(p) {
			return p, native(p), nil
		}
	}
	return choices[0], native(choices[0]), nil
}

func (h *Hub) platformAvailable(p string) bool {
	if p == "workbuddy" {
		n := 0
		for _, a := range h.wb.Accounts() {
			if a.Enabled && !a.Invalid {
				n++
			}
		}
		return n > 0
	}
	if p == "qoder" {
		_, enabled := h.qd.Count()
		return enabled > 0
	}
	if p == "trae" {
		if h.tr == nil {
			return false
		}
		_, enabled := h.tr.Count()
		return enabled > 0
	}
	return false
}

// ---------- 局域网访问 ----------

func newLanToken() string {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "wbk_" + hex.EncodeToString([]byte(time.Now().Format(time.RFC3339Nano)))[:48]
	}
	return "wbk_" + hex.EncodeToString(b)
}

// SetLanAccess 开启/关闭局域网监听；开启时若没有 Key 会自动生成。返回当前 Key。
func (h *Hub) SetLanAccess(enabled bool, token string) (string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.lanAccess = enabled
	if strings.TrimSpace(token) != "" {
		h.lanToken = strings.TrimSpace(token)
	} else if enabled && h.lanToken == "" {
		h.lanToken = newLanToken()
	}
	return h.lanToken, h.saveLocked()
}

// RegenerateLanToken 生成新的局域网访问 Key。
func (h *Hub) RegenerateLanToken() (string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.lanToken = newLanToken()
	return h.lanToken, h.saveLocked()
}

// LanAccess 返回局域网开关与 Key。
func (h *Hub) LanAccess() (bool, string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.lanAccess, h.lanToken
}

// RequireKeyLoopback 返回本机回环是否也要求访问 Key。
func (h *Hub) RequireKeyLoopback() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.requireKey
}

// SetRequireKeyLoopback 开启/关闭「本机也校验 Key」；开启时若没有 Key 会自动生成。返回当前 Key。
func (h *Hub) SetRequireKeyLoopback(enabled bool) (string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.requireKey = enabled
	if enabled && h.lanToken == "" {
		h.lanToken = newLanToken()
	}
	return h.lanToken, h.saveLocked()
}

// ModelPrices 返回模型单价的副本。
func (h *Hub) ModelPrices() map[string]ModelPrice {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make(map[string]ModelPrice, len(h.modelPrices))
	for k, v := range h.modelPrices {
		out[k] = v
	}
	return out
}

// SetModelPrices 覆盖模型单价并落盘；key 为模型名（不区分大小写），单价按每百万 token。
func (h *Hub) SetModelPrices(prices map[string]ModelPrice) error {
	out := map[string]ModelPrice{}
	for k, v := range prices {
		k = strings.TrimSpace(k)
		if k == "" || v.In < 0 || v.Out < 0 {
			continue
		}
		out[k] = v
	}
	h.mu.Lock()
	h.modelPrices = out
	err := h.saveLocked()
	h.mu.Unlock()
	return err
}

// RecentRequests 返回最近请求记录（最新在前），不含请求/响应正文。
func (h *Hub) RecentRequests() []ChatRecord {
	if h.st == nil {
		return nil
	}
	list, err := h.st.RecentRequests(recordsMax)
	if err != nil {
		return nil
	}
	out := make([]ChatRecord, 0, len(list))
	for _, r := range list {
		out = append(out, chatRecordOf(r))
	}
	return out
}

// RequestDetail 返回某条请求记录的详情（含落库的请求/响应正文）；不存在时返回 (nil, nil)。
func (h *Hub) RequestDetail(id int64) (*RequestDetail, error) {
	if h.st == nil || id <= 0 {
		return nil, nil
	}
	r, err := h.st.RequestDetail(id)
	if err != nil || r == nil {
		return nil, err
	}
	d := chatRecordOf(*r)
	return &RequestDetail{
		ChatRecord: d,
		ReqText:    r.ReqText,
		ReqSize:    r.ReqSize,
		ReqTrunc:   r.ReqTrunc,
		RespText:   r.RespText,
		RespSize:   r.RespSize,
		RespTrunc:  r.RespTrunc,
		RespKind:   r.RespKind,
	}, nil
}

func chatRecordOf(r store.Request) ChatRecord {
	return ChatRecord{
		ID:         r.ID,
		At:         r.At.Format("01-02 15:04:05"),
		Model:      r.Model,
		Native:     r.Native,
		Platform:   r.Platform,
		Account:    r.Account,
		Status:     r.Status,
		DurationMs: r.DurationMs,
		Prompt:     r.Prompt,
		Completion: r.Completion,
		Total:      r.Total,
		Estimated:  r.Estimated,
		Stream:     r.Stream,
		Err:        r.Err,
	}
}

// Usage 返回最近 days 天的用量与费用估算。
func (h *Hub) Usage(days int) []UsageDay {
	prices := h.ModelPrices()
	return h.usage.View(prices, days)
}

// SetOnRequest 注册请求完成通知，不向桌面事件传递正文或凭据。
func (h *Hub) SetOnRequest(fn func()) {
	h.mu.Lock()
	h.onRequest = fn
	h.mu.Unlock()
}

func (h *Hub) addRecord(rec ChatRecord, at time.Time) {
	h.mu.Lock()
	notify := h.onRequest
	h.mu.Unlock()
	if notify != nil {
		defer notify()
	}
	if h.st == nil {
		return
	}
	_ = h.st.AddRequest(store.Request{
		At:         at,
		Model:      rec.Model,
		Native:     rec.Native,
		Platform:   rec.Platform,
		Account:    rec.Account,
		Status:     rec.Status,
		DurationMs: rec.DurationMs,
		Prompt:     rec.Prompt,
		Completion: rec.Completion,
		Total:      rec.Total,
		Estimated:  rec.Estimated,
		Stream:     rec.Stream,
		Err:        rec.Err,
		ReqText:    rec.ReqText,
		ReqSize:    rec.ReqSize,
		ReqTrunc:   rec.ReqTrunc,
		RespText:   rec.RespText,
		RespSize:   rec.RespSize,
		RespTrunc:  rec.RespTrunc,
		RespKind:   rec.RespKind,
	}, recordsMax)
}

func (h *Hub) addUsage(platform, model string, tu tokenUsage) {
	h.usage.Add(platform, model, tu, time.Now())
}

// LanURLs 返回本机所有可用的局域网 Base URL。
func (h *Hub) LanURLs() []string {
	h.mu.Lock()
	enabled, addr := h.lanAccess, h.addr
	h.mu.Unlock()
	if !enabled {
		return nil
	}
	port := "8800"
	if addr != "" {
		if _, p, err := net.SplitHostPort(addr); err == nil && p != "" {
			port = p
		}
	}
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	out := []string{}
	seen := map[string]bool{}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := iface.Addrs()
		for _, a := range addrs {
			var ip net.IP
			switch v := a.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			ip4 := ip.To4()
			if ip4 == nil || ip4.IsLoopback() || ip4.IsLinkLocalUnicast() {
				continue
			}
			u := "http://" + ip4.String() + ":" + port + "/v1"
			if !seen[u] {
				seen[u] = true
				out = append(out, u)
			}
		}
	}
	sort.Strings(out)
	return out
}

func isLoopbackRemote(remote string) bool {
	host := remote
	if h, _, err := net.SplitHostPort(remote); err == nil {
		host = h
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return ip != nil && ip.IsLoopback()
}

func requestToken(r *http.Request) string {
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(auth) > 7 && strings.EqualFold(auth[:7], "bearer ") {
		return strings.TrimSpace(auth[7:])
	}
	if v := strings.TrimSpace(r.Header.Get("X-API-Key")); v != "" {
		return v
	}
	return strings.TrimSpace(r.Header.Get("api-key"))
}

// authMiddleware 本机免 Key；局域网请求必须带访问 Key（healthz 除外）。
func (h *Hub) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			next.ServeHTTP(w, r)
			return
		}
		loopback := isLoopbackRemote(r.RemoteAddr)
		h.mu.Lock()
		enabled, token, requireKey := h.lanAccess, h.lanToken, h.requireKey
		h.mu.Unlock()
		if loopback && !requireKey {
			next.ServeHTTP(w, r)
			return
		}
		if !loopback && !enabled {
			writeErr(w, 403, "局域网访问未开启")
			return
		}
		got := requestToken(r)
		if token == "" || got == "" || subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
			msg := "需要局域网访问 Key：Authorization: Bearer <key> 或 X-API-Key"
			if loopback {
				msg = "已开启本机 Key 校验：请带 Authorization: Bearer <key> 或 X-API-Key"
			}
			writeErr(w, 401, msg)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// Start 启动内部平台网关与 8800 统一网关。
func (h *Hub) Start() error {
	h.mu.Lock()
	if h.running {
		h.mu.Unlock()
		return nil
	}
	h.mu.Unlock()

	if err := h.ensurePlatform("workbuddy"); err != nil {
		h.logf("WorkBuddy 内部网关未启动: %v", err)
	}
	if err := h.ensurePlatform("qoder"); err != nil {
		h.logf("Qoder 内部网关未启动: %v", err)
	}
	if h.tr != nil {
		if err := h.ensurePlatform("trae"); err != nil {
			h.logf("Trae 内部网关未启动: %v", err)
		}
	}

	h.mu.Lock()
	lan := h.lanAccess
	h.mu.Unlock()
	bindAddr := "127.0.0.1:8800"
	if lan {
		bindAddr = "0.0.0.0:8800"
	}
	ln, err := net.Listen("tcp", bindAddr)
	if err != nil {
		return fmt.Errorf("监听 %s 失败: %w", bindAddr, err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", h.handleHealth)
	mux.HandleFunc("/v1/models", h.handleModels)
	mux.HandleFunc("/v1/chat/completions", h.handleChat)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		writeErr(w, 404, "not found: "+r.URL.Path)
	})
	srv := &http.Server{Handler: h.authMiddleware(mux), ReadHeaderTimeout: 15 * time.Second}
	h.mu.Lock()
	h.ln = ln
	h.srv = srv
	h.addr = ln.Addr().String()
	h.running = true
	h.startedAt = time.Now()
	h.mu.Unlock()
	go func() {
		_ = srv.Serve(ln)
		h.mu.Lock()
		if h.srv == srv {
			h.running = false
		}
		h.mu.Unlock()
	}()
	if lan {
		h.logf("统一网关已启动（局域网）：http://%s（非本机请求需访问 Key）", ln.Addr().String())
	} else {
		h.logf("统一网关已启动：http://%s", ln.Addr().String())
	}
	return nil
}

// Stop 停止 8800 与平台内部网关。
func (h *Hub) Stop(ctx context.Context) error {
	h.mu.Lock()
	if !h.running {
		h.mu.Unlock()
		return nil
	}
	srv := h.srv
	h.running = false
	h.mu.Unlock()
	if srv != nil {
		_ = srv.Shutdown(ctx)
	}
	_ = h.wb.Stop(ctx)
	_ = h.qd.StopGateway(ctx)
	if h.tr != nil {
		_ = h.tr.StopGateway(ctx)
	}
	return nil
}

func (h *Hub) Running() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.running
}

// RunningSince 以统一网关监听成功的时间为准，不跟随内部平台的启停。
func (h *Hub) RunningSince() time.Time {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.running {
		return time.Time{}
	}
	return h.startedAt
}

func (h *Hub) Addr() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.addr
}

func (h *Hub) ensurePlatform(p string) error {
	if p == "workbuddy" {
		if h.wb.Running() {
			return nil
		}
		if len(h.wb.Accounts()) == 0 {
			return fmt.Errorf("WorkBuddy 号池为空")
		}
		return h.wb.Start()
	}
	if p == "qoder" {
		if h.qd.GatewayRunning() {
			return nil
		}
		if total, _ := h.qd.Count(); total == 0 {
			return fmt.Errorf("Qoder 号池为空")
		}
		return h.qd.StartGateway("127.0.0.1:0")
	}
	if p == "trae" {
		if h.tr == nil {
			return fmt.Errorf("Trae 模块未初始化")
		}
		if h.tr.GatewayRunning() {
			return nil
		}
		if total, _ := h.tr.Count(); total == 0 {
			return fmt.Errorf("Trae 号池为空")
		}
		return h.tr.StartGateway("127.0.0.1:0")
	}
	return fmt.Errorf("未知平台: %s", p)
}

func (h *Hub) platformBase(p string) (string, error) {
	if err := h.ensurePlatform(p); err != nil {
		return "", err
	}
	if p == "workbuddy" {
		return "http://" + h.wb.Addr(), nil
	}
	if p == "trae" {
		return "http://" + h.tr.GatewayAddr(), nil
	}
	return "http://" + h.qd.GatewayAddr(), nil
}

func (h *Hub) handleHealth(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	n, e := h.requests, h.errors
	h.mu.Unlock()
	writeJSON(w, 200, map[string]any{"ok": true, "requests": n, "errors": e, "time": time.Now().Format(time.RFC3339)})
}

func (h *Hub) handleModels(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"object": "list", "data": h.Models()})
}

func (h *Hub) handleChat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, 405, "仅支持 POST")
		return
	}
	started := time.Now()
	var model string
	var stream bool
	var reqText string
	var reqSize int
	var reqTrunc bool
	fail := func(rec ChatRecord, msg string) {
		h.record(false, msg)
		rec.Model = model
		rec.Stream = stream
		rec.Err = msg
		rec.DurationMs = time.Since(started).Milliseconds()
		rec.At = time.Now().Format("01-02 15:04:05")
		rec.ReqText, rec.ReqSize, rec.ReqTrunc = reqText, reqSize, reqTrunc
		h.addRecord(rec, time.Now())
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 64<<20))
	if err != nil {
		writeErr(w, 400, "读取请求失败: "+err.Error())
		fail(ChatRecord{}, err.Error())
		return
	}
	var payload map[string]json.RawMessage
	if err := json.Unmarshal(body, &payload); err != nil {
		reqText, reqTrunc = clipHeadTail(string(body), detailReqHard)
		reqSize = len(body)
		writeErr(w, 400, "请求体不是合法 JSON: "+err.Error())
		fail(ChatRecord{}, err.Error())
		return
	}
	reqText, reqSize, reqTrunc = prepareRequestDetail(body)
	_ = json.Unmarshal(payload["model"], &model)
	_ = json.Unmarshal(payload["stream"], &stream)
	platform, native, err := h.resolveModel(model)
	if err != nil {
		writeErr(w, 400, err.Error())
		fail(ChatRecord{}, err.Error())
		return
	}
	base, err := h.platformBase(platform)
	if err != nil {
		writeErr(w, 503, err.Error())
		fail(ChatRecord{Native: native, Platform: platform}, err.Error())
		return
	}
	payload["model"], _ = json.Marshal(native)
	out, err := json.Marshal(payload)
	if err != nil {
		writeErr(w, 500, err.Error())
		fail(ChatRecord{Native: native, Platform: platform}, err.Error())
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, base+"/v1/chat/completions", strings.NewReader(string(out)))
	if err != nil {
		writeErr(w, 500, err.Error())
		fail(ChatRecord{Native: native, Platform: platform}, err.Error())
		return
	}
	req.Header.Set("Content-Type", "application/json")
	if accept := r.Header.Get("Accept"); accept != "" {
		req.Header.Set("Accept", accept)
	}
	resp, err := h.client.Do(req)
	if err != nil {
		writeErr(w, 502, "平台网关不可达: "+err.Error())
		fail(ChatRecord{Native: native, Platform: platform}, err.Error())
		return
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	w.Header().Set("X-WorkBuddy-Platform", platform)
	w.Header().Set("X-WorkBuddy-Model", native)
	w.WriteHeader(resp.StatusCode)
	tap := newUsageTap(stream)
	flusher, _ := w.(http.Flusher)
	buf := make([]byte, 32*1024)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			tap.Write(buf[:n])
			if _, werr := w.Write(buf[:n]); werr != nil {
				break
			}
			if flusher != nil {
				flusher.Flush()
			}
		}
		if rerr != nil {
			break
		}
	}
	usage := tap.Usage()
	raw := tap.Bytes()
	if usage.Total == 0 {
		prompt := estimatePromptTokens(payload["messages"], native)
		completion := estimateTokensFor(native, extractCompletionText(stream, raw))
		if prompt+completion > 0 {
			usage = tokenUsage{Prompt: prompt, Completion: completion, Total: prompt + completion, Est: true}
		}
	}
	respText, respSize, respTrunc, respKind := buildRespDetail(stream, resp.StatusCode, resp.Header.Get("Content-Type"), raw)
	rec := ChatRecord{
		At:         time.Now().Format("01-02 15:04:05"),
		Model:      model,
		Native:     native,
		Platform:   platform,
		Account:    shortID(resp.Header.Get("X-WorkBuddy-Account")),
		Status:     resp.StatusCode,
		DurationMs: time.Since(started).Milliseconds(),
		Prompt:     usage.Prompt,
		Completion: usage.Completion,
		Total:      usage.Total,
		Estimated:  usage.Est,
		Stream:     stream,
		ReqText:    reqText,
		ReqSize:    reqSize,
		ReqTrunc:   reqTrunc,
		RespText:   respText,
		RespSize:   respSize,
		RespTrunc:  respTrunc,
		RespKind:   respKind,
	}
	if resp.StatusCode == 200 {
		h.record(true, "")
		h.addUsage(platform, model, usage)
	} else {
		rec.Err = fmt.Sprintf("%s HTTP %d", platform, resp.StatusCode)
		if msg := extractErrMsg(raw); msg != "" {
			rec.Err += ": " + msg
		}
		h.record(false, rec.Err)
	}
	h.addRecord(rec, time.Now())
}

func shortID(id string) string {
	id = strings.TrimSpace(id)
	if len(id) > 10 {
		return id[:8] + "…"
	}
	return id
}

func (h *Hub) record(ok bool, errMsg string) {
	h.mu.Lock()
	h.lastAt = time.Now()
	if ok {
		h.requests++
	} else {
		h.errors++
		if errMsg != "" {
			h.lastErr = errMsg
		}
	}
	h.mu.Unlock()
}

// Stats 按进程分别累计成功和失败次数，重启监听不重置。
func (h *Hub) Stats() (requests, errors int64, lastErr string, lastAt time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.requests, h.errors, h.lastErr, h.lastAt
}

// modelOptionLabel 在有可读显示名且与原生 ID 不同时拼成「显示名（原生ID）」。
func modelOptionLabel(value, display string) string {
	display = strings.TrimSpace(display)
	if display == "" || strings.EqualFold(display, value) {
		return value
	}
	return display + "（" + value + "）"
}

// PlatformModels 返回平台原生模型选项：Value 是原生 ID，Label 带可读名。
func (h *Hub) PlatformModels(platform string) []ModelOption {
	out := []ModelOption{}
	seen := map[string]bool{}
	add := func(value, display string) {
		value = strings.TrimSpace(value)
		if value == "" || seen[strings.ToLower(value)] {
			return
		}
		seen[strings.ToLower(value)] = true
		out = append(out, ModelOption{Value: value, Label: modelOptionLabel(value, display)})
	}
	if platform == "workbuddy" {
		for _, m := range wb.LoadCatalog() {
			add(m.ID, m.Name)
		}
		return out
	}
	if platform == "qoder" {
		for _, m := range h.qd.GatewayModels() {
			add(m.Key, m.Display)
		}
		return out
	}
	if platform == "trae" && h.tr != nil {
		for _, m := range h.tr.GatewayModels() {
			add(m.Key, m.Display)
		}
	}
	return out
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": map[string]any{"message": msg, "type": "gateway_error"}})
}
