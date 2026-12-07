package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Server 是 OpenAI 兼容 API 网关（移植自 qoder2api-hub 的代理功能，
// 号池/凭据由上层注入）。
type Server struct {
	Pool Pool
	// Logf 可选：出号/信封错误等观测日志（上层接应用日志或 stderr）。
	Logf func(format string, args ...any)

	mu      sync.Mutex
	srv     *http.Server
	ln      net.Listener
	running bool
	addr    string

	affinity *affinityTable
	cosyMu   sync.Mutex
	cosy     map[string]*cosyCacheEntry
	clients  sync.Map
}

// clientFor 返回每号代理专用的 HTTP 客户端；空代理复用直连客户端。
func (s *Server) clientFor(proxyURL string) (*http.Client, error) {
	key := strings.TrimSpace(proxyURL)
	if key == "" {
		return upstreamClient, nil
	}
	if v, ok := s.clients.Load(key); ok {
		return v.(*http.Client), nil
	}
	u, err := url.Parse(key)
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("代理地址无效: %q", key)
	}
	tr := &http.Transport{
		Proxy:                 http.ProxyURL(u),
		MaxIdleConns:          32,
		IdleConnTimeout:       90 * time.Second,
		ResponseHeaderTimeout: 300 * time.Second,
		ForceAttemptHTTP2:     false,
	}
	c := &http.Client{Timeout: 600 * time.Second, Transport: tr}
	s.clients.Store(key, c)
	return c, nil
}

type cosyCacheEntry struct {
	token string
	sess  *CosySession
}

// NewServer 创建网关（未启动）。
func NewServer(pool Pool) *Server {
	return &Server{
		Pool:     pool,
		affinity: newAffinityTable(),
		cosy:     map[string]*cosyCacheEntry{},
	}
}

func (s *Server) logf(format string, args ...any) {
	if s.Logf != nil {
		s.Logf(format, args...)
	}
}

// Addr 返回实际监听地址（启动后有效）。
func (s *Server) Addr() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.addr
}

// Running 返回运行状态。
func (s *Server) Running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running
}

// Start 监听 addr（如 127.0.0.1:8790）并在后台服务。
func (s *Server) Start(addr string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running {
		return fmt.Errorf("网关已在运行: %s", s.addr)
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/models", s.withCORS(s.handleModels))
	mux.HandleFunc("/v1/chat/completions", withPost(s.withCORS(s.handleChat)))
	mux.HandleFunc("/healthz", s.withCORS(s.handleHealth))
	s.srv = &http.Server{Handler: mux}
	s.ln = ln
	s.addr = ln.Addr().String()
	s.running = true
	go func() {
		_ = s.srv.Serve(ln)
		s.mu.Lock()
		s.running = false
		s.mu.Unlock()
	}()
	return nil
}

// Stop 关闭网关。
func (s *Server) Stop(ctx context.Context) error {
	s.mu.Lock()
	if !s.running {
		s.mu.Unlock()
		return nil
	}
	srv := s.srv
	s.running = false
	s.mu.Unlock()
	return srv.Shutdown(ctx)
}

func (s *Server) cosyFor(acct *Account) *CosySession {
	key := acct.UID
	s.cosyMu.Lock()
	defer s.cosyMu.Unlock()
	if e, ok := s.cosy[key]; ok && e.token == acct.AccessToken {
		return e.sess
	}
	sess := NewCosySession(acct.UID, acct.Name, acct.AccessToken, acct.RefreshToken, acct.UserType, "", "")
	s.cosy[key] = &cosyCacheEntry{token: acct.AccessToken, sess: sess}
	return sess
}

// withCORS 允许本机浏览器跨域调用（对齐源项目的本机网关定位）。
func (s *Server) withCORS(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, x-api-key")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(204)
			return
		}
		h(w, r)
	}
}

func withPost(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeError(w, 405, "method_not_allowed", "仅支持 POST")
			return
		}
		h(w, r)
	}
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{
		"ok":       true,
		"service":  "qoder-account-switcher-gateway",
		"accounts": s.Pool.Size(),
		"time":     time.Now().Format(time.RFC3339),
	})
}

