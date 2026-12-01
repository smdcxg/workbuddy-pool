package wb

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Secrets 是 mitm/addon_wb_watch.py 导出的 WorkBuddy 凭据。
type Secrets struct {
	Authorization    string `json:"authorization"`
	RefreshToken     string `json:"x_refresh_token"`
	DeviceToken      string `json:"x_device_token"`
	UserID           string `json:"x_user_id"`
	Domain           string `json:"x-domain"`
	Product          string `json:"x-product"`
	UserAgent        string `json:"user_agent"`
	CapturedAt       string `json:"captured_at"`
	TokenRefreshedAt string `json:"token_refreshed_at,omitempty"`
}

// DefaultSecretsPath 默认在 %APPDATA%\wb-bridge\secrets.json（仓库外）。
func DefaultSecretsPath() string {
	return filepath.Join(os.Getenv("APPDATA"), "wb-bridge", "secrets.json")
}

func LoadSecrets(path string) (*Secrets, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var s Secrets
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, fmt.Errorf("解析 secrets: %w", err)
	}
	if !strings.HasPrefix(strings.ToLower(s.Authorization), "bearer ") || s.DeviceToken == "" || s.UserID == "" {
		return nil, fmt.Errorf("secrets 不完整：需要 authorization / x_device_token / x_user_id")
	}
	return &s, nil
}

// Save 原子写入，保留调用方目录权限。
func (s *Secrets) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(s, "", " ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// JWTExpiry 解析 JWT 的 exp。
func JWTExpiry(token string) (time.Time, bool) {
	token = strings.TrimSpace(token)
	if strings.HasPrefix(strings.ToLower(token), "bearer ") {
		token = strings.TrimSpace(token[7:])
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return time.Time{}, false
	}
	payload, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return time.Time{}, false
	}
	var p struct {
		Exp int64 `json:"exp"`
	}
	if json.Unmarshal(payload, &p) != nil || p.Exp == 0 {
		return time.Time{}, false
	}
	return time.Unix(p.Exp, 0), true
}

func (s *Secrets) AccessExpiry() (time.Time, bool) {
	return JWTExpiry(s.Authorization)
}

func (s *Secrets) RefreshExpiry() (time.Time, bool) {
	return JWTExpiry(s.RefreshToken)
}
