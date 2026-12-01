package wb

import "testing"

func TestNormalizeProxyFormats(t *testing.T) {
	cases := []struct {
		name, raw, proto, want string
	}{
		{"四行", "203.0.113.10\n8080\nproxyuser\nproxypass", "", "http://proxyuser:proxypass@203.0.113.10:8080"},
		{"空格分隔", "203.0.113.10 8080 proxyuser proxypass", "socks5", "socks5://proxyuser:proxypass@203.0.113.10:8080"},
		{"一行四段", "203.0.113.10:8080:proxyuser:proxypass", "", "http://proxyuser:proxypass@203.0.113.10:8080"},
		{"userinfo", "proxyuser:proxypass@203.0.113.10:8080", "", "http://proxyuser:proxypass@203.0.113.10:8080"},
		{"仅主机端口", "203.0.113.10:8080", "", "http://203.0.113.10:8080"},
		{"完整URL无选择保留", "socks5://proxyuser:proxypass@203.0.113.10:8080", "", "socks5://proxyuser:proxypass@203.0.113.10:8080"},
		{"完整URL按选择覆盖", "http://proxyuser:proxypass@203.0.113.10:8080", "socks5", "socks5://proxyuser:proxypass@203.0.113.10:8080"},
		{"空值", "  ", "", ""},
	}
	for _, c := range cases {
		got, err := NormalizeProxy(c.raw, c.proto)
		if err != nil {
			t.Fatalf("%s: err=%v", c.name, err)
		}
		if got != c.want {
			t.Fatalf("%s: got %q want %q", c.name, got, c.want)
		}
	}
}

func TestNormalizeProxyErrors(t *testing.T) {
	bad := []string{
		"203.0.113.10:99999",      // 端口越界
		"203.0.113.10:8080:user", // 缺密码
		"ftp://198.51.100.4:21",        // 协议不支持
		"203.0.113.10",            // 缺端口（单段）
	}
	for _, raw := range bad {
		if _, err := NormalizeProxy(raw, ""); err == nil {
			t.Fatalf("want error for %q", raw)
		}
	}
}
