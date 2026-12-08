package hub

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"

	"workbuddy-pool/core/store"
)

// tokenUsage 是从上游响应里旁路截获的 token 用量。
type tokenUsage struct {
	Prompt     int
	Completion int
	Total      int
	Est        bool
}

// usageTap 在转发响应时保留尾部数据，结束时从中提取最后一次 usage。
// 流式只保留尾部 256KB，非流式最多 8MB，避免长对话占内存。
type usageTap struct {
	buf    []byte
	max    int
	stream bool
}

func newUsageTap(stream bool) *usageTap {
	max := 8 << 20
	if stream {
		max = 2 << 20 // 流式保留完整文本用于缺 usage 时的字符估算
	}
	return &usageTap{max: max, stream: stream}
}

// Bytes 返回旁路缓存的响应内容副本。
func (t *usageTap) Bytes() []byte {
	return append([]byte(nil), t.buf...)
}

func (t *usageTap) Write(p []byte) {
	if len(p) >= t.max {
		t.buf = append(t.buf[:0], p[len(p)-t.max:]...)
		return
	}
	t.buf = append(t.buf, p...)
	if len(t.buf) > t.max {
		t.buf = append(t.buf[:0], t.buf[len(t.buf)-t.max:]...)
	}
}

var usageRe = regexp.MustCompile(`"usage"\s*:\s*\{([^{}]*)\}`)

// Usage 取最后一次出现的 usage 对象（流式最后一帧通常带 usage）。
func (t *usageTap) Usage() tokenUsage {
	matches := usageRe.FindAllSubmatch(t.buf, -1)
	if len(matches) == 0 {
		return tokenUsage{}
	}
	var u tokenUsage
	for _, m := range matches {
		var obj map[string]json.RawMessage
		raw := append(append([]byte("{"), m[1]...), '}')
		if json.Unmarshal(raw, &obj) != nil {
			continue
		}
		num := func(keys ...string) int {
			for _, k := range keys {
				if v, ok := obj[k]; ok {
					var f float64
					if json.Unmarshal(v, &f) == nil {
						return int(f)
					}
				}
			}
			return 0
		}
		u = tokenUsage{
			Prompt:     num("prompt_tokens", "input_tokens"),
			Completion: num("completion_tokens", "output_tokens"),
			Total:      num("total_tokens"),
		}
		if u.Total == 0 {
			u.Total = u.Prompt + u.Completion
		}
	}
	return u
}

type usageBucket struct {
	Requests   int64 `json:"requests"`
	Prompt     int64 `json:"promptTokens"`
	Completion int64 `json:"completionTokens"`
	Estimated  bool  `json:"estimated,omitempty"`
}

type usageDisk struct {
	Days map[string]map[string]*usageBucket `json:"days"`
}

const usageKeepDays = 60

// usageStore 按「日期 → 平台|模型」聚合 token 用量，写入本地状态库。
type usageStore struct {
	st *store.Store
}

func newUsageStore(dataDir string, st *store.Store) *usageStore {
	if st == nil {
		if opened, err := store.Open(dataDir); err == nil {
			st = opened
		}
	}
	u := &usageStore{st: st}
	u.importLegacy(dataDir)
	return u
}

// importLegacy 把旧版 usage.json 导入状态库（只做一次），并清掉过期天数。
func (u *usageStore) importLegacy(dataDir string) {
	if u.st == nil {
		return
	}
	_ = u.st.ImportOnce("usage:hub", func() error {
		raw, err := os.ReadFile(filepath.Join(dataDir, "usage.json"))
		if err != nil {
			return nil // 没有旧数据可导
		}
		var d usageDisk
		if json.Unmarshal(raw, &d) != nil || len(d.Days) == 0 {
			return nil
		}
		for day, m := range d.Days {
			for key, b := range m {
				if b == nil {
					continue
				}
				if err := u.st.AddUsage(day, key, store.Bucket{
					Requests:   b.Requests,
					Prompt:     b.Prompt,
					Completion: b.Completion,
					Estimated:  b.Estimated,
				}); err != nil {
					return err
				}
			}
		}
		return nil
	})
	_ = u.st.PruneUsage(time.Now().AddDate(0, 0, -usageKeepDays).Format("2006-01-02"))
}

func (u *usageStore) Add(platform, model string, tu tokenUsage, at time.Time) {
	if u.st == nil {
		return
	}
	platform = strings.TrimSpace(platform)
	model = strings.TrimSpace(model)
	if model == "" {
		model = "unknown"
	}
	_ = u.st.AddUsage(at.Format("2006-01-02"), platform+"|"+model, store.Bucket{
		Requests:   1,
		Prompt:     int64(tu.Prompt),
		Completion: int64(tu.Completion),
		Estimated:  tu.Est,
	})
}

// View 返回最近 days 天的用量，按日期倒序、行内按 token 总量降序。
func (u *usageStore) View(prices map[string]ModelPrice, days int) []UsageDay {
	if days <= 0 {
		days = 7
	}
	if u.st == nil {
		return nil
	}
	all, err := u.st.Usage("")
	if err != nil {
		return nil
	}
	dates := make([]string, 0, len(all))
	for day := range all {
		dates = append(dates, day)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(dates)))
	if len(dates) > days {
		dates = dates[:days]
	}
	out := make([]UsageDay, 0, len(dates))
	for _, day := range dates {
		rows := make([]UsageRow, 0, len(all[day]))
		for key, b := range all[day] {
			platform, model := key, ""
			if i := strings.Index(key, "|"); i >= 0 {
				platform, model = key[:i], key[i+1:]
			}
			rows = append(rows, UsageRow{
				Platform:   platform,
				Model:      model,
				Requests:   b.Requests,
				Prompt:     b.Prompt,
				Completion: b.Completion,
				Total:      b.Prompt + b.Completion,
				Estimated:  b.Estimated,
				Cost:       priceFor(prices, model, b.Prompt, b.Completion),
			})
		}
		sort.Slice(rows, func(i, j int) bool { return rows[i].Total > rows[j].Total })
		d := UsageDay{Date: day, Rows: rows}
		for _, r := range rows {
			d.Requests += r.Requests
			d.Prompt += r.Prompt
			d.Completion += r.Completion
			d.Total += r.Total
			d.Estimated = d.Estimated || r.Estimated
			d.Cost += r.Cost
		}
		out = append(out, d)
	}
	return out
}

