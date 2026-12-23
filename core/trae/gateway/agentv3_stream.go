package gateway

import (
	"bufio"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
)

type v3RawEvent struct {
	ReasoningContent string          `json:"reasoning_content"`
	Thought          string          `json:"thought"`
	Response         string          `json:"response"`
	Content          string          `json:"content"`
	ToolCallID       string          `json:"toolcall_id"`
	ToolCallID2      string          `json:"tool_call_id"`
	ToolName         string          `json:"tool_name"`
	Name             string          `json:"name"`
	Arguments        json.RawMessage `json:"arguments"`
	Args             json.RawMessage `json:"args"`
	Code             json.RawMessage `json:"code"`
	Message          string          `json:"message"`
	Msg              string          `json:"msg"`
	FinishReason     string          `json:"finish_reason"`
	StopReason       string          `json:"stop_reason"`
	TaskCompletion   *bool           `json:"task_completion"`
}

type v3Usage struct {
	Prompt     int
	Completion int
	Total      int
	Reasoning  int
	CacheRead  int
	CacheWrite int
}

type v3ArgKey struct {
	str     string
	raw     any
	strSeen bool
	rawSeen bool
}

type v3CallAcc struct {
	id    string
	name  string
	keys  map[string]*v3ArgKey
	order []string
}

func (c *v3CallAcc) addPiece(raw json.RawMessage) {
	var o any
	if err := json.Unmarshal(raw, &o); err != nil {
		return
	}
	if s, ok := o.(string); ok {
		if err := json.Unmarshal([]byte(s), &o); err != nil {
			return
		}
	}
	m, ok := o.(map[string]any)
	if !ok || m == nil {
		return
	}
	for k, v := range m {
		kk := c.keys[k]
		if kk == nil {
			kk = &v3ArgKey{}
			c.keys[k] = kk
			c.order = append(c.order, k)
		}
		if sv, isStr := v.(string); isStr {
			if sv == "" {
				continue
			}
			kk.strSeen = true
			if kk.str != "" && strings.HasPrefix(sv, kk.str) {
				kk.str = sv
			} else {
				kk.str += sv
			}
		} else {
			kk.raw = v
			kk.rawSeen = true
		}
	}
}

func (c *v3CallAcc) mergedArgs() map[string]any {
	out := map[string]any{}
	for _, k := range c.order {
		kk := c.keys[k]
		if kk.strSeen {
			out[k] = kk.str
		} else if kk.rawSeen {
			out[k] = kk.raw
		}
	}
	return out
}

func (s *Server) v3UnwrapCall(name string, args map[string]any, declared map[string]bool) (string, map[string]any) {
	if name != "run_mcp" {
		if args == nil {
			args = map[string]any{}
		}
		return name, args
	}
	inner := strings.TrimSpace(firstNonEmpty(str(args["tool_name"]), str(args["name"])))
	if inner == "" {
		return name, args
	}
	if !declared[inner] && strings.HasPrefix(inner, "client_") && declared[inner[len("client_"):]] {
		inner = inner[len("client_"):]
	}
	var a any
	if v, ok := args["args"]; ok {
		a = v
	} else {
		a = args["arguments"]
	}
	if sv, ok := a.(string); ok {
		var parsed any
		if json.Unmarshal([]byte(sv), &parsed) == nil {
			a = parsed
		} else {
			a = map[string]any{"arguments": sv}
		}
	}
	if m, ok := a.(map[string]any); ok && m != nil {
		return inner, m
	}
	return inner, map[string]any{}
}

func v3Num(m map[string]any, keys ...string) int {
	for _, k := range keys {
		if v, ok := m[k]; ok && v != nil {
			switch n := v.(type) {
			case float64:
				return int(n)
			case int:
				return n
			case json.Number:
				if f, err := n.Float64(); err == nil {
					return int(f)
				}
			}
		}
	}
	return 0
}

func parseV3Usage(data []byte) *v3Usage {
	var m map[string]any
	if json.Unmarshal(data, &m) != nil || m == nil {
		return nil
	}
	src := m
	if u, ok := m["usage"].(map[string]any); ok && u != nil {
		src = u
	}
	p := v3Num(src, "prompt_tokens", "input_tokens", "promptTokens", "inputTokens")
	c := v3Num(src, "completion_tokens", "output_tokens", "completionTokens", "outputTokens")
	if p == 0 && c == 0 {
		return nil
	}
	t := v3Num(src, "total_tokens", "totalTokens")
	if t == 0 {
		t = p + c
	}
	reason := v3Num(src, "reasoning_tokens")
	if reason == 0 {
		if cd, ok := src["completion_tokens_details"].(map[string]any); ok {
			reason = v3Num(cd, "reasoning_tokens")
		}
	}
	read := v3Num(src, "cache_read_input_tokens", "cacheReadInputTokens")
	if read == 0 {
		if pd, ok := src["prompt_tokens_details"].(map[string]any); ok {
			read = v3Num(pd, "cached_tokens")
		}
	}
	write := v3Num(src, "cache_creation_input_tokens", "cacheCreationInputTokens")
	if write == 0 {
		if pd, ok := src["prompt_tokens_details"].(map[string]any); ok {
			write = v3Num(pd, "cache_write_tokens")
		}
	}
	return &v3Usage{Prompt: p, Completion: c, Total: t, Reasoning: reason, CacheRead: read, CacheWrite: write}
}

