package hub

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"workbuddy-pool/core/qoder"
	"workbuddy-pool/core/store"
)

func TestNormalizeModelName(t *testing.T) {
	cases := [][2]string{
		{"DeepSeek-V4.1 Flash", "deepseekv41flash"},
		{"deepseek v4.1 flash", "deepseekv41flash"},
		{"  Qwen3.5-Max ", "qwen35max"},
	}
	for _, c := range cases {
		if got := normalizeModelName(c[0]); got != c[1] {
			t.Fatalf("normalize(%q)=%q, want %q", c[0], got, c[1])
		}
	}
	if normalizeModelName("DeepSeek-V4.1 Flash") != normalizeModelName("deepseek v4.1 flash") {
		t.Fatal("同一模型不同写法应归一为同一个 key")
	}
}

func TestAliasInModelsAndPinnedResolve(t *testing.T) {
	dir := t.TempDir()
	st := testStore(t, dir)
	qd, err := qoder.NewManager(dir, nil, st)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	h := NewHub(dir, st, nil, qd, nil, nil)
	alias := ModelAlias{ID: "my-deepseek", Name: "My DeepSeek", WorkBuddy: "deepseek-v4.1-flash", Qoder: "dfmodel"}
	if err := h.SetAliases([]ModelAlias{alias}); err != nil {
		t.Fatalf("SetAliases: %v", err)
	}

	views := h.Models()
	found := false
	for _, v := range views {
		if v.ID == alias.ID {
			found = true
			if strings.Join(v.Platforms, ",") != "workbuddy,qoder" {
				t.Fatalf("alias platforms=%v, want workbuddy,qoder", v.Platforms)
			}
		}
	}
	if !found {
		t.Fatalf("Models() 缺少自定义别名 %s", alias.ID)
	}

	h.active = "abcdef123456" // WorkBuddy 账号 ID（非 q 前缀）
	if p, native, err := h.resolveModel("my-deepseek"); err != nil || p != "workbuddy" || native != alias.WorkBuddy {
		t.Fatalf("置顶 WB：got (%s,%s,%v)", p, native, err)
	}
	if p, native, err := h.resolveModel("My DeepSeek"); err != nil || p != "workbuddy" {
		t.Fatalf("按显示名命中别名失败：(%s,%s,%v)", p, native, err)
	}

	h.active = "q1234567890a" // Qoder 账号 ID
	if p, native, err := h.resolveModel("my-deepseek"); err != nil || p != "qoder" || native != alias.Qoder {
		t.Fatalf("置顶 Qoder：got (%s,%s,%v)", p, native, err)
	}

	// 只配一边时自动用已配置的平台。
	if err := h.SetAliases([]ModelAlias{{ID: "wb-only", WorkBuddy: "glm-5.4"}}); err != nil {
		t.Fatalf("SetAliases: %v", err)
	}
	if p, native, err := h.resolveModel("wb-only"); err != nil || p != "workbuddy" || native != "glm-5.4" {
		t.Fatalf("单平台别名：got (%s,%s,%v)", p, native, err)
	}

	// 两边都没配：报错，不静默选平台。
	if err := h.SetAliases([]ModelAlias{{ID: "empty-alias"}}); err != nil {
		t.Fatalf("SetAliases: %v", err)
	}
	if _, _, err := h.resolveModel("empty-alias"); err == nil {
		t.Fatal("空映射别名应报错")
	}
	if _, _, err := h.resolveModel("no-such-model-xyz"); err == nil {
		t.Fatal("未知模型应报错")
	}
}

// 真实目录里同显示名的模型合并后，置顶不同平台应解析到各自原生 ID。
func TestMergedNativeResolvesByPinnedPlatform(t *testing.T) {
	dir := t.TempDir()
	st := testStore(t, dir)
	qd, err := qoder.NewManager(dir, nil, st)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	h := NewHub(dir, st, nil, qd, nil, nil)
	display := ""
	for _, v := range h.Models() {
		if len(v.Platforms) == 2 && v.Platforms[0] == "workbuddy" && v.Platforms[1] == "qoder" {
			display = v.ID
			break
		}
	}
	if display == "" {
		t.Skip("目录里没有跨平台同名模型，跳过")
	}

	h.active = "abcdef123456"
	p, wbNative, err := h.resolveModel(display)
	if err != nil || p != "workbuddy" || wbNative == "" {
		t.Fatalf("置顶 WB 解析 %s：(%s,%s,%v)", display, p, wbNative, err)
	}
	h.active = "q1234567890a"
	p, qdNative, err := h.resolveModel(display)
	if err != nil || p != "qoder" || qdNative == "" {
		t.Fatalf("置顶 Qoder 解析 %s：(%s,%s,%v)", display, p, qdNative, err)
	}
	if wbNative == qdNative {
		t.Fatalf("两个平台原生 ID 不应相同：%s", wbNative)
	}
}

