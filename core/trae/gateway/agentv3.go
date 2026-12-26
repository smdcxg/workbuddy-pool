package gateway

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Trae CN 自 2026-12 起对部分账号的 llm_utils_chat 一律回 4011（账号级端点限制），
// 官方客户端的对话走 agent-v3 任务通道 /api/agent/v3/create_agent_task，同账号同设备可用。
const (
	agentV3Path    = "/api/agent/v3/create_agent_task"
	agentV3Version = "3.4.38"
	agentV3Code    = "20261124"
	v3OldImage     = "[历史图片（早前轮次已发过，本轮未重新附上）]"
)

var agentV3Hosts = []string{
	"https://api5-normal.mchost.guru",
	"https://trae-api-cn.mchost.guru",
}

// Trae 客户端内置的 AES-256-GCM 密钥（前 8 字节与 X-Request-Pin 异或后作实际密钥）。
var traeV3BaseKey = mustHex("6195f24ca4d430f8a4833de7db8dac37d148a084e7464a351ffa68585c16b955")

func mustHex(s string) []byte {
	b, err := hex.DecodeString(s)
	if err != nil {
		panic(err)
	}
	return b
}

func sealV3Body(plain []byte) (body, pin, at string, err error) {
	salt := make([]byte, 8)
	nonce := make([]byte, 12)
	if _, err = rand.Read(salt); err != nil {
		return
	}
	if _, err = rand.Read(nonce); err != nil {
		return
	}
	at = strconv.FormatInt(time.Now().Unix(), 10)
	key := make([]byte, len(traeV3BaseKey))
	copy(key, traeV3BaseKey)
	for i := 0; i < 8 && i < len(key); i++ {
		key[i] ^= salt[i]
	}
	block, e := aes.NewCipher(key)
	if e != nil {
		err = e
		return
	}
	gcm, e := cipher.NewGCM(block)
	if e != nil {
		err = e
		return
	}
	sealed := gcm.Seal(nonce, nonce, plain, []byte(at))
	return base64.StdEncoding.EncodeToString(sealed), hex.EncodeToString(salt), at, nil
}

