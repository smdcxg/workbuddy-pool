package gateway

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	chatPath    = "/api/agent/v3/llm_utils_chat"
	appID       = "6eefa01c-1036-4c7e-9ca5-d891f63bfcd8"
	defaultIDEv = "3.4.42"
	defaultCode = "20261217"
)

var agentHosts = []string{
	"https://trae-api-cn.mchost.guru",
	"https://api5-normal.mchost.guru",
	"https://api3-normal.mchost.guru",
}

type Server struct {
	Pool Pool
	Logf func(format string, args ...any)

	mu      sync.Mutex
	srv     *http.Server
	ln      net.Listener
	running bool
	addr    string

	clients sync.Map

	quotaMu sync.Mutex
	quota   map[string]quotaMark
}

type quotaMark struct {
	code  string
	msg   string
	until time.Time
}

// markQuota 记录某账号上游额度耗尽的提示，在冷却期内直接向前端透出真实原因。
func (s *Server) markQuota(key, code, msg string, ttl time.Duration) {
	s.quotaMu.Lock()
	if s.quota == nil {
		s.quota = map[string]quotaMark{}
	}
	s.quota[key] = quotaMark{code: code, msg: msg, until: time.Now().Add(ttl)}
	s.quotaMu.Unlock()
}

func (s *Server) clearQuota(key string) {
	s.quotaMu.Lock()
	delete(s.quota, key)
	s.quotaMu.Unlock()
}

func (s *Server) activeQuota() (code, msg string) {
	now := time.Now()
	s.quotaMu.Lock()
	defer s.quotaMu.Unlock()
	for k, q := range s.quota {
		if now.After(q.until) {
			delete(s.quota, k)
			continue
		}
		return q.code, q.msg
	}
	return "", ""
}

func NewServer(pool Pool) *Server { return &Server{Pool: pool} }

func (s *Server) logf(format string, args ...any) {
	if s.Logf != nil {
		s.Logf(format, args...)
	}
}

func (s *Server) Addr() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.addr
}

func (s *Server) Running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running
}

func (s *Server) Start(addr string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running {
		return fmt.Errorf("Trae 网关已在运行: %s", s.addr)
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/models", s.handleModels)
	mux.HandleFunc("/v1/chat/completions", s.handleChat)
	mux.HandleFunc("/healthz", s.handleHealth)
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

func (s *Server) clientFor(proxyURL string) (*http.Client, error) {
	key := strings.TrimSpace(proxyURL)
	if key == "" {
		return http.DefaultClient, nil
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
		ResponseHeaderTimeout: 180 * time.Second,
		ForceAttemptHTTP2:     false,
	}
	c := &http.Client{Transport: tr}
	s.clients.Store(key, c)
	return c, nil
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"ok": true, "service": "trae-gateway", "accounts": s.Pool.Size(), "time": time.Now().Format(time.RFC3339)})
}

func (s *Server) handleModels(w http.ResponseWriter, r *http.Request) {
	data := []map[string]any{}
	for _, m := range Catalog() {
		data = append(data, map[string]any{"id": m.Key, "object": "model", "created": 0, "owned_by": "trae", "name": m.Display})
	}
	writeJSON(w, 200, map[string]any{"object": "list", "data": data})
}

type chatMessage struct {
	Role       string          `json:"role"`
	Content    json.RawMessage `json:"content"`
	Name       string          `json:"name,omitempty"`
	ToolCallID string          `json:"tool_call_id,omitempty"`
	ToolCalls  json.RawMessage `json:"tool_calls,omitempty"`
}

type chatRequest struct {
	Model           string          `json:"model"`
	Messages        []chatMessage   `json:"messages"`
	Stream          bool            `json:"stream"`
	Temperature     *float64        `json:"temperature"`
	TopP            *float64        `json:"top_p"`
	MaxTokens       int             `json:"max_tokens"`
	User            string          `json:"user"`
	ConversationID  string          `json:"conversation_id"`
	PromptCacheKey  string          `json:"prompt_cache_key"`
	Tools           json.RawMessage `json:"tools"`
	ToolChoice      json.RawMessage `json:"tool_choice"`
	ReasoningEffort string          `json:"reasoning_effort"`
}

