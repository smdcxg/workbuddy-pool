package qoder

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
)

// 额度接口清单来自对 QoderSwitcher-2.1.4.exe 的字符串逆向。
const (
	quotaUsageURL  = "https://openapi.qoder.sh/api/v2/quota/usage"
	userPlanRunURL = "https://openapi.qoder.sh/api/v2/user/planruntime"
	activityURL    = "https://api3.qoder.sh/algo/api/v2/activity"
)

// directClient 额度查询专用客户端：显式 Proxy=nil 直连，
// 不走任何环境/系统代理，避免被本机代理工具（含本程序自身 MITM）干扰。
var directClient = &http.Client{
	Timeout:   15 * time.Second,
	Transport: &http.Transport{Proxy: nil},
}

// QueryQuota 用指定账号的凭据查询额度（client 可为该账号的代理客户端）。
func QueryQuota(acct *Account, client *http.Client) Quota {
	q := Quota{UpdatedAt: time.Now().Unix(), UserType: acct.UserType}
	if acct == nil {
		q.Message = "无账号"
		return q
	}
	if client == nil {
		client = directClient
	}
	req, err := http.NewRequest(http.MethodGet, openAPIBase(acct.Region)+"/api/v2/quota/usage", nil)
	if err != nil {
		q.Message = err.Error()
		return q
	}
	setAuthHeaders(req, acct)
	resp, err := client.Do(req)
	if err != nil {
		q.Message = "网络异常: " + err.Error()
		return q
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		q.Message = err.Error()
		return q
	}
	if resp.StatusCode == 401 || resp.StatusCode == 403 {
		q.Message = fmt.Sprintf("凭据无效或已停用 (HTTP %d)", resp.StatusCode)
		return q
	}
	if resp.StatusCode >= 500 {
		q.Message = fmt.Sprintf("服务异常 (HTTP %d)", resp.StatusCode)
		return q
	}
	var parsed interface{}
	if err := json.Unmarshal(body, &parsed); err != nil {
		q.Message = "响应解析失败"
		return q
	}
	// 分档解析：响应里每个 *Quota 字段是一档额度（userQuota=套餐内、
	// addOnQuota=资源包，专属积分等以后续字段同名出现）。Total/Used/Remaining
	// 取各档合计——每日领取的 Credits 进的是资源包档，只展示套餐内会"领了看不到"。
	if pm, ok := parsed.(map[string]interface{}); ok {
		if exceeded, ok2 := pm["isQuotaExceeded"].(bool); ok2 {
			q.QuotaExceeded = exceeded
		}
		bucketNames := map[string]string{
			"userQuota":  "套餐内",
			"addOnQuota": "资源包",
		}
		for key, val := range pm {
			vm, ok2 := val.(map[string]interface{})
			if !ok2 {
				continue
			}
			if key != "userQuota" && key != "addOnQuota" && !strings.HasSuffix(key, "Quota") {
				continue
			}
			total := quotaNum(vm, "total")
			used := quotaNum(vm, "used")
			remain := quotaNum(vm, "remaining")
			if total == 0 && used == 0 && remain == 0 && key != "userQuota" {
				continue // 全零的非必备档不展示（如某些账号没有资源包）
			}
			name := bucketNames[key]
			if name == "" {
				name = key
			}
			q.Buckets = append(q.Buckets, QuotaBucket{Name: name, Total: total, Used: used, Remaining: remain})
			q.Total += total
			q.Used += used
			q.Remaining += remain
		}
		if len(q.Buckets) > 0 {
			if _, hasFlag := pm["isQuotaExceeded"]; !hasFlag {
				q.QuotaExceeded = q.Remaining <= 0
			}
			if ut, ok2 := pm["userType"].(string); ok2 && ut != "" {
				q.UserType = ut
			}
			// 展示顺序固定：套餐内 → 资源包 → 其它
			order := map[string]int{"套餐内": 0, "资源包": 1}
			sort.SliceStable(q.Buckets, func(i, j int) bool {
				return order[q.Buckets[i].Name] < order[q.Buckets[j].Name]
			})
			q.OK = true
			return q
		}
	}
	// 兜底：宽松策略在任意层级找 total/used/remaining
	if found := findQuotaNumbers(parsed); found != nil {
		q.Total, q.Used, q.Remaining = found[0], found[1], found[2]
		q.QuotaExceeded = q.Remaining <= 0
		q.OK = true
		return q
	}
	q.Message = "响应中未找到额度字段"
	return q
}

