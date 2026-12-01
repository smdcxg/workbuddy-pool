package trae

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"workbuddy-pool/core/wb"
)

type entUsageResp struct {
	Code                 int               `json:"code"`
	Message              string            `json:"message"`
	Msg                  string            `json:"msg"`
	TotalBalance         *float64          `json:"total_balance"`
	IsCreditsBilling     bool              `json:"is_credits_billing"`
	BalanceSummary       []balanceItem     `json:"balance_summary"`
	UserEntitlementPacks []entitlementPack `json:"user_entitlement_pack_list"`
}

type balanceItem struct {
	Source       int     `json:"source"`
	TotalBalance float64 `json:"total_balance"`
}

type entitlementPack struct {
	EntitlementBaseInfo struct {
		Quota struct {
			CreditsLimit float64 `json:"credits_limit"`
		} `json:"quota"`
	} `json:"entitlement_base_info"`
	Usage struct {
		CreditsAmount float64 `json:"credits_amount"`
	} `json:"usage"`
}

// queryQuota 读取 Trae CN 的积分/权益用量。
func (m *Manager) queryQuota(ctx context.Context, a Account, token string) (Quota, error) {
	client, err := m.clientFor(a.Proxy)
	if err != nil {
		return Quota{}, err
	}
	body, _ := json.Marshal(map[string]any{"require_usage": true, "req_source": 1})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ugBaseCN+entUsagePath, bytes.NewReader(body))
	if err != nil {
		return Quota{}, err
	}
	req.Header = buildHeaders(a, token, false)
	resp, err := client.Do(req)
	if err != nil {
		return Quota{}, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode != http.StatusOK {
		return Quota{}, fmt.Errorf("额度接口 HTTP %d: %s", resp.StatusCode, truncate(string(raw), 200))
	}
	payload := pickRaw(raw)
	var r entUsageResp
	if err := json.Unmarshal(payload, &r); err != nil {
		return Quota{}, fmt.Errorf("额度响应解析失败: %w", err)
	}
	if r.Code != 0 {
		return Quota{}, fmt.Errorf("额度接口业务错误 %d: %s", r.Code, firstNonEmpty(r.Message, r.Msg))
	}
	q := Quota{OK: true, UpdatedAt: time.Now().Unix(), Plan: "Trae CN"}
	var limit, used float64
	unlimited := false
	for _, p := range r.UserEntitlementPacks {
		l := p.EntitlementBaseInfo.Quota.CreditsLimit
		if l == -1 {
			unlimited = true
			continue
		}
		if l > 0 {
			limit += l
		}
		if l != 0 {
			used += p.Usage.CreditsAmount
		}
	}
	remaining := 0.0
	if r.TotalBalance != nil {
		remaining = *r.TotalBalance
	} else {
		for _, b := range r.BalanceSummary {
			remaining += b.TotalBalance
		}
		if remaining == 0 && !unlimited && limit > 0 {
			remaining = limit - used
		}
	}
	if remaining < 0 {
		remaining = 0
	}
	q.Remaining = int(remaining)
	q.Used = int(used)
	if unlimited {
		q.Total = q.Remaining + q.Used
	} else {
		q.Total = int(limit)
		if q.Total < q.Remaining {
			q.Total = q.Remaining
		}
	}
	if q.Total == q.Remaining && q.Used == 0 && limit > 0 {
		q.Used = q.Total - q.Remaining
	}
	q.QuotaExceeded = q.Remaining <= 0
	if r.IsCreditsBilling {
		q.Plan = "Credits"
	}
	return q, nil
}

// RefreshCredits 刷新全池积分。
func (m *Manager) RefreshCredits(ctx context.Context) []CreditResult {
	m.mu.Lock()
	list := append([]Account(nil), m.accounts...)
	m.mu.Unlock()
	out := make([]CreditResult, 0, len(list))
	for i := range list {
		a := list[i]
		if a.Disabled || ctx.Err() != nil {
			continue
		}
		rec := CreditResult{ID: a.ID, Email: a.Email, Credits: -1}
		tok, err := m.resolveToken(&a)
		if err != nil {
			rec.Error = err.Error()
			out = append(out, rec)
			continue
		}
		q, err := m.queryQuota(ctx, a, tok.token)
		if err != nil {
			rec.Error = err.Error()
			m.mu.Lock()
			m.quotas[a.ID] = Quota{OK: false, Message: err.Error(), UpdatedAt: time.Now().Unix()}
			m.mu.Unlock()
			out = append(out, rec)
			continue
		}
		m.mu.Lock()
		m.quotas[a.ID] = q
		m.mu.Unlock()
		rec.Credits = float64(q.Remaining)
		out = append(out, rec)
	}
	return out
}

func (m *Manager) CreditFor(id string) (Quota, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	q, ok := m.quotas[id]
	return q, ok
}

func (m *Manager) RefreshCreditsAsWB(ctx context.Context) []wb.AccountCredit {
	items := m.RefreshCredits(ctx)
	out := make([]wb.AccountCredit, 0, len(items))
	for _, c := range items {
		item := wb.AccountCredit{ID: c.ID, Credits: c.Credits, Error: c.Error, At: time.Now().Format(time.RFC3339)}
		if a, ok := m.Get(c.ID); ok {
			item.UserID, item.Nickname = a.UID, a.Name
		}
		if q, ok := m.CreditFor(c.ID); ok {
			item.Total = float64(q.Total)
			item.Plan = q.Plan
			item.IsPaid = q.IsPaid
		}
		out = append(out, item)
	}
	return out
}
