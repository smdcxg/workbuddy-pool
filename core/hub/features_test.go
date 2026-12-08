package hub

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"workbuddy-pool/core/qoder"
)

func TestAliasFixedPlatformRouting(t *testing.T) {
	dir := t.TempDir()
	st := testStore(t, dir)
	qd, err := qoder.NewManager(dir, nil, st)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	h := NewHub(dir, st, nil, qd, nil, nil)
	if err := h.SetAliases([]ModelAlias{{ID: "fixed", Platform: "qoder", Qoder: "qmodel", WorkBuddy: "wmodel"}}); err != nil {
		t.Fatalf("SetAliases: %v", err)
	}
	h.active = "abcdef123456" // 置顶 WorkBuddy，但别名固定 Qoder
	p, native, err := h.resolveModel("fixed")
	if err != nil || p != "qoder" || native != "qmodel" {
		t.Fatalf("固定平台路由：got (%s,%s,%v)", p, native, err)
	}

	// 固定平台但该平台没配原生模型：报错，不静默换平台。
	if err := h.SetAliases([]ModelAlias{{ID: "broken", Platform: "trae", WorkBuddy: "wmodel"}}); err != nil {
		t.Fatalf("SetAliases: %v", err)
	}
	if _, _, err := h.resolveModel("broken"); err == nil {
		t.Fatal("固定平台缺少原生模型应报错")
	}

	// 非法平台值归一为空（跟随置顶）。
	if err := h.SetAliases([]ModelAlias{{ID: "bad", Platform: "NOPE", WorkBuddy: "wmodel"}}); err != nil {
		t.Fatalf("SetAliases: %v", err)
	}
	if got := h.Aliases()[0].Platform; got != "" {
		t.Fatalf("非法平台应归一为空，got %q", got)
	}
}

func TestRequireKeyLoopbackAuth(t *testing.T) {
	dir := t.TempDir()
	st := testStore(t, dir)
	qd, err := qoder.NewManager(dir, nil, st)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	h := NewHub(dir, st, nil, qd, nil, nil)
	token, err := h.SetRequireKeyLoopback(true)
	if err != nil || token == "" {
		t.Fatalf("SetRequireKeyLoopback: token=%q err=%v", token, err)
	}
	called := 0
	mw := h.authMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called++ }))

	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	req.RemoteAddr = "127.0.0.1:12345"
	rec := httptest.NewRecorder()
	mw.ServeHTTP(rec, req)
	if rec.Code != 401 || called != 0 {
		t.Fatalf("回环无 Key 应 401，got code=%d called=%d", rec.Code, called)
	}

	req2 := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	req2.RemoteAddr = "127.0.0.1:12345"
	req2.Header.Set("Authorization", "Bearer "+token)
	rec2 := httptest.NewRecorder()
	mw.ServeHTTP(rec2, req2)
	if rec2.Code != 200 || called != 1 {
		t.Fatalf("回环带 Key 应放行，got code=%d called=%d", rec2.Code, called)
	}

	// /healthz 始终公开。
	req3 := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	req3.RemoteAddr = "127.0.0.1:1"
	rec3 := httptest.NewRecorder()
	mw.ServeHTTP(rec3, req3)
	if rec3.Code != 200 || called != 2 {
		t.Fatalf("healthz 应公开，got code=%d called=%d", rec3.Code, called)
	}

	// 关闭后回环恢复免 Key。
	if _, err := h.SetRequireKeyLoopback(false); err != nil {
		t.Fatalf("disable: %v", err)
	}
	req4 := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	req4.RemoteAddr = "127.0.0.1:9999"
	rec4 := httptest.NewRecorder()
	mw.ServeHTTP(rec4, req4)
	if rec4.Code != 200 || called != 3 {
		t.Fatalf("关闭后回环应免 Key，got code=%d called=%d", rec4.Code, called)
	}
}

func TestUsageTapParsesStreamAndJSON(t *testing.T) {
	tap := newUsageTap(true)
	tap.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"x\"}}]}\n\n"))
	tap.Write([]byte("data: {\"choices\":[],\"usage\":{\"prompt_tokens\":12,\"completion_tokens\":34,\"total_tokens\":46}}\n\ndata: [DONE]\n\n"))
	u := tap.Usage()
	if u.Prompt != 12 || u.Completion != 34 || u.Total != 46 {
		t.Fatalf("stream usage: %+v", u)
	}

	tap2 := newUsageTap(false)
	tap2.Write([]byte(`{"id":"x","usage":{"prompt_tokens":5,"completion_tokens":7}}`))
	u2 := tap2.Usage()
	if u2.Prompt != 5 || u2.Completion != 7 || u2.Total != 12 {
		t.Fatalf("json usage: %+v", u2)
	}

	// 尾部窗口：超过上限后只保留最后一段，之前的内容丢掉。
	tap3 := newUsageTap(true)
	tap3.Write([]byte(strings.Repeat("a", 300<<10)))
	tap3.Write([]byte(`{"usage":{"prompt_tokens":1,"completion_tokens":2,"total_tokens":3}}`))
	if u3 := tap3.Usage(); u3.Total != 3 {
		t.Fatalf("tail usage: %+v", u3)
	}
}

