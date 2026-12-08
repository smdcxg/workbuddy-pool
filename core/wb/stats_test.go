package wb

import (
	"path/filepath"
	"testing"
)

func TestRecordRequestStats(t *testing.T) {
	dir := t.TempDir()
	b := New(Config{
		AccountsPath: filepath.Join(dir, "accounts.json"),
		ListenAddr:   "127.0.0.1:0",
		Store:        testStore(t, dir),
		Logf:         func(string, ...any) {},
	})
	b.recordRequest("acc-1", true, "")
	b.recordRequest("acc-1", true, "")
	b.recordRequest("", false, "boom")

	st := b.Status()
	if st.Requests != 2 || st.RequestErrors != 1 {
		t.Fatalf("requests=%d errors=%d", st.Requests, st.RequestErrors)
	}
	if st.RequestsByAcct["acc-1"] != 2 {
		t.Fatalf("per-account count=%v", st.RequestsByAcct)
	}
	if st.LastChatError != "boom" || st.LastRequestAt == "" {
		t.Fatalf("last err=%q at=%q", st.LastChatError, st.LastRequestAt)
	}
}