type outputEvent struct {
	Response         string          `json:"response"`
	ReasoningContent string          `json:"reasoning_content"`
	Content          string          `json:"content"`
	Text             string          `json:"text"`
	FinishReason     string          `json:"finish_reason"`
	Code             json.RawMessage `json:"code"`
	Message          string          `json:"message"`
	ToolCalls        []toolCallDelta `json:"tool_calls"`
	FunctionCall     *toolCallDelta  `json:"function_call"`
}

type traeFunctionCall struct {
	Name             string `json:"name"`
	Arguments        string `json:"arguments"`
	PartialArguments string `json:"partial_arguments"`
}

type toolCallDelta struct {
	Index    int    `json:"index"`
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
	FunctionCall *traeFunctionCall `json:"function_call"`
	Name         string            `json:"name"`
	Arguments    string            `json:"arguments"`
}

func toolCallParts(tc toolCallDelta) (string, string) {
	name, args := tc.Function.Name, tc.Function.Arguments
	if name == "" && args == "" && tc.FunctionCall != nil {
		name, args = tc.FunctionCall.Name, tc.FunctionCall.Arguments
	}
	if name == "" && args == "" {
		name, args = tc.Name, tc.Arguments
	}
	return name, args
}

func (s *Server) handleChat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, 405, "method_not_allowed", "仅支持 POST")
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 64<<20))
	if err != nil {
		writeError(w, 400, "invalid_request", err.Error())
		return
	}
	var req chatRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeError(w, 400, "invalid_request", "请求体不是合法 JSON: "+err.Error())
		return
	}
	if len(req.Messages) == 0 {
		writeError(w, 400, "invalid_request", "messages 不能为空")
		return
	}
	modelKey, function := ResolveModelKey(req.Model)
	if fr, ok := s.Pool.(interface{ FunctionFor(string) string }); ok {
		if fn := fr.FunctionFor(modelKey); fn != "" {
			function = fn
		}
	}
	sessionKey := firstNonEmpty(req.ConversationID, req.PromptCacheKey, req.User)

	exclude := map[string]bool{}
	var lastErr string
	var quotaFail, ctxFail *v5Failure
	transient := 0
	for attempt := 0; attempt < 3; attempt++ {
		acct := s.Pool.Pick(sessionKey, exclude)
		if acct == nil {
			break
		}
		key := acct.ID
		if key == "" {
			key = acct.UID
		}
		answered, v5fail := s.tryAgentV5(w, r, acct, modelKey, &req)
		if answered {
			s.clearQuota(key)
			if t, isToucher := s.Pool.(interface{ TouchCredits(string) }); isToucher {
				t.TouchCredits(key)
			}
			return
		}
		if v5fail != nil {
			exclude[key] = true
			if v5fail.kind == "quota" {
				quotaFail = v5fail
				s.markQuota(key, v5fail.code, v5fail.msg, 2*time.Minute)
				s.Pool.Cooldown(key, 2*time.Minute)
				s.logf("Trae 账号额度已用完（%s）: code=%s %s", acct.UID, v5fail.code, v5fail.msg)
				continue
			}
			ctxFail = v5fail
			s.logf("Trae v5 上下文超长（%s）: code=%s %s", acct.UID, v5fail.code, v5fail.msg)
			continue
		}
		if s.tryAgentV3(w, r, acct, modelKey, &req) {
			s.clearQuota(key)
			if t, isToucher := s.Pool.(interface{ TouchCredits(string) }); isToucher {
				t.TouchCredits(key)
			}
			return
		}
		resp, err := s.openUpstream(r.Context(), acct, modelKey, function, &req)
		if err != nil {
			lastErr = err.Error()
			s.logf("Trae 上游请求失败（%s）: %v", acct.UID, err)
			s.Pool.Cooldown(key, 30*time.Second)
			exclude[key] = true
			continue
		}
		if resp.StatusCode != http.StatusOK {
			raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
			resp.Body.Close()
			lastErr = fmt.Sprintf("HTTP %d: %s", resp.StatusCode, truncate(string(raw), 300))
			s.logf("Trae 上游 HTTP %d（%s）: %s", resp.StatusCode, acct.UID, truncate(string(raw), 200))
			if resp.StatusCode == http.StatusForbidden && isTransientReject(raw) && transient < 3 {
				transient++
				attempt--
				if !sleepCtx(r.Context(), 900*time.Millisecond) {
					break
				}
				continue
			}
			s.penalize(acct, resp.StatusCode)
			exclude[key] = true
			continue
		}
		if key != "" {
			w.Header().Set("X-WorkBuddy-Account", key)
		}
		var succeeded bool
		if req.Stream {
			succeeded = s.relayStream(w, resp, req.Model, acct)
		} else {
			succeeded = s.aggregate(w, resp, req.Model)
		}
		if succeeded {
			s.clearQuota(key)
			if t, isToucher := s.Pool.(interface{ TouchCredits(string) }); isToucher {
				t.TouchCredits(key)
			}
		}
		return
	}
	if quotaFail != nil {
		writeError(w, http.StatusPaymentRequired, "quota_exhausted", fmt.Sprintf("Trae 账号额度已用完（上游 %s：%s）。请等待额度重置/签到，或添加其他 Trae 账号", quotaFail.code, quotaFail.msg))
		return
	}
	if ctxFail != nil {
		writeError(w, http.StatusBadRequest, "context_too_long", fmt.Sprintf("Trae v5 上下文超长（上游 %s）：%s；请压缩历史或新开会话后再试", ctxFail.code, ctxFail.msg))
		return
	}
	if lastErr == "" {
		if code, msg := s.activeQuota(); msg != "" {
			writeError(w, http.StatusPaymentRequired, "quota_exhausted", fmt.Sprintf("Trae 账号额度已用完（上游 %s：%s）。请等待额度重置/签到，或添加其他 Trae 账号", code, msg))
			return
		}
		lastErr = "Trae 号池没有可用账号（请检查账号是否停用/刷新 Token）"
	}
	writeError(w, 503, "no_healthy_credential", lastErr)
}

