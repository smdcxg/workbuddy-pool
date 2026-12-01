//go:build windows

package core

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"golang.org/x/sys/windows/registry"
)

var (
	wbExeMu     sync.Mutex
	wbExeCached string
)

// workBuddyDesktopInfo 返回桌面端安装路径与是否在运行。
func workBuddyDesktopInfo() DesktopInfo {
	return DesktopInfo{Path: findWorkBuddyExe(), Running: isProcessRunning("WorkBuddy.exe")}
}

// findWorkBuddyExe 首次查注册表/常见目录，找到后缓存；未安装时下次再查。
func findWorkBuddyExe() string {
	wbExeMu.Lock()
	defer wbExeMu.Unlock()
	if wbExeCached != "" {
		return wbExeCached
	}
	if p := findWorkBuddyExeUncached(); p != "" {
		wbExeCached = p
		return p
	}
	return ""
}

// findWorkBuddyExeUncached 先查卸载注册表（DisplayIcon/InstallLocation），再退回常见目录。
func findWorkBuddyExeUncached() string {
	roots := []struct {
		root registry.Key
		path string
	}{
		{registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Uninstall`},
		{registry.LOCAL_MACHINE, `Software\Microsoft\Windows\CurrentVersion\Uninstall`},
		{registry.LOCAL_MACHINE, `Software\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall`},
	}
	for _, r := range roots {
		base, err := registry.OpenKey(r.root, r.path, registry.READ)
		if err != nil {
			continue
		}
		names, _ := base.ReadSubKeyNames(-1)
		for _, name := range names {
			sk, err := registry.OpenKey(r.root, r.path+`\`+name, registry.READ)
			if err != nil {
				continue
			}
			display, _, _ := sk.GetStringValue("DisplayName")
			if !strings.Contains(strings.ToLower(display), "workbuddy") {
				sk.Close()
				continue
			}
			icon, _, _ := sk.GetStringValue("DisplayIcon")
			loc, _, _ := sk.GetStringValue("InstallLocation")
			sk.Close()
			if p := exePathFromIcon(icon); p != "" {
				base.Close()
				return p
			}
			if loc != "" {
				p := filepath.Join(loc, "WorkBuddy.exe")
				if fileExists(p) {
					base.Close()
					return p
				}
			}
		}
		base.Close()
	}

	var candidates []string
	for _, env := range []string{"LOCALAPPDATA", "ProgramFiles", "ProgramFiles(x86)"} {
		if v := os.Getenv(env); v != "" {
			candidates = append(candidates,
				filepath.Join(v, "Programs", "WorkBuddy", "WorkBuddy.exe"),
				filepath.Join(v, "WorkBuddy", "WorkBuddy.exe"))
		}
	}
	for _, p := range candidates {
		if fileExists(p) {
			return p
		}
	}
	return ""
}

func exePathFromIcon(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Trim(s, `"`)
	if i := strings.LastIndex(s, ","); i > 0 {
		s = strings.TrimSpace(s[:i])
	}
	s = strings.Trim(s, `"`)
	if strings.HasSuffix(strings.ToLower(s), ".exe") && fileExists(s) {
		return s
	}
	return ""
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func isProcessRunning(name string) bool {
	cmd := exec.Command("tasklist", "/FI", "IMAGENAME eq "+name, "/NH")
	noConsole(cmd)
	out, err := cmd.Output()
	if err != nil {
		return false
	}
	return strings.Contains(strings.ToLower(string(out)), strings.ToLower(name))
}

// launchWorkBuddy 用启动参数和环境变量把桌面端流量指向抓号代理（不动系统代理）。
// WorkBuddy 的登录分区会读 HTTP_PROXY/HTTPS_PROXY 自行 setProxy，所以两个都要给。
// 注意：WorkBuddy 是单实例，已在运行时新进程会把参数转给旧实例，需先完全退出。
func launchWorkBuddy(proxyAddr string) (string, error) {
	exe := findWorkBuddyExe()
	if exe == "" {
		return "", fmt.Errorf("未找到 WorkBuddy 桌面端，请确认已安装，或手动启动后登录")
	}
	return launchElectronApp(exe, "WorkBuddy", proxyAddr)
}

var (
	qoderExeMu     sync.Mutex
	qoderExeCached = map[string]string{}
)

// qoderRegionIsCN：空值按国内版处理（本客户端默认 CN）。
func qoderRegionIsCN(region string) bool {
	r := strings.ToLower(strings.TrimSpace(region))
	return r == "" || r == "cn"
}

func qoderRegionKey(region string) string {
	if qoderRegionIsCN(region) {
		return "cn"
	}
	return "intl"
}

// qoderDesktopInfoFor 返回指定区域 Qoder 客户端的安装路径与运行状态。
func qoderDesktopInfoFor(region string) DesktopInfo {
	p := findQoderExeFor(region)
	if p == "" {
		p = findQoderLauncherExeFor(region)
	}
	return DesktopInfo{Path: p, Running: qoderAppRunningFor(region)}
}

func qoderAppRunningFor(region string) bool {
	names := []string{"Qoder IDE.exe", "Qoder.exe"}
	if qoderRegionIsCN(region) {
		names = []string{"Qoder CN.exe"}
	}
	for _, name := range names {
		if isProcessRunning(name) {
			return true
		}
	}
	return false
}

func findQoderExeFor(region string) string {
	key := qoderRegionKey(region)
	qoderExeMu.Lock()
	defer qoderExeMu.Unlock()
	if p := qoderExeCached[key]; p != "" {
		return p
	}
	if p := findQoderExeUncached(region); p != "" {
		qoderExeCached[key] = p
		return p
	}
	return ""
}

// findQoderExeUncached 优先读对应区域 launcher 的 state.ini（CN 常装在自定义盘符/
// .qoder-versions 版本目录），再查常见目录，最后查卸载注册表。
func findQoderExeUncached(region string) string {
	for _, ini := range qoderLauncherINIsFor(region) {
		if p := exeFromLauncherINI(region, ini); p != "" {
			return p
		}
	}

	var roots []string
	for _, env := range []string{"LOCALAPPDATA", "ProgramFiles", "ProgramFiles(x86)"} {
		v := os.Getenv(env)
		if v == "" {
			continue
		}
		if qoderRegionIsCN(region) {
			roots = append(roots,
				filepath.Join(v, "Programs", "Qoder CN"),
				filepath.Join(v, "Qoder CN"))
		} else {
			roots = append(roots,
				filepath.Join(v, "Programs", "Qoder"),
				filepath.Join(v, "Programs", "Qoder IDE"),
				filepath.Join(v, "Qoder"),
				filepath.Join(v, "Qoder IDE"))
		}
	}
	for _, root := range roots {
		if p := firstQoderExeIn(region, root); p != "" {
			return p
		}
	}

	rootsReg := []struct {
		root registry.Key
		path string
	}{
		{registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Uninstall`},
		{registry.LOCAL_MACHINE, `Software\Microsoft\Windows\CurrentVersion\Uninstall`},
		{registry.LOCAL_MACHINE, `Software\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall`},
	}
	wantCN := qoderRegionIsCN(region)
	for _, r := range rootsReg {
		base, err := registry.OpenKey(r.root, r.path, registry.READ)
		if err != nil {
			continue
		}
		names, _ := base.ReadSubKeyNames(-1)
		for _, name := range names {
			sk, err := registry.OpenKey(r.root, r.path+`\`+name, registry.READ)
			if err != nil {
				continue
			}
			display, _, _ := sk.GetStringValue("DisplayName")
			low := strings.ToLower(display)
			if !strings.Contains(low, "qoder") || strings.Contains(low, "installer") || strings.Contains(low, "launcher") {
				sk.Close()
				continue
			}
			if strings.Contains(low, " cn") != wantCN {
				sk.Close()
				continue
			}
			icon, _, _ := sk.GetStringValue("DisplayIcon")
			loc, _, _ := sk.GetStringValue("InstallLocation")
			sk.Close()
			if p := exePathFromIcon(icon); p != "" && !strings.Contains(strings.ToLower(filepath.Base(p)), "launcher") {
				base.Close()
				return p
			}
			if loc != "" {
				if p := firstQoderExeIn(region, loc); p != "" {
					base.Close()
					return p
				}
			}
		}
		base.Close()
	}
	return ""
}

// qoderLauncherINIsFor 返回指定区域 launcher 配置路径。
func qoderLauncherINIsFor(region string) []string {
	var out []string
	for _, env := range []string{"LOCALAPPDATA", "APPDATA"} {
		v := os.Getenv(env)
		if v == "" {
			continue
		}
		if qoderRegionIsCN(region) {
			out = append(out,
				filepath.Join(v, "Qoder CN", "Qoder CN Launcher", "state.ini"),
				filepath.Join(v, "Qoder CN", "Qoder CN Launcher", "install.ini"),
			)
		} else {
			out = append(out,
				filepath.Join(v, "Qoder", "Qoder Launcher", "state.ini"),
				filepath.Join(v, "Qoder", "Qoder Launcher", "install.ini"),
			)
		}
	}
	return out
}

// exeFromLauncherINI 解析 launcher 的 installDir + appExecutable；
// appExecutable 可能指向旧版本，不存在时回退到该目录下最新的版本化 exe。
func exeFromLauncherINI(region, path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var dir, exe string
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(strings.TrimPrefix(line, "\ufeff"))
		i := strings.IndexByte(line, '=')
		if i <= 0 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(line[:i]))
		val := strings.TrimSpace(line[i+1:])
		switch key {
		case "installdir":
			dir = val
		case "appexecutable":
			exe = val
		}
	}
	if dir == "" || exe == "" {
		return ""
	}
	if !filepath.IsAbs(exe) {
		exe = filepath.Join(dir, exe)
	}
	if fileExists(exe) {
		return exe
	}
	if p := firstQoderExeIn(region, dir); p != "" {
		return p
	}
	return ""
}

// firstQoderExeIn 在安装根目录找对应区域的 exe（含 .qoder-versions/<版本>/ 子目录，取最新）。
func firstQoderExeIn(region, root string) string {
	if root == "" {
		return ""
	}
	names := []string{"Qoder IDE.exe", "Qoder.exe"}
	if qoderRegionIsCN(region) {
		names = []string{"Qoder CN.exe"}
	}
	for _, name := range names {
		p := filepath.Join(root, name)
		if fileExists(p) {
			return p
		}
	}
	var best string
	var bestMod int64
	for _, name := range names {
		matches, _ := filepath.Glob(filepath.Join(root, ".qoder-versions", "*", name))
		for _, p := range matches {
			st, err := os.Stat(p)
			if err != nil || st.IsDir() {
				continue
			}
			if m := st.ModTime().UnixNano(); best == "" || m > bestMod {
				best, bestMod = p, m
			}
		}
	}
	return best
}

// findQoderLauncherExeFor 定位指定区域 launcher：部分 Windows 只装了 launcher，
// 真实应用由 launcher 下载到 .qoder-versions 下。
func findQoderLauncherExeFor(region string) string {
	var candidates []string
	for _, env := range []string{"LOCALAPPDATA", "ProgramFiles", "ProgramFiles(x86)"} {
		v := os.Getenv(env)
		if v == "" {
			continue
		}
		if qoderRegionIsCN(region) {
			candidates = append(candidates,
				filepath.Join(v, "Qoder CN", "Qoder CN Launcher", "Qoder CN Launcher.exe"),
				filepath.Join(v, "Programs", "Qoder CN", "Qoder CN Launcher", "Qoder CN Launcher.exe"),
			)
		} else {
			candidates = append(candidates,
				filepath.Join(v, "Qoder", "Qoder Launcher", "Qoder Launcher.exe"),
				filepath.Join(v, "Programs", "Qoder", "Qoder Launcher", "Qoder Launcher.exe"),
				filepath.Join(v, "Qoder IDE", "Qoder IDE.exe"),
			)
		}
	}
	for _, p := range candidates {
		if fileExists(p) {
			return p
		}
	}
	return ""
}

// killQoderProcessesFor 只结束指定区域的 Qoder 进程（“结束并重启”按钮用）。
func killQoderProcessesFor(region string) {
	names := []string{"Qoder Launcher.exe", "Qoder IDE.exe", "Qoder.exe"}
	if qoderRegionIsCN(region) {
		names = []string{"Qoder CN Launcher.exe", "Qoder CN.exe"}
	}
	for _, name := range names {
		cmd := exec.Command("taskkill", "/IM", name, "/F")
		noConsole(cmd)
		_ = cmd.Run()
	}
}

// launchQoderFor 用 Chromium 的 --proxy-server 与环境变量把指定区域 Qoder 的流量
// 指向抓号代理。Qoder 是 Electron 应用，单实例：已在运行时参数会被旧实例吞掉。
func launchQoderFor(region, proxyAddr string) (string, error) {
	exe := findQoderExeFor(region)
	name := "Qoder"
	if exe == "" {
		exe = findQoderLauncherExeFor(region)
		name = "Qoder Launcher"
	}
	if exe == "" {
		label := "Qoder 国际版"
		if qoderRegionIsCN(region) {
			label = "Qoder CN"
		}
		return "", fmt.Errorf("未找到 %s 客户端（Qoder CN.exe / Qoder CN Launcher.exe 或 Qoder.exe），请确认已安装，或手动加代理启动", label)
	}
	return launchElectronApp(exe, name, proxyAddr)
}

var (
	traeExeMu     sync.Mutex
	traeExeCached string
)

// traeDesktopInfo 返回 Trae CN 桌面端路径与运行状态。
func traeDesktopInfo() DesktopInfo {
	return DesktopInfo{Path: findTraeExe(), Running: isProcessRunning("Trae CN.exe") || isProcessRunning("Trae.exe")}
}

func findTraeExe() string {
	traeExeMu.Lock()
	defer traeExeMu.Unlock()
	if traeExeCached != "" {
		return traeExeCached
	}
	if p := findTraeExeUncached(); p != "" {
		traeExeCached = p
		return p
	}
	return ""
}

func findTraeExeUncached() string {
	roots := []struct {
		root registry.Key
		path string
	}{
		{registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Uninstall`},
		{registry.LOCAL_MACHINE, `Software\Microsoft\Windows\CurrentVersion\Uninstall`},
		{registry.LOCAL_MACHINE, `Software\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall`},
	}
	for _, r := range roots {
		base, err := registry.OpenKey(r.root, r.path, registry.READ)
		if err != nil {
			continue
		}
		names, _ := base.ReadSubKeyNames(-1)
		for _, name := range names {
			sk, err := registry.OpenKey(r.root, r.path+`\`+name, registry.READ)
			if err != nil {
				continue
			}
			display, _, _ := sk.GetStringValue("DisplayName")
			low := strings.ToLower(display)
			if !strings.Contains(low, "trae") || strings.Contains(low, "installer") {
				sk.Close()
				continue
			}
			icon, _, _ := sk.GetStringValue("DisplayIcon")
			loc, _, _ := sk.GetStringValue("InstallLocation")
			sk.Close()
			if p := exePathFromIcon(icon); p != "" {
				base.Close()
				return p
			}
			if loc != "" {
				for _, n := range []string{"Trae CN.exe", "Trae.exe"} {
					p := filepath.Join(loc, n)
					if fileExists(p) {
						base.Close()
						return p
					}
				}
			}
		}
		base.Close()
	}
	var candidates []string
	for _, env := range []string{"LOCALAPPDATA", "ProgramFiles", "ProgramFiles(x86)"} {
		v := os.Getenv(env)
		if v == "" {
			continue
		}
		for _, dir := range []string{"Trae CN", "Trae"} {
			candidates = append(candidates,
				filepath.Join(v, "Programs", dir, "Trae CN.exe"),
				filepath.Join(v, "Programs", dir, "Trae.exe"),
				filepath.Join(v, dir, "Trae CN.exe"),
				filepath.Join(v, dir, "Trae.exe"))
		}
	}
	for _, p := range candidates {
		if fileExists(p) {
			return p
		}
	}
	return ""
}

// launchTrae 用 Chromium --proxy-server + 环境变量把 Trae CN 流量指向抓号代理。
func launchTrae(proxyAddr string) (string, error) {
	exe := findTraeExe()
	if exe == "" {
		return "", fmt.Errorf("未找到 Trae CN 桌面端，请确认已安装，或手动加代理启动")
	}
	return launchElectronApp(exe, "Trae CN", proxyAddr)
}

func killTraeProcesses() {
	for _, name := range []string{"Trae CN.exe", "Trae.exe"} {
		cmd := exec.Command("taskkill", "/IM", name, "/F")
		noConsole(cmd)
		_ = cmd.Run()
	}
}

func launchElectronApp(exe, name, proxyAddr string) (string, error) {
	proxyURL := "http://" + proxyAddr
	cmd := exec.Command(exe, "--proxy-server="+proxyURL)
	cmd.Dir = filepath.Dir(exe)
	cmd.Env = append(os.Environ(),
		"HTTP_PROXY="+proxyURL, "HTTPS_PROXY="+proxyURL,
		"http_proxy="+proxyURL, "https_proxy="+proxyURL,
		"NO_PROXY=localhost,127.0.0.1,::1", "no_proxy=localhost,127.0.0.1,::1",
	)
	if err := cmd.Start(); err != nil {
		return exe, fmt.Errorf("启动 %s 失败: %w", name, err)
	}
	go cmd.Wait()
	return exe, nil
}
