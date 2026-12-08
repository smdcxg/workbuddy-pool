package wb

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func newTestPool(t *testing.T) *Pool {
	t.Helper()
	dir := t.TempDir()
	return NewPool(filepath.Join(dir, "accounts.json"), "https://www.workbuddy.cn", nil, testStore(t, dir))
}

func addAcc(t *testing.T, p *Pool, uid, domain, proxy string) Account {
	t.Helper()
	a, err := p.Add(Account{UserID: uid, Domain: domain, Authorization: "Bearer x.y.z", Proxy: proxy})
	if err != nil {
		t.Fatalf("add %s: %v", uid, err)
	}
	return a
}

func TestPoolAddDedupeAndViews(t *testing.T) {
	p := newTestPool(t)
	addAcc(t, p, "u1", "www.workbuddy.cn", "socks5://u:p@h:1080")
	addAcc(t, p, "u2", "www.workbuddy.cn", "")
	if total, enabled := p.Count(); total != 2 || enabled != 2 {
		t.Fatalf("count=%d enabled=%d", total, enabled)
	}
	// 同 uid+domain 再导入：去重且保留代理。
	orig := p.Views()[0]
	if _, err := p.Add(Account{UserID: "u1", Domain: "www.workbuddy.cn", Authorization: "Bearer new.token.here"}); err != nil {
		t.Fatal(err)
	}
	if total, _ := p.Count(); total != 2 {
		t.Fatalf("dedupe failed, total=%d", total)
	}
	view := p.Views()[0]
	if view.Proxy != orig.Proxy {
		t.Fatalf("proxy not preserved: %q", view.Proxy)
	}
	if view.HasRefreshToken {
		t.Fatalf("unexpected refresh token flag")
	}
}

func TestPoolPickRotationCooling(t *testing.T) {
	p := newTestPool(t)
	a := addAcc(t, p, "u1", "d", "")
	b := addAcc(t, p, "u2", "d", "")
	first, _ := p.pick(map[string]bool{})
	second, _ := p.pick(map[string]bool{})
	if first.ID == second.ID {
		t.Fatalf("expected rotation across two picks, got same %s", first.ID)
	}
	// 排除 A 后只能选 B。
	got, ok := p.pick(map[string]bool{a.ID: true})
	if !ok || got.ID != b.ID {
		t.Fatalf("exclude pick failed: %v %v", got.ID, ok)
	}
	// 冷却两者后无可用。
	p.cooldown(a.ID, time.Minute)
	p.cooldown(b.ID, time.Minute)
	if _, ok := p.pick(map[string]bool{}); ok {
		t.Fatal("expected no account while cooling")
	}
}

func TestPoolDisableAndDelete(t *testing.T) {
	p := newTestPool(t)
	a := addAcc(t, p, "u1", "d", "")
	off := false
	if err := p.Update(a.ID, Patch{Enabled: &off}); err != nil {
		t.Fatal(err)
	}
	if _, ok := p.pick(map[string]bool{}); ok {
		t.Fatal("disabled account should not be picked")
	}
	if err := p.Delete([]string{a.ID}); err != nil {
		t.Fatal(err)
	}
	if total, _ := p.Count(); total != 0 {
		t.Fatalf("delete failed total=%d", total)
	}
}

func TestClientForProxyValidation(t *testing.T) {
	p := newTestPool(t)
	if _, err := p.ClientFor("socks5://u:p@127.0.0.1:1080"); err != nil {
		t.Fatalf("valid socks5 rejected: %v", err)
	}
	if _, err := p.ClientFor("ftp://x:1"); err == nil {
		t.Fatal("unsupported scheme should error")
	}
	if _, err := p.ClientFor(""); err != nil {
		t.Fatalf("direct client should be ok: %v", err)
	}
}

