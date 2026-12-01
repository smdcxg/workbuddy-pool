package qoder

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	deviceClientID = "e883ade2-e6e3-4d6d-adf7-f92ceff5fdcb"
	devicePollPath = "/api/v1/deviceToken/poll"
	loginTTL       = 10 * time.Minute
)

type deviceLoginSess struct {
	created  time.Time
	verifier string
	nonce    string
	region   string
}

var deviceLogins = struct {
	sync.Mutex
	m map[string]*deviceLoginSess
}{m: map[string]*deviceLoginSess{}}

func makePKCE() (string, string) {
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-._~"
	raw := make([]byte, 64)
	_, _ = rand.Read(raw)
	var sb strings.Builder
	for _, b := range raw {
		sb.WriteByte(alphabet[int(b)%len(alphabet)])
	}
	verifier := sb.String()
	sum := sha256.Sum256([]byte(verifier))
	return verifier, base64.RawURLEncoding.EncodeToString(sum[:])
}

func newUUIDish() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0F) | 0x40
	b[8] = (b[8] & 0x3F) | 0x80
	h := fmt.Sprintf("%x", b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}

// localMachineUUID 优先用 Qoder IDE 的真机 ID，否则生成并持久化一个。
func (m *Manager) localMachineUUID() string {
	if b, err := os.ReadFile(filepath.Join(os.Getenv("APPDATA"), "Qoder", "machineid")); err == nil {
		if s := strings.TrimSpace(string(b)); len(s) >= 16 {
			return s
		}
	}
	path := filepath.Join(m.dataDir, "qoder-machine-id")
	if b, err := os.ReadFile(path); err == nil {
		if s := strings.TrimSpace(string(b)); s != "" {
			return s
		}
	}
	id := newUUIDish()
	_ = os.MkdirAll(m.dataDir, 0o700)
	_ = os.WriteFile(path, []byte(id), 0o600)
	return id
}

// StartDeviceLogin 发起 Qoder 浏览器设备授权，返回授权 URL 与轮询 state。
// region: cn=国内（qoder.cn）/ intl=国际（qoder.com）。
func (m *Manager) StartDeviceLogin(region string) (map[string]string, error) {
	reg := NormalizeRegion(region)
	verifier, challenge := makePKCE()
	nonce := strings.ReplaceAll(newUUIDish(), "-", "")
	q := url.Values{}
	q.Set("challenge", challenge)
	q.Set("challenge_method", "S256")
	q.Set("nonce", nonce)
	q.Set("client_id", deviceClientID)
	q.Set("machine_id", m.localMachineUUID())
	authURL := deviceWeb(reg) + "/device/selectAccounts?" + q.Encode()
	state := fmt.Sprintf("qd-%d", time.Now().UnixNano())
	deviceLogins.Lock()
	deviceLogins.m[state] = &deviceLoginSess{created: time.Now(), verifier: verifier, nonce: nonce, region: reg}
	deviceLogins.Unlock()
	return map[string]string{"state": state, "authUrl": authURL, "region": reg}, nil
}

