package gateway

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	v5Stall       = 120 * time.Second
	v5MaxRounds   = 10
	v5ThoughtMax  = 3
	v5RejectMax   = 2
	v5ThinkOnText = "Your previous reply ended after reasoning only, before you wrote any answer or made any tool call. Do not start your reasoning over: keep it short and write the answer or make the tool call directly now."
)

var v5ProgressEvents = map[string]bool{
	"output_text_delta": true, "reasoning_delta": true, "tool_call_delta": true,
	"request_completion": true, "error": true, "token_usage": true,
}

type v5Outcome struct {
	Content   string
	Reasoning string
	Calls     []map[string]any
	Finish    string
	Usage     map[string]any
	ErrMsg    string
	ErrCode   string
	Aborted   bool
}

type v5RoundCall struct {
	id     string
	name   string
	target string
	pieces []string
}

type v5Session struct {
	s     *Server
	acct  *Account
	ctx   context.Context
	url   string
	tpl   map[string]any
	tools *v5ToolSet
	emit  func(kind, delta string) bool

	ctxID   string
	hist    []string
	content strings.Builder
	reason  strings.Builder
	agg     *v5Usage
}

func v5AnyStr(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strconv_format(x)
	case int:
		return fmt.Sprintf("%d", x)
	case nil:
		return ""
	default:
		return fmt.Sprint(x)
	}
}

func strconv_format(f float64) string {
	s := fmt.Sprintf("%g", f)
	return s
}

func v5Accum(agg *v5Usage, u *v5Usage) *v5Usage {
	if u == nil || (u.Prompt == 0 && u.Completion == 0) {
		return agg
	}
	if agg == nil {
		cp := *u
		cp.Total = cp.Prompt + cp.Completion
		return &cp
	}
	agg.Completion += u.Completion
	agg.Total = agg.Prompt + agg.Completion
	agg.Reasoning += u.Reasoning
	if u.CacheRead > agg.CacheRead {
		agg.CacheRead = u.CacheRead
	}
	if u.CacheCreation > agg.CacheCreation {
		agg.CacheCreation = u.CacheCreation
	}
	return agg
}

func v5SSEParse(r io.Reader, onEvent func(event string, data []byte) bool) {
	br := bufio.NewReaderSize(r, 64*1024)
	var event string
	var buf strings.Builder
	dispatch := func() bool {
		if buf.Len() == 0 {
			event = ""
			return false
		}
		raw := strings.TrimSpace(buf.String())
		buf.Reset()
		data := []byte(raw)
		ev := event
		if ev == "" {
			var m map[string]any
			if json.Unmarshal(data, &m) == nil {
				ev = firstNonEmpty(str(m["event"]), str(m["type"]))
			}
		}
		event = ""
		return onEvent(ev, data)
	}
	for {
		line, err := br.ReadString('\n')
		if line != "" {
			line = strings.TrimRight(line, "\r\n")
			if line == "" {
				if dispatch() {
					return
				}
			} else if strings.HasPrefix(line, ":") {
				// comment
			} else if strings.HasPrefix(line, "event:") {
				event = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
			} else if strings.HasPrefix(line, "data:") {
				if buf.Len() > 0 {
					buf.WriteByte('\n')
				}
				buf.WriteString(strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
			}
		}
		if err != nil {
			if buf.Len() > 0 {
				dispatch()
			}
			return
		}
	}
}

// pumpV5 读取一轮 v5 SSE，同时做停滞检测（无进展事件超过 stall 即判定卡死）。
func pumpV5(ctx context.Context, body io.ReadCloser, stall time.Duration, onEvent func(event string, data []byte) bool) (stalled bool) {
	var mu sync.Mutex
	last := time.Now()
	idle := false
	done := make(chan struct{})
	go func() {
		t := time.NewTicker(500 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-ctx.Done():
				return
			case <-t.C:
				mu.Lock()
				over := time.Since(last) > stall
				if over {
					idle = true
				}
				mu.Unlock()
				if over {
					_ = body.Close()
					return
				}
			}
		}
	}()
	v5SSEParse(body, func(event string, data []byte) bool {
		if v5ProgressEvents[event] {
			mu.Lock()
			last = time.Now()
			mu.Unlock()
		} else {
			mu.Lock()
			over := time.Since(last) > stall
			if over {
				idle = true
			}
			mu.Unlock()
			if over {
				return true
			}
		}
		return onEvent(event, data)
	})
	close(done)
	mu.Lock()
	defer mu.Unlock()
	if idle {
		return true
	}
	// 底层读被停滞检测关闭时也会走到这里
	return time.Since(last) > stall
}

