package wb

import (
	"path/filepath"
	"testing"
)

func mustBridge(t *testing.T, dir string, accs ...Account) *Bridge {
	t.Helper()
	path := filepath.Join(dir, "accounts.json")
	writeLegacyAccounts(t, path, accs)
	return New(Config{
		AccountsPath: path,
		SecretsPath:  filepath.Join(dir, "secrets.json"),
		UpstreamBase: "http://127.0.0.1:1",
		Store:        testStore(t, dir),
		Logf:         func(string, ...any) {},
	})
}

func TestExportImportRoundTripKeepsProxy(t *testing.T) {
	dir := t.TempDir()
	b := mustBridge(t, dir, Account{
		Nickname: "跨机账号", UserID: "u-100", Domain: "www.workbuddy.cn",
		Authorization: "Bearer tok-1", RefreshToken: "rt-1", DeviceToken: "dev-1",
		Proxy: "socks5://user:pass@1.2.3.4:1080", Enabled: true,
	})
	accs := b.pool.snapshot()
	if len(accs) != 1 {
		t.Fatalf("accounts=%d", len(accs))
	}

	code, err := b.ExportAccountJSON(accs[0].ID)
	if err != nil {
		t.Fatalf("export: %v", err)
	}

	// 导入到独立目录：与 b 不共享同一个状态库，账号才是「新增」。
	dir2 := t.TempDir()
	p2 := NewPool(filepath.Join(dir2, "p2.json"), "http://127.0.0.1:1", nil, testStore(t, dir2))
	res, err := p2.ImportPaste(code)
	if err != nil || len(res.Added) != 1 {
		t.Fatalf("import: err=%v added=%d notes=%v", err, len(res.Added), res.Notes)
	}
	got, ok := p2.getByID(res.Added[0].ID)
	if !ok {
		t.Fatal("imported account missing")
	}
	if got.Authorization != "Bearer tok-1" || got.RefreshToken != "rt-1" || got.DeviceToken != "dev-1" {
		t.Fatalf("credentials not carried: %+v", got)
	}
	if got.Proxy != "socks5://user:pass@1.2.3.4:1080" {
		t.Fatalf("proxy not carried: %q", got.Proxy)
	}
	if got.Nickname != "跨机账号" {
		t.Fatalf("nickname not carried: %q", got.Nickname)
	}
}

func TestReimportUpdatesProxyOnlyWhenProvided(t *testing.T) {
	dir := t.TempDir()
	p := NewPool(filepath.Join(dir, "p.json"), "http://127.0.0.1:1", nil, testStore(t, dir))
	base := Account{UserID: "u-200", Domain: "www.workbuddy.cn", Authorization: "Bearer t", DeviceToken: "d", Enabled: true}

	base.Proxy = "http://1.1.1.1:1000"
	if _, err := p.Add(base); err != nil {
		t.Fatalf("add: %v", err)
	}
	// 再导入不带代理：保留原代理
	noProxy := base
	noProxy.Proxy = ""
	if _, err := p.Add(noProxy); err != nil {
		t.Fatalf("re-add: %v", err)
	}
	if v := p.Views()[0]; v.Proxy != "http://1.1.1.1:1000" {
		t.Fatalf("proxy should be kept, got %q", v.Proxy)
	}
	// 再导入带新代理：覆盖
	withProxy := base
	withProxy.Proxy = "socks5://u:p@2.2.2.2:2000"
	if _, err := p.Add(withProxy); err != nil {
		t.Fatalf("re-add with proxy: %v", err)
	}
	if v := p.Views()[0]; v.Proxy != "socks5://u:p@2.2.2.2:2000" {
		t.Fatalf("proxy should be updated, got %q", v.Proxy)
	}
}
