package core

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"workbuddy-pool/core/hub"
	"workbuddy-pool/core/qoder"
	"workbuddy-pool/core/store"
	"workbuddy-pool/core/trae"
	"workbuddy-pool/core/wb"
)

const listenAddr = "127.0.0.1:8800"

// buildVersion 由发布构建通过 -ldflags -X 覆盖。
var buildVersion = "1.2.1"

const releasesLatestURL = "https://api.github.com/repos/smdcxg/workbuddy-pool/releases/latest"

// LogEntry 是界面日志条目。
type LogEntry struct {
	At    string `json:"at"`
	Level string `json:"level"`
	Msg   string `json:"msg"`
}

// App 是 WorkBuddy 专用的 Wails 应用对象：号池网关 + 积分 + 每日领取 + 新机取号。
type App struct {
	ctx     context.Context
	dataDir string
	st      *store.Store
	wb      *wb.Bridge
	qd      *qoder.Manager
	tr      *trae.Manager
	hub     *hub.Hub

	mu    sync.Mutex
	logs  []LogEntry
	capMu sync.Mutex
	cap   *Capture

	claimMu   sync.Mutex
	claimStop chan struct{}

	updLatest string
	updURL    string

	closeToTray bool
}

func NewApp() *App {
	dataDir := filepath.Join(os.Getenv("APPDATA"), "workbuddy-pool")
	a := &App{dataDir: dataDir}
	if st, err := store.Open(dataDir); err != nil {
		a.log("error", "打开本地状态库失败: "+err.Error())
	} else {
		a.st = st
	}
	a.wb = wb.New(wb.Config{
		ListenAddr:   "127.0.0.1:0",
		SecretsPath:  wb.DefaultSecretsPath(),
		AccountsPath: filepath.Join(dataDir, "accounts.json"),
		UpstreamBase: "https://www.workbuddy.cn",
		Store:        a.st,
		Logf: func(format string, args ...any) {
			a.log("info", fmt.Sprintf(format, args...))
		},
	})
	a.qd, _ = qoder.NewManager(dataDir, func(format string, args ...any) {
		a.log("info", fmt.Sprintf(format, args...))
	}, a.st)
	a.tr, _ = trae.NewManager(dataDir, func(format string, args ...any) {
		a.log("info", fmt.Sprintf(format, args...))
	}, a.st)
	a.hub = hub.NewHub(dataDir, a.st, a.wb, a.qd, a.tr, func(format string, args ...any) {
		a.log("info", fmt.Sprintf(format, args...))
	})
	a.loadUISettings()
	return a
}

func (a *App) Startup(ctx context.Context) {
	a.ctx = ctx
	a.hub.SetOnRequest(func() { runtime.EventsEmit(ctx, "gateway:request") })
	a.log("info", "多平台号池客户端启动，数据目录："+a.dataDir)
	go a.checkUpdate()
	a.startTray()
	a.hub.ApplyActive()
	total := len(a.wb.Accounts())
	if a.qd != nil {
		t, _ := a.qd.Count()
		total += t
	}
	if a.tr != nil {
		t, _ := a.tr.Count()
		total += t
	}
	if total == 0 {
		a.log("info", "号池为空：可「从本机导入」「粘贴导入」或「Qoder 浏览器授权」")
		return
	}
	if err := a.hub.Start(); err != nil {
		a.log("warn", "统一网关启动失败: "+err.Error())
		return
	}
	if a.wb.AutoCheckinEnabled() {
		a.startQoderAutoClaim()
	}
	if a.tr != nil {
		a.tr.StartCreditsLoop()
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		if err := a.wb.EnsureToken(ctx, 72*time.Hour); err != nil {
			a.log("warn", "WorkBuddy 凭据检查失败: "+err.Error())
		}
		if a.qd != nil {
			a.qd.EnsureAllTokens(ctx)
		}
		if a.tr != nil {
			a.tr.EnsureAllTokens(ctx)
			wctx, wcancel := context.WithTimeout(context.Background(), 30*time.Second)
			if n, werr := a.tr.RefreshWireFunctions(wctx); werr != nil {
				a.log("warn", "Trae 模型通道目录刷新失败: "+werr.Error())
			} else if n > 0 {
				a.log("info", fmt.Sprintf("Trae 模型通道目录已就绪（%d 个映射）", n))
			}
			wcancel()
		}
		st := a.unifiedStatus()
		a.log("info", fmt.Sprintf("号池：%d 个账号（启用 %d）", st.AccountCount, st.EnabledCount))

		ctx2, cancel2 := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel2()
		credits := a.wb.RefreshCredits(ctx2)
		known, sum := 0, 0.0
		for _, c := range credits {
			if c.Credits >= 0 {
				known++
				sum += c.Credits
			}
		}
		if a.qd != nil {
			for _, c := range a.qd.RefreshCredits(ctx2) {
				if c.Credits >= 0 {
					known++
					sum += c.Credits
				}
			}
		}
		if a.tr != nil {
			for _, c := range a.tr.RefreshCredits(ctx2) {
				if c.Credits >= 0 {
					known++
					sum += c.Credits
				}
			}
		}
		if known > 0 {
			a.log("info", fmt.Sprintf("剩余积分：%d 个账号合计 %g", known, sum))
		}
		a.wb.CheckinStatuses(ctx2)
		a.emitWB()
	}()
}

func (a *App) Shutdown(ctx context.Context) {
	if a.hub != nil {
		a.hub.SetOnRequest(nil)
	}
	a.capMu.Lock()
	if a.cap != nil {
		a.cap.Stop()
	}
	a.capMu.Unlock()
	a.stopQoderAutoClaim()
	if a.tr != nil {
		a.tr.StopCreditsLoop()
	}
	if a.hub != nil {
		wctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		_ = a.hub.Stop(wctx)
		cancel()
	}
	if a.st != nil {
		_ = a.st.Close()
	}
}

