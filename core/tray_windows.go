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
			trayMu.Unlock()
		}()
		systray.Run(func() {
			systray.SetIcon(icon)
			systray.SetTooltip("统一号池（WorkBuddy + Qoder + Trae）")
			mShow := systray.AddMenuItem("显示窗口", "打开主界面")
			systray.AddSeparator()
			mQuit := systray.AddMenuItem("退出", "退出统一号池")
			for {
				select {
				case <-mShow.ClickedCh:
					if a.ctx != nil {
						runtime.WindowShow(a.ctx)
					}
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

// BeforeClose 由 main.go 的 OnBeforeClose 调用：开启「最小化到托盘」时隐藏窗口而不是退出。
func (a *App) BeforeClose(ctx context.Context) bool {
	if !a.closeToTray || !trayActive() {
		return false
	}
	runtime.WindowHide(ctx)
	return true
}
