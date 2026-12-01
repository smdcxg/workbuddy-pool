package wb

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRequireAPIKey(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	h := requireAPIKey("k-test", ok)

	req := func(path, auth, xk string) int {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		if auth != "" {
			r.Header.Set("Authorization", auth)
		}
		if xk != "" {
			r.Header.Set("X-Api-Key", xk)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}

	if got := req("/v1/models", "", ""); got != http.StatusUnauthorized {
		t.Fatalf("no key: got %d", got)
	}
	if got := req("/v1/models", "Bearer wrong", ""); got != http.StatusUnauthorized {
		t.Fatalf("wrong key: got %d", got)
	}
	if got := req("/v1/models", "Bearer k-test", ""); got != http.StatusOK {
		t.Fatalf("bearer: got %d", got)
	}
	if got := req("/v1/models", "", "k-test"); got != http.StatusOK {
		t.Fatalf("x-api-key: got %d", got)
	}
	if got := req("/healthz", "", ""); got != http.StatusOK {
		t.Fatalf("healthz bypass: got %d", got)
	}
}
