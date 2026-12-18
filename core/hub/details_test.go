package hub

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestPrepareRequestDetailSmallKeptVerbatim(t *testing.T) {
	body := []byte(`{"model":"m","messages":[{"role":"user","content":"hi"}]}`)
	text, size, trunc := prepareRequestDetail(body)
	if text != string(body) || size != len(body) || trunc {
		t.Fatalf("小请求应原样保存: size=%d trunc=%v text=%q", size, trunc, text)
	}
}

func TestPrepareRequestDetailTrimsLongContext(t *testing.T) {
	big := strings.Repeat("汉", 30000) // 约 90KB 单条消息
	msgs := []map[string]any{
		{"role": "system", "content": "sys" + strings.Repeat("字", 9000)},
		{"role": "user", "content": big},
		{"role": "assistant", "content": "ok"},
		{"role": "user", "content": strings.Repeat("x", 120000)},
	}
	for i := 0; i < 40; i++ { // 再多塞一些历史消息，保证原始体积明显超过上限
		msgs = append([]map[string]any{{"role": "user", "content": strings.Repeat("史", 2000)}}, msgs...)
	}
	body, err := json.Marshal(map[string]any{"model": "m", "messages": msgs, "stream": true})
	if err != nil {
		t.Fatal(err)
	}
	if len(body) <= detailReqSoft {
		t.Fatalf("测试体量不够大: %d", len(body))
	}
	text, size, trunc := prepareRequestDetail(body)
	if !trunc || size != len(body) {
		t.Fatalf("应标记截断并保留原始大小: size=%d want=%d trunc=%v", size, len(body), trunc)
	}
	if len(text) > detailReqHard {
		t.Fatalf("裁剪后仍超上限: %d > %d", len(text), detailReqHard)
	}
	var obj struct {
		Model    string           `json:"model"`
		Stream   bool             `json:"stream"`
		Messages []map[string]any `json:"messages"`
	}
	if err := json.Unmarshal([]byte(text), &obj); err != nil {
		t.Fatalf("裁剪后应仍是合法 JSON: %v", err)
	}
	if obj.Model != "m" || !obj.Stream || len(obj.Messages) != len(msgs) {
		t.Fatalf("裁剪不应破坏结构: model=%q stream=%v msgs=%d/%d", obj.Model, obj.Stream, len(obj.Messages), len(msgs))
	}
	last := obj.Messages[len(obj.Messages)-1]["content"].(string)
	if len([]rune(last)) < 250 || !strings.Contains(last, "已截断") {
		t.Fatalf("超长消息应被裁剪并附注: %q", last[:min(len(last), 80)])
	}
}

func TestAssembleSSEAndBuildRespDetail(t *testing.T) {
	raw := []byte(strings.Join([]string{
		`data: {"model":"deepseek-v4.1-flash","choices":[{"delta":{"role":"assistant","content":"","reasoning_content":"","function_call":{"name":"","arguments":""},"tool_calls":[]}}]}`,
		`data: {"model":"deepseek-v4.1-flash","choices":[{"delta":{"role":"assistant","reasoning_content":"先想"}}]}`,
		`data: {"choices":[{"delta":{"reasoning_content":"一想"}}]}`,
		`data: {"choices":[{"delta":{"content":"你好"}}]}`,
		`data: {"choices":[{"delta":{"content":"，世界"}}]}`,
		`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_1","function":{"name":"get_","arguments":"{\"a\":"}}]}}]}`,
		`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"name":"weather","arguments":"1}"}}]}}]}`,
		`data: {"choices":[{"delta":{},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":10,"completion_tokens":5,"total_tokens":15}}`,
		`data: [DONE]`,
		``,
	}, "\n"))
	text, size, trunc, kind := buildRespDetail(true, 200, "text/event-stream; charset=utf-8", raw)
	if kind != "stream" || size != len(raw) || trunc {
		t.Fatalf("kind=%q size=%d trunc=%v", kind, size, trunc)
	}
	var res sseResult
	if err := json.Unmarshal([]byte(text), &res); err != nil {
		t.Fatalf("摘要不是合法 JSON: %v (%s)", err, text)
	}
	if res.Model != "deepseek-v4.1-flash" || res.Content != "你好，世界" || res.Reasoning != "先想一想" {
		t.Fatalf("内容拼接不对: %+v", res)
	}
	if res.FinishReason != "tool_calls" || res.Chunks != 8 {
		t.Fatalf("finish/chunks 不对: %+v", res)
	}
	if len(res.ToolCalls) != 1 || res.ToolCalls[0].Name != "get_weather" || res.ToolCalls[0].Arguments != `{"a":1}` || res.ToolCalls[0].ID != "call_1" {
		t.Fatalf("工具调用拼接不对: %+v", res.ToolCalls)
	}
	if !strings.Contains(string(res.Usage), `"total_tokens":15`) {
		t.Fatalf("usage 未保留: %s", res.Usage)
	}
}