func TestParseDesktopAuthPlaintextAndEncrypted(t *testing.T) {
	dir := t.TempDir()
	plain := filepath.Join(dir, "workbuddy-desktop.info")
	os.WriteFile(plain, []byte(`{"account":{"uid":"uid-1","nickname":"N"},"auth":{"accessToken":"eyJhbGciOiJIUzI1NiJ9.e30.sig","refreshToken":"rt","domain":"www.codebuddy.cn"}}`), 0o600)
	a, note, relevant := parseDesktopAuth(plain)
	if !relevant || note != "" || a.UserID != "uid-1" || a.Authorization == "" || a.Domain != "www.codebuddy.cn" {
		t.Fatalf("parse plaintext failed: %+v note=%q relevant=%v", a, note, relevant)
	}

	enc := filepath.Join(dir, "workbuddy-desktop-ai.info")
	os.WriteFile(enc, []byte(`{"account":{"uid":"uid-2"},"auth":{"accessToken":{"$wbEncrypted":1,"envelope":"xx"}}}`), 0o600)
	if _, note, relevant := parseDesktopAuth(enc); !relevant || note == "" {
		t.Fatalf("expected encrypted note, relevant=%v note=%q", relevant, note)
	}

	// 观测/辅助文件不含登录态：应被判定为不相关而不是报“缺少 accessToken”
	obs := filepath.Join(dir, "workbuddy-desktop.info.1a2b.observation.json")
	os.WriteFile(obs, []byte(`{"version":1,"identity":{"userId":"u"},"active":true}`), 0o600)
	if _, note, relevant := parseDesktopAuth(obs); relevant || note != "" {
		t.Fatalf("observation file should be skipped: relevant=%v note=%q", relevant, note)
	}

	// 深层嵌套的新结构
	deep := filepath.Join(dir, "workbuddy-nested.info")
	os.WriteFile(deep, []byte(`{"data":{"session":{"auth":{"access_token":"eyJhbGciOiJIUzI1NiJ9.e30.sig","refreshtoken":"rt2"}}},"login":{"userInfo":{"userId":"uid-9"}}}`), 0o600)
	a, note, relevant = parseDesktopAuth(deep)
	if !relevant || note != "" || a.UserID != "uid-9" || a.Authorization == "" {
		t.Fatalf("deep parse failed: %+v note=%q relevant=%v", a, note, relevant)
	}
}

func fakeJWT(uid string) string {
	payload := base64.RawURLEncoding.EncodeToString([]byte(`{"uid":"` + uid + `"}`))
	return "eyJhbGciOiJIUzI1NiJ9." + payload + ".sig"
}

func TestImportPasteFormats(t *testing.T) {
	p := newTestPool(t)

	// 1) secrets.json
	sec := `{"authorization":"Bearer ` + fakeJWT("u-1") + `","x_refresh_token":"rt","x_device_token":"dt","x_user_id":"u-1","x-domain":"www.workbuddy.cn"}`
	if res, err := p.ImportPaste(sec); err != nil || len(res.Added) != 1 || res.Added[0].UserID != "u-1" {
		t.Fatalf("secrets paste failed: %+v err=%v", res, err)
	}

	// 同一账号再导入：只更新凭据，不再新增行
	dup, err := p.ImportPaste(sec)
	if err != nil || len(dup.Added) != 0 || len(dup.Updated) != 1 {
		t.Fatalf("duplicate paste should update only: %+v err=%v", dup, err)
	}

	// 2) 面板导出（嵌套 + proxy）
	mgr := `{"accounts":[{"uid":"u-2","nickname":"N2","accessToken":"` + fakeJWT("u-2") + `","refreshToken":"rt2","domain":"www.codebuddy.cn","proxy":"socks5://u:p@h:1080"}]}`
	res, err := p.ImportPaste(mgr)
	if err != nil || len(res.Added) != 1 || res.Added[0].UserID != "u-2" || res.Added[0].Proxy == "" {
		t.Fatalf("manager paste failed: %+v err=%v", res, err)
	}

	// 3) 手机号:AT:RT（uid 从 JWT 解）
	line := "13800000000:" + fakeJWT("u-3") + ":rt3"
	res, err = p.ImportPaste(line)
	if err != nil || len(res.Added) != 1 || res.Added[0].UserID != "u-3" {
		t.Fatalf("colon paste failed: %+v err=%v", res, err)
	}

	// 4) 加密 token 被拒并给说明
	enc := `{"account":{"uid":"u-4"},"auth":{"accessToken":{"$wbEncrypted":1,"envelope":"x"}}}`
	res, _ = p.ImportPaste(enc)
	if len(res.Added) != 0 || len(res.Notes) == 0 {
		t.Fatalf("encrypted should be rejected with note: %+v", res)
	}

	// 5) F12 请求头块
	headers := "Authorization: Bearer " + fakeJWT("u-5") + "\nX-User-Id: u-5\nX-Device-Token: dt5\nX-Domain: www.workbuddy.cn"
	res, err = p.ImportPaste(headers)
	if err != nil || len(res.Added) != 1 || res.Added[0].UserID != "u-5" || !res.Added[0].HasDeviceToken {
		t.Fatalf("header block paste failed: %+v err=%v", res, err)
	}

	// 6) 不透明令牌：手机号:AT:RT（uid 取第一段）
	opaque := "13800000001:abcdefghijklmnopqrstuvwxyz123456:rt6"
	res, err = p.ImportPaste(opaque)
	if err != nil || len(res.Added) != 1 || res.Added[0].UserID != "13800000001" {
		t.Fatalf("opaque colon paste failed: %+v err=%v", res, err)
	}
}