func TestModelOptionLabel(t *testing.T) {
	cases := []struct{ value, display, want string }{
		{"glm-5.4", "GLM 5.4", "GLM 5.4（glm-5.4）"},
		{"glm-5.4", "glm-5.4", "glm-5.4"},
		{"glm-5.4", "GLM-5.4", "glm-5.4"},
		{"glm-5.4", "", "glm-5.4"},
		{"glm-5.4", "   ", "glm-5.4"},
	}
	for _, c := range cases {
		if got := modelOptionLabel(c.value, c.display); got != c.want {
			t.Fatalf("modelOptionLabel(%q,%q)=%q, want %q", c.value, c.display, got, c.want)
		}
	}
}

// 下拉选项不能依赖本机 ~/.workbuddy 缓存：CI 上没有缓存时只能拿到兜底目录。
func TestPlatformModelsReturnUsableOptions(t *testing.T) {
	dir := t.TempDir()
	st := testStore(t, dir)
	qd, err := qoder.NewManager(dir, nil, st)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	h := NewHub(dir, st, nil, qd, nil, nil)
	for _, platform := range []string{"workbuddy", "qoder"} {
		opts := h.PlatformModels(platform)
		if len(opts) == 0 {
			t.Fatalf("%s 模型选项为空", platform)
		}
		seen := map[string]bool{}
		for _, o := range opts {
			if o.Value == "" || o.Label == "" {
				t.Fatalf("%s 选项缺字段: %+v", platform, o)
			}
			if seen[o.Value] {
				t.Fatalf("%s 选项重复: %s", platform, o.Value)
			}
			seen[o.Value] = true
			if !strings.Contains(o.Label, o.Value) {
				t.Fatalf("%s 选项 %+v 的 Label 不含原生 ID", platform, o)
			}
		}
	}
}

func TestSetAliasesDedupesAndTrims(t *testing.T) {
	dir := t.TempDir()
	st := testStore(t, dir)
	qd, err := qoder.NewManager(dir, nil, st)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	h := NewHub(dir, st, nil, qd, nil, nil)
	err = h.SetAliases([]ModelAlias{
		{ID: " A ", WorkBuddy: " m1 "},
		{ID: "a", WorkBuddy: "m2"},
		{ID: ""},
	})
	if err != nil {
		t.Fatalf("SetAliases: %v", err)
	}
	got := h.Aliases()
	if len(got) != 1 || got[0].ID != "A" || got[0].WorkBuddy != "m1" {
		t.Fatalf("aliases=%+v, want 单条且去空白", got)
	}
}

func TestPickPlatformPrefersPinnedTrae(t *testing.T) {
	h := &Hub{}
	p, native, err := h.pickPlatform(modelSource{wbID: "wb-model", traeID: "glm-5.3"}, "t123", "alias")
	if err != nil {
		t.Fatalf("pickPlatform: %v", err)
	}
	if p != "trae" || native != "glm-5.3" {
		t.Fatalf("pinned Trae should win, got platform=%q native=%q", p, native)
	}
}

func TestLanAuthMiddleware(t *testing.T) {
	h := &Hub{lanAccess: true, lanToken: "wbk_test_key"}
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	handler := h.authMiddleware(next)
	cases := []struct {
		name   string
		remote string
		path   string
		auth   string
		key    string
		want   int
	}{
		{"loopback no key", "127.0.0.1:1234", "/v1/models", "", "", 200},
		{"lan no key", "192.168.1.20:1234", "/v1/models", "", "", 401},
		{"lan bearer", "192.168.1.20:1234", "/v1/models", "Bearer wbk_test_key", "", 200},
		{"lan x-api-key", "192.168.1.20:1234", "/v1/chat/completions", "", "wbk_test_key", 200},
		{"lan healthz", "192.168.1.20:1234", "/healthz", "", "", 200},
		{"lan wrong key", "192.168.1.20:1234", "/v1/models", "Bearer nope", "", 401},
	}
	for _, c := range cases {
		req := httptest.NewRequest(http.MethodGet, c.path, nil)
		req.RemoteAddr = c.remote
		if c.auth != "" {
			req.Header.Set("Authorization", c.auth)
		}
		if c.key != "" {
			req.Header.Set("X-API-Key", c.key)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Fatalf("%s: status=%d want %d", c.name, rec.Code, c.want)
		}
	}
	h.lanAccess = false
	req := httptest.NewRequest(http.MethodGet, "/v1/models", nil)
	req.RemoteAddr = "192.168.1.20:1234"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != 403 {
		t.Fatalf("lan disabled should reject non-loopback, got %d", rec.Code)
	}
}

func TestSetLanAccessPersistsToken(t *testing.T) {
	dir := t.TempDir()
	h := NewHub(dir, testStore(t, dir), nil, nil, nil, nil)
	tok, err := h.SetLanAccess(true, "")
	if err != nil {
		t.Fatalf("SetLanAccess: %v", err)
	}
	if !strings.HasPrefix(tok, "wbk_") {
		t.Fatalf("generated token = %q, want wbk_ prefix", tok)
	}
	on, got := h.LanAccess()
	if !on || got != tok {
		t.Fatalf("LanAccess = %v/%q, want true/%q", on, got, tok)
	}
	h2 := NewHub(dir, testStore(t, dir), nil, nil, nil, nil)
	on2, tok2 := h2.LanAccess()
	if !on2 || tok2 != tok {
		t.Fatalf("persisted LanAccess = %v/%q, want true/%q", on2, tok2, tok)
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
