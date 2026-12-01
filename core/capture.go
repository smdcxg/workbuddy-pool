package core

import (
	"bufio"
	"bytes"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"workbuddy-pool/core/wb"
)

// capturePort 是内置抓号代理的固定本地端口（与网关 8800、Switcher 8799/39900 错开）。
const capturePort = 39876

// maxCaptureBody 是解析登录响应体的上限；超过则只转发不解析。
const maxCaptureBody = 2 << 20

// captureHosts 是需要 MITM 的 WorkBuddy 域名后缀。
var captureHosts = []string{
	"workbuddy.cn", "workbuddy.com", "workbuddy.ai",
	"codebuddy.cn", "codebuddy.ai", "codebuddy.com",
	"tencentbuddy.com", "copilot.tencent.com",
}

// qoderCaptureHosts 是需要 MITM 的 Qoder 域名后缀（国内 .com.cn/.cn 与国际 .sh/.com）。
var qoderCaptureHosts = []string{"qoder.sh", "qoder.com", "qoder.com.cn", "qoder.cn", "qoder.ai"}

// traeCaptureHosts 是 Trae CN 的登录/请求域名（含 agent 网关）。
var traeCaptureHosts = []string{"trae.cn", "trae.com.cn", "trae.com", "trae.ai", "mchost.guru"}

// QoderCapture 是从一次 Qoder 请求头里摘出来的凭据；UID/邮箱稍后由号池补全。
type QoderCapture struct {
	Token         string
	RefreshToken  string
	PersonalToken string
	UID           string
	Email         string
	Region        string
	MachineID     string
	MachineToken  string
	MachineCode   string
	MachineType   string
	UserAgent     string
	Host          string
}

// QoderSink 处理抓到的 Qoder 凭据：返回展示名、是否新账号、错误。
type QoderSink func(QoderCapture) (string, bool, error)

// TraeCapture 是从 Trae 请求/响应里摘出来的凭据。
type TraeCapture struct {
	Token          string
	RefreshToken   string
	UID            string
	Email          string
	Name           string
	Region         string
	MachineID      string
	DeviceID       string
	IDEVersion     string
	IDEVersionCode string
	UserInfoJSON   string
	Host           string
}

type TraeSink func(TraeCapture) (string, bool, error)

// CaptureStatus 是抓号页面的状态快照。
type CaptureStatus struct {
	Running           bool   `json:"running"`
	Port              int    `json:"port"`
	CAInstalled       bool   `json:"caInstalled"`
	CAPath            string `json:"caPath"`
	Captured          int    `json:"captured"`
	CapturedWorkBuddy int    `json:"capturedWorkBuddy"`
	CapturedQoder     int    `json:"capturedQoder"`
	CapturedTrae      int    `json:"capturedTrae"`
	LastUser          string `json:"lastUser"`
	LastQoder         string `json:"lastQoder"`
	LastTrae          string `json:"lastTrae"`
	LastError         string `json:"lastError"`
}

// DesktopInfo 是 WorkBuddy 桌面端的定位与运行状态。
type DesktopInfo struct {
	Path    string `json:"path"`
	Running bool   `json:"running"`
}

// Capture 是本机「取号」代理：只接受 WorkBuddy 桌面端的流量（由启动参数指定），
// 既抓接口请求头，也解析登录/刷新响应里的 accessToken，
// 这样登录或随便发一次对话都能拿到账号。不修改系统代理。
type Capture struct {
	ca        *CA
	dataDir   string
	port      int
	onAccount func(wb.Account) (bool, error) // 返回 true 表示库里原本没有该账号
	onQoder   QoderSink
	onTrae    TraeSink

	mu        sync.Mutex
	ln        net.Listener
	running   bool
	captured  int
	capturedQ int
	capturedT int
	lastUser  string
	lastQoder string
	lastTrae  string
	lastError string
	seen      map[string]string     // uid -> 凭据指纹（auth|device|refresh），避免重复写盘
	counted   map[string]bool       // 本次抓号已计数的 uid
	pending   map[string]wb.Account // token -> 只拿到 token、还没拿到 uid 的账号
	seenQ     map[string]string     // Qoder token -> 指纹
	countedQ  map[string]bool
	seenT     map[string]string // Trae token -> 指纹
	countedT  map[string]bool

	transport *http.Transport
}