// startQoderAutoClaim 在开启自动领取时同步为 Qoder 跑活动领取。
func (a *App) startQoderAutoClaim() {
	if a.qd == nil && a.tr == nil {
		return
	}
	a.claimMu.Lock()
	if a.claimStop != nil {
		a.claimMu.Unlock()
		return
	}
	stop := make(chan struct{})
	a.claimStop = stop
	a.claimMu.Unlock()
	go func() {
		first := time.NewTimer(90 * time.Second)
		defer first.Stop()
		ticker := time.NewTicker(30 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-first.C:
			case <-ticker.C:
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
			if a.qd != nil {
				sum := a.qd.ClaimAll(ctx)
				if sum.Claimed > 0 {
					a.log("info", fmt.Sprintf("Qoder 自动领取：新领 %d 个活动", sum.Claimed))
					a.emitWB()
				}
			}
			if a.tr != nil {
				tsum := a.tr.ClaimAll(ctx)
				if tsum.Claimed > 0 {
					a.log("info", fmt.Sprintf("Trae 自动签到：新领 %d 个账号", tsum.Claimed))
					a.emitWB()
				}
			}
			cancel()
		}
	}()
}

func (a *App) stopQoderAutoClaim() {
	a.claimMu.Lock()
	if a.claimStop != nil {
		close(a.claimStop)
		a.claimStop = nil
	}
	a.claimMu.Unlock()
}

func (a *App) log(level, msg string) {
	e := LogEntry{At: time.Now().Format("2006-01-02 15:04:05"), Level: level, Msg: msg}
	a.mu.Lock()
	a.logs = append(a.logs, e)
	if len(a.logs) > 500 {
		a.logs = a.logs[len(a.logs)-500:]
	}
	a.mu.Unlock()
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "log", e)
	}
}

func (a *App) emitWB() {
	if a.ctx != nil && a.wb != nil {
		runtime.EventsEmit(a.ctx, "workbuddy", a.wb.Status())
	}
	a.updateTrayState()
}

// unifiedStatus 把 WorkBuddy / Qoder / Trae 号池合并成一份界面状态。
func (a *App) unifiedStatus() wb.Status {
	st := a.wb.Status()
	views := append([]wb.AccountView{}, st.Accounts...)
	if a.qd != nil {
		views = append(views, a.qd.Views()...)
	}
	if a.tr != nil {
		views = append(views, a.tr.Views()...)
	}
	st.Accounts = views
	st.AccountCount = len(views)
	st.EnabledCount, st.CoolingCount = 0, 0
	st.CreditsTotal, st.CreditsKnown, st.CheckedInToday = 0, 0, 0
	st.TokenTTLDays, st.RefreshTTLDays = 0, 0
	for _, v := range views {
		if v.Enabled {
			st.EnabledCount++
		}
		if v.CoolingSeconds > 0 {
			st.CoolingCount++
		}
		if v.Credits >= 0 {
			st.CreditsKnown++
			st.CreditsTotal += v.Credits
		}
		if v.TodayCheckedIn {
			st.CheckedInToday++
		}
		if v.AccessTTLDays > st.TokenTTLDays {
			st.TokenTTLDays = v.AccessTTLDays
		}
		if v.RefreshTTLDays > st.RefreshTTLDays {
			st.RefreshTTLDays = v.RefreshTTLDays
		}
	}
	addr := a.hub.Addr()
	if addr == "" {
		addr = listenAddr
	}
	port := "8800"
	if _, p, perr := net.SplitHostPort(addr); perr == nil && p != "" {
		port = p
	}
	st.Addr = addr
	st.BaseURL = "http://127.0.0.1:" + port + "/v1"
	since := a.hub.RunningSince()
	st.Running = !since.IsZero()
	st.StartedAt = ""
	if st.Running {
		st.StartedAt = since.Format(time.RFC3339)
	}
	lanOn, lanToken := a.hub.LanAccess()
	requireKey := a.hub.RequireKeyLoopback()
	st.LanAccess = lanOn
	st.RequireKey = requireKey
	if lanOn && (strings.HasPrefix(addr, "[::]:") || strings.HasPrefix(addr, "0.0.0.0:")) {
		st.Addr = "0.0.0.0:" + port
	}
	if lanOn {
		st.LanURLs = a.hub.LanURLs()
	}
	if lanOn || requireKey {
		st.LanToken = lanToken
	}
	st.Version = buildVersion
	a.mu.Lock()
	st.UpdateLatest = a.updLatest
	st.UpdateURL = a.updURL
	a.mu.Unlock()
	st.ActiveAccount = a.hub.Active()
	st.ModelCount = len(a.hub.Models())
	st.AutoCheckin = a.wb.AutoCheckinEnabled()
	req, errs, lastErr, lastAt := a.hub.Stats()
	st.Requests = req
	st.RequestErrors = errs
	st.LastChatError = lastErr
	st.LastRequestAt = ""
	if !lastAt.IsZero() {
		st.LastRequestAt = lastAt.Format(time.RFC3339)
	}
	st.LastError = ""
	return st
}

// ---------- 网关 ----------

func (a *App) StartWorkBuddyBridge() error {
	err := a.hub.Start()
	a.emitWB()
	return err
}

func (a *App) StopWorkBuddyBridge() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := a.hub.Stop(ctx)
	a.emitWB()
	return err
}

func (a *App) restartHub() error {
	if a.hub.Running() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_ = a.hub.Stop(ctx)
		cancel()
	}
	return a.hub.Start()
}