func TestBuildRespDetailErrorAndJSON(t *testing.T) {
	errBody := []byte(`{"error":{"code":"no_account_available","message":"号池里没有可用账号（全部停用/冷却/失效），请检查 WorkBuddy 页","type":"upstream_error"}}`)
	text, size, trunc, kind := buildRespDetail(true, 503, "application/json", errBody)
	if kind != "error" || trunc || size != len(errBody) || text != string(errBody) {
		t.Fatalf("错误体保存不对: kind=%q trunc=%v text=%q", kind, trunc, text)
	}
	if got := extractErrMsg(errBody); got != "号池里没有可用账号（全部停用/冷却/失效），请检查 WorkBuddy 页" {
		t.Fatalf("extractErrMsg=%q", got)
	}
	if got := extractErrMsg([]byte(`{"message":"limit exceeded"}`)); got != "limit exceeded" {
		t.Fatalf("顶层 message 未识别: %q", got)
	}
	if got := extractErrMsg([]byte("not json")); got != "" {
		t.Fatalf("非 JSON 应返回空: %q", got)
	}

	okBody := []byte(`{"id":"x","choices":[{"message":{"role":"assistant","content":"hi"}}],"usage":{"total_tokens":3}}`)
	text, _, trunc, kind = buildRespDetail(false, 200, "application/json", okBody)
	if kind != "json" || trunc || text != string(okBody) {
		t.Fatalf("非流式 JSON 应原样保存: kind=%q trunc=%v text=%q", kind, trunc, text)
	}
	if _, _, _, kind := buildRespDetail(true, 200, "application/json", nil); kind != "" {
		t.Fatalf("空响应 kind 应为空: %q", kind)
	}
}

func TestClipHeadTailKeepsValidUTF8(t *testing.T) {
	s := strings.Repeat("中", 5000)
	got, cut := clipHeadTail(s, 1000)
	if !cut || !utf8.ValidString(got) || !strings.Contains(got, "中间省略") {
		t.Fatalf("截断结果无效: cut=%v valid=%v", cut, utf8.ValidString(got))
	}
	if len(got) > 1200 {
		t.Fatalf("截断后过长: %d", len(got))
	}
	if same, cut := clipHeadTail("short", 1000); cut || same != "short" {
		t.Fatal("短文本不应截断")
	}
}

func TestHubRequestDetailRoundTrip(t *testing.T) {
	dir := t.TempDir()
	h := &Hub{st: testStore(t, dir)}
	h.addRecord(ChatRecord{
		At: "12-18 14:00:00", Model: "m", Platform: "workbuddy", Status: 503, Stream: true,
		Err:      "workbuddy HTTP 503: 冷却",
		ReqText:  `{"model":"m"}`, ReqSize: 2048, ReqTrunc: true,
		RespText: `{"error":{"message":"冷却"}}`, RespSize: 28, RespKind: "error",
	}, time.Now())
	list := h.RecentRequests()
	if len(list) != 1 || list[0].ID == 0 || list[0].ReqText != "" {
		t.Fatalf("列表不应带正文但要有 ID: %+v", list)
	}
	d, err := h.RequestDetail(list[0].ID)
	if err != nil || d == nil {
		t.Fatalf("RequestDetail: %v %v", d, err)
	}
	if d.ID != list[0].ID || d.ReqText != `{"model":"m"}` || !d.ReqTrunc || d.ReqSize != 2048 ||
		d.RespText != `{"error":{"message":"冷却"}}` || d.RespKind != "error" || d.Err != "workbuddy HTTP 503: 冷却" {
		t.Fatalf("详情不一致: %+v", d)
	}
	if d, err := h.RequestDetail(999999); err != nil || d != nil {
		t.Fatalf("不存在的 ID 应返回空: %+v %v", d, err)
	}
	if d, err := h.RequestDetail(0); err != nil || d != nil {
		t.Fatalf("非法 ID 应返回空: %+v %v", d, err)
	}

	// 详情发给前端时字段应平铺（含日志字段与正文）且列表记录不泄露正文。
	det, err := h.RequestDetail(list[0].ID)
	if err != nil || det == nil {
		t.Fatalf("RequestDetail: %v %v", det, err)
	}
	raw, err := json.Marshal(det)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("详情不是合法 JSON: %v", err)
	}
	for _, k := range []string{"id", "at", "model", "platform", "status", "stream", "error", "reqText", "reqSize", "reqTrunc", "respText", "respSize", "respKind"} {
		if _, ok := m[k]; !ok {
			t.Fatalf("详情 JSON 缺少字段 %s: %s", k, raw)
		}
	}
	lraw, _ := json.Marshal(list)
	if strings.Contains(string(lraw), "reqText") || strings.Contains(string(lraw), `{"model":"m"}`) {
		t.Fatalf("列表记录不应包含正文: %s", lraw)
	}
}
