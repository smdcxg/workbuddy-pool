package wb

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// TokenManager 负责读取 secrets 并在访问令牌临近过期时用 refresh token 自动续期。
// 实测：刷新返回新的 refresh token，但旧 token 仍然有效，不会与 WorkBuddy 客户端互踢。
type TokenManager struct {
	mu       sync.Mutex
	path     string
	baseURL  string
	client   *http.Client
	lastAt   time.Time
	lastErr  string
	lastFail time.Time
}

func NewTokenManager(secretsPath, baseURL string) *TokenManager {
	return &TokenManager{
		path:    secretsPath,
		baseURL: strings.TrimRight(baseURL, "/"),
		client: &http.Client{
			Timeout: 20 * time.Second,
		},
	}
}

func (m *TokenManager) Secrets() (*Secrets, error) {
	return LoadSecrets(m.path)
}

// Ensure 返回可用于上游的凭据。remaining 低于 minTTL 时自动刷新；
// force=true 时跳过 TTL 判断与失败退避（用于上游 401 后重试）。
func (m *TokenManager) Ensure(ctx context.Context, force bool, minTTL time.Duration) (*Secrets, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	s, err := LoadSecrets(m.path)
	if err != nil {
		return nil, err
	}
	if !force {
		if exp, ok := s.AccessExpiry(); ok && time.Until(exp) > minTTL {
			return s, nil
		}
		if s.RefreshToken == "" {
			return s, fmt.Errorf("access token 临近过期且没有 refresh token，请在抓包台重新导出")
		}
		if !m.lastFail.IsZero() && time.Since(m.lastFail) < 10*time.Minute {
			return s, fmt.Errorf("上次刷新失败，10 分钟后再试：%s", m.lastErr)
		}
	}
	refreshed, err := m.refreshLocked(ctx, s)
	if err != nil {
		m.lastErr = err.Error()
		m.lastFail = time.Now()
		return s, err
	}
	return refreshed, nil
}

// RefreshNow 强制刷新一次。
func (m *TokenManager) RefreshNow(ctx context.Context) (*Secrets, error) {
	return m.Ensure(ctx, true, 0)
}

func (m *TokenManager) LastRefresh() (time.Time, string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.lastAt, m.lastErr
}

func (m *TokenManager) refreshLocked(ctx context.Context, s *Secrets) (*Secrets, error) {
	if s.RefreshToken == "" {
		return nil, fmt.Errorf("secrets 里没有 x_refresh_token，请用 mitm/addon_wb_watch.py 重新导出")
	}
	domain := s.Domain
	if domain == "" {
		domain = "www.workbuddy.cn"
	}
	ua := s.UserAgent
	if ua == "" {
		ua = "WorkBuddy/5.11.3 WorkBuddy/5.11.3 CLI/2.176.0"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.baseURL+"/v2/plugin/auth/token/refresh", bytes.NewReader([]byte("{}")))
	if err != nil {
		return nil, err
	}
	h := req.Header
	h.Set("Content-Type", "application/json")
	h.Set("Accept", "application/json, text/plain, */*")
	h.Set("X-Refresh-Token", s.RefreshToken)
	h.Set("X-Auth-Refresh-Source", "plugin")
	h.Set("X-Device-Token", s.DeviceToken)
	h.Set("X-User-Id", s.UserID)
	h.Set("X-Domain", domain)
	if s.Product != "" {
		h.Set("X-Product", s.Product)
	} else {
		h.Set("X-Product", "SaaS")
	}
	h.Set("X-Client-Version", "5.11.3")
	h.Set("X-Client-Platform", "windows")
	h.Set("X-Client-Product", "WorkBuddy")
	h.Set("User-Agent", ua)
	if s.Authorization != "" {
		h.Set("Authorization", s.Authorization)
	}

	resp, err := m.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("刷新请求失败: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	var out struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
		Data *struct {
			AccessToken      string `json:"accessToken"`
			RefreshToken     string `json:"refreshToken"`
			ExpiresIn        int64  `json:"expiresIn"`
			RefreshExpiresIn int64  `json:"refreshExpiresIn"`
			TokenType        string `json:"tokenType"`
			Domain           string `json:"domain"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("刷新响应解析失败 HTTP %d: %s", resp.StatusCode, truncate(string(raw), 200))
	}
	if resp.StatusCode != 200 || out.Code != 0 || out.Data == nil || out.Data.AccessToken == "" {
		return nil, fmt.Errorf("刷新被拒绝 HTTP %d code=%d %s", resp.StatusCode, out.Code, truncate(string(raw), 200))
	}

	s.Authorization = "Bearer " + strings.TrimPrefix(out.Data.AccessToken, "Bearer ")
	if out.Data.RefreshToken != "" {
		s.RefreshToken = out.Data.RefreshToken
	}
	if out.Data.Domain != "" {
		s.Domain = out.Data.Domain
	}
	s.TokenRefreshedAt = time.Now().Format(time.RFC3339)
	if err := s.Save(m.path); err != nil {
		return nil, fmt.Errorf("保存新凭据失败: %w", err)
	}
	m.lastAt = time.Now()
	m.lastErr = ""
	m.lastFail = time.Time{}
	return s, nil
}

func truncate(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