// WorkBuddySetLanAccess 开启/关闭局域网监听，并重启 8800 使绑定地址生效。
func (a *App) WorkBuddySetLanAccess(enabled bool) (string, error) {
	token, err := a.hub.SetLanAccess(enabled, "")
	if err != nil {
		return "", err
	}
	if a.hub.Running() {
		if err := a.restartHub(); err != nil {
			a.log("warn", "切换局域网监听失败: "+err.Error())
			a.emitWB()
			return token, err
		}
	} else if enabled {
		if err := a.hub.Start(); err != nil {
			a.log("warn", "开启局域网监听失败: "+err.Error())
			a.emitWB()
			return token, err
		}
	}
	if enabled {
		a.log("info", "局域网网关已开启（非本机请求需要访问 Key）")
	} else {
		a.log("info", "局域网网关已关闭，仅监听 127.0.0.1")
	}
	a.emitWB()
	return token, nil
}

// WorkBuddyRegenerateLanKey 轮换局域网访问 Key。
func (a *App) WorkBuddyRegenerateLanKey() (string, error) {
	token, err := a.hub.RegenerateLanToken()
	if err != nil {
		return "", err
	}
	if a.hub.Running() {
		if err := a.restartHub(); err != nil {
			a.emitWB()
			return token, err
		}
	}
	a.log("info", "局域网访问 Key 已重新生成")
	a.emitWB()
	return token, nil
}

// WorkBuddySetRequireKeyLoopback 开关「本机回环也校验 Key」，开启时返回当前访问 Key。
func (a *App) WorkBuddySetRequireKeyLoopback(enabled bool) (string, error) {
	token, err := a.hub.SetRequireKeyLoopback(enabled)
	if err == nil {
		if enabled {
			a.log("info", "已开启本机请求 Key 校验：回环地址也需 Key")
		} else {
			a.log("info", "已关闭本机请求 Key 校验")
		}
		a.emitWB()
	}
	return token, err
}

// WorkBuddyRecentRequests 返回统一网关最近请求记录（按时间倒序）。
func (a *App) WorkBuddyRecentRequests() []hub.ChatRecord { return a.hub.RecentRequests() }

// WorkBuddyRequestDetail 返回某条请求记录的详情（请求/响应正文，超长已截断）。
func (a *App) WorkBuddyRequestDetail(id int64) (*hub.RequestDetail, error) {
	return a.hub.RequestDetail(id)
}

// WorkBuddyUsage 返回最近 days 天的用量与费用估算。
func (a *App) WorkBuddyUsage(days int) []hub.UsageDay { return a.hub.Usage(days) }

// WorkBuddyModelPrices 返回模型单价（每百万 token）。
func (a *App) WorkBuddyModelPrices() map[string]hub.ModelPrice { return a.hub.ModelPrices() }

// WorkBuddySetModelPrices 保存模型单价。
func (a *App) WorkBuddySetModelPrices(prices map[string]hub.ModelPrice) error {
	if err := a.hub.SetModelPrices(prices); err != nil {
		return err
	}
	a.emitWB()
	return nil
}

// WorkBuddyCheckUpdate 主动检查新版本，返回最新版本 tag；没有更新时返回空串。
func (a *App) WorkBuddyCheckUpdate() string {
	a.checkUpdate()
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.updLatest
}

// WorkBuddyAutoStart 返回是否已设置开机自启。
func (a *App) WorkBuddyAutoStart() bool { return autoStartEnabled() }

// WorkBuddySetAutoStart 设置开机自启（HKCU Run 项）。
func (a *App) WorkBuddySetAutoStart(enabled bool) error {
	if err := setAutoStart(enabled); err != nil {
		return err
	}
	if enabled {
		a.log("info", "已开启开机自启")
	} else {
		a.log("info", "已关闭开机自启")
	}
	return nil
}

// checkUpdate 查询 GitHub Releases 最新版本；失败静默（离线不影响使用）。
func (a *App) checkUpdate() {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, releasesLatestURL, nil)
	if err != nil {
		return
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "WorkBuddyPool/"+buildVersion)
	resp, err := (&http.Client{Timeout: 12 * time.Second}).Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return
	}
	var rel struct {
		TagName string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&rel) != nil {
		return
	}
	tag := strings.TrimSpace(rel.TagName)
	if tag == "" || !semverLess(buildVersion, tag) {
		return
	}
	a.mu.Lock()
	a.updLatest = tag
	a.updURL = rel.HTMLURL
	a.mu.Unlock()
	a.log("info", fmt.Sprintf("发现新版本 %s（当前 v%s），见「设置 → 关于」", tag, buildVersion))
}

// semverLess 比较 cur < tag（支持 v 前缀与 x.y.z 形式）。
func semverLess(cur, tag string) bool {
	parse := func(s string) []int {
		s = strings.TrimPrefix(strings.TrimSpace(s), "v")
		if i := strings.IndexAny(s, "-+"); i >= 0 {
			s = s[:i]
		}
		out := []int{0, 0, 0}
		for i, p := range strings.SplitN(s, ".", 3) {
			if i > 2 {
				break
			}
			n := 0
			for _, r := range p {
				if r < '0' || r > '9' {
					break
				}
				n = n*10 + int(r-'0')
			}
			out[i] = n
		}
		return out
	}
	a, b := parse(cur), parse(tag)
	for i := 0; i < 3; i++ {
		if b[i] != a[i] {
			return b[i] > a[i]
		}
	}
	return false
}

func (a *App) WorkBuddyStatus() wb.Status { return a.unifiedStatus() }

func (a *App) WorkBuddyModels() []wb.ModelInfo { return a.wb.Models() }

