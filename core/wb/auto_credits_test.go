package wb

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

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
	if err := saveAccountsFile(path, []Account{{
		Authorization: "Bearer test", UserID: "uid-1", Domain: "www.workbuddy.cn",
		DeviceToken: "dev", Enabled: true, Nickname: "t",
	}}); err != nil {
		t.Fatalf("save: %v", err)
	}

	var logs []string
	b := New(Config{
		AccountsPath: path,
		SecretsPath:  filepath.Join(dir, "secrets.json"),
		UpstreamBase: srv.URL,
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