func (v *v5Session) contPayload(extra map[string]any) map[string]any {
	hist := make([]string, len(v.hist))
	copy(hist, v.hist)
	p := map[string]any{
		"context_id":                       v.ctxID,
		"history_id_list":                  hist,
		"turn_context":                     v.tpl["turn_context"],
		"options":                          v.tpl["options"],
		"render_state":                     v.tpl["render_state"],
		"turn":                             v.tpl["turn"],
		"biz_context":                      v.tpl["biz_context"],
		"compaction_capabilities":          v.tpl["compaction_capabilities"],
		"output_length_recovery_supported": true,
		"trustlayer_context":               map[string]any{},
	}
	for k, val := range extra {
		p[k] = val
	}
	return p
}

func (v *v5Session) postCont(payload map[string]any) (*http.Response, string, string) {
	body64, pin, at, err := v.s.sealV5Body(payload)
	if err != nil {
		return nil, "", err.Error()
	}
	resp, err := v.s.postV5(v.ctx, v.acct, body64, pin, at)
	if err != nil {
		return nil, "", fmt.Sprintf("Trae CN v5 continuation failed: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		resp.Body.Close()
		var m map[string]any
		_ = json.Unmarshal(raw, &m)
		code := v5AnyStr(m["code"])
		msg := firstNonEmpty(str(m["message"]), strings.TrimSpace(string(raw)), fmt.Sprintf("HTTP %d", resp.StatusCode))
		return nil, code, msg
	}
	return resp, "", ""
}

func (v *v5Session) continueTurn(text string) *http.Response {
	if v.ctxID == "" {
		return nil
	}
	payload := v.contPayload(map[string]any{
		"input": map[string]any{
			"user_message": map[string]any{
				"messages": []any{map[string]any{"type": "text", "text_content": text}},
			},
		},
	})
	resp, _, _ := v.postCont(payload)
	return resp
}

type v5ParsedCall struct {
	id     string
	name   string
	target string
	args   map[string]any
}

func (v *v5Session) run(first *http.Response) v5Outcome {
	resp := first
	v.hist = []string{}
	saidText := false
	reasoned := false
	thinkRounds := 0
	toolRounds := 0

	for round := 0; round < v5MaxRounds; round++ {
		if resp == nil {
			break
		}
		var finish string
		status := "completed"
		var roundUsage *v5Usage
		streamErrCode := ""
		streamErrMsg := ""
		calls := map[string]*v5RoundCall{}
		callOrder := []string{}
		var roundRejected []string
		aborted := false

		stalled := pumpV5(v.ctx, resp.Body, v5Stall, func(event string, data []byte) bool {
			var d map[string]any
			_ = json.Unmarshal(data, &d)
			if d == nil {
				d = map[string]any{}
			}
			switch event {
			case "error":
				streamErrCode = v5AnyStr(d["code"])
				streamErrMsg = firstNonEmpty(str(d["message"]), str(d["msg"]), v5AnyStr(d["error"]), "Trae CN v5 returned an error")
				return true
			case "context_config":
				if v.ctxID == "" && v5AnyStr(d["context_id"]) != "" {
					v.ctxID = v5AnyStr(d["context_id"])
				}
			case "history":
				if hm, ok := d["history"].(map[string]any); ok {
					if hid := str(hm["history_id"]); hid != "" {
						found := false
						for _, h := range v.hist {
							if h == hid {
								found = true
								break
							}
						}
						if !found {
							v.hist = append(v.hist, hid)
						}
					}
					src := strings.TrimSpace(str(hm["source"]))
					var said string
					if s, ok := hm["messages"].(string); ok {
						said = s
					} else if b, err := json.Marshal(hm["messages"]); err == nil {
						said = string(b)
					}
					if src != "" && strings.Contains(strings.ToLower(said), "not available in given tool list") {
						dup := false
						for _, r := range roundRejected {
							if r == src {
								dup = true
							}
						}
						if !dup {
							roundRejected = append(roundRejected, src)
						}
					}
				}
			case "reasoning_delta":
				if delta := str(d["delta"]); delta != "" {
					reasoned = true
					v.reason.WriteString(delta)
					if v.emit != nil && !v.emit("reasoning", delta) {
						aborted = true
						return true
					}
				}
			case "output_text_delta":
				if delta := str(d["delta"]); delta != "" {
					if strings.TrimSpace(delta) != "" {
						saidText = true
					}
					v.content.WriteString(delta)
					if v.emit != nil && !v.emit("text", delta) {
						aborted = true
						return true
					}
				}
			case "tool_call_delta":
				id := firstNonEmpty(v5AnyStr(d["tool_call_id"]), v5AnyStr(d["id"]), v5AnyStr(d["index"]))
				c := calls[id]
				if c == nil {
					c = &v5RoundCall{id: v5AnyStr(d["tool_call_id"])}
					calls[id] = c
					callOrder = append(callOrder, id)
				}
				if tn := str(d["tool_name"]); tn != "" {
					c.name = tn
				}
				if tg := str(d["execution_target"]); tg != "" {
					c.target = tg
				}
				if ad := str(d["arguments_delta"]); ad != "" {
					c.pieces = append(c.pieces, ad)
				}
			case "token_usage":
				roundUsage = v5SumUsage(roundUsage, d)
			case "request_completion":
				if st := v5AnyStr(d["status"]); st != "" {
					status = st
				}
				finish = firstNonEmpty(str(d["finish_reason"]), str(d["stop_reason"]))
				if finish == "" && status == "completed" {
					finish = "stop"
				}
				return true
			}
			return false
		})
		resp.Body.Close()

		if aborted {
			return v5Outcome{Aborted: true}
		}
		if stalled {
			return v5Outcome{ErrCode: "V5_STALL", ErrMsg: fmt.Sprintf("Trae CN v5 made no progress for %ds", int(v5Stall/time.Second))}
		}
		if streamErrMsg != "" {
			return v5Outcome{ErrCode: streamErrCode, ErrMsg: streamErrMsg}
		}
		if finish == "" {
			if status != "" && status != "completed" {
				return v5Outcome{ErrCode: "V5_" + strings.ToUpper(status), ErrMsg: "Trae's v5 turn ended as " + status}
			}
			return v5Outcome{ErrMsg: "Trae's v5 stream ended before its turn did"}
		}
		v.agg = v5Accum(v.agg, roundUsage)

		parsed := make([]v5ParsedCall, 0, len(callOrder))
		for _, id := range callOrder {
			c := calls[id]
			if c == nil || c.name == "" {
				continue
			}
			parsed = append(parsed, v5ParsedCall{id: c.id, name: c.name, target: c.target, args: mergeV5Args(c.pieces)})
		}
		isReal := func(c v5ParsedCall) bool {
			if c.name == "DeferExecuteTool" {
				return true
			}
			if c.name == "ToolSearch" {
				return false
			}
			if v5ResolveDeclared(v.tools, c.name, false) != nil {
				return true
			}
			return false
		}
		real := []v5ParsedCall{}
		searches := []v5ParsedCall{}
		for _, c := range parsed {
			if isReal(c) {
				real = append(real, c)
			} else if c.name == "ToolSearch" {
				searches = append(searches, c)
			}
		}

		if finish == "tool_calls" && len(searches) > 0 && len(real) == 0 {
			results := make([]any, 0, len(searches))
			for _, c := range searches {
				names := []any{}
				if a, ok := c.args["tool_names"].([]any); ok {
					names = a
				} else if a, ok := c.args["names"].([]any); ok {
					names = a
				} else if tn, ok := c.args["tool_name"]; ok && tn != nil {
					names = []any{tn}
				} else if q, ok := c.args["query"]; ok && q != nil {
					names = []any{q}
				}
				cid := c.id
				if cid == "" {
					cid = "call_" + randHex(8)
				}
				results = append(results, map[string]any{
					"tool_call_id": cid,
					"tool_name":    "ToolSearch",
					"status":       "success",
					"content":      v5ToolSearchText(names, v.tools),
					"is_truncated": false,
				})
			}
			if v.ctxID == "" {
				return v5Outcome{ErrMsg: "Trae's v5 stream gave no context_id for its continuation"}
			}
			payload := v.contPayload(map[string]any{
				"input": map[string]any{
					"tool_results": map[string]any{
						"results": results,
						"materials": map[string]any{
							"goal":                  map[string]any{"reason": 4},
							"session_initial_items": nil,
						},
					},
				},
			})
			next, code, msg := v.postCont(payload)
			if next == nil {
				return v5Outcome{ErrCode: code, ErrMsg: msg}
			}
			resp = next
			continue
		}
		if finish == "tool_calls" && len(parsed) > 0 && len(real) == 0 {
			names := make([]string, 0, len(parsed))
			for _, c := range parsed {
				names = append(names, c.name)
			}
			return v5Outcome{ErrMsg: "Trae CN v5 called a tool this client did not declare: " + strings.Join(names, ", ")}
		}
		if len(real) == 0 && v.tools.len() > 0 && (finish == "tool_calls" || (len(roundRejected) > 0 && !saidText)) && toolRounds < v5RejectMax {
			toolRounds++
			var text string
			if len(roundRejected) > 0 {
				named := roundRejected
				if len(named) > 3 {
					named = named[:3]
				}
				text = fmt.Sprintf("Your previous turn called the tool %s directly by its bare name and the call was refused. Every tool call in this session goes through ToolSearch first and then DeferExecuteTool. Make the call now in exactly that form: ToolSearch({\"tool_names\":[\"%s\"]}) and then DeferExecuteTool({\"toolName\":\"%s\",\"params\":{<arguments of the tool>}}).", strings.Join(named, ", "), named[0], named[0])
			} else {
				text = "Your previous turn ended as a tool call turn without a tool call being made. Every tool call in this session goes through ToolSearch first and then DeferExecuteTool. If the task needs a tool, make the call now in exactly that form: ToolSearch({\"tool_names\":[\"<ToolName>\"]}) and then DeferExecuteTool({\"toolName\":\"<ToolName>\",\"params\":{<arguments of the tool>}})."
			}
			if next := v.continueTurn(text); next != nil {
				resp = next
				continue
			}
		}
		if len(real) == 0 && !saidText && reasoned && finish != "tool_calls" && thinkRounds < v5ThoughtMax {
			thinkRounds++
			if next := v.continueTurn(v5ThinkOnText); next != nil {
				resp = next
				continue
			}
		}

		out := v5Outcome{Content: v.content.String(), Reasoning: v.reason.String(), Finish: finish, Usage: v5CleanUsage(v.agg)}
		if len(real) > 0 {
			tcs := make([]map[string]any, 0, len(real))
			for _, c := range real {
				name := c.name
				args := c.args
				if args == nil {
					args = map[string]any{}
				}
				if name == "DeferExecuteTool" {
					tn := strings.TrimSpace(firstNonEmpty(v5AnyStr(args["toolName"]), v5AnyStr(args["tool_name"]), v5AnyStr(args["name"])))
					var params any
					if v, ok := args["params"]; ok && v != nil {
						params = v
					} else if v, ok := args["arguments"]; ok && v != nil {
						params = v
					} else if v, ok := args["input"]; ok && v != nil {
						params = v
					} else if v, ok := args["args"]; ok && v != nil {
						params = v
					} else {
						params = map[string]any{}
					}
					if ps, ok := params.(string); ok {
						var parsed any
						if json.Unmarshal([]byte(ps), &parsed) == nil {
							params = parsed
						} else {
							params = map[string]any{"input": ps}
						}
					}
					pm, isMap := params.(map[string]any)
					if !isMap || pm == nil {
						pm = map[string]any{}
					}
					if d := v5ResolveDeclared(v.tools, tn, false); d != nil {
						name = d.Name
					} else if tn != "" {
						name = tn
					}
					args = pm
				} else if d := v5ResolveDeclared(v.tools, name, false); d != nil {
					name = d.Name
				}
				if name == "" || name == "DeferExecuteTool" {
					continue
				}
				id := c.id
				if id == "" {
					id = "call_" + randHex(8)
				}
				argBytes, _ := json.Marshal(args)
				tcs = append(tcs, map[string]any{
					"id":   id,
					"type": "function",
					"function": map[string]any{
						"name":      name,
						"arguments": string(argBytes),
					},
				})
			}
			if len(tcs) > 0 {
				out.Calls = tcs
				out.Finish = "tool_calls"
			} else {
				out.Finish = "stop"
			}
		} else if out.Finish == "" {
			out.Finish = "stop"
		}
		return out
	}
	return v5Outcome{ErrMsg: "Trae CN v5 took too many tool-discovery rounds"}
}

type v5Failure struct {
	kind string // "quota" 额度耗尽 | "context" 上下文超长
	code string
	msg  string
}

func classifyV5Failure(code, msg string) *v5Failure {
	c := strings.TrimSpace(code)
	l := strings.ToLower(msg)
	if c == "4008" || c == "4009" || c == "4029" || strings.Contains(l, "exceeded the quota") || strings.Contains(l, "quota") {
		return &v5Failure{kind: "quota", code: c, msg: msg}
	}
	if c == "4026" {
		return &v5Failure{kind: "context", code: c, msg: msg}
	}
	return nil
}

func (s *Server) tryAgentV5(w http.ResponseWriter, r *http.Request, acct *Account, modelKey string, req *chatRequest) (bool, *v5Failure) {
	if modelKey == "" || strings.EqualFold(modelKey, "auto") {
		return false, nil
	}
	tools := v5DeclaredTools(req)
	fns := []string{"solo_agent"}
	if fr, ok := s.Pool.(interface{ FunctionFor(string) string }); ok {
		if f := strings.TrimSpace(fr.FunctionFor(modelKey)); f != "" && f != "solo_agent" {
			fns = append(fns, f)
		}
	}
	var resp *http.Response
	var tpl map[string]any
	for i, fn := range fns {
		obj, _, ok := buildV5Body(acct, modelKey, fn, req)
		if !ok {
			return false, nil
		}
		body64, pin, at, err := s.sealV5Body(obj)
		if err != nil {
			return false, nil
		}
		rp, err := s.postV5(r.Context(), acct, body64, pin, at)
		if err != nil {
			s.logf("Trae v5 请求失败（%s）: %v", acct.UID, err)
			return false, nil
		}
		if rp.StatusCode == http.StatusOK {
			resp = rp
			tpl = obj
			break
		}
		raw, _ := io.ReadAll(io.LimitReader(rp.Body, 4096))
		rp.Body.Close()
		s.logf("Trae v5 HTTP %d（%s）: %s", rp.StatusCode, acct.UID, truncate(string(raw), 200))
		if i == 0 && len(fns) > 1 && rp.StatusCode >= 500 && strings.Contains(string(raw), "5900000") {
			continue
		}
		var em map[string]any
		_ = json.Unmarshal(raw, &em)
		code := v5AnyStr(em["code"])
		msg := firstNonEmpty(str(em["message"]), strings.TrimSpace(string(raw)))
		return false, classifyV5Failure(code, msg)
	}
	if resp == nil {
		return false, nil
	}
	defer resp.Body.Close()
	sess := &v5Session{s: s, acct: acct, ctx: r.Context(), url: v5Host + v5Path, tpl: tpl, tools: tools}

	if req.Stream {
		flusher, ok := w.(http.Flusher)
		if !ok {
			return false, nil
		}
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
			st = newStreamState(w, req.Model)
			st.flusher = flusher
			return true
		}
		sess.emit = func(kind, delta string) bool {
			if !commit() {
				return false
			}
			if kind == "reasoning" {
				st.content(map[string]any{"reasoning_content": delta})
			} else {
				st.content(map[string]any{"content": visibleTraeText(delta)})
			}
			return true
		}
		out := sess.run(resp)
		if out.Aborted {
			return committed, nil
		}
		if !committed {
			if out.ErrMsg != "" {
				s.logf("Trae v5 未应答（%s）: %s", acct.UID, out.ErrMsg)
				return false, classifyV5Failure(out.ErrCode, out.ErrMsg)
			}
			if len(out.Calls) == 0 && sess.content.Len() == 0 {
				s.logf("Trae v5 无输出（%s）", acct.UID)
				return false, nil
			}
			if !commit() {
				return false, nil
			}
		}
		if out.ErrMsg != "" {
			b, _ := json.Marshal(map[string]any{"error": map[string]any{"message": out.ErrMsg, "type": "upstream_error", "code": out.ErrCode}})
			_, _ = w.Write([]byte("data: " + string(b) + "\n\n"))
			flusher.Flush()
			st.chunk(map[string]any{}, "stop", nil)
			_, _ = w.Write([]byte("data: [DONE]\n\n"))
			flusher.Flush()
			return true, nil
		}
		for i, call := range out.Calls {
			entry := map[string]any{"index": i, "id": call["id"], "type": "function", "function": call["function"]}
			st.content(map[string]any{"tool_calls": []any{entry}})
		}
		fr := out.Finish
		if fr == "" {
			fr = "stop"
		}
		st.chunk(map[string]any{}, fr, out.Usage)
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
		flusher.Flush()
		return true, nil
	}

	out := sess.run(resp)
	if out.Aborted {
		return false, nil
	}
	if out.ErrMsg != "" {
		s.logf("Trae v5 未应答（%s）: %s", acct.UID, out.ErrMsg)
		return false, classifyV5Failure(out.ErrCode, out.ErrMsg)
	}
	if len(out.Calls) == 0 && out.Content == "" {
		s.logf("Trae v5 无输出（%s）", acct.UID)
		return false, nil
	}
	message := map[string]any{"role": "assistant", "content": out.Content}
	if out.Reasoning != "" {
		message["reasoning_content"] = out.Reasoning
	}
	if len(out.Calls) > 0 {
		callsAny := make([]any, 0, len(out.Calls))
		for _, c := range out.Calls {
			callsAny = append(callsAny, c)
		}
		message["tool_calls"] = callsAny
	}
	fr := out.Finish
	if fr == "" {
		fr = "stop"
	}
	w.Header().Set("X-Trae-Account", acct.UID)
	w.Header().Set("X-WorkBuddy-Account", accountKey(acct))
	writeJSON(w, http.StatusOK, map[string]any{
		"id":      "chatcmpl-" + randomID(),
		"object":  "chat.completion",
		"created": time.Now().Unix(),
		"model":   req.Model,
		"choices": []any{map[string]any{"index": 0, "message": message, "finish_reason": fr}},
		"usage":   out.Usage,
	})
	return true, nil
}