// UnifiedModels 返回合并后的模型列表（跨平台同名合并）。
func (a *App) UnifiedModels() []hub.ModelView { return a.hub.Models() }

func (a *App) WorkBuddyImportLocal() (wb.ImportResult, error) {
	res, err := a.wb.ImportLocal()
	if err == nil {
		a.log("info", fmt.Sprintf("WorkBuddy 本机导入：新增 %d 个，更新 %d 个", len(res.Added), len(res.Updated)))
		a.ensureWBStarted()
	}
	a.emitWB()
	return res, err
}

// QoderImportLocal 导入本机指定区域 Qoder IDE 的登录账号（cn 读 %APPDATA%\QoderCN）。
func (a *App) QoderImportLocal(region string) (wb.ImportResult, error) {
	if a.qd == nil {
		return wb.ImportResult{}, fmt.Errorf("Qoder 模块未初始化")
	}
	res, err := a.qd.ImportLocal(region)
	if err == nil {
		a.log("info", fmt.Sprintf("Qoder %s 本机导入：新增 %d 个，更新 %d 个", region, len(res.Added), len(res.Updated)))
		a.ensureWBStarted()
	}
	a.emitWB()
	return res, err
}

// TraeImportLocal 读取本机 Trae CN 的登录态（storage.json 的 tc 加密数据）。
func (a *App) TraeImportLocal(region string) (wb.ImportResult, error) {
	if a.tr == nil {
		return wb.ImportResult{}, fmt.Errorf("Trae 模块未初始化")
	}
	res, err := a.tr.ImportLocal(region)
	if err == nil {
		a.log("info", fmt.Sprintf("Trae 本机导入：新增 %d 个，更新 %d 个", len(res.Added), len(res.Updated)))
		a.ensureWBStarted()
	}
	a.emitWB()
	return res, err
}

func (a *App) WorkBuddyPasteImport(text string) (wb.ImportResult, error) {
	res, err := a.wb.PasteImport(text)
	if err == nil {
		a.log("info", fmt.Sprintf("WorkBuddy 粘贴导入：新增 %d 个，更新 %d 个", len(res.Added), len(res.Updated)))
		a.ensureWBStarted()
	}
	a.emitWB()
	return res, err
}

// PasteImportPlatform 按平台粘贴导入。
func (a *App) PasteImportPlatform(platform, text string) (wb.ImportResult, error) {
	if platform == "qoder" {
		if a.qd == nil {
			return wb.ImportResult{}, fmt.Errorf("Qoder 模块未初始化")
		}
		res, err := a.qd.PasteImport(text)
		if err == nil {
			a.log("info", fmt.Sprintf("Qoder 粘贴导入：新增 %d 个，更新 %d 个", len(res.Added), len(res.Updated)))
			a.ensureWBStarted()
		}
		a.emitWB()
		return res, err
	}
	if platform == "trae" {
		if a.tr == nil {
			return wb.ImportResult{}, fmt.Errorf("Trae 模块未初始化")
		}
		res, err := a.tr.PasteImport(text)
		if err == nil {
			a.log("info", fmt.Sprintf("Trae 粘贴导入：新增 %d 个，更新 %d 个", len(res.Added), len(res.Updated)))
			a.ensureWBStarted()
		}
		a.emitWB()
		return res, err
	}
	return a.WorkBuddyPasteImport(text)
}

func (a *App) WorkBuddyAddAccount(in wb.Account) (wb.AccountView, error) {
	v, err := a.wb.AddAccount(in)
	if err == nil {
		a.log("info", "已添加账号 "+v.UserID)
		a.ensureWBStarted()
	}
	a.emitWB()
	return v, err
}

// QoderAddAccount 手动添加 Qoder 账号（可只填邮箱 + PAT/refresh/jt）。
func (a *App) QoderAddAccount(in qoder.Account) (wb.AccountView, error) {
	if a.qd == nil {
		return wb.AccountView{}, fmt.Errorf("Qoder 模块未初始化")
	}
	if in.Email == "" && in.UID == "" {
		return wb.AccountView{}, fmt.Errorf("Qoder 账号至少需要邮箱或 UID")
	}
	res, err := a.qd.PasteImport(mustJSON(in))
	if err != nil {
		return wb.AccountView{}, err
	}
	if len(res.Added) > 0 {
		a.ensureWBStarted()
		a.emitWB()
		return res.Added[0], nil
	}
	if len(res.Updated) > 0 {
		a.emitWB()
		return res.Updated[0], nil
	}
	if len(res.Notes) > 0 {
		return wb.AccountView{}, fmt.Errorf("%s", strings.Join(res.Notes, "；"))
	}
	return wb.AccountView{}, fmt.Errorf("添加失败")
}

