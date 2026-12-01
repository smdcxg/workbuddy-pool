package qoder

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

const (
	jobTokenExchangePath   = "/api/v1/jobToken/exchange"
	userInfoPath           = "/api/v1/userinfo"
	jobTokenRefreshPath    = "/api/v1/jobToken/refresh"
	deviceTokenRefreshPath = "/api/v1/deviceToken/refresh"
)

// UserInfo 是 /api/v1/userinfo 返回的用户档案（会话快照的身份部分）。
// 实测：仅接受 jt- 作 Bearer（pt- 会 401 TOKEN_EXPIRE）。
type UserInfo struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

// FetchUserInfo 用 jt- 拉取用户档案快照（按账号区域选 OpenAPI 域名）。
func FetchUserInfo(region, jt string) (UserInfo, error) {
	var u UserInfo
	if jt == "" {
		return u, fmt.Errorf("缺少 jt- 凭据")
	}
	req, err := http.NewRequest(http.MethodGet, openAPIBase(region)+userInfoPath, nil)
	if err != nil {
		return u, err
	}
	req.Header.Set("Authorization", "Bearer "+jt)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", qoderElectronUA)
	resp, err := directClient.Do(req)
	if err != nil {
		return u, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != 200 {
		return u, fmt.Errorf("userinfo HTTP %d: %s", resp.StatusCode, trunc(string(body), 200))
	}
	if err := json.Unmarshal(body, &u); err != nil || u.ID == "" {
		return u, fmt.Errorf("userinfo 响应解析失败: %s", trunc(string(body), 200))
	}
	return u, nil
}

// ExchangeJobToken 用 personal_access_token(pt-) 兑换新的 jt-/jrt-。
// 实测：POST {"personal_token": pt-...} → 200 {token, refresh_token, expires_in(ms)}。
func ExchangeJobToken(region, pat string) (jt, jrt string, expireAt int64, err error) {
	payload, _ := json.Marshal(map[string]string{"personal_token": pat})
	req, err := http.NewRequest(http.MethodPost, openAPIBase(region)+jobTokenExchangePath, bytes.NewReader(payload))
	if err != nil {
		return "", "", 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", qoderElectronUA)
	resp, err := directClient.Do(req)
	if err != nil {
		return "", "", 0, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != 200 {
		return "", "", 0, fmt.Errorf("exchange HTTP %d: %s", resp.StatusCode, trunc(string(body), 200))
	}
	var r struct {
		Token        string `json:"token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int64  `json:"expires_in"` // 毫秒
	}
	if err := json.Unmarshal(body, &r); err != nil || r.Token == "" {
		return "", "", 0, fmt.Errorf("exchange 响应解析失败: %s", trunc(string(body), 200))
	}
	expireAt = time.Now().UnixMilli() + r.ExpiresIn
	return r.Token, r.RefreshToken, expireAt, nil
}

func trunc(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// RefreshJobToken 用 jrt- 刷新令牌换新 jt-/jrt-。
// 实测：POST {"refresh_token": jrt-...} → 200 {token, refresh_token, expires_in(ms)}。
func RefreshJobToken(region, jrt string) (jt, newJrt string, expireAt int64, err error) {
	payload, _ := json.Marshal(map[string]string{"refresh_token": jrt})
	req, err := http.NewRequest(http.MethodPost, openAPIBase(region)+jobTokenRefreshPath, bytes.NewReader(payload))
	if err != nil {
		return "", "", 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", qoderElectronUA)
	resp, err := directClient.Do(req)
	if err != nil {
		return "", "", 0, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != 200 {
		return "", "", 0, fmt.Errorf("jobToken/refresh HTTP %d: %s", resp.StatusCode, trunc(string(body), 200))
	}
	var r struct {
		Token        string `json:"token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int64  `json:"expires_in"` // 毫秒
	}
	if err := json.Unmarshal(body, &r); err != nil || r.Token == "" {
		return "", "", 0, fmt.Errorf("refresh 响应解析失败: %s", trunc(string(body), 200))
	}
	expireAt = time.Now().UnixMilli() + r.ExpiresIn
	return r.Token, r.RefreshToken, expireAt, nil
}

// RefreshDeviceToken 用 drt- 设备刷新令牌换新 dt-。IDE 捕获来源的账号走这条链路。
// POST /api/v1/deviceToken/refresh {"refresh_token": drt-...}
// → 200 {token|device_token, refresh_token?, expires_in(ms)|expires_at}，默认 30 天。
func RefreshDeviceToken(region, drt string) (dtok, newDrt string, expireAt int64, err error) {
	payload, _ := json.Marshal(map[string]string{"refresh_token": drt})
	req, err := http.NewRequest(http.MethodPost, openAPIBase(region)+deviceTokenRefreshPath, bytes.NewReader(payload))
	if err != nil {
		return "", "", 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", qoderElectronUA)
	resp, err := directClient.Do(req)
	if err != nil {
		return "", "", 0, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != 200 {
		return "", "", 0, fmt.Errorf("deviceToken/refresh HTTP %d: %s", resp.StatusCode, trunc(string(body), 200))
	}
	var r struct {
		Token        string `json:"token"`
		DeviceToken  string `json:"device_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int64  `json:"expires_in"` // 毫秒
		ExpiresAt    string `json:"expires_at"` // RFC3339
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return "", "", 0, fmt.Errorf("deviceToken/refresh 响应解析失败: %s", trunc(string(body), 200))
	}
	tok := r.Token
	if tok == "" {
		tok = r.DeviceToken
	}
	if tok == "" {
		return "", "", 0, fmt.Errorf("deviceToken/refresh 未返回 token: %s", trunc(string(body), 200))
	}
	newDrt = r.RefreshToken
	if r.ExpiresIn > 0 {
		expireAt = time.Now().UnixMilli() + r.ExpiresIn
	} else if r.ExpiresAt != "" {
		if t, perr := time.Parse(time.RFC3339, r.ExpiresAt); perr == nil {
			expireAt = t.UnixMilli()
		}
	}
	if expireAt == 0 {
		expireAt = time.Now().UnixMilli() + 30*86400*1000
	}
	return tok, newDrt, expireAt, nil
}
