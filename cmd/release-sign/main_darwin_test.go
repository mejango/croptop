//go:build darwin && cgo

package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRehearsal(t *testing.T) {
	dir := t.TempDir()
	write := func(name, value string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	args := []string{"rehearse", "v1.0.0", strings.Repeat("a", 40), dir}
	line := fmt.Sprintf("%x  cli.zip\n", sha256.Sum256([]byte("archive")))
	write("cli.zip", "archive")
	write("SHA256SUMS.txt", line)
	if err := run(args); err != nil {
		t.Fatal(err)
	}
	if items, err := os.ReadDir(dir); err != nil || len(items) != 2 {
		t.Fatal("rehearsal changed release files")
	}
	for _, bad := range []string{line + line, strings.Replace(line, "cli.zip", "../cli.zip", 1), "", strings.Replace(line, "cli.zip", "missing", 1)} {
		write("SHA256SUMS.txt", bad)
		if err := run(args); err == nil {
			t.Fatal("invalid inventory accepted")
		}
	}
	write("SHA256SUMS.txt", line)
	write("cli.zip", "changed")
	if err := run(args); err == nil {
		t.Fatal("changed file accepted")
	}
}
