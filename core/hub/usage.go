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
	"sync"
	"time"
	"unicode"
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

// usageStore 按「日期 → 平台|模型」聚合 token 用量并落盘到 usage.json。
type usageStore struct {
	mu       sync.Mutex
	path     string
	days     map[string]map[string]*usageBucket
	dirty    bool
	lastSave time.Time
}

func newUsageStore(dataDir string) *usageStore {
	u := &usageStore{path: filepath.Join(dataDir, "usage.json"), days: map[string]map[string]*usageBucket{}}
	if raw, err := os.ReadFile(u.path); err == nil {
		var d usageDisk
		if json.Unmarshal(raw, &d) == nil && d.Days != nil {
			u.days = d.Days
		}
	}
	cutoff := time.Now().AddDate(0, 0, -usageKeepDays).Format("2006-01-02")
	for day := range u.days {
		if day < cutoff {
			delete(u.days, day)
		}
	}
	return u
}

func (u *usageStore) Add(platform, model string, tu tokenUsage, at time.Time) {
	platform = strings.TrimSpace(platform)
	model = strings.TrimSpace(model)
	if model == "" {
		model = "unknown"
	}
	key := platform + "|" + model
	day := at.Format("2006-01-02")
	u.mu.Lock()
	m := u.days[day]
	if m == nil {
		m = map[string]*usageBucket{}
		u.days[day] = m
	}
	b := m[key]
	if b == nil {
		b = &usageBucket{}
		m[key] = b
	}
	b.Requests++
	b.Prompt += int64(tu.Prompt)
	b.Completion += int64(tu.Completion)
	b.Estimated = b.Estimated || tu.Est
	u.dirty = true
	u.mu.Unlock()
}

// Flush 落盘用量；force=false 时最多每 10 秒写一次。
func (u *usageStore) Flush(force bool) {
	u.mu.Lock()
	if !u.dirty || (!force && time.Since(u.lastSave) < 10*time.Second) {
		u.mu.Unlock()
		return
	}
	u.dirty = false
	u.lastSave = time.Now()
	raw, err := json.MarshalIndent(usageDisk{Days: u.days}, "", "  ")
	path := u.path
	u.mu.Unlock()
	if err != nil {
		return
	}
	if os.MkdirAll(filepath.Dir(path), 0o700) != nil {
		return
	}
	tmp := path + ".tmp"
	if os.WriteFile(tmp, raw, 0o600) == nil {
		_ = os.Rename(tmp, path)
	}
}

// View 返回最近 days 天的用量，按日期倒序、行内按 token 总量降序。
func (u *usageStore) View(prices map[string]ModelPrice, days int) []UsageDay {
	if days <= 0 {
		days = 7
	}
	byDay := map[string][]UsageRow{}
	dates := make([]string, 0)
	u.mu.Lock()
	for day, m := range u.days {
		rows := make([]UsageRow, 0, len(m))
		for key, b := range m {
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
		byDay[day] = rows
		dates = append(dates, day)
	}
	u.mu.Unlock()

	sort.Sort(sort.Reverse(sort.StringSlice(dates)))
	if len(dates) > days {
		dates = dates[:days]
	}
	out := make([]UsageDay, 0, len(dates))
	for _, day := range dates {
		d := UsageDay{Date: day, Rows: byDay[day]}
		for _, r := range d.Rows {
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
