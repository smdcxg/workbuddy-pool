package wb

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"workbuddy-pool/core/store"
)

// platformWB 是本地状态库里 WorkBuddy 账号/签到记录所在的平台键。
const platformWB = "wb"

// Account 是号池里的一个 WorkBuddy 账号（多账号共用额度的基本单位）。
// 与旧的「单份 secrets.json」相比，多了独立的 Proxy（每号一个出口 IP）、
// Enabled 开关与导入来源等字段。
type Account struct {
	ID               string `json:"id"`
	Platform         string `json:"platform,omitempty"` // workbuddy / qoder
	Nickname         string `json:"nickname,omitempty"`
	UserID           string `json:"userId"`
	Domain           string `json:"domain,omitempty"`
	Product          string `json:"product,omitempty"`
	UserAgent        string `json:"userAgent,omitempty"`
	Authorization    string `json:"authorization"` // 形如 "Bearer eyJ..."
	RefreshToken     string `json:"refreshToken,omitempty"`
	DeviceToken      string `json:"deviceToken,omitempty"`
	Proxy            string `json:"proxy,omitempty"` // 每号出口：http/https/socks5 地址，空=直连
	Enabled          bool   `json:"enabled"`
	Source           string `json:"source,omitempty"`
	AddedAt          string `json:"addedAt,omitempty"`
	TokenRefreshedAt string `json:"tokenRefreshedAt,omitempty"`
}

// AccountView 是给界面用的脱敏视图：不返回 access/refresh/device 明文。
type AccountView struct {
	ID               string  `json:"id"`
	Platform         string  `json:"platform"`
	Region           string  `json:"region,omitempty"` // Qoder: cn / intl
	Nickname         string  `json:"nickname"`
	Phone            string  `json:"phone,omitempty"`    // 登录手机号（取自 JWT preferred_username）
	Username         string  `json:"username,omitempty"` // 登录用户名（preferred_username 非手机号时）
	UserID           string  `json:"userId"`
	Domain           string  `json:"domain"`
	Proxy            string  `json:"proxy"`
	Enabled          bool    `json:"enabled"`
	HasDeviceToken   bool    `json:"hasDeviceToken"`
	HasRefreshToken  bool    `json:"hasRefreshToken"`
	Source           string  `json:"source"`
	AddedAt          string  `json:"addedAt"`
	TokenRefreshedAt string  `json:"tokenRefreshedAt,omitempty"`
	AccessTTLDays    float64 `json:"accessTTLDays"`
	RefreshTTLDays   float64 `json:"refreshTTLDays"`
	CoolingSeconds   int     `json:"coolingSeconds"`
	Invalid          bool    `json:"invalid"` // 凭据失效、需要重新导入/登录
	Active           bool    `json:"active"`  // 当前固定消耗的账号（空=自动轮询）

	// 剩余积分（最近一次查询结果；-1 表示尚未查询/查询失败）
	Credits       float64 `json:"credits"`
	BaseCredits   float64 `json:"baseCredits"`   // 套餐基础积分
	BonusCredits  float64 `json:"bonusCredits"`  // 套餐赠送积分
	AddonCredits  float64 `json:"addonCredits"`  // 加购积分
	BenefitCredit float64 `json:"benefitCredit"` // 平台奖励积分
	QuotaTotal    float64 `json:"quotaTotal"`    // 本周期总量
	QuotaUsed     float64 `json:"quotaUsed"`     // 本周期已用 = 总量 - 剩余
	CreditsAt     string  `json:"creditsAt,omitempty"`
	CreditsErr    string  `json:"creditsErr,omitempty"`
	Plan          string  `json:"plan,omitempty"`
	IsPaid        bool    `json:"isPaid"`

	// 每日签到（最近一次查询结果）
	TodayCheckedIn bool   `json:"todayCheckedIn"`
	StreakDays     int    `json:"streakDays"`
	DailyCredit    int    `json:"dailyCredit"`
	CheckinAt      string `json:"checkinAt,omitempty"`
	CheckinErr     string `json:"checkinErr,omitempty"`
}

