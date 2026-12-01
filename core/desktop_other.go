//go:build !windows

package core

import "fmt"

func workBuddyDesktopInfo() DesktopInfo { return DesktopInfo{} }

func launchWorkBuddy(proxyAddr string) (string, error) {
	return "", fmt.Errorf("自动启动 WorkBuddy 桌面端仅支持 Windows")
}

func qoderDesktopInfoFor(region string) DesktopInfo { return DesktopInfo{} }

func launchQoderFor(region, proxyAddr string) (string, error) {
	return "", fmt.Errorf("自动启动 Qoder 客户端仅支持 Windows")
}

func killQoderProcessesFor(region string) {}

func traeDesktopInfo() DesktopInfo { return DesktopInfo{} }

func launchTrae(proxyAddr string) (string, error) {
	return "", fmt.Errorf("自动启动 Trae CN 仅支持 Windows")
}

func killTraeProcesses() {}