func (s *Server) penalize(acct *Account, status int) {
	key := acct.ID
	if key == "" {
		key = acct.UID
	}
	switch status {
	case 401:
		s.Pool.Invalidate(key)
	case 402, 429:
		s.Pool.Cooldown(key, 10*time.Minute)
	case 400, 404:
		s.Pool.Cooldown(key, 60*time.Second)
	case 403:
		s.Pool.Cooldown(key, 20*time.Second)
	default:
		s.Pool.Cooldown(key, 2*time.Minute)
	}
}

func isTransientReject(raw []byte) bool {
	var e struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	if json.Unmarshal(raw, &e) != nil {
		return false
	}
	msg := strings.ToLower(e.Message)
	return strings.Contains(msg, "access_rejected") || strings.Contains(msg, "rate limit")
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

func (s *Server) openUpstream(ctx context.Context, acct *Account, modelKey, function string, req *chatRequest) (*http.Response, error) {
	body, err := json.Marshal(buildBody(acct, modelKey, function, req))
	if err != nil {
		return nil, err
	}
	client, err := s.clientFor(acct.Proxy)
	if err != nil {
		return nil, err
	}
	var lastErr error
	for _, host := range agentHosts {
		hreq, err := http.NewRequestWithContext(ctx, http.MethodPost, host+chatPath, bytes.NewReader(body))
		if err != nil {
			lastErr = err
			continue
		}
		hreq.Header = headersFor(acct)
		resp, err := client.Do(hreq)
		if err != nil {
			lastErr = err
			continue
		}
		if resp.StatusCode == http.StatusOK {
			return resp, nil
		}
		if resp.StatusCode >= 500 {
			raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
			resp.Body.Close()
			lastErr = fmt.Errorf("HTTP %d @%s: %s", resp.StatusCode, host, truncate(string(raw), 200))
			continue
		}
		// 4xx 是账号/模型问题，换 host 无意义，交给上层冷却/换号；Body 留给上层读取错误详情。
		return resp, nil
	}
	return nil, lastErr
}

func buildBody(acct *Account, modelKey, function string, req *chatRequest) map[string]any {
	body := map[string]any{
		"messages": traeMessages(req.Messages),
		"function": function,
		"stream":   true,
	}
	if modelKey != "" && modelKey != "auto" {
		body["model"] = modelKey
		body["config_name"] = modelKey
	}
	if req.Temperature != nil {
		body["temperature"] = *req.Temperature
	}
	if req.TopP != nil {
		body["top_p"] = *req.TopP
	}
	if req.MaxTokens > 0 {
		body["max_tokens"] = req.MaxTokens
	}
	if tools := traeTools(req.Tools); len(tools) > 0 {
		body["tools"] = tools
	}
	if req.ReasoningEffort != "" {
		body["reasoning_effort"] = req.ReasoningEffort
	}
	return body
}

// traeTools 把 OpenAI tools 转成 Trae 接受的形状：parameters 需要是 JSON 字符串。
func traeTools(raw json.RawMessage) []map[string]any {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var arr []map[string]any
	if json.Unmarshal(raw, &arr) != nil {
		return nil
	}
	out := make([]map[string]any, 0, len(arr))
	for _, item := range arr {
		fn, ok := item["function"].(map[string]any)
		if !ok || fn["name"] == nil {
			continue
		}
		if params, ok := fn["parameters"]; ok && params != nil {
			if b, err := json.Marshal(params); err == nil {
				fn["parameters"] = string(b)
			}
		}
		out = append(out, item)
	}
	return out
}

func traeMessages(msgs []chatMessage) []map[string]any {
	out := make([]map[string]any, 0, len(msgs))
	for _, m := range msgs {
		role := strings.TrimSpace(m.Role)
		if role == "developer" {
			role = "system"
		}
		item := map[string]any{"role": role, "content": contentParts(m.Content)}
		if m.Name != "" {
			item["name"] = m.Name
		}
		if m.ToolCallID != "" {
			item["tool_call_id"] = m.ToolCallID
		}
		if len(m.ToolCalls) > 0 && string(m.ToolCalls) != "null" {
			var calls []map[string]any
			if json.Unmarshal(m.ToolCalls, &calls) == nil {
				for _, call := range calls {
					if fn, ok := call["function"]; ok {
						call["function_call"] = fn
						delete(call, "function")
					}
				}
				item["tool_calls"] = calls
			}
		}
		out = append(out, item)
	}
	return out
}

func contentParts(raw json.RawMessage) []map[string]any {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return []map[string]any{{"type": "text", "text": ""}}
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return []map[string]any{{"type": "text", "text": text}}
	}
	var parts []map[string]any
	if json.Unmarshal(raw, &parts) == nil {
		out := make([]map[string]any, 0, len(parts))
		for _, p := range parts {
			t, _ := p["type"].(string)
			switch t {
			case "text", "input_text":
				out = append(out, map[string]any{"type": "text", "text": str(p["text"])})
			case "image_url":
				out = append(out, p)
			}
		}
		if len(out) == 0 {
			out = append(out, map[string]any{"type": "text", "text": ""})
		}
		return out
	}
	return []map[string]any{{"type": "text", "text": s}}
}

