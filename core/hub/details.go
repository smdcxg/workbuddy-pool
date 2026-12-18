package hub

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"
)

// 请求/响应正文的保存上限：请求列表最多保留 recordsMax 条，正文按上限裁剪后
// 与日志同行存放，避免长上下文请求把 pool.db 撑爆。
const (
	detailReqSoft  = 96 << 10  // 请求正文不超过该值原样保存
	detailReqHard  = 160 << 10 // 裁剪后的请求正文目标上限
	detailRespCap  = 160 << 10 // 聚合响应 / 流式摘要的上限
	detailErrCap   = 32 << 10  // 错误响应体上限
	detailMsgRunes = 4000      // 裁剪请求时单个字符串最多保留的字符数
	detailResRunes = 64000     // 单次回复正文最多保留的字符数
	detailToolRune = 8000      // 单个工具调用参数最多保留的字符数
	detailErrRunes = 200       // 列表失败摘要最多保留的字符数
)

// clipRunes 按字符（rune）截断超长字符串并附注原文长度。
func clipRunes(s string, max int) (string, bool) {
	if max <= 0 || utf8.RuneCountInString(s) <= max {
		return s, false
	}
	r := []rune(s)
	return string(r[:max]) + fmt.Sprintf("…〔已截断，原 %d 字〕", len(r)), true
}