// NewCapture 创建抓号代理（不启动）。
func NewCapture(dataDir string, port int, onAccount func(wb.Account) (bool, error)) (*Capture, error) {
	if port <= 0 {
		port = capturePort
	}
	ca, err := NewCA(dataDir)
	if err != nil {
		return nil, err
	}
	return &Capture{
		ca:        ca,
		dataDir:   dataDir,
		port:      port,
		onAccount: onAccount,
		seen:      map[string]string{},
		counted:   map[string]bool{},
		pending:   map[string]wb.Account{},
		seenQ:     map[string]string{},
		countedQ:  map[string]bool{},
		seenT:     map[string]string{},
		countedT:  map[string]bool{},
		transport: &http.Transport{
			Proxy:             nil, // 直连上游，绝不能走（已指向自己的）系统代理
			ForceAttemptHTTP2: false,
			TLSClientConfig:   &tls.Config{},
			DialContext:       (&net.Dialer{Timeout: 15 * time.Second}).DialContext,
		},
	}, nil
}

// SetQoderSink 注册 Qoder 凭据回调（程序启动时设置一次）。
func (c *Capture) SetQoderSink(fn QoderSink) { c.onQoder = fn }

// SetTraeSink 注册 Trae 凭据回调。
func (c *Capture) SetTraeSink(fn TraeSink) { c.onTrae = fn }

// Status 返回当前状态。
func (c *Capture) Status() CaptureStatus {
	c.mu.Lock()
	st := CaptureStatus{
		Running:           c.running,
		Port:              c.port,
		CAPath:            c.ca.CertPath(),
		Captured:          c.captured + c.capturedQ + c.capturedT,
		CapturedWorkBuddy: c.captured,
		CapturedQoder:     c.capturedQ,
		CapturedTrae:      c.capturedT,
		LastUser:          c.lastUser,
		LastQoder:         c.lastQoder,
		LastTrae:          c.lastTrae,
		LastError:         c.lastError,
	}
	c.mu.Unlock()
	st.CAInstalled = c.ca.IsInstalled()
	return st
}

// InstallCA 把根证书装进当前用户信任库（一次性）。
func (c *Capture) InstallCA() error {
	if c.ca.IsInstalled() {
		return nil
	}
	return c.ca.Install()
}

// UninstallCA 卸载同名根证书（用户库，必要时清本机库），供换证书/排障用。
func (c *Capture) UninstallCA() error { return c.ca.Uninstall() }

// Start 安装信任（如需要）→ 监听本地端口。
// 不修改系统代理；WorkBuddy 桌面端通过启动参数 --proxy-server 单独接进来。
func (c *Capture) Start() (CaptureStatus, error) {
	c.mu.Lock()
	if c.running {
		c.mu.Unlock()
		return c.Status(), nil
	}
	c.mu.Unlock()

	if !c.ca.IsInstalled() {
		if err := c.ca.Install(); err != nil {
			c.setErr("安装根证书失败：" + err.Error())
			return c.Status(), fmt.Errorf("安装根证书失败：%w（也可先点「安装根证书」按钮）", err)
		}
	}

	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", c.port))
	if err != nil {
		c.setErr(err.Error())
		return c.Status(), fmt.Errorf("监听 127.0.0.1:%d 失败：%w（端口可能被占用）", c.port, err)
	}

	c.mu.Lock()
	c.ln = ln
	c.running = true
	c.seen = map[string]string{}
	c.counted = map[string]bool{}
	c.pending = map[string]wb.Account{}
	c.seenQ = map[string]string{}
	c.countedQ = map[string]bool{}
	c.seenT = map[string]string{}
	c.countedT = map[string]bool{}
	c.captured = 0
	c.capturedQ = 0
	c.capturedT = 0
	c.lastQoder = ""
	c.lastTrae = ""
	c.lastError = ""
	c.mu.Unlock()

	go c.acceptLoop(ln)
	return c.Status(), nil
}

// Stop 停止监听（系统代理不受影响）。
func (c *Capture) Stop() CaptureStatus {
	c.mu.Lock()
	ln := c.ln
	c.ln = nil
	c.running = false
	c.mu.Unlock()

	if ln != nil {
		ln.Close()
	}
	return c.Status()
}

func (c *Capture) setErr(msg string) {
	c.mu.Lock()
	c.lastError = msg
	c.mu.Unlock()
}

func (c *Capture) acceptLoop(ln net.Listener) {
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		go c.handleConn(conn)
	}
}

