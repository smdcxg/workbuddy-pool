package trae

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type UserInfo struct {
	UserID string `json:"userId"`
	Name   string `json:"name"`
	Email  string `json:"email"`
	Region string `json:"region"`
	Mobile string `json:"mobile"`
	Scope  string `json:"scope"`
	Raw    string `json:"raw"`
}

var (
	ideVersionOnce sync.Once
	ideVersionVal  string
)

func ideVersion() string {
	ideVersionOnce.Do(func() {
		ideVersionVal = defaultIDEv
		base := filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "Trae CN")
		raw, err := os.ReadFile(filepath.Join(base, "manifest.json"))
		if err != nil {
			return
		}
		var m struct {
			AppVersion string `json:"appVersion"`
		}
		if json.Unmarshal(raw, &m) == nil && strings.TrimSpace(m.AppVersion) != "" {
			ideVersionVal = strings.TrimSpace(m.AppVersion)
		}
	})
	return ideVersionVal
}

// NormalizeToken 接受裸 JWT、Cloud-IDE-JWT 或 Bearer 前缀。
func NormalizeToken(raw string) string {
	s := strings.TrimSpace(raw)
	for _, p := range []string{"Cloud-IDE-JWT ", "cloud-ide-jwt ", "Bearer ", "bearer "} {
		if strings.HasPrefix(s, p) {
			return strings.TrimSpace(s[len(p):])
		}
	}
	return s
}

func jwtClaims(token string) map[string]any {
	parts := strings.Split(NormalizeToken(token), ".")
	if len(parts) != 3 {
		return nil
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil
	}
	var m map[string]any
	if json.Unmarshal(payload, &m) != nil {
		return nil
	}
	return m
}

func jwtUID(token string) string {
	m := jwtClaims(token)
	if m == nil {
		return ""
	}
	if d, ok := m["data"].(map[string]any); ok {
		if id, ok := d["id"].(string); ok && id != "" {
			return id
		}
	}
	for _, k := range []string{"user_id", "userId", "uid", "sub"} {
		if v, ok := m[k].(string); ok && v != "" {
			return v
		}
	}
	return ""
}

func jwtExpiry(token string) int64 {
	m := jwtClaims(token)
	if m == nil {
		return 0
	}
	if f, ok := m["exp"].(float64); ok && f > 0 {
		return int64(f * 1000)
	}
	return 0
}

// hashDeviceID 仅作为最后兜底；真实设备 ID 应从 storage.json 的 icube-dc 或抓号头读取。
func hashDeviceID(machineID string) string {
	if machineID == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(machineID))
	return hex.EncodeToString(sum[:])[:32]
}

