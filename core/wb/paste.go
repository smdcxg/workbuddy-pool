package wb

import (
	"encoding/base64"
	"encoding/json"
	"strings"
)

// ImportPaste 解析「粘贴」进来的文本并入池。支持：
//
//	· 抓包导出的 secrets.json：{"authorization","x_refresh_token","x_device_token","x_user_id","x-domain"...}
//	· WorkBuddy Manager / 桌面端导出：{"account":{uid,nickname},"auth":{accessToken,refreshToken,domain}}
//	  或扁平 {"uid","accessToken","refreshToken","domain","proxy"}
//	· 多账号：{"accounts":[...]} / JSON 数组 / NDJSON（每行一个对象）
//	· 简单一行：`手机号:AT:RT` 或单独的 JWT（uid 从令牌里解）
func (p *Pool) ImportPaste(text string) (ImportResult, error) {
	accs, notes := parsePaste(text)
	res := ImportResult{Notes: notes}
	for _, a := range accs {
		p.importOne(a, &res)
	}
	if len(accs) == 0 && len(res.Notes) == 0 {
		res.Notes = append(res.Notes, "没有识别到账号：请粘贴 secrets.json、面板导出 JSON，或 `手机号:AT:RT`")
	}
	return res, nil
}

func parsePaste(text string) ([]Account, []string) {
	var out []Account
	var notes []string
	t := strings.TrimSpace(text)
	if t == "" {
		return out, []string{"内容为空"}
	}

	// 1) 整段 JSON
	var root any
	if json.Unmarshal([]byte(t), &root) == nil {
		objs := collectObjects(root)
		for _, o := range objs {
			if a, note := accountFromMap(o); note != "" {
				notes = append(notes, note)
			} else {
				out = append(out, a)
			}
		}
		if len(objs) > 0 {
			return out, notes
		}
	}

	// 2) F12 请求头块：Authorization / X-User-Id / X-Device-Token 等逐行粘贴
	if a, ok := parseHeaderBlock(t); ok {
		return []Account{a}, nil
	}

	// 3) 逐行
	for _, line := range strings.Split(t, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "//") {
			continue
		}
		if strings.HasPrefix(line, "{") {
			var m map[string]any
			if json.Unmarshal([]byte(line), &m) == nil {
				if a, note := accountFromMap(m); note != "" {
					notes = append(notes, note)
				} else {
					out = append(out, a)
				}
				continue
			}
		}
		if a, ok := parseColonLine(line); ok {
			out = append(out, a)
			continue
		}
		notes = append(notes, "无法识别的一行："+truncStr(line, 48))
	}
	return out, notes
}

func collectObjects(root any) []map[string]any {
	switch t := root.(type) {
	case map[string]any:
		if arr, ok := t["accounts"].([]any); ok {
			return toObjList(arr)
		}
		return []map[string]any{t}
	case []any:
		return toObjList(t)
	}
	return nil
}

func toObjList(arr []any) []map[string]any {
	var out []map[string]any
	for _, x := range arr {
		if m, ok := x.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func accountFromMap(m map[string]any) (Account, string) {
	if m == nil {
		return Account{}, "空条目"
	}
	acct := asMap(m["account"])
	auth := asMap(m["auth"])

	atVal := firstVal(auth["accessToken"], auth["access_token"], m["accessToken"], m["access_token"], m["authorization"])
	if encrypted(atVal) {
		return Account{}, "token 已加密（$wbEncrypted），无法解出；请用抓包导出的明文 secrets.json"
	}
	at := asStr(atVal)
	if at == "" {
		if s, ok := atVal.(string); ok {
			at = strings.TrimSpace(s)
		}
	}
	if at == "" {
		return Account{}, "缺少 accessToken / authorization"
	}

	rt := asStr(firstVal(m["x_refresh_token"], auth["refreshToken"], auth["refresh_token"], m["refreshToken"], m["refresh_token"]))
	device := asStr(firstVal(m["x_device_token"], m["x_device_token"], m["deviceToken"], m["device_token"]))

	uid := firstStr(acct, "uid", "user_id", "userId")
	if uid == "" {
		uid = firstStr(m, "x_user_id", "uid", "user_id", "userId")
	}
	if uid == "" {
		uid = jwtUID(at)
	}
	domain := asStr(firstVal(auth["domain"], m["x-domain"], m["x_domain"], m["domain"]))
	product := asStr(firstVal(m["x_product"], m["product"]))
	ua := asStr(firstVal(m["user_agent"], m["userAgent"]))
	nick := firstStr(acct, "nickname", "name")
	if nick == "" {
		nick = firstStr(m, "nickname", "name")
	}
	proxy := asStr(m["proxy"])

	if uid == "" {
		return Account{}, "缺少 user id（且无法从令牌解析）"
	}

	return Account{
		Nickname: nick, UserID: uid, Domain: domain, Product: product, UserAgent: ua,
		Authorization: at, RefreshToken: rt, DeviceToken: device, Proxy: proxy,
		Enabled: true, Source: "paste",
	}, ""
}

// parseHeaderBlock 支持把 F12「复制请求头」的内容整段粘贴：
// Authorization: Bearer ... / X-User-Id: ... / X-Device-Token: ... 等。
func parseHeaderBlock(text string) (Account, bool) {
	vals := map[string]string{}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		i := strings.IndexAny(line, ":：")
		if i <= 0 {
			continue
		}
		k := strings.ToLower(strings.TrimSpace(line[:i]))
		v := strings.TrimSpace(line[i+1:])
		v = strings.Trim(strings.TrimSpace(v), `"'`)
		switch k {
		case "authorization", "access-token", "accesstoken", "access_token":
			vals["at"] = v
		case "x-user-id", "user-id", "userid", "uid":
			vals["uid"] = v
		case "x-device-token", "device-token", "devicetoken", "device_token":
			vals["dt"] = v
		case "x-refresh-token", "refresh-token", "refreshtoken", "refresh_token":
			vals["rt"] = v
		case "x-domain", "domain":
			vals["domain"] = v
		case "x-product", "product":
			vals["product"] = v
		}
	}
	at := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(vals["at"]), "Bearer "))
	if at == "" {
		return Account{}, false
	}
	uid := strings.TrimSpace(vals["uid"])
	if uid == "" {
		uid = jwtUID(at)
	}
	if uid == "" {
		return Account{}, false
	}
	return Account{
		UserID: uid, Authorization: at, RefreshToken: vals["rt"], DeviceToken: vals["dt"],
		Domain: vals["domain"], Product: vals["product"], Enabled: true, Source: "paste",
	}, true
}