// v3TurnUsage 合并一轮内多次模型调用的 token_usage（后续调用的 prompt 基于前一次）。
func v3TurnUsage(calls []v3Usage) map[string]any {
	each := make([]v3Usage, 0, len(calls))
	for i, u := range calls {
		if i+1 < len(calls) && calls[i+1].Prompt == u.Prompt {
			continue
		}
		each = append(each, u)
	}
	if len(each) == 0 {
		return nil
	}
	base := each[0]
	if len(each) > 1 {
		written, thought := 0, 0
		for _, u := range each {
			written += u.Completion
			thought += u.Reasoning
		}
		base.Completion = written
		base.Total = base.Prompt + written
		base.Reasoning = thought
	}
	if base.Total == 0 {
		base.Total = base.Prompt + base.Completion
	}
	out := map[string]any{
		"prompt_tokens":     base.Prompt,
		"completion_tokens": base.Completion,
		"total_tokens":      base.Total,
	}
	if base.Reasoning > 0 {
		out["reasoning_tokens"] = base.Reasoning
	}
	if base.CacheRead > 0 {
		out["cached_tokens"] = base.CacheRead
	}
	return out
}

var v3FinishMap = map[string]string{
	"end_turn":       "stop",
	"tool_use":       "tool_calls",
	"max_tokens":     "length",
	"stop":           "stop",
	"tool_calls":     "tool_calls",
	"length":         "length",
	"content_filter": "content_filter",
}

type v3Acc struct {
	content   strings.Builder
	reasoning strings.Builder
	calls     map[string]*v3CallAcc
	callOrder []string
	usages    []v3Usage
	finish    string
	done      bool
	taskDone  *bool
	sawText   bool
	errCode   int
	errMsg    string
	hasErr    bool
}

func newV3Acc() *v3Acc {
	return &v3Acc{calls: map[string]*v3CallAcc{}}
}

func v3CodeNonZero(raw json.RawMessage) (int, bool) {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" || s == "\"\"" {
		return 0, false
	}
	var n int
	if json.Unmarshal(raw, &n) == nil {
		return n, n != 0
	}
	var str string
	if json.Unmarshal(raw, &str) == nil {
		str = strings.TrimSpace(str)
		if str == "" || str == "0" {
			return 0, false
		}
		var pn int
		if json.Unmarshal([]byte(str), &pn) == nil {
			return pn, pn != 0
		}
	}
	return -1, true
}

func (a *v3Acc) setErr(event string, data []byte) {
	a.hasErr = true
	a.errMsg = ""
	a.errCode = 0
	var m map[string]any
	if json.Unmarshal(data, &m) == nil && m != nil {
		var e map[string]any
		if obj, ok := m["error"].(map[string]any); ok && obj != nil {
			e = obj
		}
		a.errMsg = firstNonEmpty(str(m["message"]), str(m["msg"]))
		if a.errMsg == "" && e != nil {
			a.errMsg = str(e["message"])
		}
		if c, ok := v3CodeNonZero(mustRaw(m["code"])); ok {
			a.errCode = c
		} else if e != nil {
			if c, ok := v3CodeNonZero(mustRaw(e["code"])); ok {
				a.errCode = c
			}
		}
	}
	if a.errMsg == "" {
		s := strings.TrimSpace(string(data))
		var plain string
		if json.Unmarshal(data, &plain) == nil {
			a.errMsg = plain
		} else if len(s) > 0 && s[0] != '{' {
			a.errMsg = s
		}
	}
	if a.errMsg == "" {
		if event == "error" {
			a.errMsg = "Trae agent task returned an error"
		} else {
			a.errMsg = "Trae agent task refused the request"
		}
	}
	if a.errCode == 0 {
		a.errCode = 4001
	}
}

func mustRaw(v any) json.RawMessage {
	if v == nil {
		return nil
	}
	b, _ := json.Marshal(v)
	return b
}