func headersFor(acct *Account) http.Header {
	h := http.Header{}
	ver := firstNonEmpty(acct.IDEVersion, defaultIDEv)
	code := firstNonEmpty(acct.IDEVersionCode, defaultCode)
	h.Set("Content-Type", "application/json")
	h.Set("Authorization", "Cloud-IDE-JWT "+acct.Token)
	h.Set("X-Cloudide-Token", acct.Token)
	h.Set("X-Ide-Token", acct.Token)
	h.Set("x-plugin-channel", "icube-ai")
	h.Set("User-Agent", "Trae/"+ver)
	h.Set("x-app-id", appID)
	h.Set("x-app-version", ver)
	h.Set("x-ide-version", ver)
	h.Set("x-ide-version-code", code)
	h.Set("x-app-version-code", code)
	h.Set("x-ide-version-type", "stable")
	h.Set("x-device-brand", "82RF")
	h.Set("x-device-cpu", "Intel")
	h.Set("x-device-id", firstNonEmpty(acct.DeviceID, hashDevice(acct.MachineID), hashDevice("trae|"+acct.UID)))
	h.Set("x-machine-id", acct.MachineID)
	h.Set("x-os-version", "Windows 10")
	h.Set("x-device-type", "windows")
	h.Set("request-traffic-type", "prod")
	if acct.UID != "" {
		h.Set("x-uid", acct.UID)
	}
	reqID := uuidHex()
	h.Set("x-custom-trace-id", reqID)
	h.Set("x-flow-traceparent", "04-"+reqID+"-"+reqID[:16]+"-01")
	h.Set("X-Request-ID", reqID)
	h.Set("X-Trae-Request-ID", reqID)
	h.Set("Accept", "text/event-stream")
	return h
}

