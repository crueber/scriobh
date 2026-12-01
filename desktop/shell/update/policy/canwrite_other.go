//go:build !unix

package policy

import "os"

// CanWrite is, where there is no access(2), whether dir is a folder (update_policy.rs does the same).
func CanWrite(dir string) bool {
	fi, err := os.Stat(dir)
	return err == nil && fi.IsDir()
}