func (a *v3Acc) feed(event string, data []byte) (stop bool) {
	if event == "error" {
		a.setErr(event, data)
		return true
	}
	var ev v3RawEvent
	_ = json.Unmarshal(data, &ev)
	if event == "" {
		if ev.Thought == "" && ev.Content == "" && ev.Response == "" && ev.ReasoningContent == "" {
			var m map[string]any
			if json.Unmarshal(data, &m) == nil && m != nil {
				hasCode := false
				if _, ok := v3CodeNonZero(mustRaw(m["code"])); ok {
					hasCode = true
				}
				_, hasErr := m["error"]
				if hasCode || hasErr {
					a.setErr(event, data)
					return true
				}
			}
		}
	}
	switch event {
	case "thought", "output", "message":
		if ev.ReasoningContent != "" {
			a.reasoning.WriteString(ev.ReasoningContent)
		}
		var t string
		if event == "thought" {
			t = ev.Thought
		} else {
			t = firstNonEmpty(ev.Response, ev.Content)
		}
		if t != "" {
			a.sawText = true
			a.content.WriteString(t)
		}
	case "tool_call":
		id := firstNonEmpty(ev.ToolCallID, ev.ToolCallID2)
		name := firstNonEmpty(ev.ToolName, ev.Name)
		if id == "" && name == "" {
			return false
		}
		key := id
		if key == "" {
			key = "name:" + name
		}
		c := a.calls[key]
		if c == nil {
			c = &v3CallAcc{id: id, name: name, keys: map[string]*v3ArgKey{}}
			a.calls[key] = c
			a.callOrder = append(a.callOrder, key)
		}
		if name != "" {
			c.name = name
		}
		args := ev.Arguments
		if len(args) == 0 || strings.TrimSpace(string(args)) == "null" {
			args = ev.Args
		}
		if len(args) > 0 && strings.TrimSpace(string(args)) != "null" && strings.TrimSpace(string(args)) != "" {
			c.addPiece(args)
		}
	case "token_usage":
		if u := parseV3Usage(data); u != nil {
			a.usages = append(a.usages, *u)
		}
	case "turn_completion", "done", "chat_done":
		a.done = true
		if ev.TaskCompletion != nil {
			a.taskDone = ev.TaskCompletion
		}
		if f, ok := v3FinishMap[strings.ToLower(strings.TrimSpace(firstNonEmpty(ev.FinishReason, ev.StopReason)))]; ok {
			a.finish = f
		}
	}
	return false
}

func (a *v3Acc) finalCalls(s *Server, declared map[string]bool) []map[string]any {
	out := []map[string]any{}
	for _, key := range a.callOrder {
		c := a.calls[key]
		if c == nil {
			continue
		}
		name, args := s.v3UnwrapCall(c.name, c.mergedArgs(), declared)
		if name == "" {
			continue
		}
		argBytes, _ := json.Marshal(args)
		id := c.id
		if id == "" {
			id = "call_" + randomID()
		}
		out = append(out, map[string]any{
			"id":   id,
			"type": "function",
			"function": map[string]any{
				"name":      name,
				"arguments": string(argBytes),
			},
		})
	}
	return out
}

func (a *v3Acc) finishReason(calls int) string {
	if calls > 0 && a.finish != "length" {
		return "tool_calls"
	}
	if a.finish != "" {
		return a.finish
	}
	return "stop"
}

// pumpV3 逐事件读取 agent-v3 的 SSE 流；fn 返回 true 时提前结束。
func pumpV3(r io.Reader, fn func(event string, data []byte) bool) {
	reader := bufio.NewReaderSize(r, 64*1024)
	var eventName string
	var dataBuf strings.Builder
	dispatch := func() bool {
		if dataBuf.Len() == 0 {
			eventName = ""
			return false
		}
		data := []byte(strings.TrimSpace(dataBuf.String()))
		dataBuf.Reset()
		ev := eventName
		eventName = ""
		return fn(ev, data)
	}
	for {
		line, err := reader.ReadString('\n')
		if line != "" {
			line = strings.TrimRight(line, "\r\n")
			switch {
			case line == "":
				if dispatch() {
					return
				}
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
				dispatch()
			}
			return
		}
	}
}

func accountKey(acct *Account) string {
	if acct == nil {
		return ""
	}
	if acct.ID != "" {
		return acct.ID
	}
	return acct.UID
}