func TestPoolPinnedSelection(t *testing.T) {
	p := newTestPool(t)
	a := addAcc(t, p, "u1", "d", "")
	b := addAcc(t, p, "u2", "d", "")

	if err := p.SetPinned(b.ID); err != nil {
		t.Fatal(err)
	}
	// 固定后连续多次都选同一个号。
	for i := 0; i < 3; i++ {
		got, ok := p.pick(map[string]bool{})
		if !ok || got.ID != b.ID {
			t.Fatalf("pinned pick #%d got %s ok=%v", i, got.ID, ok)
		}
	}
	if v := p.Views(); !v[0].Active && !v[1].Active {
		t.Fatalf("views should mark pinned account active")
	}

	// 固定号停用后回退到其他可用号，而不是直接失败。
	off := false
	if err := p.Update(b.ID, Patch{Enabled: &off}); err != nil {
		t.Fatal(err)
	}
	got, ok := p.pick(map[string]bool{})
	if !ok || got.ID != a.ID {
		t.Fatalf("fallback pick failed: %s ok=%v", got.ID, ok)
	}

	// 固定不存在的账号应报错。
	if err := p.SetPinned("nope"); err == nil {
		t.Fatal("pinning unknown account should error")
	}

	// 删除固定号会清空固定状态。
	if err := p.SetPinned(b.ID); err != nil {
		t.Fatal(err)
	}
	if err := p.Delete([]string{b.ID}); err != nil {
		t.Fatal(err)
	}
	if p.PinnedID() != "" {
		t.Fatalf("pinned should be cleared after delete, got %q", p.PinnedID())
	}
}

func TestCheckinPersistsAcrossReload(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "accounts.json")
	p := NewPool(path, "http://127.0.0.1:1", nil, testStore(t, dir))
	p.setCheckin("w1", checkinState{active: true, checked: true, streak: 6, dailyCredit: 100, at: time.Now()})

	p2 := NewPool(path, "http://127.0.0.1:1", nil, testStore(t, dir))
	p2.loadCheckins()
	p2.mu.Lock()
	ck := p2.checkins["w1"]
	p2.mu.Unlock()
	if !checkedToday(ck) || ck.streak != 6 || ck.dailyCredit != 100 {
		t.Fatalf("重启后签到状态不正确: %+v", ck)
	}

	// 昨天的记录不算今日已签。
	p3 := NewPool(path, "http://127.0.0.1:1", nil, testStore(t, dir))
	p3.setCheckin("w1", checkinState{checked: true, at: time.Now().AddDate(0, 0, -1)})
	if checkedToday(p3.checkins["w1"]) {
		t.Fatal("昨天的签到不应显示为今日已签")
	}
}
