//go:build unix

package app

import "syscall"

// detached is a child that does not share this process's group, so it outlives the quit.
func detached() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setpgid: true} }
