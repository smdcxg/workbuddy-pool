package wb

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

// AccountCheckin 是单个账号的每日签到状态。
type AccountCheckin struct {
	ID             string `json:"id"`
	UserID         string `json:"userId"`
	Nickname       string `json:"nickname"`
	Active         bool   `json:"active"`
	TodayCheckedIn bool   `json:"todayCheckedIn"`
	StreakDays     int    `json:"streakDays"`
	DailyCredit    int    `json:"dailyCredit"`
	TodayCredit    int    `json:"todayCredit"`
	TotalCredits   int    `json:"totalCredits"`
	At             string `json:"at,omitempty"`
	Error          string `json:"error,omitempty"`
}

// ClaimResult 是单个账号的领取结果。
type ClaimResult struct {
	ID         string `json:"id"`
	UserID     string `json:"userId"`
	Nickname   string `json:"nickname"`
	Claimed    bool   `json:"claimed"`
	Already    bool   `json:"already"`
	Credit     int    `json:"credit"`
	StreakDays int    `json:"streakDays"`
	Message    string `json:"message,omitempty"`
	Error      string `json:"error,omitempty"`
	At         string `json:"at,omitempty"`
}

type checkinState struct {
	active      bool
	checked     bool
	streak      int
	dailyCredit int
	todayCredit int
	total       int
	at          time.Time
	err         string
}

type checkinStatusResp struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data *struct {
		Active         bool `json:"active"`
		TodayCheckedIn bool `json:"today_checked_in"`
		StreakDays     int  `json:"streak_days"`
		DailyCredit    int  `json:"daily_credit"`
		TodayCredit    int  `json:"today_credit"`
		TotalCredits   int  `json:"total_credits"`
	} `json:"data"`
}

type claimResp struct {
	Code       int    `json:"code"`
	Msg        string `json:"msg"`
	Credit     int    `json:"credit"`
	StreakDays int    `json:"streak_days"`
	Data       *struct {
		Credit      int    `json:"credit"`
		StreakDays  int    `json:"streak_days"`
		IsStreakDay bool   `json:"is_streak_day"`
		Message     string `json:"message"`
	} `json:"data"`
}

// 领取接口的业务码（来自客户端 bundle 的 mapCheckinStatus）。
const (
	checkinCodeAlready    = 1001 // 今日已领取
	checkinCodeNotEligble = 1002 // 无资格
	checkinCodeEnded      = 1003 // 活动结束
)

func (p *Pool) billingPost(ctx context.Context, a Account, path string) (*http.Response, error) {
	client, err := p.ClientFor(a.Proxy)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+path, bytes.NewReader([]byte("{}")))
	if err != nil {
		return nil, err
	}
	setBillingHeaders(req.Header, a)
	return client.Do(req)
}

