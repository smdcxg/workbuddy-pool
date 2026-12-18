package wb

import (
	"strings"
	"testing"
)

func TestErrSnippet(t *testing.T) {
	cases := []struct{ in, want string }{
		{`{"error":{"message":"rate limit exceeded","code":429}}`, "rate limit exceeded"},
		{`{"error":"quota exceeded"}`, "quota exceeded"},
		{`{"message":"too many requests"}`, "too many requests"},
		{"  plain   text\n", "plain text"},
		{"", ""},
	}
	for _, c := range cases {
		if got := errSnippet([]byte(c.in)); got != c.want {
			t.Fatalf("errSnippet(%q)=%q, want %q", c.in, got, c.want)
		}
	}
	long := errSnippet([]byte(strings.Repeat("长", 300)))
	if !strings.HasSuffix(long, "…") || len([]rune(long)) != 121 {
		t.Fatalf("超长错误应被裁剪到 120 字: len=%d", len([]rune(long)))
	}
}