func (c *Capture) handleConn(conn net.Conn) {
	defer conn.Close()
	br := bufio.NewReader(conn)
	req, err := http.ReadRequest(br)
	if err != nil {
		return
	}
	if req.Method == http.MethodConnect {
		c.handleConnect(conn, br, req)
		return
	}
	c.forwardHTTP(conn, req)
}

func (c *Capture) handleConnect(conn net.Conn, br *bufio.Reader, req *http.Request) {
	addr := req.Host
	if addr == "" {
		addr = req.URL.Host
	}
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = addr
		addr = addr + ":443"
	}

	// 非目标域名：纯 TCP 隧道（不劫持、不可见）
	if !isCaptureHost(host) {
		up, err := net.DialTimeout("tcp", addr, 10*time.Second)
		if err != nil {
			return
		}
		defer up.Close()
		if _, err := conn.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n")); err != nil {
			return
		}
		go io.Copy(up, br)
		_, _ = io.Copy(conn, up)
		return
	}

	leaf, err := c.ca.LeafTLS(host)
	if err != nil {
		return
	}
	if _, err := conn.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n")); err != nil {
		return
	}
	tlsConn := tls.Server(conn, &tls.Config{
		Certificates: []tls.Certificate{*leaf},
		MinVersion:   tls.VersionTLS12,
	})
	if err := tlsConn.Handshake(); err != nil {
		return
	}
	defer tlsConn.Close()

	tbr := bufio.NewReader(tlsConn)
	for {
		inner, err := http.ReadRequest(tbr)
		if err != nil {
			return
		}
		inner.URL.Scheme = "https"
		inner.URL.Host = addr
		inner.RequestURI = ""
		// 让 Transport 自己协商 gzip 并透明解压，登录/刷新响应才能按明文 JSON 解析。
		inner.Header.Del("Accept-Encoding")
		c.captureHeaders(host, inner.Header)

		resp, err := c.transport.RoundTrip(inner)
		if err != nil {
			writeSimpleError(tlsConn, err)
			return
		}
		if resp.StatusCode == http.StatusSwitchingProtocols {
			// WebSocket：转完握手头后直接双向透传
			_ = resp.Write(tlsConn)
			if rw, ok := resp.Body.(io.ReadWriteCloser); ok {
				go io.Copy(rw, tbr)
				_, _ = io.Copy(tlsConn, rw)
				rw.Close()
			}
			return
		}
		c.captureResponse(host, inner, resp)
		err = resp.Write(tlsConn)
		resp.Body.Close()
		if err != nil {
			return
		}
		if strings.EqualFold(inner.Header.Get("Connection"), "close") {
			return
		}
	}
}

func (c *Capture) forwardHTTP(conn net.Conn, req *http.Request) {
	if req.URL == nil || req.URL.Host == "" {
		writeSimpleError(conn, fmt.Errorf("非代理格式请求"))
		return
	}
	capture := isCaptureHost(req.URL.Hostname())
	if capture {
		req.Header.Del("Accept-Encoding")
		c.captureHeaders(req.URL.Hostname(), req.Header)
	}
	req.RequestURI = ""
	resp, err := c.transport.RoundTrip(req)
	if err != nil {
		writeSimpleError(conn, err)
		return
	}
	defer resp.Body.Close()
	if isWBCaptureHost(req.URL.Hostname()) {
		c.captureResponse(req.URL.Hostname(), req, resp)
	}
	_ = resp.Write(conn)
}

// captureHeaders 按域名分派到 WorkBuddy / Qoder / Trae 的提取逻辑。
func (c *Capture) captureHeaders(host string, h http.Header) {
	switch {
	case isWBCaptureHost(host):
		c.captureWBHeaders(host, h)
	case isQoderCaptureHost(host):
		c.captureQoderHeaders(host, h)
	case isTraeCaptureHost(host):
		c.captureTraeHeaders(host, h)
	}
}

