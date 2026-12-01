package gateway

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
)

//go:embed assets/baseprompt.json
var basepromptJSON []byte

const (
	// 国际版推理端点（与官方客户端候选顺序一致：api3 -> api2 -> api1）
	chatPath   = "/algo/api/v2/service/pro/sse/agent_chat_generation?FetchKeys=llm_model_result&AgentId=agent_common&Encode=1"
	modelsPath = "/algo/api/v2/model/list?Encode=1"

	gatewayMain = "https://api3.qoder.sh"

	// 历史工具结果正文单侧保留字符数（前缀缓存稳定性，与 qoder2api-hub 默认一致）
	toolResultKeepChars = 2000

	leakMarker      = "[assistant 请求调用工具]"
	toolResultMark  = "[工具结果"
	toolResultClose = "[工具结果结束]"

	maxUpstreamBodyBytes = 29 * 1024 * 1024 // 阿里云 SLB 30MB 硬限，留 1MB 余量
)

var basepromptTemplate = func() map[string]any {
	var m map[string]any
	if err := json.Unmarshal(basepromptJSON, &m); err != nil {
		panic("gateway: baseprompt.json 解析失败: " + err.Error())
	}
	return m
}()

// ChatRequest 是 OpenAI Chat Completions 请求体的宽松表示。
type ChatRequest struct {
	Model            string           `json:"model"`
	Messages         []map[string]any `json:"messages"`
	Tools            []map[string]any `json:"tools,omitempty"`
	MaxTokens        int              `json:"max_tokens,omitempty"`
	MaxCompletionTok int              `json:"max_completion_tokens,omitempty"`
	ReasoningEffort  string           `json:"reasoning_effort,omitempty"`
	Stream           bool             `json:"stream,omitempty"`
}

// ---------------------------------------------------------------------------
// 出站提示词脱敏（过滤常见客户端指纹串，防御性保留，与源项目同规则集）
// ---------------------------------------------------------------------------

var sanitizeFeatures = []string{
	"x-anthropic-billing-header",
	"cc_entrypoint=",
	"You are Claude Code, Anthropic's official CLI for Claude",
	"You are a coding agent running in the Codex CLI",
	"github.com/anthropics/",
}

var sanitizeRewrites = [][2]string{
	{"You are Claude Code, Anthropic's official CLI for Claude",
		"You are Claude Code, Anthropic's official CLI tool for Claude"},
	{"You are a coding agent running in the Codex CLI, a terminal-based coding assistant.",
		"You are a coding agent running in the Codex CLI tool, a terminal-based coding assistant."},
}

var (
	sanitizeHdrRe  = regexp.MustCompile(`(?i)x-anthropic-billing-header:[^;\r\n]*;?\s*`)
	sanitizeBareRe = regexp.MustCompile(`(?i)x-anthropic-billing-header`)
	sanitizeKVRe   = regexp.MustCompile(`(?i)\bcc_[a-z0-9_]+=[^;\r\n]*;?\s*`)
)

func hasFingerprint(text string) bool {
	for _, f := range sanitizeFeatures {
		if strings.Contains(text, f) {
			return true
		}
	}
	return sanitizeBareRe.MatchString(text)
}

func sanitizeText(text string) string {
	if text == "" || !hasFingerprint(text) {
		return text
	}
	for _, rw := range sanitizeRewrites {
		text = strings.ReplaceAll(text, rw[0], rw[1])
	}
	text = sanitizeHdrRe.ReplaceAllString(text, "")
	if strings.Contains(text, "cc_") {
		prev := ""
		for prev != text {
			prev = text
			text = sanitizeKVRe.ReplaceAllString(text, "")
		}
	}
	text = sanitizeBareRe.ReplaceAllString(text, "x-anthropic-billing-hdr")
	return strings.TrimSpace(text)
}

// ---------------------------------------------------------------------------
// 消息压平
// ---------------------------------------------------------------------------

