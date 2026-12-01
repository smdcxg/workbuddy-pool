package trae

import (
	"os"
	"path/filepath"
	"strings"
)

const (
	RegionCN   = "cn"
	RegionIntl = "intl"

	appID          = "6eefa01c-1036-4c7e-9ca5-d891f63bfcd8"
	oauthClientID  = "ono9krqynydwx5"
	defaultIDEv    = "3.4.25"
	defaultIdeCode = "20260716"
	chatPath       = "/api/agent/v3/llm_utils_chat"
	modelListPath  = "/api/ide/v1/get_detail_param"
	userInfoPath   = "/cloudide/api/v3/trae/GetUserInfo"
	exchangePath   = "/cloudide/api/v3/trae/oauth/ExchangeToken"
	checkinStatus  = "/trae/api/v2/ug/checkin_credits/status"
	checkinClaim   = "/trae/api/v2/ug/checkin_credits/claim"
	entUsagePath   = "/trae/api/v2/pay/ide_user_ent_usage"
)

var agentHostsCN = []string{
	"https://trae-api-cn.mchost.guru",
	"https://api5-normal.mchost.guru",
	"https://api3-normal.mchost.guru",
}

var oauthHostsCN = []string{
	"https://trae-api-cn.mchost.guru",
	"https://api.trae.com.cn",
	"https://api.trae.cn",
}

const (
	ugBaseCN    = "https://api.trae.cn"
	icubeBaseCN = "https://api.trae.com.cn"
)

func NormalizeRegion(region string) string {
	r := strings.ToLower(strings.TrimSpace(region))
	if r == "intl" || r == "international" || r == "sg" {
		return RegionIntl
	}
	return RegionCN
}

func regionLabel(region string) string {
	if NormalizeRegion(region) == RegionIntl {
		return "Trae 国际版"
	}
	return "Trae CN"
}

func domainFor(region string) string {
	if NormalizeRegion(region) == RegionIntl {
		return "trae.ai"
	}
	return "trae.cn"
}

func storagePaths(region string) []string {
	if NormalizeRegion(region) == RegionIntl {
		return []string{
			filepath.Join(userAppData(), "Trae", "User", "globalStorage", "storage.json"),
			filepath.Join(userAppData(), "Trae CN", "User", "globalStorage", "storage.json"),
		}
	}
	return []string{
		filepath.Join(userAppData(), "Trae CN", "User", "globalStorage", "storage.json"),
		filepath.Join(userAppData(), "Trae", "User", "globalStorage", "storage.json"),
	}
}

func userAppData() string {
	return os.Getenv("APPDATA")
}