func (s *Server) handleModels(w http.ResponseWriter, r *http.Request) {
	data := []map[string]any{}
	for _, m := range Catalog() {
		data = append(data, map[string]any{
			"id":       m.Display,
			"object":   "model",
			"created":  0,
			"owned_by": "qoder",
		})
	}
	writeJSON(w, 200, map[string]any{"object": "list", "data": data})
}

// handleChat 处理 OpenAI Chat Completions（流式/非流式）。
func (s *Server) handleChat(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 32*1024*1024))
	if err != nil {
		writeError(w, 400, "invalid_request", err.Error())
		return
	}
	var req ChatRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeError(w, 400, "invalid_request", "请求体不是合法 JSON: "+err.Error())
		return
	}
	if req.Model == "" {
		writeError(w, 400, "invalid_request", "缺少 model 字段")
		return
	}

	// 探测流式标记（ChatRequest 里有，但客户端可能带其它字段；宽松解析）
	var probe struct {
		Stream bool `json:"stream"`
	}
	_ = json.Unmarshal(body, &probe)

	ctx := r.Context()
	result, err := s.OpenChat(ctx, &req)
	if err != nil {
		s.writeUpstreamError(w, err)
		return
	}
	defer result.Body.Close()
	if result.Account != nil && result.Account.UID != "" {
		w.Header().Set("X-WorkBuddy-Account", result.Account.UID)
	}

	if probe.Stream {
		s.relayStream(w, result, req.Model)
		return
	}
	s.aggregate(w, result, req.Model)
}

// relayStream 把上游信封流解包后作为 SSE 转发给客户端。
func (s *Server) relayStream(w http.ResponseWriter, result *OpenChatResult, model string) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, 500, "streaming_unsupported", "客户端不支持流式响应")
		return
	}

	holder := map[string]any{}
	it := NewEnvelopeIter(result.Body, holder)
	var mu sync.Mutex
	write := func(b []byte) bool {
		mu.Lock()
		defer mu.Unlock()
		if _, err := w.Write(b); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}

	// 首字延迟心跳：上游 TTFT 可能 40-70s，每 5s 发注释帧防超时
	done := make(chan struct{})
	defer close(done)
	go func() {
		t := time.NewTicker(5 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				if !write(PingFrame) {
					return
				}
			}
		}
	}()

	for {
		chunk, doneFlag, err := it.Next()
		if err != nil {
			var env *EnvelopeError
			if errors.As(err, &env) {
				write([]byte("data: " + envelopeErrJSON(env) + "\n\n"))
			}
			break
		}
		if doneFlag {
			break
		}
		if !write([]byte("data: " + chunk + "\n\n")) {
			break
		}
	}
	write([]byte("data: [DONE]\n\n"))
}

