package gateway

import (
	"encoding/json"
	"testing"
	"time"
)

func TestMemPoolKeysByAccountID(t *testing.T) {
	a := &Account{ID: "t-1", UID: "user-1", Token: "tok"}
	p := NewMemPool([]*Account{a})

	if got := p.Pick("", map[string]bool{"t-1": true}); got != nil {
		t.Fatalf("exclude by account ID should skip the account, got %+v", got)
	}
	p.Cooldown("t-1", time.Minute)
	if got := p.Pick("", map[string]bool{}); got != nil {
		t.Fatalf("cooldown by account ID should skip the account, got %+v", got)
	}
	p.Invalidate("t-1")
	if got := p.Pick("", map[string]bool{}); got != nil {
		t.Fatalf("invalidated account should be skipped, got %+v", got)
	}
}

func TestResolveModelKeyUsesSoloWorkRemote(t *testing.T) {
	key, fn := ResolveModelKey("GLM-5.3")
	if key != "glm-5.3" || fn != "solo_work_remote" {
		t.Fatalf("ResolveModelKey(GLM-5.3) = %q/%q, want glm-5.3/solo_work_remote", key, fn)
	}
}

func TestToolCallPartsParsesFunctionCall(t *testing.T) {
	var first, second []toolCallDelta
	if err := json.Unmarshal([]byte(`[{"index":0,"id":"call_1","type":"function","function_call":{"name":"get_time","arguments":""}}]`), &first); err != nil {
		t.Fatal(err)
	}
	name, args := toolCallParts(first[0])
	if name != "get_time" || args != "" {
		t.Fatalf("first call = %q/%q", name, args)
	}
	if err := json.Unmarshal([]byte(`[{"index":0,"id":"","type":"","function_call":{"name":"","arguments":"{}"}}]`), &second); err != nil {
		t.Fatal(err)
	}
	name, args = toolCallParts(second[0])
	if name != "" || args != "{}" {
		t.Fatalf("second call = %q/%q", name, args)
	}
}

func TestVisibleTraeTextDropsInternalReasoningJSON(t *testing.T) {
	if got := visibleTraeText(`{"reasoning_content":"internal"}`); got != "" {
		t.Fatalf("reasoning wrapper leaked: %q", got)
	}
	if got := visibleTraeText(`{"content":"hello"}`); got != "hello" {
		t.Fatalf("content wrapper = %q", got)
	}
	if got := visibleTraeText(`plain answer`); got != "plain answer" {
		t.Fatalf("plain text = %q", got)
	}
}
