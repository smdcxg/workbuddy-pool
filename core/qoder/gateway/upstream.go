package gateway

import (
	"bufio"
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// 国际版推理主机候选（官方客户端同款顺序：api3 主选，api2/api1 故障切换。
// 签名只覆盖 path，换主机不影响签名有效性）。
var gatewayCandidates = []string{
	"https://api3.qoder.sh",
	"https://api2.qoder.sh",
	"https://api1.qoder.sh",
}

// 国内版推理主机候选：官方客户端按 region/endpoints 选 api5（首选），api6 兜底，
// gateway.qoder.com.cn 承载同族 /algo 接口。
var gatewayCNCandidates = []string{
	"https://api5.qoder.com.cn",
	"https://api6.qoder.com.cn",
	"https://gateway.qoder.com.cn",
}

func gatewayCandidatesFor(region string) []string {
	if strings.EqualFold(strings.TrimSpace(region), "cn") {
		return gatewayCNCandidates
	}
	return gatewayCandidates
}

// EnvelopeError 上游把错误藏在 HTTP 200 的 SSE 信封里（statusCodeValue != 200）。
type EnvelopeError struct {
	Status int
	Body   string
}

func (e *EnvelopeError) Error() string {
	return fmt.Sprintf("上游信封错误 status=%d body=%s", e.Status, e.Body)
}

// UpstreamError 上游 HTTP 错误（已读响应体）。
type UpstreamError struct {
	Status int
	Body   string
}

func (e *UpstreamError) Error() string {
	return fmt.Sprintf("上游 HTTP %d: %s", e.Status, e.Body)
}

// ErrBodyTooLarge 编码后的请求体超出出站上限（本地直接 413，不发请求）。
var ErrBodyTooLarge = errors.New("编码后请求体超过 29MB 上限")

// sessionDead 判定上游是否会话失效（TOKEN_EXPIRE / 12153）。
func sessionDead(detail string) bool {
	d := strings.ToUpper(detail)
	return strings.Contains(d, "TOKEN_EXPIRE") || strings.Contains(d, "12153")
}

// queueWaitSeconds 解析上游排队信号（10605 / isQueued / RESOURCE_LIMIT）。
func queueWaitSeconds(detail string) int {
	for _, key := range []string{`"retryAfterSeconds":`, `"retryAfter":`} {
		if idx := strings.Index(detail, key); idx >= 0 {
			rest := detail[idx+len(key):]
			end := 0
			for end < len(rest) && rest[end] >= '0' && rest[end] <= '9' {
				end++
			}
			if n, err := strconv.Atoi(rest[:end]); err == nil && n > 0 {
				return n
			}
		}
	}
	if strings.Contains(detail, "10605") || strings.Contains(detail, "isQueued") ||
		strings.Contains(detail, "RESOURCE_LIMIT") {
		return 15 // 未给明确等待时长时的保守默认值
	}
	return 0
}

// deriveSessionKey 前缀亲和键：首条 user 消息的 md5（同一会话固定同一账号，
// 命中上游按账号的前缀缓存）。
func deriveSessionKey(messages []map[string]any) string {
	for _, m := range messages {
		role, _ := m["role"].(string)
		if role == "user" {
			text, _ := flattenContentText(m["content"])
			if text != "" {
				h := md5.Sum([]byte(text))
				return hex.EncodeToString(h[:])
			}
		}
	}
	return ""
}

// ---------------------------------------------------------------------------
// 上游调用
// ---------------------------------------------------------------------------

// OpenChatResult 是一次成功的上游开启结果：信封流 + 实际出号 + 会话键。
type OpenChatResult struct {
	Body         io.ReadCloser // 上游 SSE 原始流（HTTP 200）
	Account      *Account
	SessionKey   string
	Conversation string
}

// OpenChat 构建签名请求并打开上游 SSE。账号轮换：429/401/403 冷却换号；
// 瞬时故障同账号重试 2 次并切换主机；上游排队按 retryAfterSeconds 等待后
// 同账号重试（预算内）；全部失败返回最后一个错误。
func (s *Server) OpenChat(ctx context.Context, req *ChatRequest) (*OpenChatResult, error) {
	modelKey := ResolveModelKey(req.Model)
	sessionKey := deriveSessionKey(req.Messages)
	conversation := ""
	if sessionKey != "" {
		conversation = s.affinity.Get(sessionKey)
	}

	const (
		transientRetries = 2   // 同账号瞬时故障快速重试
		queueMaxRounds   = 6   // 排队最多等待轮数
		queueBudgetSecs  = 600 // 排队总预算（秒）
	)
	var tried = map[string]bool{}
	var lastErr error
	queueRounds := 0
	queueStart := time.Now()

attemptsLoop:
	for attempts := 0; attempts < s.Pool.Size()+2; attempts++ {
		acct := s.Pool.Pick(sessionKey, tried)
		if acct == nil {
			break
		}
		tried[acct.UID] = true
		// 以实际账号身份重建请求体（aliyun_user_type 随账号）
		bodyBytes, err := BuildQoderBody(req, acct.UID, acct.Name, acct.UserType, modelKey, conversation)
		if err != nil {
			return nil, err
		}
		encoded := EncodeBody(bodyBytes)
		if len(encoded) > maxUpstreamBodyBytes {
			return nil, ErrBodyTooLarge
		}
		sess := s.cosyFor(acct)
		client, cerr := s.clientFor(acct.Proxy)
		if cerr != nil {
			lastErr = cerr
			continue attemptsLoop
		}

		transient := 0
		hostCandidates := gatewayCandidatesFor(acct.Region)
	hostLoop:
		for hostIdx := 0; hostIdx < len(hostCandidates); {
			rawURL := hostCandidates[hostIdx] + chatPath
			headers := sess.Headers(encoded, rawURL, modelKey, true, "")
			httpReq, err := http.NewRequestWithContext(ctx, "POST", rawURL, strings.NewReader(encoded))
			if err != nil {
				return nil, err
			}
			for k, v := range headers {
				httpReq.Header.Set(k, v)
			}
			resp, err := client.Do(httpReq)
			if err != nil {
				// 传输层故障：同账号重试（不换号），换下一主机
				if transient < transientRetries {
					transient++
					if !sleepCtx(ctx, time.Duration(transient)*time.Second) {
						return nil, ctx.Err()
					}
					hostIdx++
					continue
				}
				lastErr = err
				s.Pool.Cooldown(acct.UID, 15*time.Second)
				continue attemptsLoop
			}
			if resp.StatusCode != 200 {
				detail, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
				resp.Body.Close()
				body := string(detail)
				code := resp.StatusCode
				switch {
				case code == 429 || code == 401 || code == 403:
					// 账号级/凭证级：冷却换号
					if sessionDead(body) {
						s.Pool.Invalidate(acct.UID)
					}
					wait := 10 * time.Minute // 429 退避起点
					if code != 429 {
						wait = 5 * time.Minute
					}
					s.Pool.Cooldown(acct.UID, wait)
					lastErr = &UpstreamError{Status: code, Body: body}
					continue attemptsLoop
				case queueWaitSeconds(body) > 0 && queueRounds < queueMaxRounds:
					// 上游排队：等待后同账号重试
					queueRounds++
					w := queueWaitSeconds(body)
					if int(time.Since(queueStart).Seconds())+w > queueBudgetSecs {
						lastErr = &UpstreamError{Status: code, Body: "上游排队超时: " + body}
						continue attemptsLoop
					}
					if !sleepCtx(ctx, time.Duration(w+1)*time.Second) {
						return nil, ctx.Err()
					}
					continue hostLoop
				case code >= 500 || code == 418:
					// 瞬时上游故障：同账号快速重试
					if transient < transientRetries {
						transient++
						if !sleepCtx(ctx, time.Duration(transient)*time.Second) {
							return nil, ctx.Err()
						}
						continue
					}
					s.Pool.Cooldown(acct.UID, 15*time.Second)
					lastErr = &UpstreamError{Status: code, Body: body}
					continue attemptsLoop
				default:
					// 客户端参数错等确定性错误：快速失败，不换号重试
					lastErr = &UpstreamError{Status: code, Body: body}
					continue attemptsLoop
				}
			}
			// HTTP 200 已建立流，但上游可能把错误藏在信封首帧（418/5xx/403 112
			// 额度耗尽/排队/会话失效）——预读首个有效帧，错误帧按类别处理后再决定
			// 重试/换号；只有确认流健康才交给客户端。
			wrapped, envErr := peekFirstEnvelope(resp.Body)
			if envErr != nil {
				s.logf("envelope uid=%s status=%d body=%s", acct.UID[:8], envErr.Status, truncStr(envErr.Body, 120))
				switch {
				case sessionDead(envErr.Body):
					s.Pool.Invalidate(acct.UID)
					lastErr = envErr
					continue attemptsLoop
				case envErr.Status == 429:
					s.Pool.Cooldown(acct.UID, 10*time.Minute)
					lastErr = envErr
					continue attemptsLoop
				case queueWaitSeconds(envErr.Body) > 0 && queueRounds < queueMaxRounds:
					queueRounds++
					w := queueWaitSeconds(envErr.Body)
					if int(time.Since(queueStart).Seconds())+w > queueBudgetSecs {
						lastErr = &UpstreamError{Status: 403, Body: "上游排队超时: " + envErr.Body}
						continue attemptsLoop
					}
					if !sleepCtx(ctx, time.Duration(w+1)*time.Second) {
						return nil, ctx.Err()
					}
					continue hostLoop
				case envErr.Status >= 500 || envErr.Status == 418:
					if transient < transientRetries {
						transient++
						if !sleepCtx(ctx, time.Duration(transient)*time.Second) {
							return nil, ctx.Err()
						}
						continue
					}
					s.Pool.Cooldown(acct.UID, 15*time.Second)
					lastErr = envErr
					continue attemptsLoop
				case envErr.Status == 403 && strings.Contains(envErr.Body, `"105"`):
					// Login expired：dt- 身份不被推理链路接受 / 会话已死，
					// 短时内不会自愈，长冷却避免每个请求反复浪费尝试
					s.Pool.Cooldown(acct.UID, 6*time.Hour)
					lastErr = envErr
					continue attemptsLoop
				case envErr.Status == 403 && strings.Contains(envErr.Body, `"112"`):
					// 账号额度耗尽（112/pricingUrl）：长冷却换号，重试无效
					s.Pool.Cooldown(acct.UID, 30*time.Minute)
					lastErr = envErr
					continue attemptsLoop
				default:
					s.Pool.Cooldown(acct.UID, 15*time.Second)
					lastErr = envErr
					continue attemptsLoop
				}
			}
			// 成功：绑定会话亲和
			if sessionKey != "" {
				s.affinity.Bind(sessionKey, acct.UID)
				if binder, ok := s.Pool.(interface {
					BindAffinity(string, string)
				}); ok {
					binder.BindAffinity(sessionKey, acct.UID)
				}
			}
			if conversation == "" {
				conversation = newUUID()
			}
			return &OpenChatResult{Body: wrapped, Account: acct, SessionKey: sessionKey, Conversation: conversation}, nil
		}
	}
	if lastErr == nil {
		lastErr = errors.New("号池无可用账号")
	}
	return nil, lastErr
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

// wrappedBody 把预读前缀 + 剩余流组合成一个 ReadCloser，Close 关闭底层连接。
type wrappedBody struct {
	r      io.Reader
	closer io.Closer
}

func (w *wrappedBody) Read(p []byte) (int, error) { return w.r.Read(p) }
func (w *wrappedBody) Close() error               { return w.closer.Close() }

// peekFirstEnvelope 预读上游 SSE 直到首个有效内层帧：
//   - 首个信封帧是错误（statusCodeValue != 200）→ 返回 EnvelopeError（底层流已关闭）
//   - 读到内层 chunk / [DONE] / EOF → 返回包装流（把已消费的前缀拼回去）
func peekFirstEnvelope(rc io.ReadCloser) (io.ReadCloser, *EnvelopeError) {
	br := bufio.NewReaderSize(rc, 64*1024)
	var prefix strings.Builder
	for {
		line, err := br.ReadString('\n')
		prefix.WriteString(line)
		trimmed := strings.TrimSpace(line)
		if trimmed != "" && !strings.HasPrefix(trimmed, ":") {
			data := trimmed
			for strings.HasPrefix(data, "data:") {
				data = strings.TrimSpace(data[5:])
			}
			if data != "" && !strings.HasPrefix(data, ":") {
				var outer map[string]any
				if json.Unmarshal([]byte(data), &outer) == nil {
					status := 0
					switch v := outer["statusCodeValue"].(type) {
					case float64:
						status = int(v)
					case string:
						status, _ = strconv.Atoi(v)
					}
					body, _ := outer["body"].(string)
					if status != 0 && status != 200 {
						rc.Close()
						return nil, &EnvelopeError{Status: status, Body: body}
					}
					if body != "" {
						// 内层 chunk（含 [DONE]）：前缀拼回流交给上层
						return &wrappedBody{
							r:      io.MultiReader(strings.NewReader(prefix.String()), br),
							closer: rc,
						}, nil
					}
				}
			}
		}
		if err != nil {
			// EOF 或读错误：把前缀（原样内容）交给上层自然结束
			_ = rc.Close()
			return &wrappedBody{r: strings.NewReader(prefix.String()), closer: rc}, nil
		}
	}
}

var upstreamClient = &http.Client{Timeout: 600 * time.Second, Transport: &http.Transport{
	MaxIdleConns:          32,
	IdleConnTimeout:       90 * time.Second,
	ResponseHeaderTimeout: 300 * time.Second,
}}

// ---------------------------------------------------------------------------
// SSE 信封解包
// ---------------------------------------------------------------------------

// EnvelopeIter 把上游信封流解包成内层 OpenAI chunk 的 JSON 字符串。
type EnvelopeIter struct {
	scanner *bufio.Scanner
	holder  map[string]any
	done    bool
	debug   bool
}

// NewEnvelopeIter 创建信封迭代器。holder 可传 nil；否则回填 usage。
// 设置环境变量 GATEWAY_DEBUG_SSE=1 时把原始帧打到 stderr（排查用）。
func NewEnvelopeIter(r io.Reader, holder map[string]any) *EnvelopeIter {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	return &EnvelopeIter{scanner: sc, holder: holder, debug: debugSSE}
}

var debugSSE = os.Getenv("GATEWAY_DEBUG_SSE") == "1"

// Next 返回下一个内层 chunk JSON；done=true 表示流正常结束。
func (it *EnvelopeIter) Next() (chunk string, done bool, err error) {
	for it.scanner.Scan() {
		line := strings.TrimSpace(it.scanner.Text())
		if it.debug && line != "" {
			fmt.Fprintf(os.Stderr, "[sse] %s\n", truncStr(line, 500))
		}
		if line == "" || strings.HasPrefix(line, ":") {
			continue
		}
		data := line
		for strings.HasPrefix(data, "data:") {
			data = strings.TrimSpace(data[5:])
		}
		if data == "" || strings.HasPrefix(data, ":") {
			continue
		}
		var outer map[string]any
		if err := json.Unmarshal([]byte(data), &outer); err != nil {
			continue
		}
		status := 0
		switch v := outer["statusCodeValue"].(type) {
		case float64:
			status = int(v)
		case string:
			status, _ = strconv.Atoi(v)
		}
		body, _ := outer["body"].(string)
		if status != 0 && status != 200 {
			return "", false, &EnvelopeError{Status: status, Body: body}
		}
		if body == "" {
			continue
		}
		if body == "[DONE]" {
			it.done = true
			return "", true, nil
		}
		var inner map[string]any
		if err := json.Unmarshal([]byte(body), &inner); err != nil {
			continue
		}
		if it.holder != nil {
			if usage, ok := inner["usage"].(map[string]any); ok && usage != nil {
				if _, exists := it.holder["usage"]; !exists {
					it.holder["usage"] = usage
				}
			}
		}
		cleaned := cleanChunk(body)
		if cleaned == "" {
			continue
		}
		return cleaned, false, nil
	}
	if err := it.scanner.Err(); err != nil {
		return "", false, err
	}
	return "", true, nil // 流结束（无 [DONE] 也算正常结束）
}

var noiseKeys = []string{"extra_fields", "refusal", "reasoning_content"}

// cleanChunk 丢弃网关补齐的空噪音字段（与源项目同规则集）。
func cleanChunk(raw string) string {
	var obj map[string]any
	if err := json.Unmarshal([]byte(raw), &obj); err != nil {
		return raw
	}
	changed := false
	choices, ok := obj["choices"].([]any)
	if !ok {
		return raw
	}
	for _, c := range choices {
		cd, ok := c.(map[string]any)
		if !ok {
			continue
		}
		delta, ok := cd["delta"].(map[string]any)
		if !ok {
			continue
		}
		if fc, ok := delta["function_call"]; ok {
			empty := false
			if fcd, ok2 := fc.(map[string]any); ok2 {
				nm, _ := fcd["name"].(string)
				empty = nm == ""
			} else {
				empty = true
			}
			if empty {
				delete(delta, "function_call")
				changed = true
			}
		}
		if tcs, ok := delta["tool_calls"].([]any); ok && len(tcs) == 0 {
			delete(delta, "tool_calls")
			changed = true
		}
		for _, k := range noiseKeys {
			if v, ok := delta[k]; ok {
				if s, ok2 := v.(string); ok2 && s == "" {
					delete(delta, k)
					changed = true
				} else if v == nil {
					delete(delta, k)
					changed = true
				}
			}
		}
		if len(delta) == 0 && cd["finish_reason"] == nil {
			return ""
		}
	}
	if !changed {
		return raw
	}
	b, _ := json.Marshal(obj)
	return string(b)
}

// ---------------------------------------------------------------------------
// 会话亲和
// ---------------------------------------------------------------------------

type affinityTable struct {
	mu sync.Mutex
	m  map[string]string
}

func newAffinityTable() *affinityTable { return &affinityTable{m: map[string]string{}} }

func (a *affinityTable) Bind(key, uid string) {
	a.mu.Lock()
	a.m[key] = uid
	a.mu.Unlock()
}

func (a *affinityTable) Get(key string) string {
	if key == "" {
		return ""
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.m[key]
}

func (a *affinityTable) Unbind(key string) {
	a.mu.Lock()
	delete(a.m, key)
	a.mu.Unlock()
}

// PingFrame 是上游首字延迟期间的 SSE 心跳注释帧。
var PingFrame = []byte(": ping\n\n")