// v3Device 返回 agent-v3 请求使用的设备标识：15 位数字 deviceId + 64 位 hex machineId（与官方客户端一致）。
func v3Device(acct *Account) (deviceID, machineID string) {
	deviceID = strings.TrimSpace(acct.DeviceID)
	if !isAllDigits(deviceID) || len(deviceID) != 15 {
		if deviceID == "" && acct.UID == "" {
			deviceID = ""
		} else {
			sum := sha256.Sum256([]byte("trae-cn-device\x00" + deviceID + "\x00" + acct.UID))
			n := new(big.Int).SetBytes(sum[:15])
			mod := new(big.Int).SetUint64(900000000000000)
			n.Mod(n, mod)
			n.Add(n, new(big.Int).SetUint64(100000000000000))
			deviceID = n.String()
		}
	}
	machineID = strings.TrimSpace(acct.MachineID)
	if !isHex64(machineID) {
		sum := sha256.Sum256([]byte("trae-cn-machine\x00" + machineID + "\x00" + acct.UID))
		machineID = hex.EncodeToString(sum[:])
	}
	return
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func isHex64(s string) bool {
	if len(s) != 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func randHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func uuidDash() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	h := hex.EncodeToString(b)
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

func v3Headers(acct *Account, pin, at string) http.Header {
	dev, mid := v3Device(acct)
	trace := randHex(16)
	span := randHex(8)
	h := http.Header{}
	h.Set("Content-Type", "application/json")
	h.Set("Accept", "text/event-stream")
	h.Set("User-Agent", "TraeClient/TTNet")
	h.Set("Authorization", "Cloud-IDE-JWT "+acct.Token)
	h.Set("X-Cloudide-Token", acct.Token)
	h.Set("X-Ide-Token", acct.Token)
	h.Set("X-Uid", acct.UID)
	h.Set("X-App-Id", appID)
	h.Set("App-Version", agentV3Version)
	h.Set("X-App-Version", agentV3Version)
	h.Set("X-Ide-Version", agentV3Version)
	h.Set("X-Ide-Version-Code", agentV3Code)
	h.Set("X-App-Version-Code", agentV3Code)
	h.Set("X-Ide-Version-Type", "stable")
	h.Set("X-Plugin-Channel", "stable_cn")
	h.Set("Package-Type", "stable_cn")
	h.Set("X-Device-Id", dev)
	h.Set("X-Machine-Id", mid)
	h.Set("X-Device-Type", "windows")
	h.Set("X-Device-Cpu", "Intel")
	h.Set("X-OS-Version", "Windows 11 Pro")
	h.Set("X-Device-Brand", "ASUS%20TUF%20Gaming%20A15%20FA507RM_FA507RM")
	h.Set("Request-Traffic-Type", "prod")
	h.Set("X-User-Region", "CN")
	h.Set("X-Harness", "1")
	h.Set("X-Bridge-Transport", "aha")
	h.Set("X-Agent-Host-Type", "0")
	h.Set("X-Lgw-Req-Sdk-Type", "3")
	h.Set("X-Custom-Trace-Id", trace)
	h.Set("Traceparent", "00-"+trace+"-"+span+"-01")
	h.Set("X-Flow-Traceparent", "04-"+trace+"-"+span+"-01")
	h.Set("X-Request-Id", "req_"+uuidDash())
	h.Set("X-Trae-Request-Id", uuidDash())
	h.Set("X-Request-Pin", pin)
	h.Set("X-Requested-At", at)
	h.Set("X-Requested-At-Ms", strconv.FormatInt(time.Now().UnixMilli(), 10))
	// 2026-12-26 起上游网关校验这两个 SDK 头，缺任一即回 403 access_rejected [U002]。
	h.Set("X-Helios", "1:abc:def")
	h.Set("X-Medusa", "mabc")
	return h
}

func v3IsImage(p map[string]any) bool {
	if p == nil {
		return false
	}
	t, _ := p["type"].(string)
	switch t {
	case "image_url", "image", "input_image":
		return true
	}
	if v, ok := p["image_url"]; ok && v != nil {
		return true
	}
	return false
}

func v3PartText(p any) string {
	switch v := p.(type) {
	case string:
		return v
	case map[string]any:
		t, _ := v["type"].(string)
		if t == "text" || t == "input_text" || t == "output_text" || (t == "" && v["text"] != nil) || (t == "" && v["content"] != nil) {
			if s, ok := v["text"].(string); ok {
				return s
			}
			if s, ok := v["content"].(string); ok {
				return s
			}
			return str(v["text"])
		}
	}
	return ""
}

func v3Parts(raw json.RawMessage) []any {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return nil
	}
	var single any
	if json.Unmarshal(raw, &single) != nil {
		return []any{s}
	}
	switch v := single.(type) {
	case string:
		return []any{v}
	case []any:
		return v
	default:
		return []any{v}
	}
}

func v3Said(raw json.RawMessage) string {
	lines := []string{}
	for _, p := range v3Parts(raw) {
		if m, ok := p.(map[string]any); ok && v3IsImage(m) {
			lines = append(lines, v3OldImage)
			continue
		}
		if t := v3PartText(p); t != "" {
			lines = append(lines, t)
		}
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func v3ParseToolCalls(raw json.RawMessage) []map[string]any {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return nil
	}
	var arr []map[string]any
	if json.Unmarshal(raw, &arr) != nil {
		return nil
	}
	return arr
}

// flattenV3 把 OpenAI 对话压成 agent-v3 的单个 prompt + 系统规则；当前轮带图片时返回 false。
func flattenV3(msgs []chatMessage) (prompt, system string, ok bool) {
	turn := len(msgs)
	for turn > 0 && strings.EqualFold(strings.TrimSpace(msgs[turn-1].Role), "user") {
		turn--
	}
	for i := turn; i < len(msgs); i++ {
		for _, p := range v3Parts(msgs[i].Content) {
			if m, isMap := p.(map[string]any); isMap && v3IsImage(m) {
				return "", "", false
			}
		}
	}
	names := map[string]string{}
	for _, m := range msgs {
		for _, c := range v3ParseToolCalls(m.ToolCalls) {
			id := str(c["id"])
			fn, _ := c["function"].(map[string]any)
			name := str(c["name"])
			if fn != nil {
				name = str(fn["name"])
			}
			if id != "" && name != "" {
				names[id] = name
			}
		}
	}
	var blocks, systems []string
	for _, m := range msgs {
		role := strings.ToLower(strings.TrimSpace(m.Role))
		if role == "" {
			role = "user"
		}
		switch role {
		case "system", "developer":
			if t := v3Said(m.Content); t != "" {
				systems = append(systems, t)
			}
		case "user":
			blocks = append(blocks, "User: "+v3Said(m.Content))
		case "assistant":
			t := v3Said(m.Content)
			out := "Assistant:"
			if t != "" {
				out = "Assistant: " + t
			}
			for _, c := range v3ParseToolCalls(m.ToolCalls) {
				fn, _ := c["function"].(map[string]any)
				name := str(c["name"])
				if fn != nil {
					name = str(fn["name"])
				}
				name = strings.TrimSpace(name)
				args := ""
				var rawArgs any
				if fn != nil {
					rawArgs = fn["arguments"]
				}
				switch v := rawArgs.(type) {
				case string:
					args = v
				case nil:
					args = ""
				default:
					if b, err := json.Marshal(v); err == nil {
						args = string(b)
					}
				}
				out += fmt.Sprintf("\n[Assistant called tool %s (call_id=%s) with arguments: %s]", name, str(c["id"]), args)
			}
			blocks = append(blocks, out)
		case "tool", "function":
			id := strings.TrimSpace(m.ToolCallID)
			name := strings.TrimSpace(m.Name)
			if name == "" {
				name = names[id]
			}
			label := "Tool result (call_id=" + id
			if name != "" {
				label += ", name=" + name
			}
			label += "):\n"
			blocks = append(blocks, label+v3Said(m.Content))
		default:
			blocks = append(blocks, role+": "+v3Said(m.Content))
		}
	}
	if len(blocks) == 0 {
		return "", "", false
	}
	return strings.Join(blocks, "\n\n"), strings.Join(systems, "\n\n"), true
}

// v3Tools 把 OpenAI tools 转成 agent-v3 的 MCP server "client" 工具清单。
func v3Tools(req *chatRequest) (list []map[string]any, names map[string][]string) {
	names = map[string][]string{}
	rawTools := strings.TrimSpace(string(req.Tools))
	if rawTools == "" || rawTools == "null" || rawTools == "[]" {
		return []map[string]any{}, names
	}
	only := ""
	choiceRaw := strings.TrimSpace(string(req.ToolChoice))
	if choiceRaw != "" && choiceRaw != "null" {
		var cs string
		if json.Unmarshal(req.ToolChoice, &cs) == nil {
			c := strings.TrimSpace(cs)
			if c == "none" {
				return []map[string]any{}, names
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
		return []map[string]any{}, names
	}
	seen := map[string]bool{}
	converted := []map[string]any{}
	declared := []string{}
	for _, t := range arr {
		fn, ok := t["function"].(map[string]any)
		if !ok || fn == nil {
			fn = t
		}
		name := strings.TrimSpace(str(fn["name"]))
		if name == "" || seen[name] || (only != "" && name != only) {
			continue
		}
		seen[name] = true
		var schema string
		if params, exists := fn["parameters"]; exists && params != nil {
			if s, ok := params.(string); ok {
				schema = s
			} else if b, err := json.Marshal(params); err == nil {
				schema = string(b)
			}
		}
		if schema == "" {
			schema = `{"type":"object","properties":{}}`
		}
		converted = append(converted, map[string]any{
			"name":         name,
			"full_label":   "client_" + name,
			"description":  str(fn["description"]),
			"input_schema": schema,
		})
		declared = append(declared, name)
	}
	if len(converted) == 0 {
		return []map[string]any{}, names
	}
	list = []map[string]any{{
		"server_name":               "client",
		"defer_loading_server_name": "client",
		"tools":                     converted,
	}}
	names["client"] = declared
	return list, names
}

func v3DeclaredTools(req *chatRequest) map[string]bool {
	out := map[string]bool{}
	rawTools := strings.TrimSpace(string(req.Tools))
	if rawTools == "" || rawTools == "null" {
		return out
	}
	var arr []map[string]any
	if json.Unmarshal(req.Tools, &arr) != nil {
		return out
	}
	for _, t := range arr {
		fn, ok := t["function"].(map[string]any)
		if !ok || fn == nil {
			fn = t
		}
		if name := strings.TrimSpace(str(fn["name"])); name != "" {
			out[name] = true
		}
	}
	return out
}

func v3Variables(acct *Account, dev, model, prompt, system string) map[string]any {
	now := time.Now().In(time.FixedZone("CST", 8*3600))
	stamp := now.Format("20060102") + " 00:00:00, " + now.Weekday().String()
	var sys any
	if system != "" {
		sys = system
	}
	return map[string]any{
		"agent_name": "Agent", "agent_type": "solo_agent", "is_solo_mode": true, "is_in_chat_mode": false, "is_in_plan_v2": true,
		"finish_tool_name": "finish", "response_can_be_text": true, "native_function_call": true, "is_auto_mode": false,
		"powered_by": model, "date": now.Format("2006-01-02"), "current_time": stamp, "user_timezone": "Asia/Shanghai",
		"workspace_folder": "", "workspace_folders": "", "workspace_rule": "", "global_rule": "", "left_turns": nil,
		"enable_multi_agent_reader": false, "sub_agents": nil, "parent_agent_instruction": nil, "user_auto_run_prompt": nil,
		"custom_agent_prompt": sys, "system_type": "Windows", "locale": "zh-cn", "language_settings": "zh-cn",
		"environment_context": "", "os_version": "Windows 11 Pro", "available_commands": nil, "actived_environments": "",
		"supported_environments": "", "init_env_enabled": "true", "has_terminal_info": true, "max_terminals_count": 5,
		"available_terminals_count": 0,
		"available_terminals":       "<available_terminal>\nNo available terminals. Running command will automatically create a new terminal.\n</available_terminal>",
		"terminal_shell_type":       "powershell7+", "memory_info": nil, "project_chat_memory_folder": "", "chat_memory_folder": "",
		"project_id_for_chat_memory": "", "enable_chat_memory_with_history": false, "enable_todo_list": true, "empty_todo_list": true,
		"current_filename": "", "brand": "Trae", "hash_workspace": false, "hash_code": 0, "hash_file": 0, "hash_folder": 0,
		"is_command": false, "identifier": "", "is_inline_chat": false, "badge_clickable": true, "workspace_path": "", "file_path": nil,
		"is_workspace_folder_changed": false, "is_worktree": false, "home_dir": "", "unique_user_id": dev,
		"workspace_id": "", "user_data_dir": "", "skills_dir": nil, "vm_session_base_dir": nil, "work_dir": nil, "upload_dir": nil,
		"design_libraries_dir": nil, "enable_terminal_tool": nil, "enable_plan_mode": nil, "language": "", "raw_input": prompt,
		"input": prompt, "doc_type": "", "sandbox_mode_enabled": "true", "sandbox_filesystem_config": "", "sandbox_network_config": nil,
		"ralph_loop_context": nil, "is_scheduled_task": nil,
	}
}

// buildV3Body 组装 create_agent_task 请求体；当前请求无法承载（带图片/空对话）时返回 false。
func buildV3Body(acct *Account, modelKey string, req *chatRequest) (map[string]any, bool) {
	prompt, system, ok := flattenV3(req.Messages)
	if !ok {
		return nil, false
	}
	dev, _ := v3Device(acct)
	queryBytes, _ := json.Marshal([]map[string]any{{"type": "text", "data": map[string]any{"content": prompt}}})
	query := string(queryBytes)
	toolsList, toolsNames := v3Tools(req)
	var rawRules []map[string]any
	if system != "" {
		rawRules = []map[string]any{{"file_path": "SYSTEM_INSTRUCTIONS.md", "content": system, "rule_type": "always_apply"}}
	} else {
		rawRules = []map[string]any{}
	}
	varsBytes, _ := json.Marshal(v3Variables(acct, dev, modelKey, prompt, system))
	uid := acct.UID
	// agent-v3 的 config_name/model_name 必须是基础模型名（带 -max 的只作展示 id 使用）。
	body := map[string]any{
		"agent_id": nil, "tunnel_id": nil, "is_custom_model": false, "provider": "",
		"conversation_id": uuidDash(),
		"session_id":      randHex(12),
		"user_id":         uid, "device_id": dev,
		"ide_version": agentV3Version, "plugin_channel": "stable_cn",
		"agent_type": "solo_agent", "function": "solo_agent", "config_name": modelKey, "model_name": modelKey, "config_source": 1,
		"agent_version": "v3", "mode_type": 2, "is_solo_mode": true, "session_type": "side_chat", "permission_profile_id": "auto_approval",
		"extra": map[string]any{"auth_token": acct.Token, "user_scope": "marscode"},
		"query": query,
		"user_input": map[string]any{
			"id":       randHex(12),
			"messages": []map[string]any{{"type": "text", "text_content": prompt}},
			"query":    query,
		},
		"history_id_list": []any{}, "missing_history": nil, "available_tool_list": []any{},
		"mcp_tool_list": toolsList, "mcp_tool_name": toolsNames,
		"render_context": map[string]any{"variables": string(varsBytes), "references": map[string]any{}},
		"request_seq":    1, "queue_id": nil, "custom_agent_list": []any{}, "custom_subagent_info": map[string]any{},
		"extra_config": map[string]any{
			"disable_parallel_agent": true, "enable_todo_list": true, "enable_core_memory": false,
			"enable_ask_user_question_tool_user_config": true, "enable_init_command_user_config": false,
			"enable_chat_memory_user_config": false, "enable_cloud_memory_client_config": false,
			"disable_exit_plan_mode_tool": true, "visible_session_ids": nil, "hooks_configured": false,
		},
		"skill_list": []any{}, "skill_list_changed": false, "access_type": 0, "is_remote_req": false, "mcp_folder_base_path": "",
		"enable_decouple_model_extra_config": true, "history_message_limit": 600,
		"raw_rules": rawRules,
	}
	return body, true
}

func (s *Server) postAgentV3(ctx context.Context, acct *Account, body64, pin, at string) (*http.Response, error) {
	client, err := s.clientFor(acct.Proxy)
	if err != nil {
		return nil, err
	}
	var lastErr error
	var lastResp *http.Response
	for _, host := range agentV3Hosts {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, host+agentV3Path, strings.NewReader(body64))
		if err != nil {
			lastErr = err
			continue
		}
		req.Header = v3Headers(acct, pin, at)
		resp, err := client.Do(req)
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
		lastResp = resp
		break
	}
	if lastResp != nil {
		return lastResp, nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("agent-v3 请求失败")
	}
	return nil, lastErr
}

func (s *Server) tryAgentV3(w http.ResponseWriter, r *http.Request, acct *Account, modelKey string, req *chatRequest) bool {
	if modelKey == "" || strings.EqualFold(modelKey, "auto") {
		return false
	}
	body, ok := buildV3Body(acct, modelKey, req)
	if !ok {
		return false
	}
	plain, err := json.Marshal(body)
	if err != nil {
		return false
	}
	body64, pin, at, err := sealV3Body(plain)
	if err != nil {
		return false
	}
	resp, err := s.postAgentV3(r.Context(), acct, body64, pin, at)
	if err != nil {
		s.logf("Trae agent-v3 请求失败（%s）: %v", acct.UID, err)
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		s.logf("Trae agent-v3 HTTP %d（%s）: %s", resp.StatusCode, acct.UID, truncate(string(raw), 200))
		return false
	}
	declared := v3DeclaredTools(req)
	if req.Stream {
		return s.relayV3(w, resp, req.Model, acct, declared)
	}
	return s.aggregateV3(w, resp, req.Model, acct, declared)
}