// fetchCheckin 查询单个账号的签到状态。
func (p *Pool) fetchCheckin(ctx context.Context, a Account) checkinState {
	st := checkinState{at: time.Now()}
	if acc, err := p.Ensure(ctx, a.ID, false, time.Hour); err == nil {
		a = acc
	}
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	resp, err := p.billingPost(cctx, a, "/v2/billing/meter/checkin-activity-status")
	if err != nil {
		st.err = err.Error()
		return st
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != 200 {
		st.err = fmt.Sprintf("HTTP %d", resp.StatusCode)
		return st
	}
	var r checkinStatusResp
	if e := json.Unmarshal(raw, &r); e != nil || r.Code != 0 || r.Data == nil {
		st.err = "签到状态解析失败"
		return st
	}
	st.active = r.Data.Active
	st.checked = r.Data.TodayCheckedIn
	st.streak = r.Data.StreakDays
	st.dailyCredit = r.Data.DailyCredit
	st.todayCredit = r.Data.TodayCredit
	st.total = r.Data.TotalCredits
	return st
}

// CheckinStatuses 逐号查询签到状态（只读），结果写入号池快照。
func (p *Pool) CheckinStatuses(ctx context.Context) []AccountCheckin {
	accounts := p.snapshot()
	out := make([]AccountCheckin, 0, len(accounts))
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, a := range accounts {
		if !a.Enabled || !a.valid() {
			continue
		}
		a := a
		wg.Add(1)
		go func() {
			defer wg.Done()
			st := p.fetchCheckin(ctx, a)
			p.mu.Lock()
			p.checkins[a.ID] = st
			p.mu.Unlock()
			mu.Lock()
			v := AccountCheckin{
				ID: a.ID, UserID: a.UserID, Nickname: a.Nickname,
				Active: st.active, TodayCheckedIn: st.checked, StreakDays: st.streak,
				DailyCredit: st.dailyCredit, TodayCredit: st.todayCredit,
				TotalCredits: st.total, Error: st.err,
			}
			if !st.at.IsZero() {
				v.At = st.at.Format(time.RFC3339)
			}
			out = append(out, v)
			mu.Unlock()
		}()
	}
	wg.Wait()
	return out
}

// ClaimDaily 逐号领取每日积分：先查状态，未领且活动有效才领取；领完刷新积分。
func (p *Pool) ClaimDaily(ctx context.Context) []ClaimResult {
	accounts := p.snapshot()
	out := make([]ClaimResult, 0, len(accounts))
	for _, a := range accounts {
		if !a.Enabled || !a.valid() {
			continue
		}
		res := ClaimResult{ID: a.ID, UserID: a.UserID, Nickname: a.Nickname, At: time.Now().Format(time.RFC3339)}
		st := p.fetchCheckin(ctx, a)
		p.mu.Lock()
		p.checkins[a.ID] = st
		p.mu.Unlock()
		if st.err != "" {
			res.Error = st.err
			out = append(out, res)
			continue
		}
		res.Credit = st.dailyCredit
		res.StreakDays = st.streak
		if !st.active {
			res.Message = "活动未开启"
			out = append(out, res)
			continue
		}
		if st.checked {
			res.Already = true
			res.Message = "今日已领取"
			out = append(out, res)
			continue
		}
		credit, streak, claimed, already, msg, err := p.claimOne(ctx, a)
		if err != nil {
			res.Error = err.Error()
			out = append(out, res)
			continue
		}
		res.Claimed, res.Already, res.Message = claimed, already, msg
		if claimed {
			res.Credit = credit
		}
		if streak > 0 {
			res.StreakDays = streak
		}
		if claimed || already {
			// 领取后刷新该号积分与签到快照
			cs := p.fetchCredit(ctx, a)
			p.mu.Lock()
			p.credits[a.ID] = cs
			p.mu.Unlock()
			st.checked = true
			st.at = time.Now()
			p.mu.Lock()
			p.checkins[a.ID] = st
			p.mu.Unlock()
		}
		out = append(out, res)
	}
	return out
}

func (p *Pool) claimOne(ctx context.Context, a Account) (credit, streak int, claimed, already bool, msg string, err error) {
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	resp, err := p.billingPost(cctx, a, "/v2/billing/meter/daily-checkin")
	if err != nil {
		return 0, 0, false, false, "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != 200 {
		return 0, 0, false, false, "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var r claimResp
	if e := json.Unmarshal(raw, &r); e != nil {
		return 0, 0, false, false, "", fmt.Errorf("领取响应解析失败")
	}
	credit = r.Credit
	streak = r.StreakDays
	if r.Data != nil {
		if r.Data.Credit > 0 {
			credit = r.Data.Credit
		}
		if r.Data.StreakDays > 0 {
			streak = r.Data.StreakDays
		}
	}
	switch r.Code {
	case 0:
		return credit, streak, true, false, "", nil
	case checkinCodeAlready:
		return 0, streak, false, true, "今日已领取", nil
	case checkinCodeNotEligble:
		return 0, 0, false, false, "账号无参与资格", nil
	case checkinCodeEnded:
		return 0, 0, false, false, "活动已结束", nil
	default:
		m := r.Msg
		if m == "" {
			m = fmt.Sprintf("领取失败（code=%d）", r.Code)
		}
		return 0, 0, false, false, "", fmt.Errorf("%s", m)
	}
}
