package wb

import (
	"bufio"
	"encoding/json"
	"io"
	"sort"
	"strings"
	"time"
)

type toolCall struct {
	ID       string       `json:"id"`
	Type     string       `json:"type"`
	Function toolCallFunc `json:"function"`
	Index    int          `json:"index"`
}

type toolCallFunc struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type completionResp struct {
	ID      string             `json:"id"`
	Object  string             `json:"object"`
	Created int64              `json:"created"`
	Model   string             `json:"model"`
	Choices []completionChoice `json:"choices"`
	Usage   json.RawMessage    `json:"usage,omitempty"`
}

type completionChoice struct {
	Index        int           `json:"index"`
	Message      completionMsg `json:"message"`
	FinishReason string        `json:"finish_reason"`
}

type completionMsg struct {
	Role             string     `json:"role"`
	Content          *string    `json:"content"`
	ReasoningContent string     `json:"reasoning_content,omitempty"`
	ToolCalls        []toolCall `json:"tool_calls,omitempty"`
}

// aggregate 把上游 SSE 合并成一条非流式 chat.completion。
func aggregate(r io.Reader) (*completionResp, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64<<10), 8<<20)
	var (
		id, model, finish string
		created           int64
		content           strings.Builder
		reasoning         strings.Builder
		usage             json.RawMessage
		calls             = map[int]*toolCall{}
	)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "" || data == "[DONE]" {
			continue
		}
		var ch struct {
			ID      string          `json:"id"`
			Model   string          `json:"model"`
			Created int64           `json:"created"`
			Usage   json.RawMessage `json:"usage"`
			Choices []struct {
				Delta struct {
					Content          string     `json:"content"`
					ReasoningContent string     `json:"reasoning_content"`
					ToolCalls        []toolCall `json:"tool_calls"`
				} `json:"delta"`
				FinishReason string `json:"finish_reason"`
			} `json:"choices"`
		}
		if json.Unmarshal([]byte(data), &ch) != nil {
			continue
		}
		if ch.ID != "" {
			id = ch.ID
		}
		if ch.Model != "" {
			model = ch.Model
		}
		if ch.Created != 0 {
			created = ch.Created
		}
		if len(ch.Usage) > 0 && string(ch.Usage) != "null" {
			usage = ch.Usage
		}
		for _, c := range ch.Choices {
			content.WriteString(c.Delta.Content)
			reasoning.WriteString(c.Delta.ReasoningContent)
			for _, tc := range c.Delta.ToolCalls {
				cur := calls[tc.Index]
				if cur == nil {
					cur = &toolCall{Index: tc.Index, Type: "function"}
					calls[tc.Index] = cur
				}
				if tc.ID != "" {
					cur.ID = tc.ID
				}
				if tc.Type != "" {
					cur.Type = tc.Type
				}
				cur.Function.Name += tc.Function.Name
				cur.Function.Arguments += tc.Function.Arguments
			}
			if c.FinishReason != "" {
				finish = c.FinishReason
			}
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}

	msg := completionMsg{Role: "assistant", ReasoningContent: reasoning.String()}
	if content.Len() > 0 || len(calls) == 0 {
		s := content.String()
		msg.Content = &s
	}
	if len(calls) > 0 {
		idxs := make([]int, 0, len(calls))
		for i := range calls {
			idxs = append(idxs, i)
		}
		sort.Ints(idxs)
		for _, i := range idxs {
			c := calls[i]
			if c.ID == "" {
				c.ID = "call_" + randID(8)
			}
			c.Index = 0
			msg.ToolCalls = append(msg.ToolCalls, *c)
		}
	}
	if finish == "" {
		if len(msg.ToolCalls) > 0 {
			finish = "tool_calls"
		} else {
			finish = "stop"
		}
	}
	if created == 0 {
		created = time.Now().Unix()
	}
	if id == "" {
		id = "chatcmpl-" + randID(8)
	}
	return &completionResp{
		ID: id, Object: "chat.completion", Created: created, Model: model,
		Choices: []completionChoice{{Index: 0, Message: msg, FinishReason: finish}},
		Usage:   usage,
	}, nil
}
