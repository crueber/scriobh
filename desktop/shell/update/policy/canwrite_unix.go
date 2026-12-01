//go:build unix

package policy

import "golang.org/x/sys/unix"

// CanWrite is whether this person can create files in dir (access(2) with W_OK, as update_policy.rs asks).
func CanWrite(dir string) bool { return unix.Access(dir, unix.W_OK) == nil }