// clipHeadBytes 取前缀 n 字节，并退到合法 UTF-8 边界。
func clipHeadBytes(s string, n int) string {
	if n >= len(s) {
		return s
	}
	for n > 0 && n < len(s) && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

// clipHeadTail 保留首尾、省略中间，用于兜底保存超大文本。
func clipHeadTail(s string, max int) (string, bool) {
	if max <= 0 || len(s) <= max {
		return s, false
	}
	head := clipHeadBytes(s, max*2/3)
	tailMax := max - len(head)
	i := len(s) - tailMax
	if i < 0 {
		i = 0
	}
	for i < len(s) && !utf8.RuneStart(s[i]) {
		i++
	}
	tail := s[i:]
	return head + fmt.Sprintf("\n…〔中间省略 %d 字节〕\n", len(s)-len(head)-len(tail)) + tail, true
}

// trimJSONStrings 递归裁剪 JSON 值里超长的字符串，保持结构不变。
func trimJSONStrings(v any, maxRunes int) {
	switch x := v.(type) {
	case []any:
		for i, e := range x {
			if s, ok := e.(string); ok {
				x[i], _ = clipRunes(s, maxRunes)
			} else {
				trimJSONStrings(e, maxRunes)
			}
		}
	case map[string]any:
		for k, e := range x {
			if s, ok := e.(string); ok {
				x[k], _ = clipRunes(s, maxRunes)
			} else {
				trimJSONStrings(e, maxRunes)
			}
		}
	}
}

// prepareRequestDetail 生成要落库的请求正文：不超过上限原样保存；超过时按
// 逐档收紧的字符上限裁剪 JSON 里的长字符串（保持结构可读），仍压不进则退回首尾截断。
func prepareRequestDetail(body []byte) (text string, size int, trunc bool) {
	size = len(body)
	if len(body) <= detailReqSoft {
		return string(body), size, false
	}
	var v any
	if err := json.Unmarshal(body, &v); err != nil {
		s, _ := clipHeadTail(string(body), detailReqHard)
		return s, size, true
	}
	for _, lim := range []int{detailMsgRunes, 1500, 600, 250} {
		trimJSONStrings(v, lim)
		b, err := json.Marshal(v)
		if err != nil {
			break
		}
		if len(b) <= detailReqHard {
			return string(b), size, true
		}
	}
	s, _ := clipHeadTail(string(body), detailReqHard)
	return s, size, true
}

type sseToolCall struct {
	ID        string `json:"id,omitempty"`
	Name      string `json:"name,omitempty"`
	Arguments string `json:"arguments,omitempty"`
}

// sseResult 是流式响应的可读摘要。
type sseResult struct {
	Model        string          `json:"model,omitempty"`
	Content      string          `json:"content,omitempty"`
	Reasoning    string          `json:"reasoning_content,omitempty"`
	ToolCalls    []sseToolCall   `json:"tool_calls,omitempty"`
	FinishReason string          `json:"finish_reason,omitempty"`
	Usage        json.RawMessage `json:"usage,omitempty"`
	Error        string          `json:"error,omitempty"`
	Chunks       int             `json:"chunks"`
	Truncated    bool            `json:"truncated,omitempty"`
}

// looksSSE 判断响应体是不是 SSE 分片流（而不是单个 JSON）。
func looksSSE(stream bool, contentType string, raw []byte) bool {
	t := bytes.TrimSpace(raw)
	if len(t) == 0 {
		return false
	}
	if t[0] == '{' || t[0] == '[' {
		return false
	}
	if strings.Contains(strings.ToLower(contentType), "event-stream") {
		return true
	}
	return stream && bytes.HasPrefix(t, []byte("data:"))
}

// assembleSSE 把流式分片拼成一条可读的回复摘要（正文/思考/工具调用/用量/错误帧）。
func assembleSSE(raw []byte) sseResult {
	type toolAcc struct {
		id, name string
		args     strings.Builder
	}
	var (
		res   sseResult
		buf   strings.Builder
		rbuf  strings.Builder
		tools = map[int]*toolAcc{}
		order []int
	)
	acc := func(i int) *toolAcc {
		t, ok := tools[i]
		if !ok {
			t = &toolAcc{}
			tools[i] = t
			order = append(order, i)
		}
		return t
	}
	for _, line := range bytes.Split(raw, []byte("\n")) {
		line = bytes.TrimSpace(line)
		if !bytes.HasPrefix(line, []byte("data:")) {
			continue
		}
		payload := bytes.TrimSpace(bytes.TrimPrefix(line, []byte("data:")))
		if len(payload) == 0 || bytes.Equal(payload, []byte("[DONE]")) {
			continue
		}
		var ch struct {
			Model   string `json:"model"`
			Choices []struct {
				Delta struct {
					Content          string `json:"content"`
					ReasoningContent string `json:"reasoning_content"`
					Reasoning        string `json:"reasoning"`
					ToolCalls        []struct {
						Index    int    `json:"index"`
						ID       string `json:"id"`
						Function struct {
							Name      string `json:"name"`
							Arguments string `json:"arguments"`
						} `json:"function"`
					} `json:"tool_calls"`
					FunctionCall *struct {
						Name      string `json:"name"`
						Arguments string `json:"arguments"`
					} `json:"function_call"`
				} `json:"delta"`
				Message *struct {
					Content          string `json:"content"`
					ReasoningContent string `json:"reasoning_content"`
					ToolCalls        []struct {
						ID       string `json:"id"`
						Function struct {
							Name      string `json:"name"`
							Arguments string `json:"arguments"`
						} `json:"function"`
					} `json:"tool_calls"`
				} `json:"message"`
				FinishReason string `json:"finish_reason"`
			} `json:"choices"`
			Usage json.RawMessage `json:"usage"`
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(payload, &ch) != nil {
			continue
		}
		res.Chunks++
		if ch.Model != "" && res.Model == "" {
			res.Model = ch.Model
		}
		if u := bytes.TrimSpace(ch.Usage); len(u) > 0 && !bytes.Equal(u, []byte("null")) {
			res.Usage = append(json.RawMessage(nil), u...)
		}
		if ch.Error != nil && ch.Error.Message != "" {
			res.Error = ch.Error.Message
		}
		for _, c := range ch.Choices {
			d := c.Delta
			buf.WriteString(d.Content)
			if d.ReasoningContent != "" {
				rbuf.WriteString(d.ReasoningContent)
			} else {
				rbuf.WriteString(d.Reasoning)
			}
			for _, tc := range d.ToolCalls {
				a := acc(tc.Index)
				if tc.ID != "" {
					a.id = tc.ID
				}
				a.name += tc.Function.Name
				a.args.WriteString(tc.Function.Arguments)
			}
			if d.FunctionCall != nil && (d.FunctionCall.Name != "" || d.FunctionCall.Arguments != "") {
				a := acc(0)
				a.name += d.FunctionCall.Name
				a.args.WriteString(d.FunctionCall.Arguments)
			}
			if c.Message != nil && buf.Len() == 0 && rbuf.Len() == 0 && len(tools) == 0 {
				buf.WriteString(c.Message.Content)
				rbuf.WriteString(c.Message.ReasoningContent)
				for i, tc := range c.Message.ToolCalls {
					a := acc(i)
					a.id = tc.ID
					a.name = tc.Function.Name
					a.args.WriteString(tc.Function.Arguments)
				}
			}
			if c.FinishReason != "" {
				res.FinishReason = c.FinishReason
			}
		}
	}
	res.Content, res.Truncated = clipRunes(buf.String(), detailResRunes)
	res.Reasoning, _ = clipRunes(rbuf.String(), detailResRunes)
	for _, i := range order {
		t := tools[i]
		if t.id == "" && t.name == "" && t.args.Len() == 0 {
			continue // 空占位（上游会发 name/arguments 都为空的 function_call）
		}
		args, _ := clipRunes(t.args.String(), detailToolRune)
		res.ToolCalls = append(res.ToolCalls, sseToolCall{ID: t.id, Name: t.name, Arguments: args})
	}
	return res
}

// buildRespDetail 把本次响应整理成要落库的正文。
// kind：stream（拼好的流式摘要 JSON）/ json（原样响应 JSON）/ error（错误响应体）/ ""（没抓到）。
func buildRespDetail(stream bool, status int, contentType string, raw []byte) (text string, size int, trunc bool, kind string) {
	size = len(raw)
	if len(raw) == 0 {
		return "", 0, false, ""
	}
	if status != 200 {
		t, cut := clipHeadTail(string(raw), detailErrCap)
		return t, size, cut, "error"
	}
	if looksSSE(stream, contentType, raw) {
		res := assembleSSE(raw)
		b, err := json.Marshal(res)
		if err != nil {
			t, cut := clipHeadTail(string(raw), detailRespCap)
			return t, size, cut, "stream"
		}
		return string(b), size, res.Truncated || size > detailRespCap, "stream"
	}
	if len(raw) <= detailRespCap {
		return string(raw), size, false, "json"
	}
	var v any
	if json.Unmarshal(raw, &v) == nil {
		for _, lim := range []int{detailMsgRunes * 4, detailMsgRunes, 1500, 600, 250} {
			trimJSONStrings(v, lim)
			if b, err := json.Marshal(v); err == nil && len(b) <= detailRespCap {
				return string(b), size, true, "json"
			}
		}
	}
	t, _ := clipHeadTail(string(raw), detailRespCap)
	return t, size, true, "json"
}

// extractErrMsg 从错误响应体里取一条可读的错误信息（用于列表里的失败原因）。
func extractErrMsg(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	var env struct {
		Error   json.RawMessage `json:"error"`
		Message string          `json:"message"`
		Msg     string          `json:"msg"`
	}
	if json.Unmarshal(raw, &env) != nil {
		return ""
	}
	if m := strings.TrimSpace(env.Message); m != "" {
		s, _ := clipRunes(m, detailErrRunes)
		return s
	}
	if m := strings.TrimSpace(env.Msg); m != "" {
		s, _ := clipRunes(m, detailErrRunes)
		return s
	}
	if len(env.Error) == 0 {
		return ""
	}
	var obj struct {
		Message string `json:"message"`
		Code    any    `json:"code"`
	}
	if json.Unmarshal(env.Error, &obj) == nil {
		m := strings.TrimSpace(obj.Message)
		if m == "" && obj.Code != nil {
			m = strings.TrimSpace(fmt.Sprint(obj.Code))
		}
		if m != "" {
			s, _ := clipRunes(m, detailErrRunes)
			return s
		}
	}
	var s string
	if json.Unmarshal(env.Error, &s) == nil {
		if s = strings.TrimSpace(s); s != "" {
			c, _ := clipRunes(s, detailErrRunes)
			return c
		}
	}
	return ""
}