// captureWBHeaders 从一次真实请求里提取账号并交给回调入池。
// 只要 Authorization 是 Bearer 且带 X-User-Id 就认为是一条可用登录态。
func (c *Capture) captureWBHeaders(host string, h http.Header) {
	auth := strings.TrimSpace(h.Get("Authorization"))
	if !strings.HasPrefix(strings.ToLower(auth), "bearer ") || len(auth) < 30 {
		return
	}
	uid := strings.TrimSpace(firstHeader(h, "X-User-Id", "X-Uid", "X-Userid"))
	if uid == "" {
		// 个别接口不带 X-User-Id，退回从 JWT 里解析。
		uid = wb.UIDFromToken(auth)
	}
	if uid == "" {
		return
	}

	acc := wb.Account{
		UserID:        uid,
		Domain:        strings.TrimSpace(firstHeader(h, "X-Domain")),
		Product:       strings.TrimSpace(firstHeader(h, "X-Product")),
		UserAgent:     strings.TrimSpace(h.Get("User-Agent")),
		Authorization: auth,
		DeviceToken:   strings.TrimSpace(firstHeader(h, "X-Device-Token")),
		RefreshToken:  strings.TrimSpace(firstHeader(h, "X-Refresh-Token")),
		Enabled:       true,
		Source:        "capture:" + host,
	}
	if acc.Domain == "" {
		acc.Domain = host
	}

	// 与登录响应里先抓到的 token 合并（补 refreshToken 等）。
	c.mu.Lock()
	if p, ok := c.pending[tokenKey(auth)]; ok {
		if acc.RefreshToken == "" {
			acc.RefreshToken = p.RefreshToken
		}
		if acc.DeviceToken == "" {
			acc.DeviceToken = p.DeviceToken
		}
		if acc.Nickname == "" {
			acc.Nickname = p.Nickname
		}
		delete(c.pending, tokenKey(auth))
	}
	c.mu.Unlock()

	c.submitAccount(acc)
}

// captureResponse 缓冲目标域的 JSON 响应，解析登录/刷新接口返回的 token，
// 再把响应原样回写给客户端。
func (c *Capture) captureResponse(host string, req *http.Request, resp *http.Response) {
	if resp.Body == nil || resp.StatusCode == http.StatusSwitchingProtocols {
		return
	}
	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if !strings.Contains(ct, "json") {
		return
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxCaptureBody+1))
	if err != nil {
		return
	}
	parse := len(body) <= maxCaptureBody
	if !parse {
		rest, _ := io.ReadAll(resp.Body)
		body = append(body, rest...)
	}
	resp.Body.Close()
	resp.Body = io.NopCloser(bytes.NewReader(body))
	resp.ContentLength = int64(len(body))
	resp.TransferEncoding = nil
	resp.Header.Set("Content-Length", strconv.Itoa(len(body)))
	if !parse {
		return
	}
	if isWBCaptureHost(host) {
		c.parseAuthJSON(host, body)
	}
	if isTraeCaptureHost(host) {
		c.parseTraeResponse(host, req, body)
	}
}

// parseAuthJSON 在响应 JSON 里递归找 accessToken / refreshToken / uid / nickname。
// 登录接口（/v2/*/auth/token）返回的 token 就在这里，不必等后续接口的请求头。
func (c *Capture) parseAuthJSON(host string, body []byte) {
	var root any
	if json.Unmarshal(body, &root) != nil {
		return
	}
	var f authFields
	walkAuthFields(root, &f, 0)
	if f.AccessToken == "" {
		return
	}
	auth := f.AccessToken
	if !strings.HasPrefix(strings.ToLower(auth), "bearer ") {
		auth = "Bearer " + auth
	}
	acc := wb.Account{
		UserID:        f.UID,
		Domain:        host,
		Authorization: auth,
		RefreshToken:  f.RefreshToken,
		DeviceToken:   f.DeviceToken,
		Nickname:      f.Nickname,
		Enabled:       true,
		Source:        "capture:" + host,
	}
	if f.UID == "" {
		// 只拿到 token、还没拿到 uid：先挂起，等后续请求头/账号接口补全。
		c.mu.Lock()
		c.pending[tokenKey(auth)] = acc
		c.mu.Unlock()
		return
	}
	c.submitAccount(acc)
}

type authFields struct {
	AccessToken  string
	RefreshToken string
	DeviceToken  string
	UID          string
	Nickname     string
}

