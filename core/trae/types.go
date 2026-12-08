package trae

import "time"

// Account 是 Trae CN 号池账号。Token 是 Cloud-IDE-JWT，RefreshToken 用于
// oauth/ExchangeToken 轮换；MachineID 来自本机 storage.json/抓号请求头。
type Account struct {
	ID              string `json:"id"`
	Email           string `json:"email,omitempty"`
	Name            string `json:"name,omitempty"`
	UID             string `json:"uid,omitempty"`
	Region          string `json:"region,omitempty"` // cn（当前只支持国内版）
	Token           string `json:"token,omitempty"`
	RefreshToken    string `json:"refresh_token,omitempty"`
	TokenExpireAt   int64  `json:"token_expire_at,omitempty"`   // 毫秒
	RefreshExpireAt int64  `json:"refresh_expire_at,omitempty"` // 毫秒
	DeviceID        string `json:"device_id,omitempty"`
	MachineID       string `json:"machine_id,omitempty"`
	SQMID           string `json:"sqm_id,omitempty"`
	DevDeviceID     string `json:"dev_device_id,omitempty"`
	IDEVersion      string `json:"ide_version,omitempty"`
	IDEVersionCode  string `json:"ide_version_code,omitempty"`
	UserInfoJSON    string `json:"user_info_json,omitempty"`
	Proxy           string `json:"proxy,omitempty"`
	AddedAt         string `json:"added_at,omitempty"`
	Disabled        bool   `json:"disabled"`
	Source          string `json:"source,omitempty"`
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
	Plan          string        `json:"plan,omitempty"`
	IsPaid        bool          `json:"isPaid"`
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

type CreditSummary struct {
	Accounts int     `json:"accounts"`
	Known    int     `json:"known"`
	Total    float64 `json:"total"`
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

type CheckinStatus struct {
	Enabled     bool   `json:"enabled"`
	CheckedIn   bool   `json:"checkedIn"`
	Credits     int    `json:"credits"`
	Message     string `json:"message,omitempty"`
	BusinessDay string `json:"businessDay,omitempty"`
}

type claimState struct {
	At     time.Time `json:"at"`
	Result string    `json:"result"`
	Amount int       `json:"amount"`
	Streak int       `json:"streak,omitempty"` // 本机记录的连续签到天数（接口不返回）
}

// CaptureInput 是从抓号代理/粘贴/本机导入汇入的凭据。
type CaptureInput struct {
	Token           string
	RefreshToken    string
	TokenExpireAt   int64
	RefreshExpireAt int64
	UID             string
	Email           string
	Name            string
	Region          string
	MachineID       string
	DeviceID        string
	SQMID           string
	DevDeviceID     string
	IDEVersion      string
	IDEVersionCode  string
	UserInfoJSON    string
	Host            string
	Source          string
}
