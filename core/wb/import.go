package wb

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// ImportResult 是「从本机导入」的结果汇总。
type ImportResult struct {
	Added   []AccountView `json:"added"`
	Updated []AccountView `json:"updated,omitempty"`
	Notes   []string      `json:"notes"`
	Scanned []string      `json:"scanned"`
}

// ImportLocal 从本机的 WorkBuddy 桌面端与旧 secrets.json 抓取账号并入号池。
//
// 覆盖的登录态位置：
//
//	%LOCALAPPDATA%\CodeBuddyExtension\Data\Public\auth\*.info
//	%APPDATA%\CodeBuddyExtension\Data\Public\auth\*.info
//	%APPDATA%\wb-bridge\secrets.json（MITM 导出的旧格式）
//
// 新版桌面端可能把 token 加密成 $wbEncrypted 信封（密钥只在进程内存），
// 这种文件无法解析，会在 Notes 里说明。
func (p *Pool) ImportLocal() (ImportResult, error) {
	var res ImportResult
	seenFiles := map[string]bool{}

	// 1) 旧 secrets.json
	if s, err := LoadSecrets(filepathJoin(p.path, "secrets.json")); err == nil {
		a := Account{
			Nickname: "WorkBuddy（secrets.json）", UserID: s.UserID, Domain: s.Domain,
			Product: s.Product, UserAgent: s.UserAgent, Authorization: s.Authorization,
			RefreshToken: s.RefreshToken, DeviceToken: s.DeviceToken,
			Enabled: true, Source: "secrets.json",
		}
		p.importOne(a, &res)
		res.Scanned = append(res.Scanned, filepathJoin(p.path, "secrets.json"))
	}

	// 2) CodeBuddyExtension 的 auth 目录（递归，忽略 observation 等辅助文件）
	for _, root := range desktopAuthDirs() {
		files := collectAuthFiles(root)
		for _, f := range files {
			if seenFiles[f] {
				continue
			}
			seenFiles[f] = true
			a, note, relevant := parseDesktopAuth(f)
			if !relevant {
				continue
			}
			if note != "" {
				res.Notes = append(res.Notes, filepath.Base(f)+": "+note)
				continue
			}
			p.importOne(a, &res)
			res.Scanned = append(res.Scanned, f)
		}
	}
	res.Notes = append(res.Notes, "共扫描 "+itoa(len(seenFiles))+" 个候选文件")
	return res, nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

// collectAuthFiles 递归收集目录下的登录态文件（跳过 observation 等辅助 JSON）。
func collectAuthFiles(root string) []string {
	var out []string
	filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d == nil {
			return nil
		}
		if d.IsDir() {
			return nil
		}
		name := strings.ToLower(d.Name())
		if strings.Contains(name, ".observation.") || strings.HasSuffix(name, ".tmp") {
			return nil
		}
		if strings.HasSuffix(name, ".info") || (strings.HasSuffix(name, ".json") && strings.HasPrefix(name, "workbuddy")) {
			out = append(out, path)
		}
		return nil
	})
	return out
}

func (p *Pool) importOne(a Account, res *ImportResult) {
	added, created, err := p.add(a)
	if err != nil {
		res.Notes = append(res.Notes, a.Source+": "+err.Error())
		return
	}
	for _, v := range p.Views() {
		if v.ID == added.ID {
			if created {
				res.Added = append(res.Added, v)
			} else {
				res.Updated = append(res.Updated, v)
			}
			return
		}
	}
}

func desktopAuthDirs() []string {
	var dirs []string
	if v := os.Getenv("LOCALAPPDATA"); v != "" {
		dirs = append(dirs, filepath.Join(v, "CodeBuddyExtension", "Data", "Public", "auth"))
	}
	if v := os.Getenv("APPDATA"); v != "" {
		dirs = append(dirs, filepath.Join(v, "CodeBuddyExtension", "Data", "Public", "auth"))
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		dirs = append(dirs, filepath.Join(home, ".codebuddy"))
	}
	return dirs
}

// parseDesktopAuth 解析一份桌面端登录态文件（返回账号、可读说明、是否相关）。
// relevant=false 表示这是辅助文件（观测/索引等），不是登录态，直接跳过。
func parseDesktopAuth(path string) (Account, string, bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Account{}, "读取失败", true
	}
	var root map[string]any
	if json.Unmarshal(raw, &root) != nil {
		return Account{}, "不是 JSON", true
	}
	acct := asMap(root["account"])
	auth := asMap(root["auth"])

	atRaw := deepFind(root, map[string]bool{"accesstoken": true, "access_token": true}, 4)
	rtRaw := deepFind(root, map[string]bool{"refreshtoken": true, "refresh_token": true}, 4)
	uid := firstStr(acct, "uid", "user_id", "userId")
	if uid == "" {
		uid = asStr(deepFind(root, map[string]bool{"uid": true, "userid": true, "user_id": true, "uniqueuserid": true}, 4))
	}
	if atRaw == nil && rtRaw == nil && len(auth) == 0 && acct == nil {
		return Account{}, "", false
	}
	if encrypted(atRaw) || encrypted(rtRaw) || encrypted(auth["accessToken"]) || encrypted(auth["refreshToken"]) {
		return Account{}, "登录态已加密（$wbEncrypted），无法离线解出；请用抓包导出的 secrets.json 粘贴导入", true
	}
	at := asStr(atRaw)
	if at == "" {
		at = firstStr(auth, "accessToken", "access_token")
	}
	if at == "" && atRaw == nil {
		return Account{}, "没有登录令牌（WorkBuddy 可能未登录，或新版存储结构已变化）", true
	}
	rt := asStr(rtRaw)
	if rt == "" {
		rt = firstStr(auth, "refreshToken", "refresh_token")
	}
	if uid == "" {
		uid = jwtUID(at)
	}
	if at == "" {
		return Account{}, "文件里没有可用的 accessToken", true
	}
	if uid == "" {
		return Account{}, "缺少 uid", true
	}
	nickname := firstStr(acct, "nickname", "name")
	domain := firstStr(auth, "domain")
	if domain == "" {
		domain = firstStr(root, "domain")
	}
	return Account{
		Nickname: nickname, UserID: uid, Domain: domain,
		Authorization: at, RefreshToken: rt, Enabled: true, Source: path,
	}, "", true
}

// deepFind 在嵌套 JSON 里按（小写）键名找第一个非空值，最多 depth 层。
func deepFind(root any, keys map[string]bool, depth int) any {
	if root == nil || depth < 0 {
		return nil
	}
	switch t := root.(type) {
	case map[string]any:
		for k, v := range t {
			if keys[strings.ToLower(k)] && v != nil {
				return v
			}
		}
		for _, v := range t {
			if r := deepFind(v, keys, depth-1); r != nil {
				return r
			}
		}
	case []any:
		for _, v := range t {
			if r := deepFind(v, keys, depth-1); r != nil {
				return r
			}
		}
	}
	return nil
}

func asMap(v any) map[string]any {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return nil
}

func asStr(v any) string {
	if s, ok := v.(string); ok {
		return strings.TrimSpace(s)
	}
	return ""
}

func firstStr(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if s := asStr(m[k]); s != "" {
			return s
		}
	}
	return ""
}

func encrypted(v any) bool {
	switch t := v.(type) {
	case map[string]any:
		_, a := t["$wbEncrypted"]
		_, b := t["envelope"]
		return a || b
	case string:
		s := strings.TrimSpace(t)
		return strings.HasPrefix(s, "{") &&
			(strings.Contains(s, "$wbEncrypted") || strings.Contains(s, "envelope"))
	}
	return false
}
