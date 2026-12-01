package trae

import (
	"encoding/base64"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"workbuddy-pool/core/wb"
)

var jwtRe = regexp.MustCompile(`eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}`)

// PasteImport 接受导出的账号 JSON、storage.json、裸 JWT 或一段带 Authorization 的文本。
func (m *Manager) PasteImport(text string) (wb.ImportResult, error) {
	var res wb.ImportResult
	raw := strings.TrimSpace(text)
	if raw == "" {
		res.Notes = append(res.Notes, "导入内容为空")
		return res, nil
	}
	add := func(in CaptureInput) {
		if strings.TrimSpace(in.Token) == "" && strings.TrimSpace(in.RefreshToken) == "" {
			res.Notes = append(res.Notes, "跳过一条没有 token/refreshToken 的记录")
			return
		}
		view, created, err := m.CaptureAccount(in)
		if err != nil {
			res.Notes = append(res.Notes, "导入失败: "+err.Error())
			return
		}
		if created {
			res.Added = append(res.Added, view)
		} else {
			res.Updated = append(res.Updated, view)
		}
	}

	switch {
	case strings.HasPrefix(raw, "{"):
		var obj map[string]any
		if err := json.Unmarshal([]byte(raw), &obj); err != nil {
			res.Notes = append(res.Notes, "JSON 解析失败: "+err.Error())
			return res, nil
		}
		if v, ok := obj["iCubeAuthInfo://icube.cloudide"]; ok {
			add(storageInputFromValue(v, obj))
			return res, nil
		}
		if list, ok := obj["accounts"].([]any); ok {
			for _, item := range list {
				if mm, ok := item.(map[string]any); ok {
					add(inputFromMap(mm))
				}
			}
			if len(res.Added)+len(res.Updated) == 0 {
				res.Notes = append(res.Notes, "accounts 数组里没有可用凭据")
			}
			return res, nil
		}
		add(inputFromMap(obj))
		return res, nil
	case strings.HasPrefix(raw, "["):
		var list []map[string]any
		if err := json.Unmarshal([]byte(raw), &list); err != nil {
			res.Notes = append(res.Notes, "JSON 数组解析失败: "+err.Error())
			return res, nil
		}
		for _, mm := range list {
			add(inputFromMap(mm))
		}
		return res, nil
	}

	// 文本：抓第一个 JWT；同一段里如果出现 refreshToken 也一起带上。
	matches := jwtRe.FindAllString(raw, -1)
	if len(matches) == 0 {
		res.Notes = append(res.Notes, "没有识别到 Trae Token（应以 eyJ 开头的 JWT）")
		return res, nil
	}
	for _, tok := range matches {
		in := CaptureInput{Token: tok, Region: RegionCN, Source: "trae-paste"}
		if rt := regexp.MustCompile(`(?i)refresh[_-]?token["'\s:=]+([A-Za-z0-9._~+/=-]{20,})`).FindStringSubmatch(raw); len(rt) > 1 {
			in.RefreshToken = rt[1]
		}
		add(in)
	}
	return res, nil
}

func inputFromMap(mm map[string]any) CaptureInput {
	get := func(keys ...string) string {
		for _, k := range keys {
			if v, ok := mm[k]; ok {
				if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
					return strings.TrimSpace(s)
				}
			}
			for kk, v := range mm {
				if strings.EqualFold(kk, k) {
					if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
						return strings.TrimSpace(s)
					}
				}
			}
		}
		return ""
	}
	in := CaptureInput{
		Token:           NormalizeToken(get("token", "accessToken", "access_token", "jobToken", "authorization")),
		RefreshToken:    get("refreshToken", "refresh_token"),
		TokenExpireAt:   expiryFromAny(firstAny(mm, "tokenExpireAt", "token_expire_at", "expiredAt", "expiresAt", "expireAt")),
		RefreshExpireAt: expiryFromAny(firstAny(mm, "refreshExpireAt", "refresh_expire_at", "refreshExpiredAt", "refreshExpiresAt")),
		UID:             get("uid", "userId", "user_id", "userID"),
		Email:           get("email", "mail"),
		Name:            get("name", "nickname", "username"),
		Region:          firstNonEmpty(get("region"), RegionCN),
		MachineID:       get("machineId", "machine_id"),
		DeviceID:        get("deviceId", "device_id"),
		SQMID:           get("sqmId", "sqm_id"),
		DevDeviceID:     get("devDeviceId", "dev_device_id"),
		IDEVersion:      get("ideVersion", "ide_version"),
		IDEVersionCode:  get("ideVersionCode", "ide_version_code"),
		UserInfoJSON:    get("userInfoJson", "user_info_json"),
		Host:            "paste", Source: get("source"),
	}
	if strings.HasPrefix(strings.ToLower(in.Token), "bearer ") || strings.HasPrefix(strings.ToLower(in.Token), "cloud-ide-jwt ") {
		in.Token = NormalizeToken(in.Token)
	}
	return in
}

// firstAny 取第一个存在且非空的原始值（用于时间戳，可不区分字符串/数字）。
func firstAny(mm map[string]any, keys ...string) any {
	for _, k := range keys {
		if v, ok := mm[k]; ok && v != nil {
			return v
		}
		for kk, v := range mm {
			if strings.EqualFold(kk, k) && v != nil {
				return v
			}
		}
	}
	return nil
}

// expiryFromAny 兼容毫秒/秒时间戳与 RFC3339 字符串。
func expiryFromAny(v any) int64 {
	switch x := v.(type) {
	case float64:
		if x <= 0 {
			return 0
		}
		if x < 1e12 {
			return int64(x * 1000)
		}
		return int64(x)
	case json.Number:
		return expiryFromAny(string(x))
	case string:
		s := strings.TrimSpace(x)
		if s == "" {
			return 0
		}
		if n, err := strconv.ParseInt(s, 10, 64); err == nil {
			return expiryFromAny(float64(n))
		}
		return msFromString(s)
	}
	return 0
}

func storageInputFromValue(v any, top map[string]any) CaptureInput {
	authRaw, _ := v.(string)
	in := CaptureInput{Region: RegionCN, Source: "trae-storage-json"}
	var auth storageAuth
	trimmed := strings.TrimSpace(authRaw)
	if strings.HasPrefix(trimmed, "{") {
		_ = json.Unmarshal([]byte(authRaw), &auth)
	} else if buf, err := base64.StdEncoding.DecodeString(authRaw); err == nil {
		if plain, derr := decryptTC(buf); derr == nil {
			_ = json.Unmarshal(plain, &auth)
		}
	}
	in.Token = auth.Token
	in.RefreshToken = auth.RefreshToken
	in.TokenExpireAt = msFromString(auth.ExpiredAt)
	in.RefreshExpireAt = msFromString(auth.RefreshExpiredAt)
	in.UID = auth.UserID
	in.Email = auth.Account.Email
	in.Name = firstNonEmpty(auth.Account.Username, auth.UserID)
	for k, v := range top {
		switch k {
		case "telemetry.machineId":
			in.MachineID, _ = v.(string)
		case "telemetry.sqmId":
			in.SQMID, _ = v.(string)
		case "telemetry.devDeviceId":
			in.DevDeviceID, _ = v.(string)
		}
	}
	if in.MachineID == "" {
		if ls, err := readLocalAuth(RegionCN); err == nil {
			in.MachineID = ls.MachineID
			in.SQMID = ls.SQMID
			in.DevDeviceID = ls.DevDevice
		}
	}
	return in
}
