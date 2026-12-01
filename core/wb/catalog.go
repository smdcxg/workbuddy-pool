package wb

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
)

type ModelInfo struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	MaxInput      int    `json:"maxInput"`
	SupportsImage bool   `json:"supportsImage"`
	SupportsTool  bool   `json:"supportsTool"`
}

var nonChat = regexp.MustCompile(`(?i)codewise|image|video|kling|completion`)

// LoadCatalog 从 WorkBuddy 本地 product config 缓存里取可用聊天模型。
func LoadCatalog() []ModelInfo {
	home, _ := os.UserHomeDir()
	files, _ := filepath.Glob(filepath.Join(home, ".workbuddy", "cache", "acc-product-config-v3-*.json"))
	sort.Slice(files, func(i, j int) bool {
		si, _ := os.Stat(files[i])
		sj, _ := os.Stat(files[j])
		if si == nil || sj == nil {
			return false
		}
		return si.ModTime().After(sj.ModTime())
	})
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		var cfg struct {
			Models []struct {
				ID             string `json:"id"`
				Name           string `json:"name"`
				MaxInputTokens int    `json:"maxInputTokens"`
				SupportsImages bool   `json:"supportsImages"`
				SupportsTool   bool   `json:"supportsToolCall"`
			} `json:"models"`
		}
		if json.Unmarshal(raw, &cfg) != nil {
			continue
		}
		out := make([]ModelInfo, 0, len(cfg.Models))
		seen := map[string]bool{}
		for _, m := range cfg.Models {
			if m.ID == "" || seen[m.ID] || m.MaxInputTokens <= 0 || nonChat.MatchString(m.ID) {
				continue
			}
			seen[m.ID] = true
			name := m.Name
			if name == "" {
				name = m.ID
			}
			out = append(out, ModelInfo{m.ID, name, m.MaxInputTokens, m.SupportsImages, m.SupportsTool})
		}
		if len(out) > 0 {
			sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
			return out
		}
	}
	ids := []string{"fast-model", "balanced-model", "deep-model", "glm-5.4", "glm-5.3-flash",
		"kimi-k3.1-pro", "deepseek-v4-pro", "deepseek-v4.1-flash", "minimax-m3.1-flash", "hy4std"}
	out := make([]ModelInfo, 0, len(ids))
	for _, id := range ids {
		out = append(out, ModelInfo{ID: id, Name: id, MaxInput: 200000, SupportsTool: true})
	}
	return out
}
