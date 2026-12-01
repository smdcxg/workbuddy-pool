package gateway

import (
	_ "embed"
	"encoding/json"
	"strings"
)

//go:embed assets/catalog-intl.json
var catalogIntlJSON []byte

// ModelEntry 官方模型目录的一个条目（精简字段，与 qoder2api-hub 快照同源）。
type ModelEntry struct {
	Key           string   `json:"key"`
	Display       string   `json:"display"`
	Ctx           int      `json:"ctx"`
	Reasoning     bool     `json:"reasoning"`
	VL            bool     `json:"vl"`
	Efforts       []string `json:"efforts"`
	DefaultEffort string   `json:"defaultEffort"`
}

var catalogIntl = mustLoadCatalog()

func mustLoadCatalog() []ModelEntry {
	var out []ModelEntry
	if err := json.Unmarshal(catalogIntlJSON, &out); err != nil {
		panic("gateway: catalog-intl.json 解析失败: " + err.Error())
	}
	return out
}

// Catalog 返回国际版模型目录快照。
func Catalog() []ModelEntry { return catalogIntl }

// ResolveModelKey 把客户端写的模型名解析成上游 key：先按 key 精确匹配，
// 再按显示名（大小写不敏感）匹配；未命中原样返回（透传语义）。
func ResolveModelKey(model string) string {
	raw := strings.TrimSpace(model)
	if raw == "" {
		return raw
	}
	for _, m := range catalogIntl {
		if m.Key == raw {
			return m.Key
		}
	}
	low := strings.ToLower(raw)
	for _, m := range catalogIntl {
		if strings.ToLower(m.Display) == low {
			return m.Key
		}
	}
	return raw
}

// MetaFor 返回某上游 key 的目录元数据（未命中返回零值）。
func MetaFor(key string) ModelEntry {
	for _, m := range catalogIntl {
		if m.Key == key {
			return m
		}
	}
	return ModelEntry{Key: key, Display: key, Ctx: 180000}
}

// NormalizeReasoningEffort 把客户端档位归一到模型官方支持集合（与上游
// 行为对齐：不支持的档位不报错、直接忽略，这里改为映射到最近合法档）。
func NormalizeReasoningEffort(effort string, meta ModelEntry) (string, string) {
	e := strings.ToLower(strings.TrimSpace(effort))
	if e == "" {
		return "", ""
	}
	switch e {
	case "none", "off", "disabled", "disable", "false", "0", "no":
		return "none", ""
	}
	if len(meta.Efforts) == 0 {
		// 模型没有档位表（路由器/未知模型）：原样透传
		return e, ""
	}
	for _, s := range meta.Efforts {
		if s == e {
			return e, ""
		}
	}
	rank := map[string]int{"none": 0, "minimal": 1, "low": 2, "medium": 3, "high": 4, "xhigh": 5, "max": 6}
	want, ok := rank[e]
	if !ok {
		d := meta.DefaultEffort
		if d == "" {
			d = meta.Efforts[0]
		}
		return d, "unknown level -> " + d
	}
	best := ""
	bestKey := 1 << 30
	for _, c := range meta.Efforts {
		if _, ok2 := rank[c]; !ok2 {
			continue
		}
		dist := abs(rank[c] - want)
		if meta.DefaultEffort != "" {
			dist = dist*10 + abs(rank[c]-rank[meta.DefaultEffort])
		}
		if dist < bestKey {
			bestKey = dist
			best = c
		}
	}
	if best == "" {
		return "", "dropped"
	}
	if best == e {
		return e, ""
	}
	return best, "unsupported level " + e + " -> " + best
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
