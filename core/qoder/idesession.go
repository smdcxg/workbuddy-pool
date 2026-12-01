package qoder

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"workbuddy-pool/core/wb"
)

var avatarUIDRe = regexp.MustCompile(`/users/([0-9a-fA-F-]{8,})/`)

// idesession 是 Qoder IDE 磁盘登录态（machine_token 为明文，jt- 不落盘）。
type idesession struct {
	Found     bool
	LoggedIn  bool
	Email     string
	Name      string
	UID       string
	UserType  string
	MachineID string
	Machine   string
	MachineTy string
}

func readIDESession(region string) (idesession, error) {
	var s idesession
	dir := "Qoder"
	if NormalizeRegion(region) == RegionCN {
		dir = "QoderCN"
	}
	base := filepath.Join(os.Getenv("APPDATA"), dir)
	if _, err := os.Stat(base); err != nil {
		return s, fmt.Errorf("未找到 Qoder %s IDE 数据目录: %s", region, base)
	}
	s.Found = true
	if raw, err := os.ReadFile(filepath.Join(base, "SharedClientCache", "cache", "status.json")); err == nil {
		var st struct {
			LoggedIn  bool   `json:"logged_in"`
			Username  string `json:"username"`
			Email     string `json:"email"`
			AvatarURL string `json:"avatar_url"`
			UserType  string `json:"user_type"`
		}
		if json.Unmarshal(raw, &st) == nil {
			s.LoggedIn = st.LoggedIn
			s.Name = st.Username
			s.Email = st.Email
			s.UserType = st.UserType
			if m := avatarUIDRe.FindStringSubmatch(st.AvatarURL); m != nil {
				s.UID = m[1]
			}
		}
	}
	if raw, err := os.ReadFile(filepath.Join(base, "SharedClientCache", "cache", "machine_token.json")); err == nil {
		var mt struct {
			Token string `json:"token"`
			Type  string `json:"type"`
		}
		if json.Unmarshal(raw, &mt) == nil {
			s.Machine = mt.Token
			s.MachineTy = mt.Type
		}
	}
	if raw, err := os.ReadFile(filepath.Join(base, "machineid")); err == nil {
		s.MachineID = strings.TrimSpace(string(raw))
	}
	return s, nil
}

// ImportLocal 导入本机指定区域 Qoder IDE 当前登录账号（CN: %APPDATA%\QoderCN）。
func (m *Manager) ImportLocal(region string) (wb.ImportResult, error) {
	var res wb.ImportResult
	reg := NormalizeRegion(region)
	s, err := readIDESession(reg)
	if err != nil {
		return res, err
	}
	if !s.LoggedIn || s.Email == "" {
		return res, fmt.Errorf("Qoder %s IDE 当前未登录，请先在 IDE 里登录目标账号", reg)
	}
	acct := Account{
		Email: s.Email, Name: s.Name, UID: s.UID, UserType: s.UserType, Region: reg,
		MachineID: s.MachineID, MachineToken: s.Machine, MachineType: s.MachineTy,
		Source: "qoder-ide",
	}
	v, created, err := m.Add(acct)
	if err != nil {
		return res, err
	}
	if created {
		res.Added = append(res.Added, v)
	} else {
		res.Updated = append(res.Updated, v)
	}
	res.Notes = append(res.Notes, "已导入 IDE 登录态；聊天凭据（jt-）不落盘，请用「浏览器授权加号」或粘贴 PAT 补齐")
	return res, nil
}