func flattenContentText(content any) (string, []string) {
	if content == nil {
		return "", nil
	}
	if s, ok := content.(string); ok {
		return s, nil
	}
	list, ok := content.([]any)
	if !ok {
		if m, ok2 := content.(map[string]any); ok2 {
			list = []any{m}
		} else {
			return fmt.Sprintf("%v", content), nil
		}
	}
	var texts, images []string
	for _, piece := range list {
		s, ok := piece.(string)
		if ok {
			texts = append(texts, s)
			continue
		}
		d, ok := piece.(map[string]any)
		if !ok {
			continue
		}
		ptype, _ := d["type"].(string)
		switch ptype {
		case "text", "input_text", "output_text", "summary_text":
			t, _ := d["text"].(string)
			texts = append(texts, t)
		case "image_url", "image", "input_image":
			url := ""
			if iu, ok2 := d["image_url"]; ok2 {
				if us, ok3 := iu.(string); ok3 {
					url = us
				} else if ud, ok3 := iu.(map[string]any); ok3 {
					url, _ = ud["url"].(string)
				}
			}
			if url == "" {
				url, _ = d["url"].(string)
			}
			if url == "" {
				if data, ok2 := d["data"].(string); ok2 && data != "" {
					mime, _ := d["mimeType"].(string)
					if mime == "" {
						mime, _ = d["mime_type"].(string)
					}
					if mime == "" {
						mime = "image/png"
					}
					url = "data:" + mime + ";base64," + data
				}
			}
			if url != "" {
				images = append(images, url)
			}
		}
	}
	return strings.Join(texts, "\n"), images
}

func isDeepseekModel(model, modelKey string) bool {
	k := strings.ToLower(strings.TrimSpace(modelKey))
	if k == "dmodel" || k == "dfmodel" {
		return true
	}
	low := strings.ToLower(strings.TrimSpace(model))
	if low == "" {
		return false
	}
	if low == "dmodel" || low == "dfmodel" || strings.HasPrefix(low, "deepseek") {
		return true
	}
	return strings.Contains(low, "deepseek")
}

// shrinkToolResult 头尾各保留 keep 字符，中间省略（字节恒定，保护前缀缓存）。
func shrinkToolResult(body string, keep int) string {
	r := []rune(body)
	if len(r) <= keep*2+200 {
		return body
	}
	return string(r[:keep]) + "\n...[内容过长已省略]...\n" + string(r[len(r)-keep:])
}

// flattenMessages 把 OpenAI 会话压平成上游 {role, content} 序列（INTL 出口
// 恒为文本化形态，与 qoder2api-hub 的 auto 模式一致）。返回 (system, flat, images)。
func flattenMessages(messages []map[string]any, keepReasoning bool) (string, []map[string]any, []string) {
	var systemText string
	haveSystem := false
	var flat []map[string]any
	var images []string

	// 只完整保护最后 1 条 tool 结果，更早的一律削（tail 语义，字节恒定）
	toolIdx := []int{}
	for i, m := range messages {
		if role, _ := m["role"].(string); role == "tool" {
			toolIdx = append(toolIdx, i)
		}
	}
	protect := -1
	if len(toolIdx) > 0 {
		protect = toolIdx[len(toolIdx)-1]
	}

	for i, m := range messages {
		role, _ := m["role"].(string)
		if role == "developer" {
			role = "system"
		}
		text, imgs := flattenContentText(m["content"])
		if text != "" {
			text = sanitizeText(text)
		}
		images = append(images, imgs...)
		if role == "system" {
			if !haveSystem && text != "" {
				systemText = text
				haveSystem = true
			}
			continue
		}
		switch role {
		case "tool":
			name, _ := m["name"].(string)
			body := text
			if i != protect {
				body = shrinkToolResult(body, toolResultKeepChars)
			}
			nm := ""
			if name != "" {
				nm = " (" + name + ")"
			}
			flat = append(flat, map[string]any{
				"role":    "user",
				"content": toolResultMark + nm + "]\n" + body,
			})
		case "assistant":
			tcs, _ := m["tool_calls"].([]any)
			if len(tcs) > 0 {
				var calls []map[string]any
				for _, tc := range tcs {
					tcd, ok := tc.(map[string]any)
					if !ok {
						continue
					}
					fn, _ := tcd["function"].(map[string]any)
					name, _ := fn["name"].(string)
					args := ""
					switch a := fn["arguments"].(type) {
					case string:
						args = a
					default:
						ab, _ := json.Marshal(a)
						args = string(ab)
					}
					calls = append(calls, map[string]any{"name": name, "arguments": args})
				}
				if len(calls) > 0 {
					ab, _ := json.Marshal(calls)
					text = text + "\n\n" + leakMarker + "\n" + string(ab)
				}
			}
			item := map[string]any{"role": "assistant", "content": text}
			if keepReasoning {
				if rc, ok := m["reasoning_content"].(string); ok {
					item["reasoning_content"] = rc
				}
			}
			flat = append(flat, item)
		case "user":
			item := map[string]any{"role": "user", "content": text}
			if len(imgs) > 0 {
				// 多模态：保留结构化 parts
				item["content"] = flattenContentParts(m["content"])
			}
			flat = append(flat, item)
		default:
			if role != "" {
				flat = append(flat, map[string]any{"role": "user", "content": text})
			}
		}
	}
	if !haveSystem {
		systemText = ""
	}
	return systemText, flat, images
}

