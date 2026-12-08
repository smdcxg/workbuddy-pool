package trae

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"workbuddy-pool/core/wb"
)

type checkinResp struct {
	Code       int     `json:"code"`
	Msg        string  `json:"msg"`
	Message    string  `json:"message"`
	Enable     bool    `json:"enable"`
	CheckedIn  bool    `json:"checked_in"`
	CheckedIn2 bool    `json:"checkedIn"`
	Credits    float64 `json:"credits"`
	Amount     float64 `json:"amount"`
	Credit     float64 `json:"credit"`
	Trend      string  `json:"trend"`
	Data       *struct {
		Enable    bool    `json:"enable"`
		CheckedIn bool    `json:"checked_in"`
		Credits   float64 `json:"credits"`
		Amount    float64 `json:"amount"`
		Code      int     `json:"code"`
		Msg       string  `json:"msg"`
	} `json:"data"`
}

func (r checkinResp) checked() bool {
	if r.CheckedIn || r.CheckedIn2 {
		return true
	}
	if r.Data != nil && r.Data.CheckedIn {
		return true
	}
	return false
}

func (r checkinResp) credited() int {
	v := r.Credits
	if r.Amount > v {
		v = r.Amount
	}
	if r.Credit > v {
		v = r.Credit
	}
	if r.Data != nil {
		if r.Data.Credits > v {
			v = r.Data.Credits
		}
		if r.Data.Amount > v {
			v = r.Data.Amount
		}
	}
	if v < 0 {
		return 0
	}
	return int(v)
}

func (r checkinResp) errorMessage() string {
	msg := firstNonEmpty(r.Message, r.Msg)
	if r.Data != nil {
		msg = firstNonEmpty(msg, r.Data.Msg)
	}
	if msg == "" {
		msg = "Trae 签到接口返回异常"
	}
	return fmt.Sprintf("%s (code=%d)", msg, r.Code)
}

func (m *Manager) postCheckin(ctx context.Context, a Account, token, path string) (checkinResp, error) {
	client, err := m.clientFor(a.Proxy)
	if err != nil {
		return checkinResp{}, err
	}
	body, _ := json.Marshal(map[string]any{"req_source": 1})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ugBaseCN+path, bytes.NewReader(body))
	if err != nil {
		return checkinResp{}, err
	}
	req.Header = buildHeaders(a, token, false)
	resp, err := client.Do(req)
	if err != nil {
		return checkinResp{}, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return checkinResp{}, fmt.Errorf("签到接口 HTTP %d: %s", resp.StatusCode, truncate(string(raw), 200))
	}
	payload := pickRaw(raw)
	var r checkinResp
	if err := json.Unmarshal(payload, &r); err != nil {
		return checkinResp{}, fmt.Errorf("签到响应解析失败: %w", err)
	}
	if r.Code != 0 {
		return r, fmt.Errorf("%s", r.errorMessage())
	}
	return r, nil
}

func (m *Manager) checkinStatus(ctx context.Context, a Account, token string) (checkinResp, error) {
	return m.postCheckin(ctx, a, token, checkinStatus)
}

func (m *Manager) claimOnce(ctx context.Context, a Account, token string) (checkinResp, error) {
	return m.postCheckin(ctx, a, token, checkinClaim)
}

func (m *Manager) setClaim(id, result string, amount int) {
	now := time.Now()
	m.mu.Lock()
	prev := m.claims[id]
	if prev.At.IsZero() || !sameDay(prev.At, now) {
		if !prev.At.IsZero() && sameDay(prev.At, now.AddDate(0, 0, -1)) {
			prev.Streak++
		} else {
			prev.Streak = 1
		}
		prev.Amount = 0
	}
	if prev.Streak == 0 {
		prev.Streak = 1
	}
	if result == "ok" {
		prev.Amount += amount
	}
	prev.At = now
	prev.Result = result
	m.claims[id] = prev
	m.mu.Unlock()
	m.saveClaims()
}

// CheckinStatuses 查询全池签到状态（不领取）。
func (m *Manager) CheckinStatuses(ctx context.Context) []wb.AccountCheckin {
	m.mu.Lock()
	list := append([]Account(nil), m.accounts...)
	m.mu.Unlock()
	out := make([]wb.AccountCheckin, 0, len(list))
	for i := range list {
		a := list[i]
		if a.Disabled || ctx.Err() != nil {
			continue
		}
		item := wb.AccountCheckin{ID: a.ID, UserID: a.UID, Nickname: a.Name}
		tok, err := m.resolveToken(&a)
		if err != nil {
			item.Error = err.Error()
			out = append(out, item)
			continue
		}
		st, err := m.checkinStatus(ctx, a, tok.token)
		if err != nil {
			item.Error = err.Error()
			out = append(out, item)
			continue
		}
		item.Active = st.Enable
		item.TodayCheckedIn = st.checked()
		item.TotalCredits = st.credited()
		item.At = time.Now().Format(time.RFC3339)
		if item.TodayCheckedIn {
			m.setClaim(a.ID, "replayed", 0)
		}
		out = append(out, item)
	}
	return out
}