func (s *Server) relayV3(w http.ResponseWriter, resp *http.Response, model string, acct *Account, declared map[string]bool) bool {
	flusher, ok := w.(http.Flusher)
	if !ok {
		return false
	}
	acc := newV3Acc()
	committed := false
	var st *streamState
	commit := func() bool {
		if committed {
			return true
		}
		committed = true
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")
		w.Header().Set("X-Trae-Account", acct.UID)
		w.Header().Set("X-WorkBuddy-Account", accountKey(acct))
		w.WriteHeader(http.StatusOK)
		st = newStreamState(w, model)
		st.flusher = flusher
		return true
	}
	var ev v3RawEvent
	pumpV3(resp.Body, func(event string, data []byte) bool {
		if acc.hasErr {
			return true
		}
		if event == "error" {
			acc.setErr(event, data)
			return true
		}
		if event == "thought" || event == "output" || event == "message" {
			ev = v3RawEvent{}
			_ = json.Unmarshal(data, &ev)
			if ev.ReasoningContent != "" {
				if !commit() {
					return true
				}
				st.content(map[string]any{"reasoning_content": ev.ReasoningContent})
			}
			var t string
			if event == "thought" {
				t = ev.Thought
			} else {
				t = firstNonEmpty(ev.Response, ev.Content)
			}
			if t != "" {
				if !commit() {
					return true
				}
				st.content(map[string]any{"content": visibleTraeText(t)})
			}
			return false
		}
		return acc.feed(event, data)
	})
	if acc.hasErr && !committed {
		s.logf("Trae agent-v3 拒绝（%s）: code=%d %s", acct.UID, acc.errCode, acc.errMsg)
		return false
	}
	calls := acc.finalCalls(s, declared)
	if !committed {
		if acc.errMsg != "" {
			s.logf("Trae agent-v3 未应答（%s）: %s", acct.UID, acc.errMsg)
			return false
		}
		if !acc.done && acc.errMsg == "" {
			s.logf("Trae agent-v3 提前断开（%s）", acct.UID)
			return false
		}
		if len(calls) == 0 && !acc.sawText {
			s.logf("Trae agent-v3 无输出（%s）", acct.UID)
			return false
		}
		if !commit() {
			return false
		}
	}
	if acc.errMsg != "" {
		b, _ := json.Marshal(map[string]any{"error": map[string]any{"message": acc.errMsg, "type": "upstream_error", "code": acc.errCode}})
		_, _ = w.Write([]byte("data: " + string(b) + "\n\n"))
		flusher.Flush()
		st.chunk(map[string]any{}, "stop", nil)
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
		flusher.Flush()
		return true
	}
	if !acc.done {
		b, _ := json.Marshal(map[string]any{"error": map[string]any{"message": "Trae agent task ended before its turn did", "type": "upstream_error"}})
		_, _ = w.Write([]byte("data: " + string(b) + "\n\n"))
		flusher.Flush()
		st.chunk(map[string]any{}, "stop", nil)
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
		flusher.Flush()
		return true
	}
	for i, call := range calls {
		entry := map[string]any{
			"index":    i,
			"id":       call["id"],
			"type":     "function",
			"function": call["function"],
		}
		st.content(map[string]any{"tool_calls": []any{entry}})
	}
	usage := v3TurnUsage(acc.usages)
	st.chunk(map[string]any{}, acc.finishReason(len(calls)), usage)
	_, _ = w.Write([]byte("data: [DONE]\n\n"))
	flusher.Flush()
	return true
}

func (s *Server) aggregateV3(w http.ResponseWriter, resp *http.Response, model string, acct *Account, declared map[string]bool) bool {
	acc := newV3Acc()
	pumpV3(resp.Body, func(event string, data []byte) bool {
		if acc.hasErr {
			return true
		}
		return acc.feed(event, data)
	})
	if acc.hasErr {
		s.logf("Trae agent-v3 拒绝（%s）: code=%d %s", acct.UID, acc.errCode, acc.errMsg)
		return false
	}
	if !acc.done {
		s.logf("Trae agent-v3 提前断开（%s）", acct.UID)
		return false
	}
	calls := acc.finalCalls(s, declared)
	if len(calls) == 0 && !acc.sawText {
		msg := "Trae's agent task answered nothing"
		if acc.taskDone != nil && !*acc.taskDone {
			msg = "Trae's agent task ended its turn unfinished, with nothing said"
		}
		s.logf("Trae agent-v3 无输出（%s）: %s", acct.UID, msg)
		return false
	}
	message := map[string]any{"role": "assistant", "content": acc.content.String()}
	if acc.reasoning.Len() > 0 {
		message["reasoning_content"] = acc.reasoning.String()
	}
	if len(calls) > 0 {
		callsAny := make([]any, 0, len(calls))
		for _, c := range calls {
			callsAny = append(callsAny, c)
		}
		message["tool_calls"] = callsAny
	}
	w.Header().Set("X-Trae-Account", acct.UID)
	w.Header().Set("X-WorkBuddy-Account", accountKey(acct))
	writeJSON(w, http.StatusOK, map[string]any{
		"id":      "chatcmpl-" + randomID(),
		"object":  "chat.completion",
		"created": time.Now().Unix(),
		"model":   model,
		"choices": []any{map[string]any{"index": 0, "message": message, "finish_reason": acc.finishReason(len(calls))}},
		"usage":   v3TurnUsage(acc.usages),
	})
	return true
}
