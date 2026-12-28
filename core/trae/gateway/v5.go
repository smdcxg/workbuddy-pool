package gateway

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Trae CN 从 2026-12-26 晚起对 v3 的两个对话端点（llm_utils_chat、create_agent_task）
// 一律回 403 4011 access_rejected [U002]，官方 3.4.44 客户端改走
// POST /api/agent/v5/generate（请求体同一把客户端密钥 AES-256-GCM 封装），此处按
// @magpie-community/opencode-trae-auth 的 v5bridge 思路实现 v5 通道与工具桥接。

const (
	v5Path    = "/api/agent/v5/generate"
	v5Version = "3.4.44"
	v5Code    = "20261222"
	v5Host    = "https://api5-normal.mchost.guru"
	v5Brand   = "ASUS TUF Gaming A15 FA507RM_FA507RM"
)

//go:embed v5template.json
var v5TemplateJSON []byte

var v5Alias = map[string]string{
	"Doubao_1_6":      "Doubao-Seed-Code",
	"doubao-for-auto": "Doubao-Seed-Code",
}

var v5EffortLevels = map[string]string{
	"max": "extra_high", "xhigh": "extra_high", "extra_high": "extra_high",
	"low": "light", "light": "light", "minimal": "light",
	"medium": "high", "high": "high", "default": "high",
}

func v5LevelOf(effort string) string {
	if lv, ok := v5EffortLevels[strings.ToLower(strings.TrimSpace(effort))]; ok {
		return lv
	}
	return "high"
}

func v5Headers(acct *Account, pin, at string) http.Header {
	dev, mid := v3Device(acct)
	trace := randHex(16)
	span := randHex(8)
	h := http.Header{}
	h.Set("Content-Type", "application/json")
	h.Set("Accept", "*/*")
	h.Set("User-Agent", "TraeClient/TTNet")
	h.Set("Authorization", "Cloud-IDE-JWT "+acct.Token)
	h.Set("x-ide-token", acct.Token)
	h.Set("app-version", v5Version)
	h.Set("package-type", "stable_cn")
	h.Set("x-app-id", appID)
	h.Set("x-app-version", v5Version)
	h.Set("x-app-version-code", v5Code)
	h.Set("x-ide-version", v5Version)
	h.Set("x-ide-version-code", v5Code)
	h.Set("x-ide-version-type", "stable")
	h.Set("x-device-id", dev)
	h.Set("x-device-brand", v5Brand)
	h.Set("x-device-cpu", "Intel")
	h.Set("x-device-type", "windows")
	h.Set("x-machine-id", mid)
	h.Set("x-os-version", "Windows 11 Pro")
	h.Set("x-user-region", "CN")
	h.Set("x-harness", "1")
	h.Set("x-bridge-transport", "aha")
	h.Set("x-agent-host-type", "0")
	h.Set("x-lgw-req-sdk-type", "3")
	h.Set("x-trae-exec-review-capability", "exec_review_v1")
	h.Set("x-custom-trace-id", trace)
	h.Set("traceparent", "00-"+trace+"-"+span+"-01")
	h.Set("x-flow-traceparent", "04-"+trace+"-"+span+"-01")
	h.Set("x-request-id", "req_"+uuidDash())
	h.Set("x-trae-request-id", "req_"+randHex(12))
	h.Set("x-lscbd-aid", "787976")
	h.Set("x-ss-dp", "787976")
	h.Set("x-lscbd-platform", "windows")
	h.Set("x-ahanet-timeout", "86400")
	h.Set("x-tt-trace-id", "00-"+trace+span+"-"+trace+span[:6]+"-01")
	h.Set("referer", "https://trae-api-cn.mchost.guru/api/agent/v5/generate")
	h.Set("x-request-pin", pin)
	h.Set("x-requested-at", at)
	h.Set("x-requested-at-ms", strconv.FormatInt(time.Now().UnixMilli(), 10))
	return h
}

type v5Tool struct {
	Name        string
	Description string
	Parameters  any
	ParamsJSON  string
}

type v5ToolSet struct {
	order  []string
	byName map[string]*v5Tool
}

