package qoder

import (
	"context"
	"time"
)

// RefreshCredits 刷新所有启用账号的额度。
func (m *Manager) RefreshCredits(ctx context.Context) []CreditResult {
	m.mu.Lock()
	list := append([]Account(nil), m.accounts...)
	m.mu.Unlock()

	out := make([]CreditResult, 0, len(list))
	for i := range list {
		if list[i].Disabled {
			continue
		}
		if ctx.Err() != nil {
			break
		}
		a := list[i]
		if a.JobToken == "" && (a.RefreshToken != "" || a.PersonalAccessToken != "") {
			_, _ = m.resolveToken(&a)
			if fresh, ok := m.Get(a.ID); ok {
				a = fresh
			}
		}
		client, err := m.clientFor(a.Proxy)
		if err != nil {
			out = append(out, CreditResult{ID: a.ID, Email: a.Email, Credits: -1, Error: err.Error()})
			m.setQuota(a.ID, Quota{Message: err.Error(), UpdatedAt: time.Now().Unix()})
			continue
		}
		q := QueryQuota(&a, client)
		m.setQuota(a.ID, q)
		r := CreditResult{ID: a.ID, Email: a.Email, Credits: -1}
		if q.OK {
			r.Credits = float64(q.Remaining)
		} else {
			r.Error = q.Message
		}
		if a.UserType == "" && q.UserType != "" {
			m.setUserType(a.ID, q.UserType)
		}
		out = append(out, r)
	}
	return out
}

func (m *Manager) setQuota(id string, q Quota) {
	m.mu.Lock()
	m.quotas[id] = q
	m.mu.Unlock()
}

func (m *Manager) setUserType(id, userType string) {
	m.mu.Lock()
	for i := range m.accounts {
		if m.accounts[i].ID == id && m.accounts[i].UserType == "" {
			m.accounts[i].UserType = userType
			_ = m.saveLocked()
			break
		}
	}
	m.mu.Unlock()
}

// CreditFor 返回单账号最近一次额度。
func (m *Manager) CreditFor(id string) (Quota, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	q, ok := m.quotas[id]
	return q, ok
}
