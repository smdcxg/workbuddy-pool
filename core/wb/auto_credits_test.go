package wb

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"workbuddy-pool/core/store"
)

// writeLegacyAccounts 写一份旧版 accounts.json，供号池首次导入状态库。
func writeLegacyAccounts(t *testing.T, path string, list []Account) {
	t.Helper()
	raw, err := json.Marshal(list)
	if err != nil {
		t.Fatalf("marshal accounts: %v", err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatalf("write accounts: %v", err)
	}
}

func TestRunCreditsRefreshUpdatesPool(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/billing/meter/get-user-resource-summary" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"data":{"TotalCredits":"12.5","CreditGroups":[
			{"Kind":"plan_base","CycleRemainCapacity":"10","CycleTotalCapacity":"100"},
			{"Kind":"benefit","CycleRemainCapacity":"2.5","CycleTotalCapacity":"10"}]}}`))
	}))
	defer srv.Close()

	dir := t.TempDir()
	path := filepath.Join(dir, "accounts.json")
	writeLegacyAccounts(t, path, []Account{{
		Authorization: "Bearer test", UserID: "uid-1", Domain: "www.workbuddy.cn",
		DeviceToken: "dev", Enabled: true, Nickname: "t",
	}})

	var logs []string
	b := New(Config{
		AccountsPath: path,
		SecretsPath:  filepath.Join(dir, "secrets.json"),
		UpstreamBase: srv.URL,
		Store:        testStore(t, dir),
		Logf:         func(f string, a ...any) { logs = append(logs, f) },
	})
	if n := len(b.pool.snapshot()); n != 1 {
		t.Fatalf("accounts=%d", n)
	}

	b.runCreditsRefresh()

	views := b.pool.Views()
	if views[0].Credits != 12.5 || views[0].BaseCredits != 10 || views[0].BenefitCredit != 2.5 {
		t.Fatalf("view credits=%v base=%v benefit=%v", views[0].Credits, views[0].BaseCredits, views[0].BenefitCredit)
	}
	found := false
	for _, l := range logs {
		if strings.Contains(l, "积分自动刷新") {
			found = true
		}
	}
	if !found {
		t.Fatalf("want auto-refresh log, got %v", logs)
	}

	// 再跑一次且数值不变：不应重复记日志
	before := len(logs)
	b.runCreditsRefresh()
	if len(logs) != before {
		t.Fatalf("unexpected duplicate log: %v", logs[before:])
	}
}

// testStore 打开测试用状态库，并在用例结束时关闭（Windows 下 TempDir 清理要求句柄已释放）。
func testStore(t *testing.T, dir string) *store.Store {
	t.Helper()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}