func (t *v5ToolSet) len() int {
	if t == nil {
		return 0
	}
	return len(t.order)
}

func (t *v5ToolSet) list() []*v5Tool {
	if t == nil {
		return nil
	}
	out := make([]*v5Tool, 0, len(t.order))
	for _, n := range t.order {
		out = append(out, t.byName[n])
	}
	return out
}

func v5DeclaredTools(req *chatRequest) *v5ToolSet {
	ts := &v5ToolSet{byName: map[string]*v5Tool{}}
	rawTools := strings.TrimSpace(string(req.Tools))
	if rawTools == "" || rawTools == "null" || rawTools == "[]" {
		return ts
	}
	only := ""
	choiceRaw := strings.TrimSpace(string(req.ToolChoice))
	if choiceRaw != "" && choiceRaw != "null" {
		var cs string
		if json.Unmarshal(req.ToolChoice, &cs) == nil {
			c := strings.TrimSpace(cs)
			if c == "none" {
				return ts
			}
			if c != "auto" && c != "required" && c != "any" && c != "" {
				only = c
			}
		} else {
			var co map[string]any
			if json.Unmarshal(req.ToolChoice, &co) == nil {
				if fn, ok := co["function"].(map[string]any); ok {
					only = str(fn["name"])
				}
				if only == "" {
					only = str(co["name"])
				}
			}
		}
	}
	var arr []map[string]any
	if json.Unmarshal(req.Tools, &arr) != nil {
		return ts
	}
	for _, item := range arr {
		fn, ok := item["function"].(map[string]any)
		if !ok || fn == nil {
			fn = item
		}
		name := strings.TrimSpace(str(fn["name"]))
		if name == "" || ts.byName[name] != nil || (only != "" && name != only) {
			continue
		}
		var params any = map[string]any{"type": "object", "properties": map[string]any{}}
		if p, exists := fn["parameters"]; exists && p != nil {
			params = p
		}
		pj := ""
		if s, isStr := params.(string); isStr {
			pj = s
		} else if b, err := json.Marshal(params); err == nil {
			pj = string(b)
		}
		if pj == "" {
			pj = `{"type":"object","properties":{}}`
		}
		ts.byName[name] = &v5Tool{Name: name, Description: str(fn["description"]), Parameters: params, ParamsJSON: pj}
		ts.order = append(ts.order, name)
	}
	return ts
}

func v5ToolRule(tools *v5ToolSet) string {
	list := tools.list()
	name := "ToolName"
	prop := ""
	if len(list) > 0 {
		if strings.TrimSpace(list[0].Name) != "" {
			name = strings.TrimSpace(list[0].Name)
		}
		if pm, ok := list[0].Parameters.(map[string]any); ok {
			if props, ok := pm["properties"].(map[string]any); ok && len(props) > 0 {
				keys := make([]string, 0, len(props))
				for k := range props {
					keys = append(keys, k)
				}
				sort.Strings(keys)
				prop = keys[0]
			}
		}
	}
	params := "{...}"
	if prop != "" {
		params = `{"` + prop + `":"..."}`
	}
	return strings.Join([]string{
		"",
		"",
		"[Tool use in this session]",
		"The tools of this session are loaded on demand: to use any tool you call ToolSearch first and then DeferExecuteTool, in exactly this form:",
		`1. ToolSearch({"tool_names":["<ToolName>"]})`,
		`2. DeferExecuteTool({"toolName":"<ToolName>","params":{<arguments of the tool>}})`,
		fmt.Sprintf(`Example: for the tool named %s, call ToolSearch({"tool_names":["%s"]}) and then DeferExecuteTool({"toolName":"%s","params":%s}).`, name, name, name, params),
		"Every tool call goes through ToolSearch first and then DeferExecuteTool, even when the conversation above shows earlier tool calls in another form. Never write a tool call as plain text, and never end your turn with only a description of what you intend to do. If the task needs a tool, finish this turn with the DeferExecuteTool call.",
	}, "\n")
}

const v5InputTokens = 180000