// parseColonLine 支持 `手机号:AT:RT` 或单个 JWT。
func parseColonLine(line string) (Account, bool) {
	parts := strings.Split(line, ":")
	if len(parts) >= 3 {
		at := strings.TrimSpace(strings.TrimPrefix(parts[1], "Bearer "))
		rt := strings.TrimSpace(parts[2])
		if looksLikeToken(at) {
			uid := jwtUID(at)
			if uid == "" {
				uid = strings.TrimSpace(parts[0])
			}
			if uid != "" {
				return Account{UserID: uid, Authorization: at, RefreshToken: rt, Enabled: true, Source: "paste"}, true
			}
		}
	}
	one := strings.TrimSpace(strings.TrimPrefix(line, "Bearer "))
	if looksLikeJWT(one) {
		if uid := jwtUID(one); uid != "" {
			return Account{UserID: uid, Authorization: one, Enabled: true, Source: "paste"}, true
		}
	}
	return Account{}, false
}

func firstVal(vals ...any) any {
	for _, v := range vals {
		if v == nil {
			continue
		}
		if s, ok := v.(string); ok && strings.TrimSpace(s) == "" {
			continue
		}
		return v
	}
	return nil
}

func looksLikeJWT(s string) bool {
	return strings.Count(s, ".") == 2 && strings.HasPrefix(s, "eyJ")
}

// looksLikeToken 接受 JWT 或不透明令牌（长度足够、无空白/斜杠）。
func looksLikeToken(s string) bool {
	s = strings.TrimSpace(s)
	return len(s) >= 20 && !strings.ContainsAny(s, " \t\r\n/")
}

// UIDFromToken 从 Authorization/accessToken 里解析用户 ID，
// 供抓号等拿不到 X-User-Id 时的兜底。
func UIDFromToken(token string) string { return jwtUID(token) }

// jwtClaims 解析 JWT payload（不校验签名）；过期令牌同样能解出身份信息。
func jwtClaims(token string) map[string]any {
	token = strings.TrimSpace(token)
	if len(token) > 7 && strings.EqualFold(token[:7], "bearer ") {
		token = strings.TrimSpace(token[7:])
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil
	}
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return nil
	}
	var p map[string]any
	if json.Unmarshal(b, &p) != nil {
		return nil
	}
	return p
}

// jwtUID 从 JWT payload 里取用户标识（uid/sub/userId/preferred_username）。
func jwtUID(token string) string {
	p := jwtClaims(token)
	if p == nil {
		return ""
	}
	for _, k := range []string{"uid", "sub", "userId", "user_id", "preferred_username"} {
		if s, ok := p[k].(string); ok && strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}

func looksLikePhone(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	digits := 0
	for i, r := range s {
		if r >= '0' && r <= '9' {
			digits++
			continue
		}
		if r == '+' && i == 0 {
			continue
		}
		return false
	}
	return digits >= 7 && digits <= 15
}

// tokenIdentity 从 WorkBuddy 令牌里解出手机号 / 用户名（preferred_username）。
func tokenIdentity(token string) (phone, username string) {
	p := jwtClaims(token)
	if p == nil {
		return "", ""
	}
	pu := ""
	for _, k := range []string{"preferred_username", "phone_number", "phone", "username"} {
		if s, ok := p[k].(string); ok && strings.TrimSpace(s) != "" {
			pu = strings.TrimSpace(s)
			break
		}
	}
	if pu == "" {
		return "", ""
	}
	if looksLikePhone(pu) {
		return pu, ""
	}
	return "", pu
}

func (a Account) identity() (phone, username string) {
	phone, username = tokenIdentity(a.Authorization)
	if phone == "" && username == "" {
		phone, username = tokenIdentity(a.RefreshToken)
	}
	return phone, username
}

// DisplayName 返回界面展示名：自定义昵称优先，其次登录手机号 / 用户名。
func (a Account) DisplayName() string {
	if n := strings.TrimSpace(a.Nickname); n != "" {
		return n
	}
	phone, username := a.identity()
	if phone != "" {
		return phone
	}
	return username
}

func truncStr(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