// quotaNum 读取额度对象里的数值字段（容忍 float64/int 形态）。
func quotaNum(m map[string]interface{}, key string) int {
	for k, v := range m {
		if !strings.EqualFold(k, key) {
			continue
		}
		switch n := v.(type) {
		case float64:
			return int(n)
		case int:
			return n
		}
	}
	return 0
}

// ProbeUser 用 jt- 查额度接口拿归属用户 ID 与类型（捕获流量建号用）。
func ProbeUser(region, jt string) (uid, userType string, ok bool) {
	if jt == "" {
		return "", "", false
	}
	req, err := http.NewRequest(http.MethodGet, openAPIBase(region)+"/api/v2/quota/usage", nil)
	if err != nil {
		return "", "", false
	}
	req.Header.Set("Authorization", "Bearer "+jt)
	req.Header.Set("User-Agent", qoderElectronUA)
	req.Header.Set("Accept", "application/json")
	resp, err := directClient.Do(req)
	if err != nil {
		return "", "", false
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != 200 {
		return "", "", false
	}
	var r struct {
		UserID   string `json:"userId"`
		UserType string `json:"userType"`
	}
	if json.Unmarshal(body, &r) != nil || r.UserID == "" {
		return "", "", false
	}
	return r.UserID, r.UserType, true
}

func setAuthHeaders(req *http.Request, acct *Account) {
	if acct.MachineToken != "" {
		req.Header.Set("dt-token", acct.MachineToken)
	}
	// 额度接口实测只认 jt-（user_info_json.token）；pt- 会返回 TOKEN_EXPIRE。
	tok := acct.JobToken
	if tok == "" {
		tok = acct.PersonalAccessToken
	}
	if tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	if acct.MachineID != "" {
		req.Header.Set("X-Machine-Id", acct.MachineID)
	}
	if acct.MachineType != "" {
		req.Header.Set("X-Machine-Type", acct.MachineType)
	}
	req.Header.Set("User-Agent", qoderElectronUA)
	req.Header.Set("Accept", "application/json")
}

// qoderElectronUA 与逆向出的 service.qoderElectronUA 一致，
// 使请求指纹与 Qoder 官方客户端一致。
const qoderElectronUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Qoder/1.0 Chrome/148.0.7778.97 Electron/42.2.0 Safari/537.36"

// findQuotaNumbers 在任意嵌套层级寻找第一个同时含 total 与 used/remaining 的对象。
func findQuotaNumbers(v interface{}) []int {
	switch t := v.(type) {
	case map[string]interface{}:
		total, hasTotal := numField(t, "total")
		used, hasUsed := numField(t, "used")
		remain, hasRemain := numField(t, "remaining")
		if hasTotal && (hasUsed || hasRemain) {
			if !hasRemain {
				remain = total - used
			}
			if !hasUsed {
				used = total - remain
			}
			return []int{total, used, remain}
		}
		for _, child := range t {
			if r := findQuotaNumbers(child); r != nil {
				return r
			}
		}
	case []interface{}:
		for _, child := range t {
			if r := findQuotaNumbers(child); r != nil {
				return r
			}
		}
	}
	return nil
}

func numField(m map[string]interface{}, key string) (int, bool) {
	for k, v := range m {
		if !strings.EqualFold(k, key) {
			continue
		}
		switch n := v.(type) {
		case float64:
			return int(n), true
		case int:
			return n, true
		}
	}
	return 0, false
}