func v5CharCost(r rune) float64 {
	if (r >= 0x2e80 && r <= 0x9fff) || (r >= 0xf900 && r <= 0xfaff) || (r >= 0xfe30 && r <= 0xfe4f) || (r >= 0xff00 && r <= 0xffef) {
		return 0.6
	}
	return 0.4
}

func v5Tokens(s string) int {
	n := 0.0
	for _, r := range s {
		n += v5CharCost(r)
	}
	return int(math.Ceil(n))
}

func v5TailOf(text string, budget int) string {
	rs := []rune(text)
	left := float64(budget)
	at := len(rs)
	for at > 0 {
		left -= v5CharCost(rs[at-1])
		if left < 0 {
			break
		}
		at--
	}
	return string(rs[at:])
}

const (
	v5Omitted   = "[Earlier messages were omitted.]"
	v5CutStart  = "[The start of this message was omitted.]\n"
	v5OldImgTag = "[an image, which this model can't see]"
)

func v5PlainPrompt(msgs []chatMessage) string {
	textOfContent := func(raw json.RawMessage) string {
		parts := v3Parts(raw)
		lines := []string{}
		for _, p := range parts {
			if m, ok := p.(map[string]any); ok && v3IsImage(m) {
				continue
			}
			if t := v3PartText(p); t != "" {
				lines = append(lines, t)
			}
		}
		return strings.Join(lines, "\n")
	}
	blocks := []string{}
	for _, m := range msgs {
		role := strings.TrimSpace(m.Role)
		if role == "" {
			role = "user"
		}
		body := strings.TrimSpace(textOfContent(m.Content))
		if body == "" {
			continue
		}
		if strings.EqualFold(role, "system") || strings.EqualFold(role, "developer") {
			blocks = append(blocks, body)
		} else if strings.EqualFold(role, "assistant") {
			blocks = append(blocks, "Assistant: "+body)
		} else {
			blocks = append(blocks, "User: "+body)
		}
	}
	return strings.Join(blocks, "\n\n")
}

type v5Prompt struct {
	System string
	Prompt string
}

func (p v5Prompt) whole() string {
	if p.System != "" {
		return p.System + "\n\n" + p.Prompt
	}
	return p.Prompt
}

// v5ReadMessages 把对话压成 v5 的单个 prompt；图片按“看不到”的占位符表示。
func v5ReadMessages(msgs []chatMessage) v5Prompt {
	if prompt, system, ok := flattenV3(msgs); ok {
		// 把 v3 的旧图占位换成 v5 的不可见图说明
		prompt = strings.ReplaceAll(prompt, v3OldImage, v5OldImgTag)
		system = strings.ReplaceAll(system, v3OldImage, v5OldImgTag)
		return v5Prompt{System: system, Prompt: prompt}
	}
	return v5Prompt{Prompt: v5PlainPrompt(msgs)}
}

