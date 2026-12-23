package gateway

import "strings"

// ModelEntry 是 Trae 原生模型：Key 为上游 config_name，Display 为界面名。
type ModelEntry struct {
	Key      string `json:"key"`
	Display  string `json:"display"`
	Function string `json:"function,omitempty"`
}

var catalog = []ModelEntry{
	{Key: "auto", Display: "Auto", Function: "inline_chat"},
	{Key: "glm-5.4", Display: "GLM-5.4"},
	{Key: "glm-5.3", Display: "GLM-5.3"},
	{Key: "glm-5.3-flash", Display: "GLM-5.3-Flash"},
	{Key: "glm-5.3-flashx", Display: "GLM-5.3-FlashX"},
	{Key: "glm-5.1", Display: "GLM-5.1"},
	{Key: "glm-5", Display: "GLM-5"},
	{Key: "glm-5v-turbo", Display: "GLM-5V-Turbo"},
	{Key: "glm-4.7", Display: "GLM-4.7"},
	{Key: "deepseek-v4.1-flash-1214", Display: "DeepSeek-V4.1-Flash-1214", Function: "solo_agent_remote"},
	{Key: "deepseek-v4.1-flash", Display: "DeepSeek-V4.1-Flash"},
	{Key: "DeepSeek-V4-Pro-Official", Display: "DeepSeek-V4-Pro"},
	{Key: "DeepSeek-V4-Pro", Display: "DeepSeek-V4-Pro (Coder)"},
	{Key: "DeepSeek-V4-Flash", Display: "DeepSeek-V4-Flash"},
	{Key: "deepseek-V3.1", Display: "DeepSeek-V3.1-Terminus"},
	{Key: "kimi-k3.1-pro-highspeed", Display: "Kimi-K3.1-Pro-Highspeed"},
	{Key: "kimi-k3.1-pro", Display: "Kimi-K3.1-Pro"},
	{Key: "kimi-k3", Display: "Kimi-K3"},
	{Key: "kimi-k2.6", Display: "Kimi-K2.6"},
	{Key: "kimi-k2.5", Display: "Kimi-K2.5"},
	{Key: "qwen4-max", Display: "Qwen4-Max"},
	{Key: "qwen3.8-max", Display: "Qwen3.8-Max"},
	{Key: "qwen3.8-flash", Display: "Qwen3.8-Flash"},
	{Key: "qwen-3.7-plus", Display: "Qwen3.7-Plus"},
	{Key: "qwen-3.6-plus", Display: "Qwen3.6-Plus"},
	{Key: "qwen-3.5", Display: "Qwen3.5-Plus"},
	{Key: "qwen3-coder", Display: "Qwen3-Coder"},
	{Key: "minimax-m3.1-flash", Display: "MiniMax-M3.1-Flash"},
	{Key: "minimax-m3", Display: "MiniMax-M3"},
	{Key: "minimax-m2.7", Display: "MiniMax-M2.7"},
	{Key: "minimax-m2.5", Display: "MiniMax-M2.5"},
	{Key: "mimo-v2.6-pro", Display: "MiMo-V2.6-Pro"},
	{Key: "mimo-v2.6-flash", Display: "MiMo-V2.6-Flash"},
	{Key: "step-5-preview", Display: "Step-5-Preview"},
	{Key: "Doubao-Seed-2.1-Turbo", Display: "Seed-2.1-Turbo"},
	{Key: "Doubao-Seed-2.1-Pro", Display: "Seed-2.1-Pro"},
	{Key: "Doubao-Seed-Evolving", Display: "Seed-Evolving"},
	{Key: "Doubao-Seed-Code", Display: "Seed-Code"},
	{Key: "Doubao-Seed-2.0-Code", Display: "Doubao-Seed-2.0-Code"},
	{Key: "Doubao_1_6", Display: "Doubao-Seed-Code"},
	{Key: "doubao_1_8", Display: "Doubao-Seed-1.8"},
}

// Catalog 返回去掉 auto 的原生模型清单。
func Catalog() []ModelEntry {
	out := make([]ModelEntry, 0, len(catalog)-1)
	for _, m := range catalog {
		if m.Key == "auto" {
			continue
		}
		out = append(out, m)
	}
	return out
}

func normalize(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || (r >= 0x4e00 && r <= 0x9fff) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// ResolveModelKey 把客户端模型名解析为 (config_name, function)。
func ResolveModelKey(model string) (string, string) {
	raw := strings.TrimSpace(model)
	if raw == "" || strings.EqualFold(raw, "auto") {
		return "auto", "inline_chat"
	}
	for _, m := range catalog {
		if strings.EqualFold(m.Key, raw) || strings.EqualFold(m.Display, raw) {
			if m.Key == "auto" {
				return "auto", "inline_chat"
			}
			return m.Key, catalogFunction(m)
		}
	}
	n := normalize(raw)
	for _, m := range catalog {
		if m.Key == "auto" {
			continue
		}
		if normalize(m.Key) == n || normalize(m.Display) == n {
			return m.Key, catalogFunction(m)
		}
	}
	return raw, "solo_work_remote"
}

func catalogFunction(m ModelEntry) string {
	if strings.TrimSpace(m.Function) != "" {
		return m.Function
	}
	return "solo_work_remote"
}
