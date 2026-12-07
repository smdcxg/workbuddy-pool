package core

import (
	"encoding/json"
	"os"
	"path/filepath"
)

type uiSettings struct {
	CloseToTray bool `json:"closeToTray"`
}

func (a *App) uiSettingsPath() string {
	return filepath.Join(a.dataDir, "ui-settings.json")
}

func (a *App) loadUISettings() {
	raw, err := os.ReadFile(a.uiSettingsPath())
	if err != nil {
		return
	}
	var s uiSettings
	if json.Unmarshal(raw, &s) == nil {
		a.closeToTray = s.CloseToTray
	}
}

func (a *App) saveUISettings() error {
	raw, err := json.MarshalIndent(uiSettings{CloseToTray: a.closeToTray}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(a.dataDir, 0o700); err != nil {
		return err
	}
	tmp := a.uiSettingsPath() + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, a.uiSettingsPath())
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
