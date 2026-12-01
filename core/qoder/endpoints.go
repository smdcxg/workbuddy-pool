package qoder

import "strings"

// Qoder 分国内（CN）与国际（intl）两套服务端点：登录站、OpenAPI、推理主机都不同。
const (
	RegionCN   = "cn"
	RegionIntl = "intl"
)

// NormalizeRegion 归一区域；空值默认 CN（本客户端面向国内 Qoder）。
func NormalizeRegion(region string) string {
	switch strings.ToLower(strings.TrimSpace(region)) {
	case "intl", "global", "international", "qoder.sh", "com":
		return RegionIntl
	default:
		return RegionCN
	}
}

func openAPIBase(region string) string {
	if NormalizeRegion(region) == RegionIntl {
		return "https://openapi.qoder.sh"
	}
	return "https://openapi.qoder.com.cn"
}

// chatBases 返回推理主机候选（主选 + 故障切换），签名只覆盖 path，换主机不影响签名。
func chatBases(region string) []string {
	if NormalizeRegion(region) == RegionIntl {
		return []string{"https://api3.qoder.sh", "https://api2.qoder.sh", "https://api1.qoder.sh"}
	}
	return []string{"https://api5.qoder.com.cn", "https://api6.qoder.com.cn", "https://gateway.qoder.com.cn"}
}

func deviceWeb(region string) string {
	if NormalizeRegion(region) == RegionIntl {
		return "https://qoder.com"
	}
	return "https://qoder.cn"
}

func regionDomain(region string) string {
	if NormalizeRegion(region) == RegionIntl {
		return "qoder.sh"
	}
	return "qoder.com.cn"
}
