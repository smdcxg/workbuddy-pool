package trae

import (
	"testing"
	"time"
)

func TestAddReturnsTTLAndUnlocks(t *testing.T) {
	m, err := NewManager(t.TempDir(), nil)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	exp := time.Now().Add(10 * 24 * time.Hour).UnixMilli()
	rexp := time.Now().Add(30 * 24 * time.Hour).UnixMilli()
	v, created, err := m.Add(Account{UID: "u1", Token: "tok", RefreshToken: "ref", TokenExpireAt: exp, RefreshExpireAt: rexp})
	if err != nil || !created {
		t.Fatalf("Add: created=%v err=%v", created, err)
	}
	if v.AccessTTLDays < 9.9 || v.AccessTTLDays > 10.1 {
		t.Fatalf("AccessTTLDays=%v, want ~10", v.AccessTTLDays)
	}
	if v.RefreshTTLDays < 29.9 || v.RefreshTTLDays > 30.1 {
		t.Fatalf("RefreshTTLDays=%v, want ~30", v.RefreshTTLDays)
	}
	if got := len(m.Views()); got != 1 {
		t.Fatalf("Views after Add returned %d accounts, want 1 (mutex leaked?)", got)
	}
	if total, enabled := m.Count(); total != 1 || enabled != 1 {
		t.Fatalf("Count after Add = %d/%d, want 1/1", total, enabled)
	}
}

func TestBuildCodeAndDefaultFunction(t *testing.T) {
	if got := normalizeBuildCode("2.3.108162"); got != defaultIdeCode {
		t.Fatalf("dotted build version should fall back to %s, got %s", defaultIdeCode, got)
	}
	if got := normalizeBuildCode("20250101"); got != "20250101" {
		t.Fatalf("numeric build version should be kept, got %s", got)
	}
	m, err := NewManager(t.TempDir(), nil)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	if got := m.FunctionFor("glm-5.3"); got != "solo_work_remote" {
		t.Fatalf("default Trae function = %q, want solo_work_remote", got)
	}
	if got := m.FunctionFor("auto"); got != "" {
		t.Fatalf("auto must keep inline_chat, got function %q", got)
	}
}

func TestClaimStatePersistsAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	m1, err := NewManager(dir, nil)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	now := time.Now()
	m1.mu.Lock()
	m1.claims["t1"] = claimState{At: now, Result: "replayed"}
	m1.claims["old"] = claimState{At: now.AddDate(0, 0, -10), Result: "ok"}
	m1.mu.Unlock()
	m1.saveClaims()

	m2, err := NewManager(dir, nil)
	if err != nil {
		t.Fatalf("NewManager2: %v", err)
	}
	m2.mu.Lock()
	ck, ok := m2.claims["t1"]
	_, oldKept := m2.claims["old"]
	m2.mu.Unlock()
	if !ok {
		t.Fatal("重启后应恢复当日签到状态")
	}
	if !sameDay(ck.At, time.Now()) || (ck.Result != "ok" && ck.Result != "replayed") {
		t.Fatalf("恢复的签到状态不正确: %+v", ck)
	}
	if oldKept {
		t.Fatal("超过 7 天的签到记录应被清理")
	}
}
