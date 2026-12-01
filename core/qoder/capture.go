package qoder

import (
	"fmt"
	"strings"

	"workbuddy-pool/core/wb"
)

// CaptureInput 是抓号代理从 Qoder 请求头里摘出的凭据。
type CaptureInput struct {
	Token               string
	RefreshToken        string
	PersonalAccessToken string
	UID                 string
	Email               string
	Region              string
	MachineID           string
	MachineToken        string
	MachineCode         string
	MachineType         string
	UserAgent           string
	Host                string
}

// CaptureAccount 把抓到的令牌补全成完整账号并入池：
// jt-/dt- 直接取用户信息；jrt-/drt- 先刷新；pt- 先兑换。
func (m *Manager) CaptureAccount(in CaptureInput) (wb.AccountView, bool, error) {
	a := Account{
		UID:                 strings.TrimSpace(in.UID),
		Email:               strings.TrimSpace(in.Email),
		Region:              NormalizeRegion(in.Region),
		MachineID:           strings.TrimSpace(in.MachineID),
		MachineToken:        strings.TrimSpace(in.MachineToken),
		MachineCode:         strings.TrimSpace(in.MachineCode),
		MachineType:         strings.TrimSpace(in.MachineType),
		PersonalAccessToken: strings.TrimSpace(in.PersonalAccessToken),
		Source:              "capture:" + strings.TrimSpace(in.Host),
	}
	tok := strings.TrimSpace(in.Token)
	if tok != "" {
		a.JobToken = tok
	}
	if rt := strings.TrimSpace(in.RefreshToken); rt != "" {
		a.RefreshToken = rt
	}

	jt := a.JobToken
	if jt == "" {
		var err error
		switch {
		case strings.HasPrefix(a.RefreshToken, "drt-"):
			jt, a.RefreshToken, a.TokenExpireAt, err = RefreshDeviceToken(a.Region, a.RefreshToken)
		case a.RefreshToken != "":
			jt, a.RefreshToken, a.TokenExpireAt, err = RefreshJobToken(a.Region, a.RefreshToken)
		case a.PersonalAccessToken != "":
			jt, a.RefreshToken, a.TokenExpireAt, err = ExchangeJobToken(a.Region, a.PersonalAccessToken)
		default:
			return wb.AccountView{}, false, fmt.Errorf("抓到的 Qoder 凭据里没有可用令牌")
		}
		if err != nil {
			return wb.AccountView{}, false, fmt.Errorf("Qoder 令牌续期失败: %w", err)
		}
		a.JobToken = jt
	}

	if a.UID == "" || a.Email == "" {
		if ui, err := FetchUserInfo(a.Region, jt); err == nil {
			if a.UID == "" {
				a.UID = ui.ID
			}
			if a.Email == "" {
				a.Email = ui.Email
			}
			if a.Name == "" {
				a.Name = ui.Name
			}
		} else if a.UID == "" && a.Email == "" {
			return wb.AccountView{}, false, fmt.Errorf("已抓到 Qoder 令牌，但补全用户信息失败：%w", err)
		}
	}
	return m.Add(a)
}
