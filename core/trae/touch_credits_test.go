package trae

import (
	"testing"
	"time"
)

func TestTouchCreditsThrottlesPerAccount(t *testing.T) {
	m := &Manager{
		logf:         func(string, ...any) {},
		accounts:     []Account{{ID: "a1"}},
		quotas:       map[string]Quota{"a1": {OK: true, Remaining: 100, UpdatedAt: time.Now().Unix()}},
		tokCache:     map[string]gwToken{},
		quotaTouched: map[string]time.Time{},
	}

	m.TouchCredits("a1")
	m.mu.Lock()
	first := m.quotaTouched["a1"]
	m.mu.Unlock()
	if first.IsZero() {
		t.Fatal("首次调用应记录节流时间戳")
	}

	m.TouchCredits("a1")
	m.mu.Lock()
	second := m.quotaTouched["a1"]
	m.mu.Unlock()
	if !second.Equal(first) {
		t.Fatal("节流窗口内不应再次触发刷新")
	}

	time.Sleep(200 * time.Millisecond)
	if q, ok := m.CreditFor("a1"); !ok || q.Remaining != 100 {
		t.Fatalf("后台查询失败时不应覆盖上一次成功快照: %+v", q)
	}
}