// tokenRates 是各类字符的 token/字符比例，按官方 tokenizer 实测：
// DeepSeek-V3、Qwen2.5、GLM-4 分别在其 HuggingFace 词表上跑中文/英文/
// 数字/标点/emoji 样本得到；default 取 o200k_base 实测值。
type tokenRates struct {
	han, punct, ascii, digit, other float64
}

var tokenRateTable = map[string]tokenRates{
	"deepseek": {han: 0.56, punct: 0.89, ascii: 0.19, digit: 0.34, other: 1.67},
	"qwen":     {han: 0.66, punct: 1.00, ascii: 0.19, digit: 1.00, other: 1.00},
	"glm":      {han: 0.62, punct: 0.89, ascii: 0.19, digit: 0.63, other: 2.50},
	"default":  {han: 0.75, punct: 0.89, ascii: 0.19, digit: 0.34, other: 1.58},
}

// modelFamily 按模型名猜分词器家族，只影响估算比例，不影响实际请求。
func modelFamily(model string) string {
	m := strings.ToLower(model)
	switch {
	case strings.Contains(m, "deepseek"):
		return "deepseek"
	case strings.Contains(m, "glm"):
		return "glm"
	case strings.Contains(m, "qwen"), strings.Contains(m, "qwq"), strings.Contains(m, "kimi"):
		return "qwen"
	case strings.Contains(m, "minimax"):
		return "glm"
	}
	return "default"
}

func isCJKPunct(r rune) bool {
	return (r >= 0x3000 && r <= 0x303F) ||
		(r >= 0xFF00 && r <= 0xFF65) ||
		(r >= 0x2010 && r <= 0x2027) ||
		r == 0x2026
}

// estimateTokensFor 用模型族系数估算 token 数。
func estimateTokensFor(model, s string) int {
	rates := tokenRateTable[modelFamily(model)]
	var score float64
	for _, r := range s {
		switch {
		case unicode.Is(unicode.Han, r):
			score += rates.han
		case isCJKPunct(r):
			score += rates.punct
		case r >= '0' && r <= '9':
			score += rates.digit
		case r < 128:
			score += rates.ascii
		default:
			score += rates.other
		}
	}
	n := int(math.Round(score))
	if n == 0 && score > 0 {
		n = 1
	}
	return n
}

// estimatePromptTokens 从请求 messages/tools 里提取文本估算输入 tokens。
func estimatePromptTokens(raw json.RawMessage, model string) int {
	if len(raw) == 0 {
		return 0
	}
	var msgs []map[string]any
	if json.Unmarshal(raw, &msgs) != nil {
		return 0
	}
	var b strings.Builder
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case string:
			b.WriteString(x)
		case []any:
			for _, e := range x {
				walk(e)
			}
		case map[string]any:
			for k, e := range x {
				if k == "role" || k == "type" {
					continue
				}
				walk(e)
			}
		}
	}
	for _, m := range msgs {
		if c, ok := m["content"]; ok {
			walk(c)
		}
		if tc, ok := m["tool_calls"]; ok {
			walk(tc)
		}
	}
	text := b.String()
	return estimateTokensFor(model, text)
}

// extractCompletionText 从流式 SSE 或非流式 JSON 里提取助手输出文本，用于估算。
func extractCompletionText(stream bool, data []byte) string {
	var b strings.Builder
	if stream {
		for _, line := range bytes.Split(data, []byte("\n")) {
			line = bytes.TrimSpace(line)
			if !bytes.HasPrefix(line, []byte("data:")) {
				continue
			}
			payload := bytes.TrimSpace(bytes.TrimPrefix(line, []byte("data:")))
			if len(payload) == 0 || bytes.Equal(payload, []byte("[DONE]")) {
				continue
			}
			var obj struct {
				Choices []struct {
					Delta struct {
						Content   string `json:"content"`
						Reasoning string `json:"reasoning_content"`
					} `json:"delta"`
				} `json:"choices"`
			}
			if json.Unmarshal(payload, &obj) != nil {
				continue
			}
			for _, ch := range obj.Choices {
				b.WriteString(ch.Delta.Content)
				b.WriteString(ch.Delta.Reasoning)
			}
		}
		return b.String()
	}
	var obj struct {
		Choices []struct {
			Message struct {
				Content   string `json:"content"`
				Reasoning string `json:"reasoning_content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if json.Unmarshal(data, &obj) == nil {
		for _, ch := range obj.Choices {
			b.WriteString(ch.Message.Content)
			b.WriteString(ch.Message.Reasoning)
		}
	}
	return b.String()
}

// priceFor 按 每百万 token 单价计算成本；模型名不区分大小写匹配。
func priceFor(prices map[string]ModelPrice, model string, prompt, completion int64) float64 {
	if len(prices) == 0 {
		return 0
	}
	p, ok := prices[model]
	if !ok {
		for k, v := range prices {
			if strings.EqualFold(k, model) {
				p, ok = v, true
				break
			}
		}
	}
	if !ok {
		return 0
	}
	return float64(prompt)/1e6*p.In + float64(completion)/1e6*p.Out
}
