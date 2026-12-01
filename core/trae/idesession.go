package trae

import (
	"fmt"

	"workbuddy-pool/core/wb"
)

// ImportLocal 读取本机 Trae CN 的登录态（storage.json，CN 版为 tc 加密）。
func (m *Manager) ImportLocal(region string) (wb.ImportResult, error) {
	var res wb.ImportResult
	reg := NormalizeRegion(region)
	ls, err := readLocalAuth(reg)
	if err != nil {
		res.Notes = append(res.Notes, fmt.Sprintf("%s 本机导入失败: %v", regionLabel(reg), err))
		return res, nil
	}
	res.Scanned = append(res.Scanned, ls.Path)
	auth := ls.Auth
	if auth.Token == "" && auth.RefreshToken == "" {
		res.Notes = append(res.Notes, fmt.Sprintf("%s 的 storage.json 没有可用 token", regionLabel(reg)))
		return res, nil
	}
	in := CaptureInput{
		Token: auth.Token, RefreshToken: auth.RefreshToken,
		TokenExpireAt: msFromString(auth.ExpiredAt), RefreshExpireAt: msFromString(auth.RefreshExpiredAt),
		UID: auth.UserID, Email: auth.Account.Email, Name: firstNonEmpty(auth.Account.Username, auth.UserID),
		Region: reg, MachineID: ls.MachineID, DeviceID: ls.DeviceID, SQMID: ls.SQMID, DevDeviceID: ls.DevDevice,
		IDEVersion: ideVersion(), IDEVersionCode: normalizeBuildCode(ls.BuildVersion),
		Host: "local:" + ls.Path, Source: "trae-local",
	}
	view, created, err := m.CaptureAccount(in)
	if err != nil {
		res.Notes = append(res.Notes, fmt.Sprintf("%s 导入失败: %v", regionLabel(reg), err))
		return res, nil
	}
	if created {
		res.Added = append(res.Added, view)
	} else {
		res.Updated = append(res.Updated, view)
	}
	return res, nil
}
