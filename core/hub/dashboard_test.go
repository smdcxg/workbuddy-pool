package hub

import (
	"testing"
	"time"
)

func TestGatewayRunningSince(t *testing.T) {
	started := time.Now()
	h := &Hub{startedAt: started}
	if !h.RunningSince().IsZero() {
		t.Fatal("stopped gateway still reports uptime")
	}
	h.running = true
	if !h.RunningSince().Equal(started) {
		t.Fatal("incorrect gateway start time")
	}
}

func TestRequestNotificationAfterRecord(t *testing.T) {
	dir := t.TempDir()
	h := NewHub(dir, testStore(t, dir), nil, nil, nil, nil)
	calls := 0
	h.SetOnRequest(func() {
		calls++
		rows := h.RecentRequests()
		if len(rows) != 1 || rows[0].Model != "demo" {
			t.Errorf("record missing when callback fires: %+v", rows)
		}
	})
	h.addRecord(ChatRecord{Model: "demo", Status: 200}, time.Now())
	h.SetOnRequest(nil)
	h.addRecord(ChatRecord{Model: "demo", Status: 429}, time.Now())
	if calls != 1 {
		t.Fatalf("got %d callbacks, want 1", calls)
	}
}
