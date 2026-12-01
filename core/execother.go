//go:build !windows

package core

import "os/exec"

func noConsole(*exec.Cmd) {}
