package wb

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// AccountCredit 是单个账号的剩余积分查询结果（单位 credits，可能带小数）。
type AccountCredit struct {
	ID       string  `json:"id"`
	UserID   string  `json:"userId"`
	Nickname string  `json:"nickname"`
	Credits  float64 `json:"credits"` // -1 = 查询失败/未知
	Base     float64 `json:"base"`    // 套餐基础积分（plan_base）
	Bonus    float64 `json:"bonus"`   // 套餐赠送积分（plan_bonus）
	Addon    float64 `json:"addon"`   // 加购积分（addon）
	Benefit  float64 `json:"benefit"` // 平台奖励积分（benefit）
	Total    float64 `json:"total"`
	IsPaid   bool    `json:"isPaid"`
	Plan     string  `json:"plan"`
	At       string  `json:"at"`
	Error    string  `json:"error,omitempty"`
}

type creditState struct {
	credits float64
	base    float64
	bonus   float64
	addon   float64
	benefit float64
	total   float64
	paid    bool
	plan    string
	at      time.Time
	err     string
}

// creditResp 对应 /billing/meter/get-user-resource-summary 的返回。
// 注意：金额字段是字符串，且可能带小数（如 "996.95000001"）。
type creditResp struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data *struct {
		TotalCredits            string `json:"TotalCredits"`
		IsPaidUser              bool   `json:"IsPaidUser"`
		SubscriptionPackageName string `json:"SubscriptionPackageName"`
		CreditGroups            []struct {
			Kind                string `json:"Kind"`
			Name                string `json:"Name"`
			CycleRemainCapacity string `json:"CycleRemainCapacity"`
			CycleTotalCapacity  string `json:"CycleTotalCapacity"`
		} `json:"CreditGroups"`
		Packages []struct {
			CycleRemainCapacity string `json:"CycleRemainCapacity"`
			CycleTotalCapacity  string `json:"CycleTotalCapacity"`
		} `json:"Packages"`
	} `json:"data"`
}

type creditAmounts struct {
	credits float64
	base    float64
	bonus   float64
	addon   float64
	benefit float64
	total   float64
}

// RefreshCredits 逐号查询剩余积分（走每号自己的代理出口），并写入号池快照。
func (p *Pool) RefreshCredits(ctx context.Context) []AccountCredit {
	accounts := p.snapshot()
	out := make([]AccountCredit, 0, len(accounts))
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
			st := p.fetchCredit(ctx, a)
			p.mu.Lock()
			p.credits[a.ID] = st
			p.mu.Unlock()
			mu.Lock()
			out = append(out, creditToView(a, st))
			mu.Unlock()
		}()
	}
	wg.Wait()
	return out
}

func creditToView(a Account, st creditState) AccountCredit {
	v := AccountCredit{
		ID: a.ID, UserID: a.UserID, Nickname: a.DisplayName(),
		Credits: st.credits, Base: st.base, Bonus: st.bonus, Addon: st.addon, Benefit: st.benefit,
		Total: st.total, IsPaid: st.paid, Plan: st.plan, Error: st.err,
	}
	if !st.at.IsZero() {
		v.At = st.at.Format(time.RFC3339)
	}
	return v
}

func (p *Pool) fetchCredit(ctx context.Context, a Account) creditState {
	st := creditState{credits: -1, at: time.Now()}
	// 尽量用新鲜 token（续期不影响只读查询）。
	if acc, err := p.Ensure(ctx, a.ID, false, time.Hour); err == nil {
		a = acc
	}
	client, err := p.ClientFor(a.Proxy)
	if err != nil {
		st.err = err.Error()
		return st
	}
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(cctx, http.MethodPost,
		p.baseURL+"/billing/meter/get-user-resource-summary", bytes.NewReader([]byte("{}")))
	if err != nil {
		st.err = err.Error()
		return st
	}
	setBillingHeaders(req.Header, a)

	resp, err := client.Do(req)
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
	amt, paid, plan, perr := parseCreditSummary(raw)
	if perr != nil {
		st.err = perr.Error()
		return st
	}
	st.credits, st.base, st.bonus, st.addon, st.benefit = amt.credits, amt.base, amt.bonus, amt.addon, amt.benefit
	st.total, st.paid, st.plan = amt.total, paid, plan
	return st
}

// setBillingHeaders 设置 billing/meter 系列接口所需的账号头（summary/checkin 共用）。
func setBillingHeaders(h http.Header, a Account) {
	domain := a.Domain
	if domain == "" {
		domain = "www.workbuddy.cn"
	}
	product := a.Product
	if product == "" {
		product = "SaaS"
	}
	ua := a.UserAgent
	if ua == "" {
		ua = "WorkBuddy/5.11.3 WorkBuddy/5.11.3 CLI/2.176.0"
	}
	h.Set("Authorization", a.Authorization)
	h.Set("X-User-Id", a.UserID)
	h.Set("X-Domain", domain)
	h.Set("X-Device-Token", a.DeviceToken)
	h.Set("X-Product", product)
	h.Set("X-Client-Version", "5.11.3")
	h.Set("X-Client-Platform", "windows")
	h.Set("X-Client-Product", "WorkBuddy")
	h.Set("Content-Type", "application/json")
	h.Set("Accept", "application/json")
	h.Set("Accept-Language", "zh")
	h.Set("User-Agent", ua)
}

func parseAmount(s string) (float64, bool) {
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return f, err == nil
}

// parseCreditSummary 解析 summary 响应：TotalCredits 是可能带小数的字符串，作为总数；
// 同时按 CreditGroups 拆出基础/赠送/加购/平台奖励。取不到 TotalCredits 时退化为分组合计。
func parseCreditSummary(raw []byte) (amt creditAmounts, paid bool, plan string, err error) {
	var r creditResp
	if e := json.Unmarshal(raw, &r); e != nil {
		return creditAmounts{credits: -1}, false, "", fmt.Errorf("响应解析失败")
	}
	if r.Code != 0 || r.Data == nil {
		return creditAmounts{credits: -1}, false, "", fmt.Errorf("接口返回 code=%d %s", r.Code, r.Msg)
	}
	amt = creditAmounts{credits: -1}
	var groupSum, groupTotal, pkgSum, pkgTotal float64
	for _, g := range r.Data.CreditGroups {
		remain, ok := parseAmount(g.CycleRemainCapacity)
		if ok {
			groupSum += remain
			switch strings.ToLower(g.Kind) {
			case "plan_base":
				amt.base = remain
			case "plan_bonus":
				amt.bonus = remain
			case "addon":
				amt.addon = remain
			case "benefit":
				amt.benefit = remain
			}
		}
		if t, ok := parseAmount(g.CycleTotalCapacity); ok {
			groupTotal += t
		}
	}
	for _, pk := range r.Data.Packages {
		if v, ok := parseAmount(pk.CycleRemainCapacity); ok {
			pkgSum += v
		}
		if v, ok := parseAmount(pk.CycleTotalCapacity); ok {
			pkgTotal += v
		}
	}
	if v, ok := parseAmount(r.Data.TotalCredits); ok {
		amt.credits = v
	} else if len(r.Data.CreditGroups) > 0 {
		amt.credits = groupSum
	} else {
		amt.credits = pkgSum
	}
	amt.total = groupTotal
	if amt.total == 0 {
		amt.total = pkgTotal
	}
	return amt, r.Data.IsPaidUser, r.Data.SubscriptionPackageName, nil
}
