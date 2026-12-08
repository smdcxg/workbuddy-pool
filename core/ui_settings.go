package core

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

type uiSettings struct {
	CloseToTray bool `json:"closeToTray"`
}

// settingKeyUI 是界面设置在状态库 settings 表里的键。
const settingKeyUI = "ui"

func (a *App) uiSettingsPath() string {
	return filepath.Join(a.dataDir, "ui-settings.json")
}

func (a *App) loadUISettings() {
	if a.st == nil {
		return
	}
	// 旧版 ui-settings.json 只在首次启动时导入状态库，之后只读库。
	if err := a.st.ImportOnce("settings:ui", func() error {
		raw, err := os.ReadFile(a.uiSettingsPath())
		if err != nil {
			return nil // 没有旧数据可导
		}
		var s uiSettings
		if json.Unmarshal(raw, &s) != nil {
			return nil
		}
		return a.st.SetSetting(settingKeyUI, s)
	}); err != nil {
		a.log("warn", "导入旧版界面设置失败: "+err.Error())
	}
	var s uiSettings
	if ok, err := a.st.SettingInto(settingKeyUI, &s); err != nil || !ok {
		return
	}
	a.closeToTray = s.CloseToTray
}

func (a *App) saveUISettings() error {
	if a.st == nil {
		return fmt.Errorf("本地状态库未就绪")
	}
	return a.st.SetSetting(settingKeyUI, uiSettings{CloseToTray: a.closeToTray})
}

// WorkBuddyCloseToTray 返回是否开启「关闭窗口时最小化到托盘」。
func (a *App) WorkBuddyCloseToTray() bool { return a.closeToTray }

// WorkBuddySetCloseToTray 开关「关闭窗口时最小化到托盘」。
func (a *App) WorkBuddySetCloseToTray(enabled bool) error {
	if enabled && !a.startTray() {
		return errNoTrayIcon
	}
	a.closeToTray = enabled
	if !enabled {
		a.stopTray()
	}
	return a.saveUISettings()
}
