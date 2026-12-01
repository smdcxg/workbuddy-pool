package hub

import (
	"strings"
	"unicode"
)

// ModelAlias 是自定义模型：一个客户端模型名映射到各平台的原生模型 ID。
type ModelAlias struct {
	ID        string `json:"id"`
	Name      string `json:"name,omitempty"`
	WorkBuddy string `json:"workbuddy,omitempty"`
	Qoder     string `json:"qoder,omitempty"`
	Trae      string `json:"trae,omitempty"`
}

// ModelView 是 /v1/models 输出的合并后模型。
type ModelView struct {
	ID        string   `json:"id"`
	Object    string   `json:"object"`
	Created   int      `json:"created"`
	OwnedBy   string   `json:"owned_by"`
	Name      string   `json:"name,omitempty"`
	Platforms []string `json:"platforms,omitempty"`
}

// ModelOption 是模型映射下拉的一项：Value 是真正写进映射的原生 ID，Label 供界面显示。
type ModelOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type modelSource struct {
	wbID   string
	qdID   string
	traeID string
}

func normalizeModelName(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func nonEmpty(vv ...string) string {
	for _, v := range vv {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