func hashDevice(machineID string) string {
	if machineID == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(machineID))
	return hex.EncodeToString(sum[:])[:32]
}

var idMu sync.Mutex
var idSeq int64

// uuidHex 生成 32 位小写十六进制 UUID（去掉横杠），供 Trae 上游必填字段使用。
func uuidHex() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return randomID()
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return hex.EncodeToString(b)
}

func randomID() string {
	idMu.Lock()
	idSeq++
	n := idSeq
	idMu.Unlock()
	return fmt.Sprintf("trae-%d-%d", time.Now().UnixNano(), n)
}

type streamState struct {
	w         http.ResponseWriter
	flusher   http.Flusher
	model     string
	id        string
	created   int64
	sentRole  bool
	toolCalls map[int]bool
	finish    string
	usage     map[string]any
}

func newStreamState(w http.ResponseWriter, model string) *streamState {
	return &streamState{
		w:         w,
		flusher:   w.(http.Flusher),
		model:     model,
		id:        "chatcmpl-" + randomID(),
		created:   time.Now().Unix(),
		toolCalls: map[int]bool{},
	}
}

func (st *streamState) chunk(delta map[string]any, finish any, usage map[string]any) {
	obj := map[string]any{
		"id":      st.id,
		"object":  "chat.completion.chunk",
		"created": st.created,
		"model":   st.model,
		"choices": []any{map[string]any{"index": 0, "delta": delta, "finish_reason": finish}},
	}
	if usage != nil {
		obj["usage"] = usage
	}
	b, _ := json.Marshal(obj)
	_, _ = st.w.Write([]byte("data: " + string(b) + "\n\n"))
	st.flusher.Flush()
}

func (st *streamState) content(delta map[string]any) {
	if !st.sentRole {
		st.sentRole = true
		delta["role"] = "assistant"
	}
	st.chunk(delta, nil, nil)
}

// visibleTraeText 过滤上游把内部 reasoning/tool_calls 包成 JSON 后塞进 response 的文本。
func visibleTraeText(text string) string {
	s := strings.TrimSpace(text)
	if s == "" || !strings.HasPrefix(s, "{") {
		return text
	}
	var m map[string]any
	if json.Unmarshal([]byte(s), &m) != nil {
		return text
	}
	_, hasReason := m["reasoning_content"]
	_, hasToolCalls := m["tool_calls"]
	c, hasContent := m["content"].(string)
	if !hasReason && !hasToolCalls {
		if hasContent && len(m) == 1 {
			return c
		}
		return text
	}
	if hasContent {
		return c
	}
	if r, ok := m["response"].(string); ok && r != text {
		return r
	}
	return ""
}

