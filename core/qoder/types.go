package qoder

import "time"

// Account 是 Qoder 号池里的一个账号。会话凭据优先级：
// JobToken(jt-/dt-) → RefreshToken(jrt-/drt-) 刷新 → PersonalAccessToken(pt-) 兑换。
type Account struct {
	ID                  string `json:"id"`
	Email               string `json:"email"`
	Name                string `json:"name,omitempty"`
	Region              string `json:"region,omitempty"` // cn（国内，默认）/ intl
	UID                 string `json:"uid,omitempty"`
	MachineCode         string `json:"machine_code,omitempty"`
	MachineID           string `json:"machine_id,omitempty"`
	MachineToken        string `json:"machine_token,omitempty"`
	MachineType         string `json:"machine_type,omitempty"`
	UserInfoJSON        string `json:"user_info_json,omitempty"`
	UserType            string `json:"user_type,omitempty"`
	PersonalAccessToken string `json:"personal_access_token,omitempty"`
	JobToken            string `json:"job_token,omitempty"`
	RefreshToken        string `json:"refresh_token,omitempty"`
	TokenExpireAt       int64  `json:"token_expire_at,omitempty"`
	Proxy               string `json:"proxy,omitempty"`
	AddedAt             string `json:"added_at,omitempty"`
	Disabled            bool   `json:"disabled"`
	Source              string `json:"source,omitempty"`
}

type QuotaBucket struct {
	Name      string `json:"name"`
	Total     int    `json:"total"`
	Used      int    `json:"used"`
	Remaining int    `json:"remaining"`
}

type Quota struct {
	Total         int           `json:"total"`
	Used          int           `json:"used"`
	Remaining     int           `json:"remaining"`
	QuotaExceeded bool          `json:"quotaExceeded"`
	UserType      string        `json:"userType"`
	PlanTier      string        `json:"planTier"`
	OK            bool          `json:"ok"`
	Message       string        `json:"message"`
	Buckets       []QuotaBucket `json:"buckets,omitempty"`
	UpdatedAt     int64         `json:"updatedAt"`
}

type CreditResult struct {
	ID      string  `json:"id"`
	Email   string  `json:"email"`
	Credits float64 `json:"credits"`
	Error   string  `json:"error,omitempty"`
}

type ClaimRecord struct {
	ID     string `json:"id,omitempty"`
	Email  string `json:"email"`
	Result string `json:"result"`
	Info   string `json:"info"`
}

type ClaimSummary struct {
	At       string        `json:"at"`
	Scanned  int           `json:"scanned"`
	Claimed  int           `json:"claimed"`
	Replayed int           `json:"replayed"`
	Errors   int           `json:"errors"`
	Records  []ClaimRecord `json:"records"`
}

type DeviceLoginStatus struct {
	Status  string `json:"status"`
	Message string `json:"message"`
	Email   string `json:"email,omitempty"`
}

type claimState struct {
	At     time.Time `json:"at"`
	Result string    `json:"result"`
	Amount int       `json:"amount"`
	Streak int       `json:"streak,omitempty"` // 本机记录的连续签到天数（接口不返回）
}

type CreditSummary struct {
	Accounts int     `json:"accounts"`
	Known    int     `json:"known"`
	Total    float64 `json:"total"`
}