// PollDeviceLogin 轮询授权结果；成功后自动入库。
func (m *Manager) PollDeviceLogin(state string) (DeviceLoginStatus, error) {
	deviceLogins.Lock()
	sess, ok := deviceLogins.m[state]
	deviceLogins.Unlock()
	if !ok {
		return DeviceLoginStatus{Status: "unknown", Message: "state 不存在，请重新发起授权"}, nil
	}
	if time.Since(sess.created) > loginTTL {
		deviceLogins.Lock()
		delete(deviceLogins.m, state)
		deviceLogins.Unlock()
		return DeviceLoginStatus{Status: "expired", Message: "授权窗口已过期，请重新发起"}, nil
	}

	q := url.Values{}
	q.Set("nonce", sess.nonce)
	q.Set("verifier", sess.verifier)
	q.Set("challenge_method", "S256")
	req, err := http.NewRequest("GET", openAPIBase(sess.region)+devicePollPath+"?"+q.Encode(), nil)
	if err != nil {
		return DeviceLoginStatus{}, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "QoderWork")
	resp, err := directClient.Do(req)
	if err != nil {
		return DeviceLoginStatus{Status: "pending", Message: "轮询中: " + trunc(err.Error(), 80)}, nil
	}
	defer resp.Body.Close()
	if resp.StatusCode == 404 || resp.StatusCode == 202 {
		return DeviceLoginStatus{Status: "pending", Message: "等待浏览器完成 Qoder 设备授权"}, nil
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != 200 {
		return DeviceLoginStatus{Status: "error", Message: fmt.Sprintf("poll HTTP %d: %s", resp.StatusCode, trunc(string(body), 160))}, nil
	}
	var data struct {
		Token        string `json:"token"`
		DeviceToken  string `json:"device_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int64  `json:"expires_in"`
		ExpiresAt    string `json:"expires_at"`
	}
	if err := json.Unmarshal(body, &data); err != nil {
		return DeviceLoginStatus{Status: "pending", Message: "等待授权完成"}, nil
	}
	tok := data.Token
	if tok == "" {
		tok = data.DeviceToken
	}
	if tok == "" {
		return DeviceLoginStatus{Status: "pending", Message: "等待 token 下发"}, nil
	}

	ui, _ := fetchDeviceUserInfo(sess.region, tok)
	expireAt := time.Now().UnixMilli() + 30*86400*1000
	if data.ExpiresIn > 0 {
		expireAt = time.Now().UnixMilli() + data.ExpiresIn
	} else if data.ExpiresAt != "" {
		if t, perr := time.Parse(time.RFC3339, data.ExpiresAt); perr == nil {
			expireAt = t.UnixMilli()
		}
	}
	email := ui.Email
	if email == "" {
		email = fmt.Sprintf("%s@device.qoder", ui.ID)
	}
	acct := Account{
		Email: email, Name: ui.Name, UID: ui.ID, UserType: ui.UserType, Region: sess.region,
		JobToken: tok, RefreshToken: firstNonEmpty(data.RefreshToken, ui.RefreshToken),
		TokenExpireAt: expireAt, Source: "qoder-oauth",
	}
	if acct.Name == "" {
		acct.Name = acct.Email
	}
	if _, _, err := m.Add(acct); err != nil {
		return DeviceLoginStatus{Status: "error", Message: err.Error()}, nil
	}
	deviceLogins.Lock()
	delete(deviceLogins.m, state)
	deviceLogins.Unlock()
	return DeviceLoginStatus{Status: "ok", Message: "授权成功，账号已加入号池", Email: email}, nil
}

// CancelDeviceLogin 取消进行中的授权。
func (m *Manager) CancelDeviceLogin(state string) {
	deviceLogins.Lock()
	delete(deviceLogins.m, state)
	deviceLogins.Unlock()
}

type deviceUserInfo struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Email        string `json:"email"`
	UserType     string `json:"user_type"`
	RefreshToken string `json:"refreshToken"`
}

func fetchDeviceUserInfo(region, tok string) (deviceUserInfo, error) {
	var ui deviceUserInfo
	req, err := http.NewRequest("GET", openAPIBase(region)+"/api/v1/userinfo", nil)
	if err != nil {
		return ui, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", qoderElectronUA)
	req.Header.Set("Authorization", "Bearer "+tok)
	resp, err := directClient.Do(req)
	if err != nil {
		return ui, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != 200 {
		return ui, fmt.Errorf("userinfo HTTP %d", resp.StatusCode)
	}
	err = json.Unmarshal(body, &ui)
	return ui, err
}

func firstNonEmpty(vv ...string) string {
	for _, v := range vv {
		if v != "" {
			return v
		}
	}
	return ""
}
