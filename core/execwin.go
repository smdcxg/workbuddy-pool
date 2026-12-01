//go:build windows

package core

import (
	"os/exec"
	"syscall"
)

// noConsole 隐藏子进程的控制台窗口：
// GUI 程序（Wails 无控制台）拉起 certutil 等控制台程序时会闪黑框、抢焦点。
func noConsole(cmd *exec.Cmd) {
	const createNoWindow = 0x08000000
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNoWindow,
	}
}
