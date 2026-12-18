package hub

import (
	"strings"
	"unicode"
)

// ModelAlias 是自定义模型：一个客户端模型名映射到各平台的原生模型 ID。
// Platform 非空时表示固定走该平台（workbuddy/qoder/trae），不再跟随置顶账号。
type ModelAlias struct {
	ID        string `json:"id"`
	Name      string `json:"name,omitempty"`
	WorkBuddy string `json:"workbuddy,omitempty"`
	Qoder     string `json:"qoder,omitempty"`
	Trae      string `json:"trae,omitempty"`
	Platform  string `json:"platform,omitempty"`
}

// ModelPrice 是模型单价（每百万 token，币种由用户自行统一）。
type ModelPrice struct {
	In  float64 `json:"in"`
	Out float64 `json:"out"`
}

// ChatRecord 是统一网关最近一次请求的记录（内存环，重启清空）。
type ChatRecord struct {
	ID         int64  `json:"id,omitempty"`
	At         string `json:"at"`
	Model      string `json:"model"`
	Native     string `json:"native,omitempty"`
	Platform   string `json:"platform,omitempty"`
	Account    string `json:"account,omitempty"`
	Status     int    `json:"status"`
	DurationMs int64  `json:"durationMs"`
	Prompt     int    `json:"promptTokens,omitempty"`
	Completion int    `json:"completionTokens,omitempty"`
	Total      int    `json:"totalTokens,omitempty"`
	Estimated  bool   `json:"estimated,omitempty"`
	Stream     bool   `json:"stream,omitempty"`
	Err        string `json:"error,omitempty"`

	// 请求/响应正文只在详情接口返回，不随列表下发。
	ReqText   string `json:"-"`
	ReqSize   int    `json:"-"`
	ReqTrunc  bool   `json:"-"`
	RespText  string `json:"-"`
	RespSize  int    `json:"-"`
	RespTrunc bool   `json:"-"`
	RespKind  string `json:"-"`
}

// RequestDetail 是单条请求的详情：日志字段 + 请求/响应正文（超长已截断）。
type RequestDetail struct {
	ChatRecord
	ReqText   string `json:"reqText,omitempty"`
	ReqSize   int    `json:"reqSize,omitempty"`
	ReqTrunc  bool   `json:"reqTrunc,omitempty"`
	RespText  string `json:"respText,omitempty"`
	RespSize  int    `json:"respSize,omitempty"`
	RespTrunc bool   `json:"respTrunc,omitempty"`
	RespKind  string `json:"respKind,omitempty"`
}

// UsageRow 是按平台+模型聚合的用量行。
type UsageRow struct {
	Platform   string  `json:"platform"`
	Model      string  `json:"model"`
	Requests   int64   `json:"requests"`
	Prompt     int64   `json:"promptTokens"`
	Completion int64   `json:"completionTokens"`
	Total      int64   `json:"totalTokens"`
	Estimated  bool    `json:"estimated,omitempty"`
	Cost       float64 `json:"cost"`
}

// UsageDay 是某一天的用量汇总，Rows 按 token 总量降序。
type UsageDay struct {
	Date       string     `json:"date"`
	Requests   int64      `json:"requests"`
	Prompt     int64      `json:"promptTokens"`
	Completion int64      `json:"completionTokens"`
	Total      int64      `json:"totalTokens"`
	Estimated  bool       `json:"estimated,omitempty"`
	Cost       float64    `json:"cost"`
	Rows       []UsageRow `json:"rows"`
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

func platformLabel(p string) string {
	switch p {
	case "workbuddy":
		return "WorkBuddy"
	case "qoder":
		return "Qoder"
	case "trae":
		return "Trae CN"
	}
	return p
}

func nonEmpty(vv ...string) string {
	for _, v := range vv {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
