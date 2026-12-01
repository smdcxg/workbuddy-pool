package wb

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// NormalizeProxy 把多种代理写法统一成可出站的 URL：
//   - 完整地址：http://user:pass@host:port、socks5://...
//   - 四行/四段：ip 端口 账号 密码（换行、空格、逗号分隔均可）
//   - 一行：ip:port:账号:密码、账号:密码@ip:port、ip:port
//
// protocol 是未显式带协议时的默认值（http/https/socks5/socks5h），空则用 http。
func NormalizeProxy(raw, protocol string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	if strings.Contains(s, "://") {
		u, err := url.Parse(s)
		if err != nil || u.Hostname() == "" {
			return "", fmt.Errorf("代理地址无效: %q", raw)
		}
		// 界面显式选择协议时以选择为准；否则保留地址里自带的协议。
		if p := strings.ToLower(strings.TrimSpace(protocol)); p != "" {
			if err := validateProxyScheme(p); err != nil {
				return "", err
			}
			u.Scheme = p
		}
		if err := validateProxyScheme(u.Scheme); err != nil {
			return "", err
		}
		if u.Port() == "" {
			return "", fmt.Errorf("代理地址缺少端口: %q", raw)
		}
		if err := validatePort(u.Port()); err != nil {
			return "", err
		}
		return u.String(), nil
	}

	scheme := strings.ToLower(strings.TrimSpace(protocol))
	if scheme == "" {
		scheme = "http"
	}
	if err := validateProxyScheme(scheme); err != nil {
		return "", err
	}

	fields := strings.FieldsFunc(s, func(r rune) bool {
		return r == '\n' || r == '\r' || r == '\t' || r == ' ' || r == ',' || r == ';'
	})

	// 账号:密码@主机:端口
	if len(fields) == 1 && strings.Contains(fields[0], "@") {
		u, err := url.Parse(scheme + "://" + fields[0])
		if err != nil || u.Hostname() == "" || u.Port() == "" {
			return "", fmt.Errorf("无法识别代理格式: %q", raw)
		}
		if err := validatePort(u.Port()); err != nil {
			return "", err
		}
		return u.String(), nil
	}

	var host, port, user, pass string
	switch len(fields) {
	case 4:
		host, port, user, pass = fields[0], fields[1], fields[2], fields[3]
	case 2:
		host, port = fields[0], fields[1]
	case 1:
		parts := strings.Split(fields[0], ":")
		switch len(parts) {
		case 2:
			host, port = parts[0], parts[1]
		case 4:
			host, port, user, pass = parts[0], parts[1], parts[2], parts[3]
		case 3:
			return "", fmt.Errorf("代理格式缺少密码（需要 ip 端口 账号 密码）: %q", raw)
		default:
			return "", fmt.Errorf("无法识别代理格式: %q", raw)
		}
	default:
		return "", fmt.Errorf("无法识别代理格式（需要 ip 端口 账号 密码 四行）: %q", raw)
	}

	host = strings.TrimSpace(host)
	if host == "" || strings.ContainsAny(host, "/@ ") {
		return "", fmt.Errorf("代理主机无效: %q", host)
	}
	if err := validatePort(port); err != nil {
		return "", err
	}
	auth := ""
	if user != "" || pass != "" {
		auth = url.UserPassword(user, pass).String() + "@"
	}
	return scheme + "://" + auth + host + ":" + strings.TrimSpace(port), nil
}

func validateProxyScheme(s string) error {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "http", "https", "socks5", "socks5h":
		return nil
	}
	return fmt.Errorf("代理协议不支持: %q（用 http/https/socks5/socks5h）", s)
}

// ProxyProbe 是代理连通性测试结果。
type ProxyProbe struct {
	OK        bool   `json:"ok"`
	Protocol  string `json:"protocol"`
	Status    int    `json:"status"`
	LatencyMs int64  `json:"latencyMs"`
	Error     string `json:"error,omitempty"`
}

// TestProxy 通过给定代理访问 WorkBuddy 首页，验证协议/账号是否正确。
// 只做只读请求，不携带任何账号凭据。
func TestProxy(ctx context.Context, proxyURL string) ProxyProbe {
	u, err := url.Parse(strings.TrimSpace(proxyURL))
	if err != nil || u.Hostname() == "" {
		return ProxyProbe{Error: "代理地址无效"}
	}
	probe := ProxyProbe{Protocol: strings.ToLower(u.Scheme)}
	tr := &http.Transport{
		Proxy:                 http.ProxyURL(u),
		TLSHandshakeTimeout:   8 * time.Second,
		ResponseHeaderTimeout: 10 * time.Second,
		DisableKeepAlives:     true,
	}
	client := &http.Client{Transport: tr, Timeout: 12 * time.Second}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://www.workbuddy.cn/", nil)
	if err != nil {
		probe.Error = err.Error()
		return probe
	}
	start := time.Now()
	resp, err := client.Do(req)
	probe.LatencyMs = time.Since(start).Milliseconds()
	if err != nil {
		probe.Error = hideProxySecret(err.Error(), u)
		return probe
	}
	resp.Body.Close()
	probe.OK = true
	probe.Status = resp.StatusCode
	return probe
}

func hideProxySecret(msg string, u *url.URL) string {
	if u.User != nil {
		msg = strings.ReplaceAll(msg, u.User.String()+"@", "***@")
	}
	return msg
}

func validatePort(p string) error {
	n, err := strconv.Atoi(strings.TrimSpace(p))
	if err != nil || n < 1 || n > 65535 {
		return fmt.Errorf("代理端口无效: %q", p)
	}
	return nil
}