// walkAuthFields 在嵌套 JSON 里按字段名找值（最多 8 层）。
func walkAuthFields(v any, f *authFields, depth int) {
	if v == nil || depth > 8 {
		return
	}
	switch t := v.(type) {
	case map[string]any:
		for k, val := range t {
			s, ok := val.(string)
			if !ok || strings.TrimSpace(s) == "" {
				continue
			}
			switch strings.ToLower(k) {
			case "accesstoken", "access_token":
				if f.AccessToken == "" {
					f.AccessToken = s
				}
			case "refreshtoken", "refresh_token":
				if f.RefreshToken == "" {
					f.RefreshToken = s
				}
			case "devicetoken", "device_token":
				if f.DeviceToken == "" {
					f.DeviceToken = s
				}
			case "uid", "userid", "user_id", "uniqueuserid":
				if f.UID == "" {
					f.UID = s
				}
			case "nickname":
				if f.Nickname == "" {
					f.Nickname = s
				}
			}
		}
		for _, val := range t {
			walkAuthFields(val, f, depth+1)
		}
	case []any:
		for _, val := range t {
			walkAuthFields(val, f, depth+1)
		}
	}
}

// submitAccount 统一做去重与计数，再交给回调入池。
func (c *Capture) submitAccount(acc wb.Account) {
	fp := acc.Authorization + "|" + acc.DeviceToken + "|" + acc.RefreshToken

	c.mu.Lock()
	if prev, ok := c.seen[acc.UserID]; ok && prev == fp {
		c.mu.Unlock()
		return
	}
	countNew := !c.counted[acc.UserID]
	c.mu.Unlock()

	_, err := c.onAccount(acc)

	c.mu.Lock()
	defer c.mu.Unlock()
	c.lastUser = maskUID(acc.UserID)
	if err != nil {
		c.lastError = err.Error()
		return
	}
	c.seen[acc.UserID] = fp
	if countNew {
		c.counted[acc.UserID] = true
		c.captured++
	}
	c.lastError = ""
}

func tokenKey(auth string) string {
	auth = strings.TrimSpace(auth)
	if len(auth) > 7 && strings.EqualFold(auth[:7], "bearer ") {
		auth = strings.TrimSpace(auth[7:])
	}
	return auth
}

// captureQoderHeaders 从 Qoder 请求头里提取会话令牌与机器标识。
// Qoder 的 api3/openapi 都用 Bearer jt-/dt-，机器信息在 Cosy-* 头里。
func (c *Capture) captureQoderHeaders(host string, h http.Header) {
	if c.onQoder == nil {
		return
	}
	auth := strings.TrimSpace(h.Get("Authorization"))
	if !strings.HasPrefix(strings.ToLower(auth), "bearer ") {
		return
	}
	tok := strings.TrimSpace(auth[7:])
	if len(tok) < 16 {
		return
	}

	qc := QoderCapture{
		UID:          strings.TrimSpace(firstHeader(h, "Cosy-Userid", "X-User-Id", "X-Userid")),
		Email:        strings.TrimSpace(firstHeader(h, "Cosy-Useremail", "X-User-Email")),
		Region:       qoderRegionForHost(host),
		MachineID:    strings.TrimSpace(firstHeader(h, "Cosy-Machineid")),
		MachineToken: strings.TrimSpace(firstHeader(h, "Cosy-Machinetoken")),
		MachineCode:  strings.TrimSpace(firstHeader(h, "Cosy-Machinecode")),
		MachineType:  strings.TrimSpace(firstHeader(h, "Cosy-Machinetype")),
		UserAgent:    strings.TrimSpace(h.Get("User-Agent")),
		Host:         host,
	}

	// 只认 Qoder 自己的令牌族；普通第三方 JWT 不当作账号，避免误入库。
	switch {
	case strings.HasPrefix(tok, "jt-"), strings.HasPrefix(tok, "dt-"):
		qc.Token = tok
	case strings.HasPrefix(tok, "jrt-"), strings.HasPrefix(tok, "drt-"):
		qc.RefreshToken = tok
	case strings.HasPrefix(tok, "pt-"):
		qc.PersonalToken = tok
	default:
		return
	}
	// 同一请求可能同时带会话令牌和刷新令牌头，能拿就一起拿。
	if rt := strings.TrimSpace(firstHeader(h, "X-Refresh-Token", "Cosy-Refreshtoken")); rt != "" && qc.RefreshToken == "" {
		qc.RefreshToken = rt
	}
	c.submitQoder(qc)
}