func TestPriceForMatchesCaseInsensitive(t *testing.T) {
	prices := map[string]ModelPrice{"GLM-5.4": {In: 2, Out: 8}}
	got := priceFor(prices, "glm-5.4", 1_000_000, 500_000)
	if got != 2+4 {
		t.Fatalf("priceFor = %v, want 6", got)
	}
	if priceFor(nil, "glm-5.4", 1000, 1000) != 0 {
		t.Fatal("无单价时应为 0")
	}
}

func TestUsageStoreAggregatesAndPersists(t *testing.T) {
	dir := t.TempDir()
	u := newUsageStore(dir, testStore(t, dir))
	now := time.Now()
	u.Add("qoder", "glm-5.4", tokenUsage{Prompt: 10, Completion: 5, Total: 15}, now)
	u.Add("qoder", "glm-5.4", tokenUsage{Prompt: 20, Completion: 5, Total: 25}, now)
	u.Add("workbuddy", "glm-5.4", tokenUsage{Prompt: 100, Completion: 50, Total: 150}, now)

	v := u.View(map[string]ModelPrice{"glm-5.4": {In: 1, Out: 2}}, 7)
	if len(v) != 1 {
		t.Fatalf("days=%d, want 1", len(v))
	}
	day := v[0]
	if day.Requests != 3 || day.Total != 190 || len(day.Rows) != 2 {
		t.Fatalf("day=%+v", day)
	}
	if day.Rows[0].Platform != "workbuddy" {
		t.Fatalf("rows 应按 tokens 降序: %+v", day.Rows)
	}
	if day.Cost <= 0 {
		t.Fatalf("cost 应按配置单价计算: %+v", day)
	}

	// 重新加载后数据仍在。
	u2 := newUsageStore(dir, testStore(t, dir))
	v2 := u2.View(nil, 7)
	if len(v2) != 1 || v2[0].Total != 190 || v2[0].Requests != 3 {
		t.Fatalf("reload: %+v", v2)
	}
}

func TestEstimateTokensFallback(t *testing.T) {
	if n := estimateTokensFor("deepseek-v4.1-flash", "你好世界"); n != 2 {
		t.Fatalf("deepseek CJK estimate = %d, want 2", n)
	}
	if n := estimateTokensFor("glm-5.4", "你好世界"); n != 2 {
		t.Fatalf("glm CJK estimate = %d, want 2", n)
	}
	if n := estimateTokensFor("qwen3-max", "1234567890"); n != 10 {
		t.Fatalf("qwen digit estimate = %d, want 10", n)
	}
	if n := estimateTokensFor("unknown-model", "hello world"); n != 2 {
		t.Fatalf("ASCII estimate = %d, want 2", n)
	}
	han100 := strings.Repeat("汉", 100)
	if n := estimateTokensFor("deepseek-chat", han100); n != 56 {
		t.Fatalf("deepseek 100 Han = %d, want 56", n)
	}
	if n := estimateTokensFor("glm-4", han100); n != 62 {
		t.Fatalf("glm 100 Han = %d, want 62", n)
	}
	msgs := json.RawMessage(`[{"role":"user","content":"你好，帮我写个函数"},{"role":"assistant","content":[{"type":"text","text":"好的"}]}]`)
	if n := estimatePromptTokens(msgs, "glm-5.4"); n <= 0 {
		t.Fatalf("prompt estimate = %d", n)
	}
	stream := []byte("data: {\"choices\":[{\"delta\":{\"content\":\"你好\"}}]}\n\ndata: {\"choices\":[{\"delta\":{\"content\":\"世界\"}}]}\n\ndata: [DONE]\n\n")
	if text := extractCompletionText(true, stream); text != "你好世界" {
		t.Fatalf("stream text = %q", text)
	}
	plain := []byte(`{"choices":[{"message":{"content":"hello"}}]}`)
	if text := extractCompletionText(false, plain); text != "hello" {
		t.Fatalf("json text = %q", text)
	}
}

func TestUsageStoreKeepsEstimatedFlag(t *testing.T) {
	dir := t.TempDir()
	u := newUsageStore(dir, testStore(t, dir))
	u.Add("workbuddy", "glm-5.4", tokenUsage{Prompt: 10, Completion: 5, Total: 15, Est: true}, time.Now())
	v := u.View(nil, 7)
	if len(v) != 1 || !v[0].Estimated || !v[0].Rows[0].Estimated {
		t.Fatalf("estimated flag not preserved: %+v", v)
	}
}