// DefaultAccountsPath 号池默认落在 %APPDATA%\wb-bridge\accounts.json（与旧 secrets.json 同目录）。
func DefaultAccountsPath() string {
	return filepath.Join(os.Getenv("APPDATA"), "wb-bridge", "accounts.json")
}

func accountID(userID, domain, authorization string) string {
	key := strings.TrimSpace(userID) + "|" + strings.ToLower(strings.TrimSpace(domain))
	if strings.TrimSpace(userID) == "" {
		key = authorization
	}
	sum := sha1.Sum([]byte(key))
	return hex.EncodeToString(sum[:])[:12]
}

func (a *Account) normalize() {
	a.UserID = strings.TrimSpace(a.UserID)
	if a.Platform == "" {
		a.Platform = "workbuddy"
	}
	a.Domain = strings.TrimSpace(a.Domain)
	if a.Domain == "" {
		a.Domain = "www.workbuddy.cn"
	}
	a.Authorization = strings.TrimSpace(a.Authorization)
	if a.Authorization != "" && !strings.HasPrefix(strings.ToLower(a.Authorization), "bearer ") {
		a.Authorization = "Bearer " + a.Authorization
	}
	a.Proxy = strings.TrimSpace(a.Proxy)
	if a.Product == "" {
		a.Product = "SaaS"
	}
	if a.ID == "" {
		a.ID = accountID(a.UserID, a.Domain, a.Authorization)
	}
	if a.AddedAt == "" {
		a.AddedAt = time.Now().Format(time.RFC3339)
	}
}

// valid 判断是否具备发起请求的最低字段。
func (a *Account) valid() bool {
	return strings.HasPrefix(strings.ToLower(a.Authorization), "bearer ") && a.UserID != ""
}

func (a *Account) accessTTLDays() float64 {
	if exp, ok := JWTExpiry(a.Authorization); ok {
		return round1(time.Until(exp).Hours() / 24)
	}
	return 0
}

func (a *Account) refreshTTLDays() float64 {
	if exp, ok := JWTExpiry(a.RefreshToken); ok {
		return round1(time.Until(exp).Hours() / 24)
	}
	return 0
}

// loadAccountsFile 只读旧版 accounts.json（仅用于首次导入本地状态库）。
func loadAccountsFile(path string) ([]Account, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var list []Account
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, fmt.Errorf("解析 accounts.json: %w", err)
	}
	for i := range list {
		list[i].normalize()
	}
	return list, nil
}

// accountRows 把账号列表按原顺序转成状态库的行（每行一个账号的原始 JSON）。
func accountRows(list []Account) ([]store.Row, error) {
	rows := make([]store.Row, 0, len(list))
	for _, a := range list {
		raw, err := json.Marshal(a)
		if err != nil {
			return nil, err
		}
		rows = append(rows, store.Row{ID: a.ID, Data: raw})
	}
	return rows, nil
}

// accountsFromRows 把状态库的行还原成账号列表（按库内顺序）。
func accountsFromRows(rows []store.Row) ([]Account, error) {
	list := make([]Account, 0, len(rows))
	for _, r := range rows {
		var a Account
		if err := json.Unmarshal(r.Data, &a); err != nil {
			return nil, err
		}
		a.normalize()
		list = append(list, a)
	}
	return list, nil
}

// migrateFromSecrets 把旧的单份 secrets.json 迁成一个账号（只在 accounts 文件缺失时调用）。
func migrateFromSecrets(secretsPath string) ([]Account, bool) {
	s, err := LoadSecrets(secretsPath)
	if err != nil {
		return nil, false
	}
	a := Account{
		Nickname:      "WorkBuddy（旧凭据迁移）",
		UserID:        s.UserID,
		Domain:        s.Domain,
		Product:       s.Product,
		UserAgent:     s.UserAgent,
		Authorization: s.Authorization,
		RefreshToken:  s.RefreshToken,
		DeviceToken:   s.DeviceToken,
		Enabled:       true,
		Source:        "secrets.json",
	}
	a.normalize()
	return []Account{a}, true
}
