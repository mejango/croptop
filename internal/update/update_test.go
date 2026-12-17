package update

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"testing"
)

func TestNewer(t *testing.T) {
	cases := []struct {
		cur, cand string
		want      bool
	}{{"0.7.4", "0.7.5", true}, {"0.7.4", "v0.8.0", true}, {"0.7.4", "0.7.4", false}, {"0.7.4", "0.7.3", false}, {"1.0.0", "0.9.9", false}, {"dev", "9.9.9", false}, {"0.7.4-rc1", "0.7.4", false}}
	for _, c := range cases {
		if got := Newer(c.cur, c.cand); got != c.want {
			t.Errorf("Newer(%q, %q) = %v, want %v", c.cur, c.cand, got, c.want)
		}
	}
}

func TestMissingChecksums(t *testing.T) {
	ext := ".tar.gz"
	if runtime.GOOS == "windows" {
		ext = ".zip"
	}
	name := fmt.Sprintf("croptop_1_%s_%s%s", runtime.GOOS, runtime.GOARCH, ext)
	release := &Release{Tag: "v1", Assets: []Asset{{Name: name}}}
	if _, err := Apply(context.Background(), release, func(string) { t.Fatal("started download") }); err == nil || !strings.Contains(err.Error(), "checksums.txt") {
		t.Fatalf("missing checksums: %v", err)
	}
}

func TestChecksumMatches(t *testing.T) {
	const line = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad  archive"
	matches := func(list string) bool { return checksumMatches([]byte(list), []byte("abc"), "archive") }
	if !matches("other\n" + line + "\r\n") {
		t.Fatal("valid checksum rejected")
	}
	for _, list := range []string{"", line + ".old", "0" + line, "0" + line[1:], line + "\n" + line, strings.Replace(line, "  ", " ", 1)} {
		if matches(list) {
			t.Errorf("accepted %q", list)
		}
	}
}