func (c *Capture) submitQoder(qc QoderCapture) {
	key := firstNonEmptyStr(qc.Token, qc.RefreshToken, qc.PersonalToken)
	if key == "" {
		return
	}
	fp := key + "|" + qc.MachineToken

	c.mu.Lock()
	if prev, ok := c.seenQ[key]; ok && prev == fp {
		c.mu.Unlock()
		return
	}
	countNew := !c.countedQ[key]
	c.mu.Unlock()

	label, created, err := c.onQoder(qc)

	c.mu.Lock()
	defer c.mu.Unlock()
	if err != nil {
		c.lastError = err.Error()
		return
	}
	c.lastQoder = label
	c.seenQ[key] = fp
	if created && countNew {
		c.countedQ[key] = true
		c.capturedQ++
	}
	c.lastError = ""
}

func firstNonEmptyStr(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func isWBCaptureHost(host string) bool {
	host = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	for _, d := range captureHosts {
		if host == d || strings.HasSuffix(host, "."+d) {
			return true
		}
	}
	return false
}

func isQoderCaptureHost(host string) bool {
	host = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	for _, d := range qoderCaptureHosts {
		if host == d || strings.HasSuffix(host, "."+d) {
			return true
		}
	}
	return false
}

func isTraeCaptureHost(host string) bool {
	host = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	for _, d := range traeCaptureHosts {
		if host == d || strings.HasSuffix(host, "."+d) {
			return true
		}
	}
	return false
}

// qoderRegionForHost 按命中的域判断区域：.sh/.com 属国际版，.com.cn/.cn 属国内版。
func qoderRegionForHost(host string) string {
	h := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	if h == "qoder.sh" || strings.HasSuffix(h, ".qoder.sh") ||
		h == "qoder.com" || strings.HasSuffix(h, ".qoder.com") {
		return "intl"
	}
	return "cn"
}

func isCaptureHost(host string) bool {
	return isWBCaptureHost(host) || isQoderCaptureHost(host) || isTraeCaptureHost(host)
}

// captureTraeHeaders 从 Trae 请求头里摘 Cloud-IDE-JWT / X-Cloudide-Token。
func (c *Capture) captureTraeHeaders(host string, h http.Header) {
	if c.onTrae == nil {
		return
	}
	tok := NormalizeTraeToken(firstHeader(h, "X-Cloudide-Token"))
	if tok == "" {
		tok = NormalizeTraeToken(h.Get("Authorization"))
	}
	if tok == "" || len(tok) < 32 {
		return
	}
	tc := TraeCapture{
		Token:          tok,
		UID:            strings.TrimSpace(firstHeader(h, "x-uid", "X-Uid", "X-User-Id")),
		Region:         "cn",
		MachineID:      strings.TrimSpace(firstHeader(h, "x-machine-id")),
		DeviceID:       strings.TrimSpace(firstHeader(h, "x-device-id")),
		IDEVersion:     strings.TrimSpace(firstHeader(h, "x-ide-version")),
		IDEVersionCode: strings.TrimSpace(firstHeader(h, "x-ide-version-code")),
		UserInfoJSON:   "",
		Host:           host,
	}
	if tc.MachineID == "" {
		if ls, err := ReadTraeLocalStorage(); err == nil {
			tc.MachineID = ls.MachineID
		}
	}
	c.submitTrae(tc)
}

func (c *Capture) parseTraeResponse(host string, req *http.Request, body []byte) {
	if c.onTrae == nil {
		return
	}
	tok := NormalizeTraeToken(firstHeader(req.Header, "X-Cloudide-Token"))
	if tok == "" {
		tok = NormalizeTraeToken(req.Header.Get("Authorization"))
	}
	var root any
	if json.Unmarshal(body, &root) != nil {
		return
	}
	var uid, name, email, userJSON string
	var respToken, refresh string
	var walk func(any, int)
	walk = func(v any, depth int) {
		if v == nil || depth > 6 {
			return
		}
		switch t := v.(type) {
		case map[string]any:
			for k, val := range t {
				lk := strings.ToLower(k)
				if s, ok := val.(string); ok {
					switch lk {
					case "userid", "user_id", "uid":
						if uid == "" && s != "" && lk == "userid" {
							uid = s
						}
					case "screenname", "name", "username":
						if name == "" && s != "" {
							name = s
						}
					case "nonplaintextemail", "email":
						if email == "" && strings.Contains(s, "@") {
							email = s
						}
					case "token", "accesstoken", "access_token":
						if respToken == "" && strings.Count(s, ".") == 2 {
							respToken = s
						}
					case "refreshtoken", "refresh_token":
						if refresh == "" && len(s) > 20 {
							refresh = s
						}
					}
				}
			}
			userJSONBytes, _ := json.Marshal(t)
			if userJSON == "" && uid != "" {
				userJSON = string(userJSONBytes)
			}
			for _, val := range t {
				walk(val, depth+1)
			}
		case []any:
			for _, val := range t {
				walk(val, depth+1)
			}
		}
	}
	walk(root, 0)
	if respToken != "" {
		tok = NormalizeTraeToken(respToken)
	}
	if tok == "" && refresh == "" {
		return
	}
	if tok != "" && uid == "" {
		uid = UIDFromTraeToken(tok)
	}
	tc := TraeCapture{
		Token: tok, RefreshToken: refresh, UID: uid, Name: name, Email: email,
		Region: "cn", UserInfoJSON: userJSON, Host: host,
	}
	if tc.MachineID == "" {
		if ls, err := ReadTraeLocalStorage(); err == nil {
			tc.MachineID = ls.MachineID
			tc.DeviceID = ls.DeviceID
		}
	}
	c.submitTrae(tc)
}

func (c *Capture) submitTrae(tc TraeCapture) {
	key := firstNonEmptyStr(tc.Token, tc.RefreshToken)
	if key == "" {
		return
	}
	fp := key + "|" + tc.RefreshToken + "|" + tc.MachineID
	c.mu.Lock()
	if prev, ok := c.seenT[key]; ok && prev == fp {
		c.mu.Unlock()
		return
	}
	countNew := !c.countedT[key]
	c.mu.Unlock()

	label, created, err := c.onTrae(tc)

	c.mu.Lock()
	defer c.mu.Unlock()
	if err != nil {
		c.lastError = err.Error()
		return
	}
	c.lastTrae = label
	c.seenT[key] = fp
	if created && countNew {
		c.countedT[key] = true
		c.capturedT++
	}
	c.lastError = ""
}

func NormalizeTraeToken(raw string) string {
	s := strings.TrimSpace(raw)
	for _, p := range []string{"Cloud-IDE-JWT ", "cloud-ide-jwt ", "Bearer ", "bearer "} {
		if strings.HasPrefix(s, p) {
			return strings.TrimSpace(s[len(p):])
		}
	}
	return s
}

func UIDFromTraeToken(token string) string {
	parts := strings.Split(NormalizeTraeToken(token), ".")
	if len(parts) != 3 {
		return ""
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return ""
	}
	var m map[string]any
	if json.Unmarshal(payload, &m) != nil {
		return ""
	}
	if d, ok := m["data"].(map[string]any); ok {
		if id, ok := d["id"].(string); ok {
			return id
		}
	}
	if id, ok := m["user_id"].(string); ok {
		return id
	}
	return ""
}

// TraeLocalInfo 是抓号页需要的本机 Trae 设备标识。
type TraeLocalInfo struct {
	MachineID string
	DeviceID  string
}

// ReadTraeLocalStorage 读取 %APPDATA%\Trae CN 的 telemetry 设备标识（不触碰 token）。
func ReadTraeLocalStorage() (TraeLocalInfo, error) {
	p := filepath.Join(os.Getenv("APPDATA"), "Trae CN", "User", "globalStorage", "storage.json")
	raw, err := os.ReadFile(p)
	if err != nil {
		return TraeLocalInfo{}, err
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(raw, &top); err != nil {
		return TraeLocalInfo{}, err
	}
	var out TraeLocalInfo
	_ = json.Unmarshal(top["telemetry.machineId"], &out.MachineID)
	_ = json.Unmarshal(top["telemetry.devDeviceId"], &out.DeviceID)
	return out, nil
}

func firstHeader(h http.Header, keys ...string) string {
	for _, k := range keys {
		if v := h.Get(k); v != "" {
			return v
		}
	}
	return ""
}

// maskUID 只用于界面/日志展示，避免把完整用户 ID 落进日志。
func maskUID(uid string) string {
	if len(uid) <= 6 {
		return "***"
	}
	return uid[:3] + "***" + uid[len(uid)-4:]
}

func writeSimpleError(w io.Writer, err error) {
	resp := fmt.Sprintf("HTTP/1.1 502 Bad Gateway\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s", len(err.Error()), err.Error())
	_, _ = io.WriteString(w, resp)
}
