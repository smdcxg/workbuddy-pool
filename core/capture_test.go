package core

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"workbuddy-pool/core/wb"
)

func TestIsWBCaptureHost(t *testing.T) {
	yes := []string{"www.workbuddy.cn", "workbuddy.cn", "api.codebuddy.ai", "WWW.WORKBUDDY.CN."}
	no := []string{"example.com", "workbuddy.cn.evil.com", "notworkbuddy.com"}
	for _, h := range yes {
		if !isWBCaptureHost(h) {
			t.Fatalf("expected target: %s", h)
		}
	}
	for _, h := range no {
		if isWBCaptureHost(h) {
			t.Fatalf("expected pass-through: %s", h)
		}
	}
}

func TestCaptureHeadersExtractAndDedupe(t *testing.T) {
	dir := t.TempDir()
	var got []wb.Account
	c, err := NewCapture(dir, 0, func(a wb.Account) (bool, error) {
		got = append(got, a)
		return len(got) == 1, nil
	})
	if err != nil {
		t.Fatal(err)
	}

	h := http.Header{}
	h.Set("Authorization", "Bearer eyJhbGciOiJIUzI1NiJ9.dGVzdA.sig")
	h.Set("X-User-Id", "uid-12345678")
	h.Set("X-Device-Token", "dt-abc")
	h.Set("X-Refresh-Token", "rt-xyz")
	h.Set("X-Domain", "www.workbuddy.cn")
	h.Set("X-Product", "WorkBuddy")
	h.Set("User-Agent", "Mozilla/5.0 test")

	c.captureHeaders("www.workbuddy.cn", h)
	if len(got) != 1 {
		t.Fatalf("expected 1 account, got %d", len(got))
	}
	a := got[0]
	if a.UserID != "uid-12345678" || a.DeviceToken != "dt-abc" || a.RefreshToken != "rt-xyz" ||
		a.Domain != "www.workbuddy.cn" || a.Product != "WorkBuddy" || a.Source != "capture:www.workbuddy.cn" {
		t.Fatalf("unexpected account: %+v", a)
	}

	// 同一 uid + 同一 Authorization：去重，不重复写盘。
	c.captureHeaders("www.workbuddy.cn", h)
	if len(got) != 1 {
		t.Fatalf("dedupe failed, got %d", len(got))
	}

	// 换新 Authorization：应再次入池（刷新后的令牌）。
	h.Set("Authorization", "Bearer eyJhbGciOiJIUzI1NiJ9.dGVzdDI.sig")
	c.captureHeaders("www.workbuddy.cn", h)
	if len(got) != 2 {
		t.Fatalf("expected re-capture on token change, got %d", len(got))
	}

	// 缺 X-User-Id 且 JWT 里也没有 uid 的请求不算账号。
	h2 := http.Header{}
	h2.Set("Authorization", "Bearer eyJhbGciOiJIUzI1NiJ9.only.sig")
	c.captureHeaders("www.workbuddy.cn", h2)
	if len(got) != 2 {
		t.Fatalf("missing uid should be ignored, got %d", len(got))
	}

	// 缺 X-User-Id 但 JWT 带 uid：从令牌兜底解析。
	h3 := http.Header{}
	payload := base64.RawURLEncoding.EncodeToString([]byte(`{"uid":"uid-jwt-9"}`))
	h3.Set("Authorization", "Bearer eyJhbGciOiJIUzI1NiJ9."+payload+".sig")
	c.captureHeaders("www.workbuddy.cn", h3)
	if len(got) != 3 || got[2].UserID != "uid-jwt-9" {
		t.Fatalf("jwt uid fallback failed: %+v", got)
	}

	st := c.Status()
	if st.Captured != 2 || st.LastUser != "uid***wt-9" {
		t.Fatalf("unexpected status: %+v", st)
	}
}

// TestParseAuthJSON 登录/刷新接口的响应体里带 accessToken，必须能直接解析成账号。
func TestParseAuthJSON(t *testing.T) {
	var got []wb.Account
	c, err := NewCapture(t.TempDir(), 0, func(a wb.Account) (bool, error) {
		got = append(got, a)
		return true, nil
	})
	if err != nil {
		t.Fatal(err)
	}

	body := []byte(`{"code":0,"data":{"data":{"accessToken":"eyJhbGciOiJIUzI1NiJ9.body.sig","refreshToken":"rt-1","uid":"uid-999","nickname":"N"}}}`)
	c.parseAuthJSON("www.workbuddy.cn", body)
	if len(got) != 1 {
		t.Fatalf("expected account from login body, got %d", len(got))
	}
	a := got[0]
	if a.UserID != "uid-999" || a.Authorization != "Bearer eyJhbGciOiJIUzI1NiJ9.body.sig" ||
		a.RefreshToken != "rt-1" || a.Nickname != "N" || a.Domain != "www.workbuddy.cn" {
		t.Fatalf("unexpected account: %+v", a)
	}

	// 只有 token 没有 uid：先挂起，后续请求头补全时合并 refreshToken。
	pendingBody := []byte(`{"data":{"accessToken":"eyJhbGciOiJIUzI1NiJ9.pending.sig"}}`)
	c.parseAuthJSON("www.workbuddy.cn", pendingBody)
	if len(got) != 1 {
		t.Fatalf("pending token should not be submitted without uid")
	}
	h := http.Header{}
	h.Set("Authorization", "Bearer eyJhbGciOiJIUzI1NiJ9.pending.sig")
	h.Set("X-User-Id", "uid-pending")
	c.captureHeaders("www.workbuddy.cn", h)
	if len(got) != 2 {
		t.Fatalf("pending token should merge on header capture, got %d", len(got))
	}
	if got[1].UserID != "uid-pending" {
		t.Fatalf("unexpected merged account: %+v", got[1])
	}
}

