//go:build windows

package core

import (
	"context"
	"errors"
	"sync"

	"fyne.io/systray"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

var errNoTrayIcon = errors.New("托盘图标未初始化")

var (
	trayMu      sync.Mutex
	trayIcon    []byte
	trayRunning bool

	trayGW     *systray.MenuItem
	trayAuto   *systray.MenuItem
	trayGWOn   bool
	trayAutoOn bool
)

// SetTrayIcon 传入托盘图标（Windows 需 ICO 字节）。
func (a *App) SetTrayIcon(icon []byte) {
	trayMu.Lock()
	trayIcon = append([]byte(nil), icon...)
	trayMu.Unlock()
}

// startTray 启动托盘图标；已启动或没有图标时返回当前状态。
func (a *App) startTray() bool {
	trayMu.Lock()
	if trayRunning {
		trayMu.Unlock()
		return true
	}
	if len(trayIcon) == 0 {
		trayMu.Unlock()
		return false
	}
	icon := append([]byte(nil), trayIcon...)
	trayRunning = true
	trayMu.Unlock()

	go func() {
		defer func() {
			_ = recover()
			trayMu.Lock()
			trayRunning = false
			trayGW, trayAuto = nil, nil
			trayMu.Unlock()
		}()
		systray.Run(func() {
			// 左键：直接显示主窗口；右键：不设回调，由库弹出菜单。
			systray.SetOnTapped(func() {
				if a.ctx != nil {
					runtime.WindowShow(a.ctx)
				}
			})
			systray.SetIcon(icon)
			systray.SetTooltip("统一号池（WorkBuddy + Qoder + Trae）")

			mShow := systray.AddMenuItem("显示窗口", "打开主界面")
			systray.AddSeparator()
			running := a.hub != nil && a.hub.Running()
			gwTitle := "启动网关"
			if running {
				gwTitle = "停止网关"
			}
			mGW := systray.AddMenuItem(gwTitle, "启动/停止 8800 统一网关")
			autoOn := a.wb != nil && a.wb.AutoCheckinEnabled()
			mAuto := systray.AddMenuItemCheckbox("自动领取积分", "每日自动领取积分", autoOn)
			systray.AddSeparator()
			mQuit := systray.AddMenuItem("退出", "退出统一号池")

			trayMu.Lock()
			trayGW, trayAuto = mGW, mAuto
			trayGWOn = running
			trayAutoOn = autoOn
			trayMu.Unlock()
			a.updateTrayState()

			for {
				select {
				case <-mShow.ClickedCh:
					if a.ctx != nil {
						runtime.WindowShow(a.ctx)
					}
				case <-mGW.ClickedCh:
					if a.hub != nil {
						if a.hub.Running() {
							_ = a.StopWorkBuddyBridge()
						} else {
							_ = a.StartWorkBuddyBridge()
						}
					}
					a.updateTrayState()
				case <-mAuto.ClickedCh:
					if a.wb != nil {
						_ = a.WorkBuddySetAutoCheckin(!a.wb.AutoCheckinEnabled())
					}
					a.updateTrayState()
				case <-mQuit.ClickedCh:
					systray.Quit()
					if a.ctx != nil {
						runtime.Quit(a.ctx)
					}
					return
				}
			}
		}, func() {})
	}()
	return true
}

func (a *App) stopTray() {
	trayMu.Lock()
	running := trayRunning
	trayMu.Unlock()
	if running {
		systray.Quit()
	}
}

func trayActive() bool {
	trayMu.Lock()
	defer trayMu.Unlock()
	return trayRunning
}

// updateTrayState 让托盘菜单跟随网关/自动领取状态（界面操作也会触发）。
func (a *App) updateTrayState() {
	trayMu.Lock()
	gw, auto := trayGW, trayAuto
	running := a.hub != nil && a.hub.Running()
	autoOn := a.wb != nil && a.wb.AutoCheckinEnabled()
	changedGW := running != trayGWOn
	changedAuto := autoOn != trayAutoOn
	trayGWOn, trayAutoOn = running, autoOn
	trayMu.Unlock()
	if gw != nil && changedGW {
		if running {
			gw.SetTitle("停止网关")
		} else {
			gw.SetTitle("启动网关")
		}
	}
	if auto != nil && changedAuto {
		if autoOn {
			auto.Check()
		} else {
			auto.Uncheck()
		}
	}
}

// BeforeClose 由 main.go 的 OnBeforeClose 调用：开启「最小化到托盘」时隐藏窗口而不是退出。
func (a *App) BeforeClose(ctx context.Context) bool {
	if !a.closeToTray || !trayActive() {
		return false
	}
	runtime.WindowHide(ctx)
	return true
}