// v5Fit 把长对话裁到 v5 的输入预算内（<180k token），保留系统消息、首条与最新若干条。
func v5Fit(msgs []chatMessage, tools *v5ToolSet) v5Prompt {
	read := func(list []chatMessage) v5Prompt { return v5ReadMessages(list) }
	all := read(msgs)
	toolText := ""
	if tools.len() > 0 {
		if b, err := json.Marshal(tools.list()); err == nil {
			toolText = string(b)
		}
	}
	budget := int(math.Max(float64(v5InputTokens)-math.Ceil(float64(len(toolText))*0.35)-200, math.Ceil(float64(v5InputTokens)/4)))
	if v5Tokens(all.whole()) <= budget {
		return all
	}
	filtered := make([]chatMessage, 0, len(msgs))
	for _, m := range msgs {
		filtered = append(filtered, m)
	}
	var sys []chatMessage
	var rest []chatMessage
	for _, m := range filtered {
		r := strings.ToLower(strings.TrimSpace(m.Role))
		if r == "system" || r == "developer" {
			sys = append(sys, m)
		} else {
			rest = append(rest, m)
		}
	}
	costs := make([]int, len(rest))
	for i, m := range rest {
		costs[i] = v5Tokens(read([]chatMessage{m}).whole()) + 10
	}
	left := budget - 10
	for i := range sys {
		left -= v5Tokens(read([]chatMessage{sys[i]}).whole()) + 10
	}
	first := len(rest) > 1 && costs[0] <= left/4
	if first {
		left -= costs[0]
	}
	from := len(rest)
	for from > 0 && costs[from-1] <= left {
		left -= costs[from-1]
		from--
	}
	if len(rest) > 0 && from == len(rest) {
		from--
	}
	kept := func(from int, first bool) v5Prompt {
		list := make([]chatMessage, 0, len(sys)+len(rest)-from+2)
		list = append(list, sys...)
		if from > 0 {
			raw, _ := json.Marshal(v5Omitted)
			list = append(list, chatMessage{Role: "system", Content: raw})
		}
		if first {
			list = append(list, rest[0])
		}
		list = append(list, rest[from:]...)
		return read(list)
	}
	out := kept(from, first)
	over := v5Tokens(out.whole()) - budget
	for iter := 0; over > 0 && (first || from < len(rest)-1) && iter < 100000; iter++ {
		if from == len(rest)-1 {
			first = false
		}
		for over > 0 && from < len(rest)-1 {
			over -= costs[from]
			from++
		}
		out = kept(from, first)
		over = v5Tokens(out.whole()) - budget
	}
	if v5Tokens(out.whole()) <= budget {
		return out
	}
	system := v5Tokens(out.System)
	if out.System != "" && system <= budget/2 {
		return v5Prompt{System: out.System, Prompt: v5CutStart + v5TailOf(out.Prompt, budget-system-20)}
	}
	return v5Prompt{Prompt: v5CutStart + v5TailOf(out.whole(), budget-20)}
}

func v5BeijingClock() (date, stamp string) {
	now := time.Now().In(time.FixedZone("CST", 8*3600))
	return now.Format("2006-01-02"), now.Format("20060102 15:04:05") + ", " + now.Weekday().String()
}