func TestMaskUID(t *testing.T) {
	if maskUID("abc") != "***" {
		t.Fatal("short uid should be fully masked")
	}
	if maskUID("uid-12345678") != "uid***5678" {
		t.Fatalf("unexpected mask: %s", maskUID("uid-12345678"))
	}
}

// TestCaptureMITMEndToEnd 走一遍真实链路：客户端 CONNECT → 本地代理 TLS 劫持 →
// 上游（httptest TLS）回包。登录接口没有 Authorization 头，token 只在响应体里，
// 这里验证响应体能被解析成账号，且响应原样转发给客户端。
func TestCaptureMITMEndToEnd(t *testing.T) {
	const loginBody = `{"code":0,"data":{"data":{"accessToken":"eyJhbGciOiJIUzI1NiJ9.body.sig","refreshToken":"rt-e2e","uid":"uid-e2e-1","nickname":"E2E"}}}`
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/auth/token" {
			t.Errorf("unexpected upstream path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(loginBody))
	}))
	defer upstream.Close()
	upAddr := strings.TrimPrefix(upstream.URL, "https://")

	var got []wb.Account
	c, err := NewCapture(t.TempDir(), 0, func(a wb.Account) (bool, error) {
		got = append(got, a)
		return true, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// 测试里上游证书不匹配目标域名，并固定拨号到 httptest 服务。
	c.transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	c.transport.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, upAddr)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go c.acceptLoop(ln)

	raw, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	fmt.Fprintf(raw, "CONNECT www.workbuddy.cn:443 HTTP/1.1\r\nHost: www.workbuddy.cn:443\r\n\r\n")
	br := bufio.NewReader(raw)
	connectResp, err := http.ReadResponse(br, &http.Request{Method: http.MethodConnect})
	if err != nil {
		t.Fatalf("read CONNECT response: %v", err)
	}
	if connectResp.StatusCode != 200 {
		t.Fatalf("CONNECT status = %d", connectResp.StatusCode)
	}

	caPEM, err := os.ReadFile(c.ca.CertPath())
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(caPEM) {
		t.Fatal("bad CA pem")
	}
	tlsConn := tls.Client(raw, &tls.Config{ServerName: "www.workbuddy.cn", RootCAs: pool})
	if err := tlsConn.Handshake(); err != nil {
		t.Fatalf("client handshake: %v", err)
	}
	defer tlsConn.Close()

	// 登录轮询：不带 Authorization（X-No-Authorization），token 只在响应体。
	fmt.Fprintf(tlsConn, "GET /v2/auth/token?state=abc HTTP/1.1\r\n"+
		"Host: www.workbuddy.cn\r\n"+
		"X-No-Authorization: true\r\n"+
		"Connection: close\r\n\r\n")

	inner, err := http.ReadResponse(bufio.NewReader(tlsConn), nil)
	if err != nil {
		t.Fatalf("read inner response: %v", err)
	}
	if inner.StatusCode != 200 {
		t.Fatalf("inner status = %d", inner.StatusCode)
	}
	respBody, _ := io.ReadAll(inner.Body)
	inner.Body.Close()
	if string(respBody) != loginBody {
		t.Fatalf("response body not forwarded intact: %q", string(respBody))
	}

	if len(got) != 1 {
		t.Fatalf("expected account parsed from login response, got %d: %+v", len(got), got)
	}
	a := got[0]
	if a.UserID != "uid-e2e-1" || a.Authorization != "Bearer eyJhbGciOiJIUzI1NiJ9.body.sig" ||
		a.RefreshToken != "rt-e2e" || a.Nickname != "E2E" {
		t.Fatalf("unexpected account: %+v", a)
	}
	if a.Domain != "www.workbuddy.cn" || !strings.HasPrefix(a.Source, "capture:") {
		t.Fatalf("unexpected domain/source: %+v", a)
	}
}