// TraeAddAccount 手动添加 Trae CN 账号（token 或 refreshToken 二选一）。
func (a *App) TraeAddAccount(in trae.Account) (wb.AccountView, error) {
	if a.tr == nil {
		return wb.AccountView{}, fmt.Errorf("Trae 模块未初始化")
	}
	res, err := a.tr.PasteImport(mustJSON(in))
	if err != nil {
		return wb.AccountView{}, err
	}
	if len(res.Added) > 0 {
		a.ensureWBStarted()
		a.emitWB()
		return res.Added[0], nil
	}
	if len(res.Updated) > 0 {
		a.emitWB()
		return res.Updated[0], nil
	}
	if len(res.Notes) > 0 {
		return wb.AccountView{}, fmt.Errorf("%s", strings.Join(res.Notes, "；"))
	}
	return wb.AccountView{}, fmt.Errorf("添加失败")
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func (a *App) WorkBuddyUpdateAccount(id string, patch wb.Patch) error {
	var err error
	if strings.HasPrefix(id, "q") && a.qd != nil {
		err = a.qd.Update(id, patch)
	} else if strings.HasPrefix(id, "t") && a.tr != nil {
		err = a.tr.Update(id, patch)
	} else {
		err = a.wb.UpdateAccount(id, patch)
	}
	a.emitWB()
	return err
}

// WorkBuddySetActiveAccount 固定当前消耗的账号（空字符串=恢复自动轮询）。
func (a *App) WorkBuddySetActiveAccount(id string) error {
	err := a.hub.SetActive(id)
	a.emitWB()
	return err
}

func (a *App) WorkBuddyDataDir() string { return a.dataDir }

// WorkBuddyOpenDataDir 在资源管理器中打开数据目录。
func (a *App) WorkBuddyOpenDataDir() error {
	if a.ctx == nil {
		return fmt.Errorf("窗口尚未就绪")
	}
	if err := os.MkdirAll(a.dataDir, 0o700); err != nil {
		return err
	}
	runtime.BrowserOpenURL(a.ctx, "file:///"+filepath.ToSlash(a.dataDir))
	return nil
}

// ---------- 号池 ----------

// ensureWBStarted 号池有账号且统一网关未启动时自动拉起。
func (a *App) ensureWBStarted() {
	if a.hub == nil || a.hub.Running() {
		return
	}
	total := len(a.wb.Accounts())
	if a.qd != nil {
		t, _ := a.qd.Count()
		total += t
	}
	if a.tr != nil {
		t, _ := a.tr.Count()
		total += t
	}
	if total == 0 {
		return
	}
	if err := a.hub.Start(); err != nil {
		a.log("warn", "网关自动启动失败: "+err.Error())
		return
	}
	a.log("info", "号池已有账号，统一网关已自动启动")
	a.emitWB()
}

func (a *App) WorkBuddyAccounts() []wb.AccountView {
	views := append([]wb.AccountView{}, a.wb.Accounts()...)
	if a.qd != nil {
		views = append(views, a.qd.Views()...)
	}
	if a.tr != nil {
		views = append(views, a.tr.Views()...)
	}
	return views
}

// WorkBuddyExportAccount 返回单个账号的完整 JSON（含凭据与代理），用于换机迁移导入码。
// WorkBuddyExportAccount 返回单个账号的导入码；includeProxy=false 时去掉代理配置。
func (a *App) WorkBuddyExportAccount(id string, includeProxy bool) (string, error) {
	var code string
	var err error
	if strings.HasPrefix(id, "q") && a.qd != nil {
		code, err = a.qd.ExportAccountJSON(id)
	} else if strings.HasPrefix(id, "t") && a.tr != nil {
		code, err = a.tr.ExportAccountJSON(id)
	} else {
		code, err = a.wb.ExportAccountJSON(id)
	}
	if err != nil {
		return "", err
	}
	if !includeProxy {
		var m map[string]any
		if json.Unmarshal([]byte(code), &m) == nil {
			delete(m, "proxy")
			if raw, merr := json.MarshalIndent(m, "", "  "); merr == nil {
				code = string(raw)
			}
		}
	}
	if includeProxy {
		a.log("info", "已导出账号导入码（含凭据与代理）")
	} else {
		a.log("info", "已导出账号导入码（不含代理）")
	}
	return code, nil
}

// WorkBuddyNormalizeProxy 把「IP / 端口 / 账号 / 密码」等写法统一成代理 URL，供界面预览与校验。
func (a *App) WorkBuddyNormalizeProxy(raw, protocol string) (string, error) {
	return wb.NormalizeProxy(raw, protocol)
}

// WorkBuddyTestProxy 通过指定代理访问 WorkBuddy，验证协议是否正确、代理是否可用。
func (a *App) WorkBuddyTestProxy(proxy string) wb.ProxyProbe {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return wb.TestProxy(ctx, proxy)
}

func (a *App) WorkBuddyDeleteAccounts(ids []string) error {
	var wbIDs, qdIDs, trIDs []string
	for _, id := range ids {
		if strings.HasPrefix(id, "q") && a.qd != nil {
			qdIDs = append(qdIDs, id)
		} else if strings.HasPrefix(id, "t") && a.tr != nil {
			trIDs = append(trIDs, id)
		} else {
			wbIDs = append(wbIDs, id)
		}
	}
	if len(trIDs) > 0 {
		if err := a.tr.Delete(trIDs); err != nil {
			return err
		}
	}
	if len(qdIDs) > 0 {
		if err := a.qd.Delete(qdIDs); err != nil {
			return err
		}
	}
	if len(wbIDs) > 0 {
		if err := a.wb.DeleteAccounts(wbIDs); err != nil {
			return err
		}
	}
	a.emitWB()
	return nil
}

func (a *App) WorkBuddyReloadAccounts() error {
	err := a.wb.ReloadAccounts()
	if a.qd != nil {
		if qerr := a.qd.Reload(); qerr != nil && err == nil {
			err = qerr
		}
	}
	if a.tr != nil {
		if terr := a.tr.Reload(); terr != nil && err == nil {
			err = terr
		}
	}
	if err == nil {
		a.ensureWBStarted()
	}
	a.emitWB()
	return err
}

// RefreshWorkBuddyToken 续期全池凭据。
func (a *App) RefreshWorkBuddyToken() (wb.Status, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	_, err := a.wb.RefreshToken(ctx)
	if a.qd != nil {
		a.qd.EnsureAllTokens(ctx)
	}
	if a.tr != nil {
		a.tr.EnsureAllTokens(ctx)
	}
	a.emitWB()
	return a.unifiedStatus(), err
}

// ---------- 积分 / 每日领取 ----------

func (a *App) WorkBuddyRefreshCredits() ([]wb.AccountCredit, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	res := a.wb.RefreshCredits(ctx)
	if a.qd != nil {
		for _, c := range a.qd.RefreshCredits(ctx) {
			item := wb.AccountCredit{ID: c.ID, Credits: c.Credits, Error: c.Error, At: time.Now().Format(time.RFC3339)}
			if acc, ok := a.qd.Get(c.ID); ok {
				item.UserID = acc.UID
				item.Nickname = acc.Name
				item.Plan = acc.UserType
			}
			if q, ok := a.qd.CreditFor(c.ID); ok {
				item.Total = float64(q.Total)
				item.IsPaid = q.UserType != "" && !strings.Contains(strings.ToLower(q.UserType), "free")
				item.Plan = q.UserType
			}
			res = append(res, item)
		}
	}
	if a.tr != nil {
		for _, c := range a.tr.RefreshCredits(ctx) {
			item := wb.AccountCredit{ID: c.ID, Credits: c.Credits, Error: c.Error, At: time.Now().Format(time.RFC3339)}
			if acc, ok := a.tr.Get(c.ID); ok {
				item.UserID = acc.UID
				item.Nickname = acc.Name
			}
			if q, ok := a.tr.CreditFor(c.ID); ok {
				item.Total = float64(q.Total)
				item.IsPaid = q.IsPaid
				item.Plan = q.Plan
			}
			res = append(res, item)
		}
	}
	known, total := 0, 0.0
	for _, c := range res {
		if c.Credits >= 0 {
			known++
			total += c.Credits
		}
	}
	a.log("info", fmt.Sprintf("积分已刷新：%d/%d 个账号可读，合计 %g", known, len(res), total))
	a.emitWB()
	return res, nil
}

func (a *App) WorkBuddyCheckinStatus() ([]wb.AccountCheckin, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	res := a.wb.CheckinStatuses(ctx)
	if a.tr != nil {
		res = append(res, a.tr.CheckinStatuses(ctx)...)
	}
	a.emitWB()
	return res, nil
}

func (a *App) WorkBuddyClaimDaily() ([]wb.ClaimResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	res := a.wb.ClaimDaily(ctx)
	if a.qd != nil {
		sum := a.qd.ClaimAll(ctx)
		byID := map[string]wb.AccountView{}
		for _, v := range a.qd.Views() {
			byID[v.ID] = v
		}
		for _, r := range sum.Records {
			item := wb.ClaimResult{ID: r.ID, Message: r.Info, At: sum.At}
			if v, ok := byID[r.ID]; ok {
				item.UserID, item.Nickname = v.UserID, v.Nickname
			}
			switch r.Result {
			case "ok":
				item.Claimed = true
			case "replayed":
				item.Already = true
			case "error":
				item.Error = r.Info
			}
			res = append(res, item)
		}
	}
	if a.tr != nil {
		sum := a.tr.ClaimAll(ctx)
		byID := map[string]wb.AccountView{}
		for _, v := range a.tr.Views() {
			byID[v.ID] = v
		}
		for _, r := range sum.Records {
			item := wb.ClaimResult{ID: r.ID, Message: r.Info, At: sum.At}
			if v, ok := byID[r.ID]; ok {
				item.UserID, item.Nickname = v.UserID, v.Nickname
			}
			switch r.Result {
			case "ok":
				item.Claimed = true
			case "replayed":
				item.Already = true
			case "error":
				item.Error = r.Info
			}
			res = append(res, item)
		}
	}
	claimed, already, failed, credit := 0, 0, 0, 0
	for _, r := range res {
		switch {
		case r.Claimed:
			claimed++
			credit += r.Credit
		case r.Already:
			already++
		case r.Error != "":
			failed++
		}
	}
	a.log("info", fmt.Sprintf("领取积分/签到：新领 %d（+%d），今日已领 %d，失败 %d", claimed, credit, already, failed))
	a.emitWB()
	return res, nil
}

func (a *App) WorkBuddySetAutoCheckin(enabled bool) error {
	if err := a.wb.SetAutoCheckin(enabled); err != nil {
		return err
	}
	if enabled {
		a.startQoderAutoClaim()
		a.log("info", "每日自动领取已开启（WorkBuddy + Qoder + Trae，每 30 分钟检查）")
	} else {
		a.stopQoderAutoClaim()
		a.log("info", "每日自动领取已关闭")
	}
	a.emitWB()
	return nil
}

// ---------- Qoder 授权 / 模型映射 ----------

func (a *App) QoderStartDeviceLogin(region string) (map[string]string, error) {
	if a.qd == nil {
		return nil, fmt.Errorf("Qoder 模块未初始化")
	}
	return a.qd.StartDeviceLogin(region)
}

func (a *App) QoderPollDeviceLogin(state string) (qoder.DeviceLoginStatus, error) {
	if a.qd == nil {
		return qoder.DeviceLoginStatus{Status: "error", Message: "Qoder 模块未初始化"}, nil
	}
	st, err := a.qd.PollDeviceLogin(state)
	if st.Status == "ok" {
		a.ensureWBStarted()
		a.emitWB()
	}
	return st, err
}

func (a *App) QoderCancelDeviceLogin(state string) {
	if a.qd != nil {
		a.qd.CancelDeviceLogin(state)
	}
}

// GetModelAliases 返回自定义模型映射。
func (a *App) GetModelAliases() []hub.ModelAlias { return a.hub.Aliases() }

// SetModelAliases 保存自定义模型映射。
func (a *App) SetModelAliases(list []hub.ModelAlias) error {
	err := a.hub.SetAliases(list)
	a.emitWB()
	return err
}

// PlatformModels 返回平台原生模型选项，供映射界面下拉（Value=原生 ID，Label=可读名）。
func (a *App) PlatformModels(platform string) []hub.ModelOption {
	return a.hub.PlatformModels(platform)
}

// ---------- 新机取号（本机抓包） ----------

// capture 懒加载抓号代理；抓到登录态后直接入池并自动拉起网关。
func (a *App) capture() (*Capture, error) {
	a.capMu.Lock()
	defer a.capMu.Unlock()
	if a.cap != nil {
		return a.cap, nil
	}
	c, err := NewCapture(a.dataDir, capturePort, func(acc wb.Account) (bool, error) {
		existed := false
		for _, v := range a.wb.Accounts() {
			if v.UserID == acc.UserID && strings.EqualFold(v.Domain, acc.Domain) {
				existed = true
				break
			}
		}
		_, err := a.wb.AddAccount(acc)
		if err == nil {
			a.log("info", "抓号成功："+maskUID(acc.UserID)+"（"+acc.Domain+"）")
			a.ensureWBStarted()
			a.emitWB()
		}
		return !existed, err
	})
	if err != nil {
		return nil, err
	}
	c.SetQoderSink(func(qc QoderCapture) (string, bool, error) {
		if a.qd == nil {
			return "", false, fmt.Errorf("Qoder 模块未初始化")
		}
		view, created, err := a.qd.CaptureAccount(qoder.CaptureInput{
			Token: qc.Token, RefreshToken: qc.RefreshToken, PersonalAccessToken: qc.PersonalToken,
			UID: qc.UID, Email: qc.Email, Region: qc.Region,
			MachineID: qc.MachineID, MachineToken: qc.MachineToken, MachineCode: qc.MachineCode, MachineType: qc.MachineType,
			UserAgent: qc.UserAgent, Host: qc.Host,
		})
		if err != nil {
			a.log("warn", "Qoder 抓号失败: "+err.Error())
			return "", false, err
		}
		label := maskUID(view.UserID)
		if created {
			a.log("info", "Qoder 抓号成功："+label)
		} else {
			a.log("info", "Qoder 抓号更新凭据："+label)
		}
		a.ensureWBStarted()
		a.emitWB()
		return label, created, nil
	})
	c.SetTraeSink(func(tc TraeCapture) (string, bool, error) {
		if a.tr == nil {
			return "", false, fmt.Errorf("Trae 模块未初始化")
		}
		view, created, err := a.tr.CaptureAccount(trae.CaptureInput{
			Token: tc.Token, RefreshToken: tc.RefreshToken, UID: tc.UID, Email: tc.Email, Name: tc.Name,
			Region: tc.Region, MachineID: tc.MachineID, DeviceID: tc.DeviceID,
			IDEVersion: tc.IDEVersion, IDEVersionCode: tc.IDEVersionCode,
			UserInfoJSON: tc.UserInfoJSON, Host: tc.Host, Source: "trae-capture:" + tc.Host,
		})
		if err != nil {
			a.log("warn", "Trae 抓号失败: "+err.Error())
			return "", false, err
		}
		label := maskUID(view.UserID)
		if created {
			a.log("info", "Trae 抓号成功："+label)
		} else {
			a.log("info", "Trae 抓号更新凭据："+label)
		}
		a.ensureWBStarted()
		a.emitWB()
		return label, created, nil
	})
	a.cap = c
	return c, nil
}

func (a *App) WorkBuddyCaptureStatus() CaptureStatus {
	c, err := a.capture()
	if err != nil {
		return CaptureStatus{Port: capturePort, LastError: err.Error()}
	}
	return c.Status()
}

func (a *App) WorkBuddyCaptureInstallCA() (CaptureStatus, error) {
	c, err := a.capture()
	if err != nil {
		return CaptureStatus{Port: capturePort, LastError: err.Error()}, err
	}
	if err := c.InstallCA(); err != nil {
		a.log("warn", "安装抓号根证书失败: "+err.Error())
		return c.Status(), err
	}
	a.log("info", "抓号根证书已安装到当前用户信任库")
	return c.Status(), nil
}

// WorkBuddyCaptureUninstallCA 卸载同名抓号根证书（可随后重新安装）。
func (a *App) WorkBuddyCaptureUninstallCA() (CaptureStatus, error) {
	c, err := a.capture()
	if err != nil {
		return CaptureStatus{Port: capturePort, LastError: err.Error()}, err
	}
	if err := c.UninstallCA(); err != nil {
		a.log("warn", "卸载抓号根证书失败: "+err.Error())
		return c.Status(), err
	}
	a.log("info", "抓号根证书已卸载")
	return c.Status(), nil
}

func (a *App) WorkBuddyCaptureStart() (CaptureStatus, error) {
	c, err := a.capture()
	if err != nil {
		return CaptureStatus{Port: capturePort, LastError: err.Error()}, err
	}
	st, err := c.Start()
	if err != nil {
		a.log("warn", "开始抓号失败: "+err.Error())
		return st, err
	}
	a.log("info", "抓号已开启（仅代理本页启动的 WorkBuddy / Qoder / Trae，不改系统代理）")
	a.log("info", fmt.Sprintf("抓号代理监听 127.0.0.1:%d；启动对应客户端后登录或发一次请求即可", st.Port))
	return st, nil
}

func (a *App) WorkBuddyCaptureStop() (CaptureStatus, error) {
	c, err := a.capture()
	if err != nil {
		return CaptureStatus{Port: capturePort, LastError: err.Error()}, err
	}
	st := c.Stop()
	a.log("info", "抓号已停止（系统代理未做任何修改）")
	return st, nil
}

// WorkBuddyCaptureDesktop 返回桌面端路径与运行状态，供取号页提示。
func (a *App) WorkBuddyCaptureDesktop() DesktopInfo { return workBuddyDesktopInfo() }

// WorkBuddyCaptureLaunchDesktop 以抓号代理启动 WorkBuddy 桌面端，直接抓它的登录请求。
func (a *App) WorkBuddyCaptureLaunchDesktop() (string, error) {
	c, err := a.capture()
	if err != nil {
		return "", err
	}
	st := c.Status()
	if !st.Running {
		return "", fmt.Errorf("请先点「开始抓号」，再启动 WorkBuddy 桌面端")
	}
	info := workBuddyDesktopInfo()
	if info.Running {
		return info.Path, fmt.Errorf("WorkBuddy 已在运行：请先完全退出它再点启动，否则单实例会忽略代理参数")
	}
	path, err := launchWorkBuddy(fmt.Sprintf("127.0.0.1:%d", st.Port))
	if err == nil {
		a.log("info", "已启动 WorkBuddy 桌面端（流量走抓号代理）："+path)
	} else {
		a.log("warn", "启动 WorkBuddy 桌面端失败: "+err.Error())
	}
	return path, err
}

// QoderCaptureDesktop 返回 Qoder 客户端路径与运行状态。
// QoderCaptureDesktop 返回指定区域（cn/intl）Qoder 客户端路径与运行状态。
func (a *App) QoderCaptureDesktop(region string) DesktopInfo { return qoderDesktopInfoFor(region) }

func qoderRegionLabel(region string) string {
	if qoder.NormalizeRegion(region) == qoder.RegionIntl {
		return "Qoder 国际版"
	}
	return "Qoder CN"
}

// QoderCaptureLaunchDesktop 以抓号代理启动指定区域的 Qoder 客户端。
func (a *App) QoderCaptureLaunchDesktop(region string) (string, error) {
	c, err := a.capture()
	if err != nil {
		return "", err
	}
	label := qoderRegionLabel(region)
	st := c.Status()
	if !st.Running {
		return "", fmt.Errorf("请先点「开始抓号」，再启动 %s", label)
	}
	info := qoderDesktopInfoFor(region)
	if info.Running {
		return info.Path, fmt.Errorf("%s 已在运行：请先完全退出它，或用「结束并重启」（单实例会忽略代理参数）", label)
	}
	path, err := launchQoderFor(region, fmt.Sprintf("127.0.0.1:%d", st.Port))
	if err == nil {
		a.log("info", "已启动 "+label+"（流量走抓号代理）："+path)
	} else {
		a.log("warn", "启动 "+label+" 失败: "+err.Error())
	}
	return path, err
}

// QoderCaptureRestartDesktop 结束指定区域 Qoder 进程后，用抓号代理重新启动。
// 用于 IDE 常驻托盘/后台、普通启动会被单实例吞掉参数的场景。
func (a *App) QoderCaptureRestartDesktop(region string) (string, error) {
	c, err := a.capture()
	if err != nil {
		return "", err
	}
	label := qoderRegionLabel(region)
	st := c.Status()
	if !st.Running {
		return "", fmt.Errorf("请先点「开始抓号」，再重启 %s", label)
	}
	a.log("warn", "结束 "+label+" 进程并以抓号代理重启")
	killQoderProcessesFor(region)
	time.Sleep(1200 * time.Millisecond)
	path, err := launchQoderFor(region, fmt.Sprintf("127.0.0.1:%d", st.Port))
	if err == nil {
		a.log("info", "已重启 "+label+"（流量走抓号代理）："+path)
	} else {
		a.log("warn", "重启 "+label+" 失败: "+err.Error())
	}
	return path, err
}

// TraeCaptureDesktop 返回 Trae CN 客户端路径与运行状态。
func (a *App) TraeCaptureDesktop() DesktopInfo { return traeDesktopInfo() }

// TraeCaptureLaunchDesktop 以抓号代理启动 Trae CN。
func (a *App) TraeCaptureLaunchDesktop() (string, error) {
	c, err := a.capture()
	if err != nil {
		return "", err
	}
	st := c.Status()
	if !st.Running {
		return "", fmt.Errorf("请先点「开始抓号」，再启动 Trae CN")
	}
	info := traeDesktopInfo()
	if info.Running {
		return info.Path, fmt.Errorf("Trae CN 已在运行：请先完全退出它（或用「结束并重启」），单实例会忽略代理参数")
	}
	path, err := launchTrae(fmt.Sprintf("127.0.0.1:%d", st.Port))
	if err == nil {
		a.log("info", "已启动 Trae CN（流量走抓号代理）："+path)
	} else {
		a.log("warn", "启动 Trae CN 失败: "+err.Error())
	}
	return path, err
}

// TraeCaptureRestartDesktop 结束 Trae 进程后以抓号代理重启。
func (a *App) TraeCaptureRestartDesktop() (string, error) {
	c, err := a.capture()
	if err != nil {
		return "", err
	}
	st := c.Status()
	if !st.Running {
		return "", fmt.Errorf("请先点「开始抓号」，再重启 Trae CN")
	}
	a.log("warn", "结束 Trae CN 进程并以抓号代理重启")
	killTraeProcesses()
	time.Sleep(1200 * time.Millisecond)
	path, err := launchTrae(fmt.Sprintf("127.0.0.1:%d", st.Port))
	if err == nil {
		a.log("info", "已重启 Trae CN（流量走抓号代理）："+path)
	} else {
		a.log("warn", "重启 Trae CN 失败: "+err.Error())
	}
	return path, err
}

// ---------- 日志 ----------

func (a *App) Logs() []LogEntry {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]LogEntry, len(a.logs))
	copy(out, a.logs)
	return out
}

func (a *App) ClearLogs() {
	a.mu.Lock()
	a.logs = nil
	a.mu.Unlock()
}
