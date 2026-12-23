package trae

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"workbuddy-pool/core/trae/gateway"
)

// Trae 把可调用模型分散在多个 SOLO function 下；同一模型用错 function 会回 4001/4011。
var traeWireFunctions = []string{
	"solo_work_remote",
	"solo_work_lite",
	"solo_agent_remote",
	"chat_v3",
	"solo_coder",
	"solo_agent",
}

type wireDirectoryRow struct {
	ConfigName  string
	DisplayName string
}

type wireDirectoryResp struct {
	ConfigInfoList []struct {
		ConfigName    string `json:"config_name"`
		DisplayConfig struct {
			DisplayName string `json:"display_name"`
		} `json:"display_config"`
	} `json:"config_info_list"`
}

// FunctionFor 返回某个模型在 Trae 上游应使用的 function；目录未刷新时默认走最宽的 solo_work_remote。
func (m *Manager) FunctionFor(modelKey string) string {
	key := strings.TrimSpace(modelKey)
	if key == "" || strings.EqualFold(key, "auto") {
		return ""
	}
	m.mu.Lock()
	fn := m.wireFn[key]
	if fn == "" {
		fn = m.wireFn[strings.ToLower(key)]
	}
	m.mu.Unlock()
	if fn != "" {
		return fn
	}
	if _, fam := gateway.ResolveModelKey(key); fam != "" && fam != "solo_work_remote" {
		return fam
	}
	return "solo_work_remote"
}

// RefreshWireFunctions 拉取五个 SOLO function 的模型目录，按优先级建立 config_name → function 映射。
func (m *Manager) RefreshWireFunctions(ctx context.Context) (int, error) {
	m.mu.Lock()
	list := append([]Account(nil), m.accounts...)
	m.mu.Unlock()
	var lastErr error
	for i := range list {
		a := list[i]
		if a.Disabled || ctx.Err() != nil {
			continue
		}
		tok, err := m.resolveToken(&a)
		if err != nil || tok == nil || tok.token == "" {
			if err != nil {
				lastErr = err
			}
			continue
		}
		client, err := m.clientFor(a.Proxy)
		if err != nil {
			lastErr = err
			continue
		}
		mapped := 0
		for _, fn := range traeWireFunctions {
			rows, ferr := fetchWireDirectory(ctx, client, a, tok.token, fn)
			if ferr != nil {
				lastErr = ferr
				continue
			}
			m.mu.Lock()
			for _, row := range rows {
				for _, key := range []string{row.ConfigName, strings.ToLower(row.ConfigName), strings.ToLower(row.DisplayName)} {
					if key == "" {
						continue
					}
					if _, exists := m.wireFn[key]; !exists {
						m.wireFn[key] = fn
						mapped++
					}
				}
			}
			m.mu.Unlock()
		}
		if mapped > 0 {
			return mapped, nil
		}
	}
	return 0, lastErr
}

func fetchWireDirectory(ctx context.Context, client *http.Client, a Account, token, fn string) ([]wireDirectoryRow, error) {
	body, _ := json.Marshal(map[string]any{
		"function":            fn,
		"config_names":        nil,
		"need_prompt":         false,
		"current_config_info": nil,
		"poly_prompt":         true,
		"mode_type":           nil,
		"agent_type":          nil,
	})
	var lastErr error
	for _, host := range agentHostsCN {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, host+modelListPath, bytes.NewReader(body))
		if err != nil {
			lastErr = err
			continue
		}
		h := buildHeaders(a, token, false)
		h.Del("X-Cloudide-Token")
		h.Del("x-uid")
		req.Header = h
		resp, err := client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			lastErr = fmt.Errorf("模型目录 HTTP %d: %s", resp.StatusCode, truncate(string(raw), 160))
			continue
		}
		var r wireDirectoryResp
		if err := json.Unmarshal(pickRaw(raw), &r); err != nil {
			lastErr = fmt.Errorf("模型目录解析失败: %w", err)
			continue
		}
		out := make([]wireDirectoryRow, 0, len(r.ConfigInfoList))
		for _, row := range r.ConfigInfoList {
			if strings.TrimSpace(row.ConfigName) == "" {
				continue
			}
			out = append(out, wireDirectoryRow{ConfigName: row.ConfigName, DisplayName: row.DisplayConfig.DisplayName})
		}
		return out, nil
	}
	return nil, lastErr
}