func (s *Server) relayStream(w http.ResponseWriter, resp *http.Response, model string, acct *Account) bool {
	defer resp.Body.Close()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Trae-Account", acct.UID)
	w.WriteHeader(200)
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, 500, "streaming_unsupported", "客户端不支持流式响应")
		return false
	}
	succeeded := true
	st := newStreamState(w, model)
	st.flusher = flusher
	st.sentRole = false

	emit := func(evName string, data []byte) bool {
		var ev outputEvent
		_ = json.Unmarshal(data, &ev)
		// 有些帧只带 code/message，按上游错误处理。
		if len(ev.Code) > 0 {
			var codeNum int
			if json.Unmarshal(ev.Code, &codeNum) == nil && codeNum != 0 {
				b, _ := json.Marshal(map[string]any{"error": map[string]any{"message": firstNonEmpty(ev.Message, fmt.Sprintf("Trae 业务错误 %d", codeNum)), "type": "upstream_error", "code": codeNum}})
				_, _ = w.Write([]byte("data: " + string(b) + "\n\n"))
				flusher.Flush()
				succeeded = false
				return true
			}
		}
		if ev.ReasoningContent != "" {
			st.content(map[string]any{"reasoning_content": ev.ReasoningContent})
		}
		text := visibleTraeText(firstNonEmpty(ev.Response, ev.Content, ev.Text))
		if text != "" {
			st.content(map[string]any{"content": text})
		}
		calls := ev.ToolCalls
		if len(calls) == 0 && ev.FunctionCall != nil {
			calls = []toolCallDelta{*ev.FunctionCall}
		}
		for i, tc := range calls {
			idx := tc.Index
			if idx == 0 && i > 0 {
				idx = i
			}
			fnName, fnArgs := toolCallParts(tc)
			if fnName == "" && fnArgs == "" {
				continue
			}
			entry := map[string]any{"index": idx, "function": map[string]any{"name": fnName, "arguments": fnArgs}}
			if !st.toolCalls[idx] {
				st.toolCalls[idx] = true
				entry["id"] = firstNonEmpty(tc.ID, fmt.Sprintf("call_%d_%d", idx, st.created))
				entry["type"] = firstNonEmpty(tc.Type, "function")
			}
			st.content(map[string]any{"tool_calls": []any{entry}})
			st.finish = "tool_calls"
		}
		if ev.FinishReason != "" {
			st.finish = ev.FinishReason
		}
		switch evName {
		case "metadata":
			// 模型回显可能在这里，忽略即可。
		case "token_usage":
			var u map[string]any
			if json.Unmarshal(data, &u) == nil {
				st.usage = u
			}
		case "done":
			return true
		}
		return false
	}

	reader := bufio.NewReaderSize(resp.Body, 64*1024)
	var eventName string
	var dataBuf strings.Builder
	finished := false
	for !finished {
		line, err := reader.ReadString('\n')
		if line != "" {
			line = strings.TrimRight(line, "\r\n")
			switch {
			case line == "":
				if dataBuf.Len() > 0 {
					data := []byte(strings.TrimSpace(dataBuf.String()))
					dataBuf.Reset()
					if emit(eventName, data) {
						finished = true
					}
				}
				eventName = ""
			case strings.HasPrefix(line, "event:"):
				eventName = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
			case strings.HasPrefix(line, "data:"):
				if dataBuf.Len() > 0 {
					dataBuf.WriteByte('\n')
				}
				dataBuf.WriteString(strings.TrimSpace(strings.TrimPrefix(line, "data:")))
			}
		}
		if err != nil {
			if dataBuf.Len() > 0 {
				_ = emit(eventName, []byte(strings.TrimSpace(dataBuf.String())))
			}
			break
		}
	}
	if st.finish == "" {
		if len(st.toolCalls) > 0 {
			st.finish = "tool_calls"
		} else {
			st.finish = "stop"
		}
	}
	st.chunk(map[string]any{}, st.finish, st.usage)
	_, _ = w.Write([]byte("data: [DONE]\n\n"))
	flusher.Flush()
	return succeeded
}