// ClaimAll 对全池执行每日签到（幂等），并回查积分确认到账。
func (m *Manager) ClaimAll(ctx context.Context) ClaimSummary {
	sum := ClaimSummary{At: time.Now().Format("2006-01-02 15:04:05")}
	m.mu.Lock()
	list := append([]Account(nil), m.accounts...)
	m.mu.Unlock()
	for i := range list {
		a := list[i]
		if a.Disabled || ctx.Err() != nil {
			continue
		}
		rec := ClaimRecord{ID: a.ID, Email: a.Email}
		sum.Scanned++
		tok, err := m.resolveToken(&a)
		if err != nil {
			sum.Errors++
			rec.Result = "error"
			rec.Info = err.Error()
			m.setClaim(a.ID, "error", 0)
			sum.Records = append(sum.Records, rec)
			continue
		}
		st, serr := m.checkinStatus(ctx, a, tok.token)
		if serr != nil {
			sum.Errors++
			rec.Result = "error"
			rec.Info = serr.Error()
			m.setClaim(a.ID, "error", 0)
			sum.Records = append(sum.Records, rec)
			continue
		}
		if st.checked() {
			sum.Replayed++
			rec.Result = "replayed"
			rec.Info = "今日已签到"
			m.setClaim(a.ID, "replayed", 0)
			sum.Records = append(sum.Records, rec)
			continue
		}
		before, _ := m.queryQuota(ctx, a, tok.token)
		res, cerr := m.claimOnce(ctx, a, tok.token)
		if cerr != nil {
			sum.Errors++
			rec.Result = "error"
			rec.Info = cerr.Error()
			m.setClaim(a.ID, "error", 0)
			sum.Records = append(sum.Records, rec)
			continue
		}
		amount := res.credited()
		if amount == 0 {
			after, qerr := m.queryQuota(ctx, a, tok.token)
			if qerr == nil && before.OK && after.OK && after.Remaining > before.Remaining {
				amount = after.Remaining - before.Remaining
			}
		}
		if amount > 0 {
			sum.Claimed++
			rec.Result = "ok"
			rec.Info = fmt.Sprintf("签到成功 +%d credits", amount)
			m.setClaim(a.ID, "ok", amount)
		} else {
			sum.Replayed++
			rec.Result = "replayed"
			rec.Info = "今日已签到（积分未增加）"
			m.setClaim(a.ID, "replayed", 0)
		}
		sum.Records = append(sum.Records, rec)
		time.Sleep(300 * time.Millisecond)
	}
	if sum.Claimed > 0 {
		_ = m.RefreshCredits(ctx)
	}
	return sum
}

// claimsFile 是旧版签到记录文件（仅首次导入状态库时读取）。
func (m *Manager) claimsFile() string {
	return filepath.Join(m.dataDir, "trae-claims.json")
}

type claimsDisk struct {
	Claims map[string]claimState `json:"claims"`
}

// importLegacyClaims 把旧版 trae-claims.json 导入状态库（只做一次）。
func (m *Manager) importLegacyClaims() {
	if m.st == nil {
		return
	}
	err := m.st.ImportOnce("claims:trae", func() error {
		raw, err := os.ReadFile(m.claimsFile())
		if err != nil {
			return nil // 没有旧数据可导
		}
		var d claimsDisk
		if json.Unmarshal(raw, &d) != nil || d.Claims == nil {
			return nil
		}
		if len(d.Claims) == 0 {
			return nil
		}
		rows := make(map[string][]byte, len(d.Claims))
		for id, ck := range d.Claims {
			b, err := json.Marshal(ck)
			if err != nil {
				return err
			}
			rows[id] = b
		}
		if err := m.st.SaveClaims(platformTrae, rows); err != nil {
			return err
		}
		m.logf("已从旧版 JSON 迁移 %d 条签到记录", len(rows))
		return nil
	})
	if err != nil {
		m.logf("导入旧版签到记录失败: %v", err)
	}
}

func (m *Manager) loadClaims() {
	if m.st == nil {
		return
	}
	m.importLegacyClaims()
	stored, err := m.st.Claims(platformTrae)
	if err != nil {
		m.logf("读取签到记录失败: %v", err)
		return
	}
	cutoff := time.Now().AddDate(0, 0, -7)
	m.mu.Lock()
	for id, raw := range stored {
		var ck claimState
		if json.Unmarshal(raw, &ck) != nil {
			continue
		}
		if ck.At.IsZero() || ck.At.Before(cutoff) {
			continue
		}
		if sameDay(ck.At, time.Now()) && ck.Streak == 0 {
			ck.Streak = 1
		}
		m.claims[id] = ck
	}
	m.mu.Unlock()
}

func (m *Manager) saveClaims() {
	if m.st == nil {
		return
	}
	m.mu.Lock()
	rows := make(map[string][]byte, len(m.claims))
	for k, v := range m.claims {
		raw, err := json.Marshal(v)
		if err != nil {
			continue
		}
		rows[k] = raw
	}
	m.mu.Unlock()
	if err := m.st.SaveClaims(platformTrae, rows); err != nil {
		m.logf("保存签到记录失败: %v", err)
	}
}