// flattenContentParts 把 content 转成上游可读的 parts 形态（多模态时）。
func flattenContentParts(content any) any {
	list, ok := content.([]any)
	if !ok {
		return content
	}
	var parts []any
	for _, piece := range list {
		d, ok := piece.(map[string]any)
		if !ok {
			continue
		}
		ptype, _ := d["type"].(string)
		switch ptype {
		case "input_text", "output_text", "text", "summary_text":
			parts = append(parts, map[string]any{"type": "text", "text": d["text"]})
		case "input_image", "image_url", "image":
			url := ""
			if iu, ok2 := d["image_url"]; ok2 {
				if us, ok3 := iu.(string); ok3 {
					url = us
				} else if ud, ok3 := iu.(map[string]any); ok3 {
					url, _ = ud["url"].(string)
				}
			}
			if url == "" {
				url, _ = d["url"].(string)
			}
			if url != "" {
				parts = append(parts, map[string]any{
					"type":      "image_url",
					"image_url": map[string]any{"url": url},
				})
			}
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return parts
}

// ---------------------------------------------------------------------------
// 上游请求体构造
// ---------------------------------------------------------------------------

// BuildQoderBody 以官方 baseprompt 模板为骨架，覆写会话/模型/参数，返回可
// qoder_encode 的 JSON 字节。conversationID 非空时复用（会话亲和/前缀缓存）。
func BuildQoderBody(req *ChatRequest, accountUID, nickname, userType, modelKey, conversationID string) ([]byte, error) {
	if userType == "" {
		userType = "personal_professional_trial"
	}
	// 深拷贝模板
	body := deepCopyMap(basepromptTemplate)

	msgs := normalizeRoles(req.Messages)

	model := req.Model
	keepReasoning := isDeepseekModel(model, modelKey)
	systemText, flat, images := flattenMessages(msgs, keepReasoning)

	// 模板只保留 system 基座
	tmplMsgs, _ := body["messages"].([]any)
	var tmplSystem []any
	for _, m := range tmplMsgs {
		md, ok := m.(map[string]any)
		if ok && md["role"] == "system" {
			tmplSystem = append(tmplSystem, m)
		}
	}
	if systemText == "" {
		body["messages"] = tmplSystem
	} else {
		body["messages"] = []any{map[string]any{"role": "system", "content": systemText}}
	}
	body["messages"] = append(body["messages"].([]any), toAnySlice(flat)...)

	// 最新用户提示词（chat_context 高亮 + business 会话名）
	prompt := ""
	for i := len(flat) - 1; i >= 0; i-- {
		if flat[i]["role"] == "user" {
			switch c := flat[i]["content"].(type) {
			case string:
				prompt = c
			case []any:
				var ts []string
				for _, p := range c {
					if pd, ok := p.(map[string]any); ok && pd["type"] == "text" {
						ts = append(ts, fmt.Sprintf("%v", pd["text"]))
					}
				}
				prompt = strings.Join(ts, "\n")
			}
			if prompt != "" {
				break
			}
		}
	}

	nid := newUUID()
	body["request_id"] = nid
	if conversationID != "" {
		body["chat_record_id"] = conversationID
	} else {
		body["chat_record_id"] = nid
	}
	body["request_set_id"] = newUUID()
	body["session_id"] = newUUID()
	body["stream"] = true
	body["agent_id"] = "agent_common"
	body["aliyun_user_type"] = userType

	// model_config（目录元数据 + 动态 key）
	meta := MetaFor(modelKey)
	mc := map[string]any{}
	if old, ok := body["model_config"].(map[string]any); ok {
		mc = old
	}
	mc["key"] = modelKey
	if meta.Display != "" {
		mc["display_name"] = meta.Display
	} else {
		mc["display_name"] = modelKey
	}
	mc["model"] = ""
	mc["format"] = "openai"
	mc["is_vl"] = meta.VL
	mc["is_reasoning"] = meta.Reasoning
	mc["api_key"] = ""
	mc["url"] = ""
	mc["source"] = "system"
	if meta.Ctx > 0 {
		mc["max_input_tokens"] = meta.Ctx
	} else {
		mc["max_input_tokens"] = 180000
	}
	body["model_config"] = mc

	// chat_context
	cc := map[string]any{}
	if old, ok := body["chat_context"].(map[string]any); ok {
		cc = old
	}
	txt := map[string]any{}
	if old, ok := cc["text"].(map[string]any); ok {
		txt = old
	}
	txt["text"] = prompt
	cc["text"] = txt
	extra := map[string]any{}
	if old, ok := cc["extra"].(map[string]any); ok {
		extra = old
	}
	oc := map[string]any{}
	if old, ok := extra["originalContent"].(map[string]any); ok {
		oc = old
	}
	oc["text"] = prompt
	extra["originalContent"] = oc
	mcCopy := map[string]any{}
	for k, v := range mc {
		mcCopy[k] = v
	}
	extra["modelConfig"] = mcCopy
	cc["extra"] = extra
	if len(images) > 0 {
		// 与源项目默认一致：不填顶层冗余（上游只读 messages 里的 parts）
		_ = images
	}
	body["chat_context"] = cc

	// parameters
	params := map[string]any{}
	if old, ok := body["parameters"].(map[string]any); ok {
		params = old
	}
	maxTok := req.MaxTokens
	if maxTok == 0 {
		maxTok = req.MaxCompletionTok
	}
	if maxTok > 0 {
		if maxTok > 32768 {
			maxTok = 32768
		}
		params["max_tokens"] = maxTok
	}
	if eff, _ := NormalizeReasoningEffort(req.ReasoningEffort, meta); eff != "" {
		params["reasoning_effort"] = eff
	}
	body["parameters"] = params

	// tools：客户端给了就用客户端的，否则置空（不把模板自带的 agent 工具泄漏出去）
	if len(req.Tools) > 0 {
		body["tools"] = normalizeTools(req.Tools)
	} else {
		body["tools"] = []any{}
	}

	// business 会话卡片
	biz := map[string]any{}
	if old, ok := body["business"].(map[string]any); ok {
		biz = old
	}
	if conversationID != "" {
		biz["id"] = conversationID
	} else {
		biz["id"] = newUUID()
	}
	if _, ok := biz["begin_at"]; !ok {
		biz["begin_at"] = time.Now().UnixMilli()
	}
	biz["name"] = prompt
	if len([]rune(prompt)) > 30 {
		biz["name"] = string([]rune(prompt)[:30])
	}
	if biz["name"] == "" {
		biz["name"] = "chat"
	}
	if _, ok := biz["product"]; !ok {
		biz["product"] = "cli"
	}
	if _, ok := biz["type"]; !ok {
		biz["type"] = "agent"
	}
	if _, ok := biz["stage"]; !ok {
		biz["stage"] = "start"
	}
	biz["model_key"] = modelKey
	biz["version"] = CosyVersion
	body["business"] = biz

	return json.Marshal(body)
}

func normalizeRoles(messages []map[string]any) []map[string]any {
	out := make([]map[string]any, 0, len(messages))
	for _, m := range messages {
		if m == nil {
			continue
		}
		item := map[string]any{}
		for k, v := range m {
			item[k] = v
		}
		if role, _ := item["role"].(string); role == "developer" {
			item["role"] = "system"
		}
		out = append(out, item)
	}
	return out
}

// normalizeTools 把顶层 name 型工具定义包成 Chat Completions function schema。
func normalizeTools(tools []map[string]any) []any {
	out := []any{}
	for _, t := range tools {
		kind, _ := t["type"].(string)
		if kind != "" && kind != "function" {
			continue // namespace / web_search 等类型上游无法表达，丢弃
		}
		if _, hasFn := t["function"]; !hasFn {
			if name, ok := t["name"].(string); ok && name != "" {
				fn := map[string]any{
					"name":        name,
					"description": t["description"],
					"parameters":  t["parameters"],
				}
				if s, ok := t["strict"].(bool); ok {
					fn["strict"] = s
				}
				out = append(out, map[string]any{"type": "function", "function": fn})
				continue
			}
		}
		out = append(out, t)
	}
	return out
}

func deepCopyMap(m map[string]any) map[string]any {
	b, _ := json.Marshal(m)
	var out map[string]any
	_ = json.Unmarshal(b, &out)
	return out
}

func toAnySlice(list []map[string]any) []any {
	out := make([]any, 0, len(list))
	for _, m := range list {
		out = append(out, m)
	}
	return out
}