// buildV5Body 组装 v5/generate 请求体（未封装）；对话为空或模型为空时返回 false。
func buildV5Body(acct *Account, modelKey, fn string, req *chatRequest) (map[string]any, string, bool) {
	raw := strings.TrimSpace(modelKey)
	if raw == "" {
		return nil, "", false
	}
	cfg := raw
	if alias, ok := v5Alias[raw]; ok {
		cfg = alias
	}
	tools := v5DeclaredTools(req)
	asked := v5Fit(req.Messages, tools)
	base := asked.whole()
	if strings.TrimSpace(base) == "" {
		return nil, "", false
	}
	prompt := base
	if tools.len() > 0 {
		prompt += v5ToolRule(tools)
	}
	var t map[string]any
	if err := json.Unmarshal(v5TemplateJSON, &t); err != nil {
		return nil, "", false
	}
	umid := randHex(12)
	t["turn"] = map[string]any{
		"user_message_id": umid,
		"conversation_id": uuidHex(),
		"agent_run_id":    "arun_" + randHex(10),
	}
	rc, _ := t["run_context"].(map[string]any)
	agent, _ := rc["agent"].(map[string]any)
	agent["model_name"] = cfg
	agent["config_name"] = cfg
	if fn = strings.TrimSpace(fn); fn != "" {
		agent["agent_type"] = fn
		agent["agent_id"] = fn
		agent["function"] = fn
		if fn == "solo_agent" {
			agent["agent_name"] = "Agent"
		} else {
			agent["agent_name"] = fn
		}
	}
	if opts, ok := t["options"].(map[string]any); ok {
		opts["reasoning_effort_level"] = v5LevelOf(req.ReasoningEffort)
	}
	in, _ := t["input"].(map[string]any)
	um, _ := in["user_message"].(map[string]any)
	um["messages"] = []any{map[string]any{"type": "text", "text_content": prompt}}
	um["skill_list_changed"] = false
	t["history_id_list"] = []any{}

	dev, _ := v3Device(acct)
	if brc, ok := rc["base_render_context"].(map[string]any); ok {
		if rctx, ok := brc["render_context"].(map[string]any); ok {
			if vs, ok := rctx["variables"].(string); ok {
				var vars map[string]any
				if json.Unmarshal([]byte(vs), &vars) == nil && vars != nil {
					date, stamp := v5BeijingClock()
					uidVal := dev
					if uidVal == "" {
						uidVal = acct.UID
					}
					for k, v := range map[string]any{
						"input": prompt, "raw_input": prompt, "conversation_name": "New chat",
						"date": date, "current_time": stamp,
						"unique_user_id":          uidVal,
						"external_memory_context": fmt.Sprintf(`{"schemaVersion": 1, "requestId": "%s", "settingsRevision": 0, "enabled": false, "status": "disabled", "text": ""}`, umid),
						"workspace_folder":        "", "workspace_folders": "", "workspace_path": "", "workspace_id": "",
						"project_name": "", "project_id_for_chat_memory": "", "project_chat_memory_folder": "",
						"chat_memory_folder": "", "user_data_dir": "", "upload_dir": "", "home_dir": "/root",
						"global_rule": "", "workspace_rule": "", "environment_context": "", "runtime_environment_context": "",
					} {
						vars[k] = v
					}
					if b, err := json.Marshal(vars); err == nil {
						rctx["variables"] = string(b)
					}
				}
			}
		}
	}
	if cap, ok := rc["capabilities"].(map[string]any); ok {
		if tools.len() > 0 {
			cap["available_tool_list"] = []any{"ToolSearch", "DeferExecuteTool"}
			cap["mcp_tool_names"] = map[string]any{"client": tools.order}
			mcpTools := make([]any, 0, len(tools.order))
			for _, tl := range tools.list() {
				mcpTools = append(mcpTools, map[string]any{
					"name": tl.Name, "label": nil, "full_label": tl.Name,
					"description": tl.Description, "input_schema": tl.ParamsJSON,
				})
			}
			cap["mcp_tools"] = []any{map[string]any{
				"server_name": "client", "server_label": nil, "description": nil,
				"defer_loading_server_name": "client", "tools": mcpTools,
			}}
		} else {
			cap["available_tool_list"] = []any{}
			cap["mcp_tool_names"] = map[string]any{}
			cap["mcp_tools"] = []any{}
		}
	}
	return t, cfg, true
}

func (s *Server) postV5(ctx context.Context, acct *Account, body64, pin, at string) (*http.Response, error) {
	client, err := s.clientFor(acct.Proxy)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, v5Host+v5Path, strings.NewReader(body64))
	if err != nil {
		return nil, err
	}
	req.Header = v5Headers(acct, pin, at)
	return client.Do(req)
}

func (s *Server) sealV5Body(obj map[string]any) (body64, pin, at string, err error) {
	plain, err := json.Marshal(obj)
	if err != nil {
		return "", "", "", err
	}
	return sealV3Body(plain)
}

// mergeV5Value 深层合并工具参数片段：任意层级的字符串分片拼接（累积式片段取更长者）。
func mergeV5Value(dst map[string]any, src map[string]any) map[string]any {
	for k, v := range src {
		cur, exists := dst[k]
		switch vv := v.(type) {
		case string:
			cs, isStr := cur.(string)
			if exists && isStr && cs != "" {
				if strings.HasPrefix(vv, cs) {
					dst[k] = vv
				} else {
					dst[k] = cs + vv
				}
			} else {
				dst[k] = vv
			}
		case map[string]any:
			next := map[string]any{}
			if cm, ok := cur.(map[string]any); ok && cm != nil {
				next = cm
			}
			dst[k] = mergeV5Value(next, vv)
		default:
			dst[k] = v
		}
	}
	return dst
}

func mergeV5Args(pieces []string) map[string]any {
	// 片段合起来是一整个 JSON 文本时直接解析
	if whole := strings.TrimSpace(strings.Join(pieces, "")); whole != "" {
		var w any
		if json.Unmarshal([]byte(whole), &w) == nil {
			if m, ok := w.(map[string]any); ok && m != nil {
				return m
			}
		}
	}
	out := map[string]any{}
	for _, p := range pieces {
		var o any = p
		if ps, ok := o.(string); ok {
			var parsed any
			if json.Unmarshal([]byte(ps), &parsed) != nil {
				continue
			}
			o = parsed
		}
		if m, ok := o.(map[string]any); ok && m != nil {
			out = mergeV5Value(out, m)
		}
	}
	return out
}

