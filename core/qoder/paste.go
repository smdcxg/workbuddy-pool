package qoder

import (
	"encoding/json"
	"fmt"
	"strings"

	"workbuddy-pool/core/wb"
)

// PasteImport 解析 Qoder 账号 JSON / PAT 行并入库。
func (m *Manager) PasteImport(text string) (wb.ImportResult, error) {
	var res wb.ImportResult
	t := strings.TrimSpace(text)
	if t == "" {
		res.Notes = append(res.Notes, "内容为空")
		return res, nil
	}
	accs, notes := parseQoderPaste(t)
	res.Notes = append(res.Notes, notes...)
	if len(accs) == 0 && len(notes) == 0 {
		res.Notes = append(res.Notes, "没有识别到 Qoder 账号：请粘贴账号 JSON、QoderSwitcher 导出，或 `邮箱:pt-...`")
	}
	region := regionFromText(t)
	for _, a := range accs {
		if a.Region == "" {
			a.Region = region
		}
		if err := m.enrich(&a); err != nil {
			res.Notes = append(res.Notes, a.Email+": "+err.Error())
			continue
		}
		v, created, err := m.Add(a)
		if err != nil {
			res.Notes = append(res.Notes, a.Email+": "+err.Error())
			continue
		}
		if created {
			res.Added = append(res.Added, v)
		} else {
			res.Updated = append(res.Updated, v)
		}
	}
	return res, nil
}

// enrich 用 PAT/refresh 交换 jt，并补全 uid/email。
func (m *Manager) enrich(a *Account) error {
	reg := NormalizeRegion(a.Region)
	if a.JobToken != "" {
		if a.UID == "" || a.Email == "" || a.Name == "" {
			if ui, err := FetchUserInfo(reg, a.JobToken); err == nil {
				a.UID = firstNonEmpty(a.UID, ui.ID)
				a.Email = firstNonEmpty(a.Email, ui.Email)
				a.Name = firstNonEmpty(a.Name, ui.Name)
			}
		}
		if a.UID == "" && a.Email == "" {
			return fmt.Errorf("缺少 uid/email（且无法从会话凭据解析）")
		}
		return nil
	}
	if a.RefreshToken != "" {
		var tok, nrt string
		var exp int64
		var err error
		if strings.HasPrefix(a.RefreshToken, "drt-") {
			tok, nrt, exp, err = RefreshDeviceToken(reg, a.RefreshToken)
		} else {
			tok, nrt, exp, err = RefreshJobToken(reg, a.RefreshToken)
		}
		if err != nil {
			return fmt.Errorf("刷新凭据失败: %w", err)
		}
		a.JobToken, a.RefreshToken, a.TokenExpireAt = tok, firstNonEmpty(nrt, a.RefreshToken), exp
		return m.enrich(a)
	}
	if a.PersonalAccessToken != "" {
		tok, nrt, exp, err := ExchangeJobToken(reg, a.PersonalAccessToken)
		if err != nil {
			return fmt.Errorf("PAT 兑换失败: %w", err)
		}
		a.JobToken, a.RefreshToken, a.TokenExpireAt = tok, nrt, exp
		return m.enrich(a)
	}
	return fmt.Errorf("缺少 job_token / refresh_token / personal_access_token")
}

// regionFromText 从导出内容里的域名粗略判断区域；都没有则按国内版处理。
func regionFromText(text string) string {
	low := strings.ToLower(text)
	switch {
	case strings.Contains(low, "qoder.com.cn"), strings.Contains(low, "qoder.cn"):
		return RegionCN
	case strings.Contains(low, "qoder.sh"):
		return RegionIntl
	default:
		return RegionCN
	}
}

func parseQoderPaste(t string) ([]Account, []string) {
	var out []Account
	var notes []string

	var root any
	if json.Unmarshal([]byte(t), &root) == nil {
		objs := collectQoderObjects(root)
		for _, o := range objs {
			if a, note := accountFromQoderMap(o); note != "" {
				notes = append(notes, note)
			} else {
				out = append(out, a)
			}
		}
		if len(objs) > 0 {
			return out, notes
		}
	}

	for _, line := range strings.Split(t, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "//") {
			continue
		}
		if a, ok := parseQoderLine(line); ok {
			out = append(out, a)
			continue
		}
		notes = append(notes, "无法识别的一行: "+trunc(line, 48))
	}
	return out, notes
}

