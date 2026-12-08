package qoder

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	claimCampaignsURL = "https://openapi.qoder.sh/sash/api/v1/me/campaigns"
	claimURLTmpl      = "https://openapi.qoder.sh/sash/api/v1/me/campaigns/%s/claim"
	claimMachineOS    = "x86_64_win32"
	claimUA           = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Qoder/0.5.2 Chrome/150.0.7871.114 Electron/43.1.1 Safari/537.36"
)

func setClaimHeaders(h http.Header, tok string, id MachineIdentity, minimal bool, origin string) {
	h.Set("Authorization", "Bearer "+tok)
	h.Set("Accept", "*/*")
	h.Set("User-Agent", claimUA)
	h.Set("Origin", origin)
	h.Set("Referer", origin+"/growth-page/activity-iframe")
	h.Set("Cosy-Clienttype", "10")
	h.Set("Cosy-Version", "0.5.2")
	h.Set("Cosy-Machineos", claimMachineOS)
	h.Set("Cosy-Machinehostname", id.Hostname)
	if minimal {
		return
	}
	h.Set("Cosy-Machineid", id.MachineID)
	h.Set("Cosy-Machinetoken", id.MachineToken)
	h.Set("Cosy-Machinecode", id.MachineCode)
	h.Set("Cosy-Machinetype", id.MachineType)
}

type campaignsResult struct {
	Campaigns    []map[string]any
	ShowCampaign bool
	Claimable    bool
	Code         int
	Err          string
}