func (s *Server) aggregate(w http.ResponseWriter, resp *http.Response, model string) bool {
	defer resp.Body.Close()
	var content, reasoning strings.Builder
	finish := "stop"
	toolCalls := map[int]map[string]any{}
	var usage map[string]any
	errCode := 0
	errMsg := ""
	reader := bufio.NewReaderSize(resp.Body, 64*1024)
	var eventName string
	var dataBuf strings.Builder
	process := func(data []byte) bool {
		var ev outputEvent
		if json.Unmarshal(data, &ev) != nil {
			return eventName == "done"
		}
		if len(ev.Code) > 0 {
			var n int
			if json.Unmarshal(ev.Code, &n) == nil && n != 0 {
				errCode = n
				errMsg = firstNonEmpty(ev.Message, fmt.Sprintf("Trae 业务错误 %d", n))
				return true
			}
		}
		if ev.ReasoningContent != "" {
			reasoning.WriteString(ev.ReasoningContent)
		}
		content.WriteString(visibleTraeText(firstNonEmpty(ev.Response, ev.Content, ev.Text)))
		calls := ev.ToolCalls
		if len(calls) == 0 && ev.FunctionCall != nil {
			calls = []toolCallDelta{*ev.FunctionCall}
		}
		for i, tc := range calls {
			idx := tc.Index
			if idx == 0 && i > 0 {
				idx = i
			}
			fnName, fnArgs := toolCallParts(tc)
			if fnName == "" && fnArgs == "" {
				continue
			}
			entry, ok := toolCalls[idx]
			if !ok {
				entry = map[string]any{"id": firstNonEmpty(tc.ID, fmt.Sprintf("call_%d_%d", idx, time.Now().Unix())), "type": firstNonEmpty(tc.Type, "function"), "function": map[string]any{"name": "", "arguments": ""}}
				toolCalls[idx] = entry
			}
			f := entry["function"].(map[string]any)
			f["name"] = str(f["name"]) + fnName
			f["arguments"] = str(f["arguments"]) + fnArgs
			finish = "tool_calls"
		}
		if ev.FinishReason != "" {
			finish = ev.FinishReason
		}
		if eventName == "token_usage" {
			_ = json.Unmarshal(data, &usage)
		}
		if eventName == "done" {
			return true
		}
		if eventName == "error" {
			if errCode == 0 {
				errCode = -1
			}
			if errMsg == "" {
				errMsg = firstNonEmpty(ev.Message, "Trae 上游返回错误")
			}
			return true
		}
		return false
	}
	finished := false
	for {
		line, err := reader.ReadString('\n')
		if line != "" {
			line = strings.TrimRight(line, "\r\n")
			switch {
			case line == "":
				if dataBuf.Len() > 0 {
					finished = process([]byte(strings.TrimSpace(dataBuf.String())))
					dataBuf.Reset()
				} else if eventName == "done" {
					finished = true
				}
				eventName = ""
			case strings.HasPrefix(line, "event:"):
				eventName = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
			case strings.HasPrefix(line, "data:"):
				if dataBuf.Len() > 0 {
					dataBuf.WriteByte('\n')
				}
				dataBuf.WriteString(strings.TrimSpace(strings.TrimPrefix(line, "data:")))
			}
		}
		if finished {
			break
		}
		if err != nil {
			if dataBuf.Len() > 0 {
				process([]byte(strings.TrimSpace(dataBuf.String())))
			}
			break
		}
	}
	if errCode != 0 {
		status := http.StatusBadRequest
		switch errCode {
		case 4011:
			status = http.StatusTooManyRequests
		case 4008, 1005:
			status = http.StatusPaymentRequired
		}
		if errMsg == "" {
			errMsg = "Trae 上游拒绝请求"
		}
		writeError(w, status, "upstream_error", fmt.Sprintf("%s (Trae code %d)", errMsg, errCode))
		return false
	}
	message := map[string]any{"role": "assistant", "content": content.String()}
	if reasoning.Len() > 0 {
		message["reasoning_content"] = reasoning.String()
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
		"id":      "chatcmpl-" + randomID(),
		"object":  "chat.completion",
		"created": time.Now().Unix(),
		"model":   model,
		"choices": []any{map[string]any{"index": 0, "message": message, "finish_reason": finish}},
		"usage":   usage,
	})
	return true
}

func str(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, typ, msg string) {
	writeJSON(w, status, map[string]any{"error": map[string]any{"message": msg, "type": typ}})
}
