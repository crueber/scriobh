//go:build windows

package app

import "syscall"

func detached() *syscall.SysProcAttr { return &syscall.SysProcAttr{} }