// legacySyntheticDeviceID 识别旧版本用 JS int32 哈希生成的 19 位数字设备号。
func legacySyntheticDeviceID(id string) bool {
	if len(id) != 19 {
		return false
	}
	for _, r := range id {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func deviceIDFor(a Account) string {
	if a.DeviceID != "" && !legacySyntheticDeviceID(a.DeviceID) {
		return a.DeviceID
	}
	// 本机导入的旧账号可能带着旧哈希设备号；同机账号优先换成 storage.json 里的真实设备 ID。
	if ls, err := readLocalAuth(a.Region); err == nil && ls.DeviceID != "" {
		if a.MachineID == "" || ls.MachineID == "" || a.MachineID == ls.MachineID {
			return ls.DeviceID
		}
	}
	if a.DeviceID != "" {
		return a.DeviceID
	}
	if a.DevDeviceID != "" {
		return a.DevDeviceID
	}
	if a.MachineID != "" {
		return hashDeviceID(a.MachineID)
	}
	key := firstNonEmpty(a.UID, a.Email)
	if key == "" {
		return ""
	}
	return hashDeviceID("trae|" + key)
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func buildHeaders(a Account, token string, stream bool) http.Header {
	h := http.Header{}
	ver := firstNonEmpty(a.IDEVersion, ideVersion())
	code := firstNonEmpty(a.IDEVersionCode, defaultIdeCode)
	h.Set("Content-Type", "application/json")
	h.Set("Authorization", "Cloud-IDE-JWT "+token)
	h.Set("X-Cloudide-Token", token)
	h.Set("X-Ide-Token", token)
	h.Set("x-plugin-channel", "icube-ai")
	h.Set("User-Agent", "Trae/"+ver)
	h.Set("x-app-id", appID)
	h.Set("x-app-version", ver)
	h.Set("x-ide-version", ver)
	h.Set("x-ide-version-code", code)
	h.Set("x-app-version-code", code)
	h.Set("x-ide-version-type", "stable")
	h.Set("x-device-brand", "82RF")
	h.Set("x-device-cpu", "Intel")
	h.Set("x-device-id", deviceIDFor(a))
	h.Set("x-machine-id", a.MachineID)
	h.Set("x-os-version", "Windows 10")
	h.Set("x-device-type", "windows")
	h.Set("request-traffic-type", "prod")
	if a.UID != "" {
		h.Set("x-uid", a.UID)
	}
	reqID := randomHex(16)
	h.Set("x-custom-trace-id", reqID)
	h.Set("x-flow-traceparent", "04-"+reqID+"-"+reqID[:16]+"-01")
	h.Set("X-Request-ID", reqID)
	h.Set("X-Trae-Request-ID", reqID)
	if stream {
		h.Set("Accept", "text/event-stream")
	} else {
		h.Set("Accept", "application/json")
	}
	return h
}

type rawResult struct {
	Result json.RawMessage `json:"Result"`
	Data   json.RawMessage `json:"data"`
}

func pickRaw(body []byte) json.RawMessage {
	var rr rawResult
	if json.Unmarshal(body, &rr) == nil {
		if len(rr.Result) > 0 && string(rr.Result) != "null" {
			return rr.Result
		}
		if len(rr.Data) > 0 && string(rr.Data) != "null" {
			return rr.Data
		}
	}
	return body
}

// FetchUserInfo 用 Cloud-IDE-JWT 调 GetUserInfo；失败时可在调用方回退到 JWT claims。
func FetchUserInfo(ctx context.Context, client *http.Client, token, region string) (UserInfo, error) {
	token = NormalizeToken(token)
	body, err := json.Marshal(map[string]any{})
	if err != nil {
		return UserInfo{}, err
	}
	var lastErr error
	for _, host := range oauthHostsCN {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, host+userInfoPath, bytes.NewReader(body))
		if err != nil {
			lastErr = err
			continue
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("x-cloudide-token", token)
		resp, err := client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			lastErr = fmt.Errorf("GetUserInfo HTTP %d: %s", resp.StatusCode, truncate(string(raw), 200))
			continue
		}
		payload := pickRaw(raw)
		var u struct {
			ScreenName         string `json:"ScreenName"`
			UserID             string `json:"UserID"`
			Region             string `json:"Region"`
			NonPlainTextMobile string `json:"NonPlainTextMobile"`
			NonPlainTextEmail  string `json:"NonPlainTextEmail"`
		}
		if json.Unmarshal(payload, &u) == nil && u.UserID != "" {
			return UserInfo{UserID: u.UserID, Name: u.ScreenName, Email: u.NonPlainTextEmail, Region: u.Region, Mobile: u.NonPlainTextMobile, Raw: string(payload)}, nil
		}
		lastErr = fmt.Errorf("GetUserInfo 响应缺少 UserID")
	}
	return UserInfo{}, lastErr
}

type refreshResult struct {
	Token        string
	RefreshToken string
	ExpireAt     int64
	RefreshAt    int64
	Raw          string
}

func decodeRefresh(body []byte) refreshResult {
	var out refreshResult
	var m map[string]any
	if json.Unmarshal(body, &m) != nil {
		return out
	}
	if res, ok := m["Result"].(map[string]any); ok {
		m = res
	}
	if d, ok := m["data"].(map[string]any); ok {
		m = d
	}
	pick := func(keys ...string) string {
		for _, k := range keys {
			if v, ok := m[k].(string); ok && strings.TrimSpace(v) != "" {
				return strings.TrimSpace(v)
			}
		}
		return ""
	}
	out.Token = pick("token", "Token", "access_token", "accessToken")
	out.RefreshToken = pick("refreshToken", "RefreshToken", "refresh_token")
	num := func(keys ...string) int64 {
		for _, k := range keys {
			if v, ok := m[k].(float64); ok && v > 0 {
				return int64(v)
			}
			if v, ok := m[k].(string); ok {
				if t := msFromString(v); t > 0 {
					return t
				}
			}
		}
		return 0
	}
	out.ExpireAt = num("expiredAt", "ExpiredAt", "TokenExpireAt", "tokenExpireAt")
	out.RefreshAt = num("refreshExpiredAt", "RefreshExpiredAt", "RefreshExpireAt", "refreshExpireAt")
	out.Raw = truncate(string(body), 500)
	return out
}

// Refresh 用 refreshToken 换新 JWT；CN 依次尝试 agent / icube / ug 三个入口。
func Refresh(ctx context.Context, client *http.Client, refreshToken string) (refreshResult, error) {
	refreshToken = strings.TrimSpace(refreshToken)
	if refreshToken == "" {
		return refreshResult{}, fmt.Errorf("缺少 refreshToken")
	}
	body, _ := json.Marshal(map[string]any{
		"ClientID":     oauthClientID,
		"RefreshToken": refreshToken,
		"ClientSecret": "-",
		"UserID":       "",
	})
	var lastErr error
	for _, host := range oauthHostsCN {
		path := exchangePath
		if strings.Contains(host, "api.trae.cn") {
			path = "/trae/api/v3/oauth/ExchangeToken"
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, host+path, bytes.NewReader(body))
		if err != nil {
			lastErr = err
			continue
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			lastErr = fmt.Errorf("ExchangeToken HTTP %d @%s: %s", resp.StatusCode, host, truncate(string(raw), 200))
			continue
		}
		res := decodeRefresh(raw)
		if res.Token == "" {
			lastErr = fmt.Errorf("ExchangeToken 响应缺少 Token @%s", host)
			continue
		}
		return res, nil
	}
	return refreshResult{}, lastErr
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
