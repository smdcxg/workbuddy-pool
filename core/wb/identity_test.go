package wb

import (
	"encoding/base64"
	"encoding/json"
	"testing"
)

func testJWT(claims map[string]any) string {
	h, _ := json.Marshal(map[string]string{"alg": "RS256", "typ": "JWT"})
	p, _ := json.Marshal(claims)
	return base64.RawURLEncoding.EncodeToString(h) + "." + base64.RawURLEncoding.EncodeToString(p) + ".sig"
}

func TestTokenIdentity(t *testing.T) {
	phone := testJWT(map[string]any{"sub": "u1", "preferred_username": "13800001111"})
	if p, u := tokenIdentity("Bearer " + phone); p != "13800001111" || u != "" {
		t.Fatalf("phone=%q username=%q", p, u)
	}
	uname := testJWT(map[string]any{"sub": "u2", "preferred_username": "alice"})
	if p, u := tokenIdentity(uname); p != "" || u != "alice" {
		t.Fatalf("phone=%q username=%q", p, u)
	}
	if p, u := tokenIdentity("not-a-jwt"); p != "" || u != "" {
		t.Fatalf("opaque token leaked identity: %q %q", p, u)
	}
}

func TestDisplayNameFallbacks(t *testing.T) {
	phone := testJWT(map[string]any{"sub": "u1", "preferred_username": "13800001111"})
	a := Account{UserID: "u1", Authorization: "Bearer " + phone}
	if got := a.DisplayName(); got != "13800001111" {
		t.Fatalf("phone fallback: %q", got)
	}
	a.Nickname = "主号"
	if got := a.DisplayName(); got != "主号" {
		t.Fatalf("nickname should win: %q", got)
	}
	// 访问令牌不透明时，退回刷新令牌里的 preferred_username。
	b := Account{UserID: "u2", Authorization: "Bearer opaque", RefreshToken: phone}
	if got := b.DisplayName(); got != "13800001111" {
		t.Fatalf("refresh fallback: %q", got)
	}
}

func TestViewsExposePhoneFromJWT(t *testing.T) {
	p := newTestPool(t)
	phone := testJWT(map[string]any{"sub": "u-phone", "preferred_username": "13800001111"})
	acct, err := p.Add(Account{
		UserID: "u-phone", Domain: "www.workbuddy.cn",
		Authorization: "Bearer " + phone, Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	var v AccountView
	for _, vv := range p.Views() {
		if vv.ID == acct.ID {
			v = vv
		}
	}
	if v.Phone != "13800001111" {
		t.Fatalf("view phone=%q", v.Phone)
	}
	if v.Nickname != "" {
		t.Fatalf("raw nickname should stay empty, got %q", v.Nickname)
	}
	// 重新授权（更新令牌）后手机号跟着令牌走。
	phone2 := testJWT(map[string]any{"sub": "u-phone", "preferred_username": "13900002222"})
	if _, err := p.Add(Account{
		UserID: "u-phone", Domain: "www.workbuddy.cn",
		Authorization: "Bearer " + phone2, Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	for _, vv := range p.Views() {
		if vv.ID == acct.ID && vv.Phone != "13900002222" {
			t.Fatalf("phone not refreshed: %q", vv.Phone)
		}
	}
}