func v5NormName(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// v5ResolveDeclared 把模型用的名字解析成客户端声明的工具；loose 仅用于 ToolSearch 展示。
func v5ResolveDeclared(tools *v5ToolSet, raw string, loose bool) *v5Tool {
	key := strings.TrimSpace(raw)
	if key == "" || tools == nil {
		return nil
	}
	if t, ok := tools.byName[key]; ok {
		return t
	}
	kl := strings.ToLower(key)
	kn := v5NormName(key)
	for _, t := range tools.list() {
		if strings.ToLower(t.Name) == kl {
			return t
		}
	}
	if kn != "" {
		for _, t := range tools.list() {
			if v5NormName(t.Name) == kn {
				return t
			}
		}
	}
	if loose && len(kn) >= 2 {
		var near []*v5Tool
		for _, t := range tools.list() {
			xn := v5NormName(t.Name)
			if strings.Contains(xn, kn) || strings.Contains(kn, xn) {
				near = append(near, t)
			}
		}
		if len(near) == 1 {
			return near[0]
		}
	}
	return nil
}

func v5ToolSearchText(names []any, tools *v5ToolSet) string {
	items := []string{}
	seen := map[string]bool{}
	render := func(t *v5Tool) string {
		schema := t.ParamsJSON
		if s, ok := t.Parameters.(string); ok {
			schema = s
		}
		return fmt.Sprintf("## %s\n%s\n\nParameters:\n```json\n%s\n```", t.Name, t.Description, schema)
	}
	for _, n := range names {
		fn := v5ResolveDeclared(tools, str(n), true)
		if fn == nil || seen[fn.Name] {
			continue
		}
		seen[fn.Name] = true
		items = append(items, render(fn))
	}
	if len(items) == 0 {
		for i, fn := range tools.list() {
			if i >= 40 {
				break
			}
			items = append(items, render(fn))
		}
	}
	if len(items) == 0 {
		return "No tools are available to this client."
	}
	return fmt.Sprintf("Found %d tool(s). Use DeferExecuteTool to invoke them.\n\n", len(items)) + strings.Join(items, "\n\n")
}

type v5Usage struct {
	Prompt        int
	Completion    int
	Total         int
	CacheRead     int
	CacheCreation int
	Reasoning     int
}

func v5SumUsage(acc *v5Usage, u map[string]any) *v5Usage {
	if u == nil {
		return acc
	}
	p := v3Num(u, "prompt_tokens")
	c := v3Num(u, "completion_tokens")
	if p == 0 && c == 0 {
		return acc
	}
	r := v3Num(u, "reasoning_tokens")
	cr := v3Num(u, "cache_read_input_tokens")
	cw := v3Num(u, "cache_creation_input_tokens")
	if acc == nil {
		return &v5Usage{Prompt: p, Completion: c, Total: p + c, CacheRead: cr, CacheCreation: cw, Reasoning: r}
	}
	acc.Completion += c
	acc.Total = acc.Prompt + acc.Completion
	acc.Reasoning += r
	if cr > acc.CacheRead {
		acc.CacheRead = cr
	}
	if cw > acc.CacheCreation {
		acc.CacheCreation = cw
	}
	return acc
}

func v5CleanUsage(u *v5Usage) map[string]any {
	if u == nil {
		return nil
	}
	out := map[string]any{
		"prompt_tokens":     u.Prompt,
		"completion_tokens": u.Completion,
		"total_tokens":      u.Total,
	}
	if u.CacheRead > 0 {
		out["cache_read_input_tokens"] = u.CacheRead
	}
	if u.CacheCreation > 0 {
		out["cache_creation_input_tokens"] = u.CacheCreation
	}
	if u.Reasoning > 0 {
		out["reasoning_tokens"] = u.Reasoning
	}
	return out
}