func campaignsGet(client *http.Client, tok string, id MachineIdentity, minimal bool, region string) campaignsResult {
	req, err := http.NewRequest("GET", openAPIBase(region)+"/sash/api/v1/me/campaigns", nil)
	if err != nil {
		return campaignsResult{Code: -1, Err: err.Error()}
	}
	setClaimHeaders(req.Header, tok, id, minimal, openAPIBase(region))
	resp, err := client.Do(req)
	if err != nil {
		return campaignsResult{Code: -1, Err: err.Error()}
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != 200 {
		return campaignsResult{Code: resp.StatusCode, Err: string(b)}
	}
	var r struct {
		ShowCampaign bool             `json:"showCampaign"`
		Claimable    bool             `json:"claimable"`
		Campaigns    []map[string]any `json:"campaigns"`
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return campaignsResult{Code: 200, Err: "campaigns 解析失败: " + err.Error()}
	}
	return campaignsResult{Campaigns: r.Campaigns, ShowCampaign: r.ShowCampaign, Claimable: r.Claimable, Code: 200}
}

func campaignsForAccount(client *http.Client, tok, region string) campaignsResult {
	id := NativeMachineIdentity(false)
	res := campaignsGet(client, tok, id, false, region)
	if res.Code == 200 && !res.ShowCampaign {
		res2 := campaignsGet(client, tok, id, true, region)
		if res2.Code == 200 && res2.ShowCampaign {
			return res2
		}
		id = NativeMachineIdentity(true)
		res3 := campaignsGet(client, tok, id, false, region)
		if res3.Code == 200 && res3.ShowCampaign {
			return res3
		}
		return res
	}
	return res
}

type claimOutcome struct {
	Status      string
	Replayed    bool
	FailureCode string
	Amount      int
	HTTP        int
	Raw         string
}

func claimCampaign(client *http.Client, tok, campaignID, region string) claimOutcome {
	req, err := http.NewRequest("POST", fmt.Sprintf(openAPIBase(region)+"/sash/api/v1/me/campaigns/%s/claim", campaignID), bytes.NewReader([]byte("{}")))
	if err != nil {
		return claimOutcome{HTTP: -1, Raw: err.Error()}
	}
	id := NativeMachineIdentity(false)
	setClaimHeaders(req.Header, tok, id, false, openAPIBase(region))
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return claimOutcome{HTTP: -1, Raw: err.Error()}
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	out := claimOutcome{HTTP: resp.StatusCode, Raw: string(b)}
	var r struct {
		Status      string `json:"status"`
		Replayed    bool   `json:"replayed"`
		FailureCode string `json:"failureCode"`
		Benefit     struct {
			Amount int `json:"amount"`
		} `json:"benefit"`
	}
	if json.Unmarshal(b, &r) == nil {
		out.Status = r.Status
		out.Replayed = r.Replayed
		out.FailureCode = r.FailureCode
		out.Amount = r.Benefit.Amount
	}
	return out
}

// claimDailyCN 是国内版每日签到领取（/sash/api/v1/me/daily-check-in/claim）。
// 国内客户端没有 campaigns 列表，直接 POST claim，服务端幂等（replayed=已领）。
func claimDailyCN(client *http.Client, tok, region string) claimOutcome {
	req, err := http.NewRequest("POST", openAPIBase(region)+"/sash/api/v1/me/daily-check-in/claim", bytes.NewReader([]byte("{}")))
	if err != nil {
		return claimOutcome{HTTP: -1, Raw: err.Error()}
	}
	id := NativeMachineIdentity(false)
	setClaimHeaders(req.Header, tok, id, false, openAPIBase(region))
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return claimOutcome{HTTP: -1, Raw: err.Error()}
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	out := claimOutcome{HTTP: resp.StatusCode, Raw: string(b)}
	var r struct {
		Code        int    `json:"code"`
		Msg         string `json:"msg"`
		Status      string `json:"status"`
		Replayed    bool   `json:"replayed"`
		Claimed     bool   `json:"claimed"`
		FailureCode string `json:"failureCode"`
		Credit      int    `json:"credit"`
		Benefit     struct {
			Amount int `json:"amount"`
		} `json:"benefit"`
		Data *struct {
			Status      string `json:"status"`
			Replayed    bool   `json:"replayed"`
			Claimed     bool   `json:"claimed"`
			Credit      int    `json:"credit"`
			Amount      int    `json:"amount"`
			FailureCode string `json:"failureCode"`
			Benefit     struct {
				Amount int `json:"amount"`
			} `json:"benefit"`
		} `json:"data"`
	}
	if json.Unmarshal(b, &r) == nil {
		out.Status = r.Status
		out.Replayed = r.Replayed
		out.FailureCode = r.FailureCode
		out.Amount = r.Benefit.Amount
		if r.Credit > 0 {
			out.Amount = r.Credit
		}
		claimed := r.Claimed
		if r.Data != nil {
			if r.Data.Status != "" {
				out.Status = r.Data.Status
			}
			if r.Data.Replayed {
				out.Replayed = true
			}
			if r.Data.FailureCode != "" {
				out.FailureCode = r.Data.FailureCode
			}
			if r.Data.Benefit.Amount > 0 {
				out.Amount = r.Data.Benefit.Amount
			}
			if r.Data.Credit > 0 {
				out.Amount = r.Data.Credit
			}
			if r.Data.Amount > 0 {
				out.Amount = r.Data.Amount
			}
			claimed = claimed || r.Data.Claimed
		}
		low := strings.ToLower(r.Msg + " " + out.FailureCode + " " + out.Status)
		if out.Status == "" {
			switch {
			case r.Code == 0 && claimed:
				out.Status = "CLAIMED"
			case strings.Contains(low, "already") || strings.Contains(low, "已领") || strings.Contains(low, "replay"):
				out.Status = "CLAIMED"
				out.Replayed = true
			case r.Code != 0:
				out.FailureCode = firstNonEmpty(r.Msg, out.FailureCode)
			}
		}
		if out.Status == "" && resp.StatusCode == 200 && out.FailureCode == "" {
			out.Status = "CLAIMED"
		}
	}
	return out
}

func campaignBenefit(c map[string]any) (kind string, amount int) {
	if ben, ok := c["benefit"].(map[string]any); ok {
		kind, _ = ben["kind"].(string)
		if f, ok2 := ben["amount"].(float64); ok2 {
			amount = int(f)
		}
	}
	return
}

// ClaimAll 对全池执行一轮活动领取（幂等）。
func (m *Manager) ClaimAll(ctx context.Context) ClaimSummary {
	sum := ClaimSummary{At: time.Now().Format("2006-01-02 15:04:05")}
	m.mu.Lock()
	list := append([]Account(nil), m.accounts...)
	m.mu.Unlock()

	globalCampaigns := map[string]string{}
	seenByAccount := map[string]map[string]bool{}
	tokens := map[string]string{}

	for i := range list {
		a := list[i]
		if a.Disabled || ctx.Err() != nil {
			continue
		}
		rec := ClaimRecord{ID: a.ID, Email: a.Email}
		sum.Scanned++
		tok, err := m.resolveToken(&a)
		if err != nil || tok == nil || tok.jt == "" {
			sum.Errors++
			rec.Result = "error"
			rec.Info = "凭据解析失败"
			if err != nil {
				rec.Info = err.Error()
			}
			sum.Records = append(sum.Records, rec)
			continue
		}
		client, err := m.clientFor(a.Proxy)
		if err != nil {
			sum.Errors++
			rec.Result = "error"
			rec.Info = err.Error()
			sum.Records = append(sum.Records, rec)
			continue
		}
		region := NormalizeRegion(a.Region)
		if region == RegionCN {
			out := claimDailyCN(client, tok.jt, region)
			switch {
			case out.HTTP == 200 && (out.Status == "CLAIMED" || out.Status == "SUCCESS" || out.Status == "OK"):
				if out.Replayed {
					sum.Replayed++
					rec.Result = "replayed"
					rec.Info = "今日已领"
				} else {
					sum.Claimed++
					rec.Result = "ok"
					rec.Info = fmt.Sprintf("签到成功 +%d credits", out.Amount)
				}
			case out.FailureCode == "SAME_PERSON_ALREADY_CLAIMED":
				sum.Replayed++
				rec.Result = "replayed"
				rec.Info = "同人已领"
			default:
				sum.Errors++
				rec.Result = "error"
				rec.Info = fmt.Sprintf("签到 HTTP=%d %s", out.HTTP, trunc(out.Raw, 80))
			}
			amount := 0
			if rec.Result == "ok" {
				amount = out.Amount
			}
			m.setClaim(a.ID, rec.Result, amount)
			sum.Records = append(sum.Records, rec)
			time.Sleep(300 * time.Millisecond)
			continue
		}
		tokens[a.ID] = tok.jt
		res := campaignsForAccount(client, tok.jt, region)
		if res.Code != 200 {
			sum.Errors++
			rec.Result = "error"
			rec.Info = fmt.Sprintf("campaigns HTTP=%d %s", res.Code, trunc(res.Err, 80))
			sum.Records = append(sum.Records, rec)
			continue
		}
		seen := map[string]bool{}
		claimedHere := false
		claimedAmount := 0
		for _, c := range res.Campaigns {
			cid, _ := c["campaignId"].(string)
			ckey, _ := c["campaignKey"].(string)
			seen[cid] = true
			kind, _ := campaignBenefit(c)
			if kind == "CREDITS" {
				globalCampaigns[cid] = ckey
			}
			status, _ := c["claimStatus"].(string)
			if status != "CLAIMABLE" {
				continue
			}
			out := claimCampaign(client, tok.jt, cid, region)
			switch {
			case out.HTTP == 200 && out.Status == "CLAIMED":
				if out.Replayed {
					sum.Replayed++
					rec.Result = "replayed"
					rec.Info = ckey + " 已领过"
				} else {
					sum.Claimed++
					claimedHere = true
					claimedAmount += out.Amount
					rec.Result = "ok"
					rec.Info = fmt.Sprintf("%s 领取成功 +%d credits", ckey, out.Amount)
				}
			case out.FailureCode == "SAME_PERSON_ALREADY_CLAIMED":
				sum.Replayed++
				rec.Result = "replayed"
				rec.Info = ckey + " 同人已领"
			case out.FailureCode == "RISK_BLOCKED":
				rec.Result = "error"
				rec.Info = ckey + " 风控拦截"
				sum.Errors++
			default:
				sum.Errors++
				rec.Result = "error"
				rec.Info = fmt.Sprintf("%s claim HTTP=%d %s", ckey, out.HTTP, trunc(out.Raw, 60))
			}
			time.Sleep(300 * time.Millisecond)
		}
		seenByAccount[a.ID] = seen
		if !claimedHere && rec.Result == "" {
			rec.Result = "none"
			rec.Info = "无可领活动"
		}
		m.setClaim(a.ID, rec.Result, claimedAmount)
		sum.Records = append(sum.Records, rec)
		time.Sleep(300 * time.Millisecond)
	}

	// 第二遍：全局活动对未见过它的账号各提交一次。
	for i := range list {
		a := list[i]
		if a.Disabled || ctx.Err() != nil {
			continue
		}
		tok := tokens[a.ID]
		if tok == "" {
			continue
		}
		if NormalizeRegion(a.Region) == RegionCN {
			continue
		}
		client, err := m.clientFor(a.Proxy)
		if err != nil {
			continue
		}
		seen := seenByAccount[a.ID]
		for cid, ckey := range globalCampaigns {
			if seen[cid] {
				continue
			}
			_ = ckey
			out := claimCampaign(client, tok, cid, RegionIntl)
			if out.HTTP != 200 {
				continue
			}
			switch {
			case out.Status == "CLAIMED":
				if out.Replayed {
					sum.Replayed++
				} else {
					sum.Claimed++
					m.setClaim(a.ID, "ok", out.Amount)
				}
			case out.FailureCode == "SAME_PERSON_ALREADY_CLAIMED":
				sum.Replayed++
			}
			time.Sleep(300 * time.Millisecond)
		}
	}
	if sum.Claimed > 0 {
		_ = m.RefreshCredits(ctx)
	}
	return sum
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

// claimsFile 是旧版领取记录文件（仅首次导入状态库时读取）。
func (m *Manager) claimsFile() string {
	return filepath.Join(m.dataDir, "qoder-claims.json")
}

type claimsDisk struct {
	Claims map[string]claimState `json:"claims"`
}

// importLegacyClaims 把旧版 qoder-claims.json 导入状态库（只做一次）。
func (m *Manager) importLegacyClaims() {
	if m.st == nil {
		return
	}
	err := m.st.ImportOnce("claims:qoder", func() error {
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
		if err := m.st.SaveClaims(platformQoder, rows); err != nil {
			return err
		}
		m.logf("已从旧版 JSON 迁移 %d 条领取记录", len(rows))
		return nil
	})
	if err != nil {
		m.logf("导入旧版领取记录失败: %v", err)
	}
}

func (m *Manager) loadClaims() {
	if m.st == nil {
		return
	}
	m.importLegacyClaims()
	stored, err := m.st.Claims(platformQoder)
	if err != nil {
		m.logf("读取领取记录失败: %v", err)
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
	if err := m.st.SaveClaims(platformQoder, rows); err != nil {
		m.logf("保存领取记录失败: %v", err)
	}
}
