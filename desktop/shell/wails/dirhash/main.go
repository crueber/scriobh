// Command dirhash prints the h1: tree hash Go records in go.sum for a module, computed over a directory, so that
// fork.sh can show its copy of Wails is the module Go knows. It is golang.org/x/mod/sumdb/dirhash's Hash1, written out
// to keep the shell's module free of a dependency for twenty lines.
//
//	go run ./wails/dirhash <dir> <module>@<version>
package main

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: dirhash <dir> <module>@<version>")
		os.Exit(2)
	}
	dir, prefix := os.Args[1], os.Args[2]
	var names []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type().IsRegular() {
			rel, err := filepath.Rel(dir, path)
			if err != nil {
				return err
			}
			names = append(names, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "dirhash:", err)
		os.Exit(1)
	}
	sort.Strings(names)
	summary := sha256.New()
	for _, name := range names {
		if strings.Contains(name, "\n") {
			fmt.Fprintln(os.Stderr, "dirhash: a file name holds a newline")
			os.Exit(1)
		}
		f, err := os.Open(filepath.Join(dir, filepath.FromSlash(name)))
		if err != nil {
			fmt.Fprintln(os.Stderr, "dirhash:", err)
			os.Exit(1)
		}
		h := sha256.New()
		_, err = io.Copy(h, f)
		f.Close()
		if err != nil {
			fmt.Fprintln(os.Stderr, "dirhash:", err)
			os.Exit(1)
		}
		fmt.Fprintf(summary, "%x  %s/%s\n", h.Sum(nil), prefix, name)
	}
	fmt.Println("h1:" + base64.StdEncoding.EncodeToString(summary.Sum(nil)))
}