func collectQoderObjects(root any) []map[string]any {
	switch v := root.(type) {
	case map[string]any:
		if arr, ok := v["accounts"].([]any); ok {
			return qoderObjList(arr)
		}
		if data, ok := v["data"].(map[string]any); ok {
			if arr, ok2 := data["accounts"].([]any); ok2 {
				return qoderObjList(arr)
			}
			return []map[string]any{data}
		}
		return []map[string]any{v}
	case []any:
		return qoderObjList(v)
	}
	return nil
}

func qoderObjList(arr []any) []map[string]any {
	out := make([]map[string]any, 0, len(arr))
	for _, x := range arr {
		if m, ok := x.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func qmap(m map[string]any, key string) map[string]any {
	if v, ok := m[key].(map[string]any); ok {
		return v
	}
	return nil
}

func qstr(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			if s, ok2 := v.(string); ok2 && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
	}
	return ""
}

func accountFromQoderMap(m map[string]any) (Account, string) {
	acct := qmap(m, "account")
	auth := qmap(m, "auth")
	machine := qmap(m, "machine")
	uid := qstr(acct, "uid", "id")
	if uid == "" {
		uid = qstr(m, "uid", "user_id", "userId")
	}
	email := qstr(acct, "email")
	if email == "" {
		email = qstr(m, "email")
	}
	name := qstr(acct, "name", "nickname")
	if name == "" {
		name = qstr(m, "name", "nickname")
	}
	jt := qstr(auth, "accessToken", "token")
	if jt == "" {
		jt = qstr(m, "job_token", "access_token", "token", "authorization", "machine_token")
	}
	jt = strings.TrimSpace(strings.TrimPrefix(jt, "Bearer "))
	rt := qstr(auth, "refreshToken")
	if rt == "" {
		rt = qstr(m, "refresh_token")
	}
	pat := qstr(m, "personal_access_token", "pat", "personal_token")
	proxy := qstr(m, "proxy")
	mt := qstr(machine, "token", "machine_token")
	if mt == "" {
		mt = qstr(m, "machine_token")
	}
	mid := qstr(machine, "id", "machine_id")
	if mid == "" {
		mid = qstr(m, "machine_id")
	}
	mty := qstr(machine, "type", "machine_type")
	if mty == "" {
		mty = qstr(m, "machine_type")
	}
	ut := qstr(m, "user_type")
	if ut == "" {
		ut = qstr(acct, "user_type")
	}
	if jt == "" && rt == "" && pat == "" {
		return Account{}, "缺少 job_token / refresh_token / personal_access_token"
	}
	if email == "" && uid == "" {
		email = qstr(m, "email")
	}
	a := Account{
		Email: email, Name: name, UID: uid, UserType: ut, Region: qstr(m, "region", "area"),
		JobToken: jt, RefreshToken: rt, PersonalAccessToken: pat,
		MachineToken: mt, MachineID: mid, MachineType: mty,
		Proxy: proxy, Source: "qoder-paste",
	}
	return a, ""
}

func parseQoderLine(line string) (Account, bool) {
	parts := strings.SplitN(line, ":", 2)
	if len(parts) != 2 {
		return Account{}, false
	}
	email := strings.TrimSpace(parts[0])
	tok := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(parts[1]), "Bearer "))
	if email == "" || tok == "" {
		return Account{}, false
	}
	a := Account{Email: email, Source: "qoder-paste"}
	switch {
	case strings.HasPrefix(tok, "pt-"):
		a.PersonalAccessToken = tok
	case strings.HasPrefix(tok, "jrt-"):
		a.RefreshToken = tok
	case strings.HasPrefix(tok, "jt-"), strings.HasPrefix(tok, "dt-"):
		a.JobToken = tok
	default:
		return Account{}, false
	}
	return a, true
}