// aggregate 非流式：把上游信封流折叠成一个 chat.completion 对象。
func (s *Server) aggregate(w http.ResponseWriter, result *OpenChatResult, model string) {
	var content, reasoning []string
	finish := "stop"
	toolCalls := map[int]map[string]any{}
	var usage any
	respID := "chatcmpl-" + newUUID()[:8]
	var created int64

	holder := map[string]any{}
	it := NewEnvelopeIter(result.Body, holder)
	for {
		chunk, doneFlag, err := it.Next()
		if err != nil || doneFlag {
			break
		}
		var obj map[string]any
		if err := json.Unmarshal([]byte(chunk), &obj); err != nil {
			continue
		}
		if id, ok := obj["id"].(string); ok && id != "" {
			respID = id
		}
		if m, ok := obj["model"].(string); ok && m != "" {
			model = m
		}
		if c, ok := obj["created"].(float64); ok && c > 0 {
			created = int64(c)
		}
		if u, ok := obj["usage"].(map[string]any); ok && u != nil {
			usage = u
		}
		choices, _ := obj["choices"].([]any)
		for _, ch := range choices {
			cd, ok := ch.(map[string]any)
			if !ok {
				continue
			}
			delta, _ := cd["delta"].(map[string]any)
			if delta != nil {
				if c, ok := delta["content"].(string); ok && c != "" {
					content = append(content, c)
				}
				if rc, ok := delta["reasoning_content"].(string); ok && rc != "" {
					reasoning = append(reasoning, rc)
				}
				if tcs, ok := delta["tool_calls"].([]any); ok {
					for _, tc := range tcs {
						tcd, ok := tc.(map[string]any)
						if !ok {
							continue
						}
						idx := 0
						if f, ok := tcd["index"].(float64); ok {
							idx = int(f)
						}
						fn, _ := tcd["function"].(map[string]any)
						entry, exists := toolCalls[idx]
						if !exists {
							entry = map[string]any{
								"id":   tcd["id"],
								"type": tcd["type"],
								"function": map[string]any{
									"name":      strOf(fn["name"]),
									"arguments": strOf(fn["arguments"]),
								},
							}
							if entry["id"] == nil || entry["id"] == "" {
								entry["id"] = "call_" + newUUID()[:12]
							}
							if entry["type"] == nil || entry["type"] == "" {
								entry["type"] = "function"
							}
							toolCalls[idx] = entry
						} else {
							if tcd["id"] != nil && tcd["id"] != "" {
								entry["id"] = tcd["id"]
							}
							efn, _ := entry["function"].(map[string]any)
							if nm := strOf(fn["name"]); nm != "" {
								efn["name"] = strOf(efn["name"]) + nm
							}
							if args := strOf(fn["arguments"]); args != "" {
								efn["arguments"] = strOf(efn["arguments"]) + args
							}
						}
					}
				}
			}
			if fr, ok := cd["finish_reason"].(string); ok && fr != "" {
				finish = fr
			}
		}
	}
	if usage == nil {
		if u, ok := holder["usage"]; ok {
			usage = u
		}
	}
	if created == 0 {
		created = time.Now().Unix()
	}

	message := map[string]any{"role": "assistant", "content": strings.Join(content, "")}
	if len(reasoning) > 0 {
		message["reasoning_content"] = strings.Join(reasoning, "")
	}
	if len(toolCalls) > 0 {
		calls := []any{}
		for i := 0; i < len(toolCalls); i++ {
			if c, ok := toolCalls[i]; ok {
				calls = append(calls, c)
			}
		}
		message["tool_calls"] = calls
		if finish == "stop" {
			finish = "tool_calls"
		}
	}

	writeJSON(w, 200, map[string]any{
		"id":      respID,
		"object":  "chat.completion",
		"created": created,
		"model":   model,
		"choices": []any{map[string]any{
			"index":         0,
			"message":       message,
			"finish_reason": finish,
		}},
		"usage": usage,
	})
}

func strOf(v any) string {
	switch s := v.(type) {
	case string:
		return s
	case nil:
		return ""
	default:
		b, _ := json.Marshal(s)
		return string(b)
	}
}

// writeUpstreamError 把上游错误映射成 OpenAI 风格错误响应。
func (s *Server) writeUpstreamError(w http.ResponseWriter, err error) {
	var env *EnvelopeError
	if errors.As(err, &env) {
		status := 502
		if env.Status == 429 {
			status = 429
		} else if env.Status == 430 {
			status = 426 // 版本过低
		}
		writeError(w, status, "upstream_error", fmt.Sprintf("上游错误 %d: %s", env.Status, truncStr(env.Body, 300)))
		return
	}
	var up *UpstreamError
	if errors.As(err, &up) {
		status := 502
		switch up.Status {
		case 401, 403:
			status = 401
		case 429:
			status = 429
		case 400:
			status = 400
		}
		writeError(w, status, "upstream_error", fmt.Sprintf("上游 HTTP %d: %s", up.Status, truncStr(up.Body, 300)))
		return
	}
	if errors.Is(err, ErrBodyTooLarge) {
		writeError(w, 413, "payload_too_large", err.Error())
		return
	}
	writeError(w, 502, "bad_gateway", err.Error())
}

func envelopeErrJSON(env *EnvelopeError) string {
	b, _ := json.Marshal(map[string]any{
		"error": map[string]any{
			"message": fmt.Sprintf("上游错误 %d: %s", env.Status, truncStr(env.Body, 200)),
			"type":    "upstream_error",
		},
	})
	return string(b)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	b, _ := json.Marshal(v)
	_, _ = w.Write(b)
}

func writeError(w http.ResponseWriter, status int, typ, msg string) {
	writeJSON(w, status, map[string]any{
		"error": map[string]any{
			"message": msg,
			"type":    typ,
		},
	})
}

func truncStr(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}
