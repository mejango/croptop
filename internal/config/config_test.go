package config

import (
	"strings"
	"sync"
	"testing"
)

func TestPasscodeAndRoundTrip(t *testing.T) {
	dir := t.TempDir()
	c, err := Load(dir)
	if err != nil || c.Listen != DefaultListen || c.HasPasscode() {
		t.Fatalf("fresh config: %+v %v", c, err)
	}
	c.SetPasscode("x")
	c.Listen = "0.0.0.0:8086"
	if err := c.Save(dir); err != nil {
		t.Fatal(err)
	}
	c2, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !c2.CheckPasscode("x") || c2.CheckPasscode("y") || c2.Listen != "0.0.0.0:8086" {
		t.Fatalf("round trip: %+v", c2)
	}
}

// This is the on-disk SHA-256 format from releases through 0.13.33.
func legacyConfig(t *testing.T, dir string) *Config {
	t.Helper()
	c := &Config{
		Listen:       DefaultListen,
		PasscodeSalt: "1234567890abcdef1234567890abcdef",
		PasscodeHash: "6cc8b1e1e2d82b0dc1109d3ed56b0a50e3aa476461081a496ba2c40d4110673a",
	}
	if err := c.Save(dir); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	return loaded
}

func TestLegacyPasscodeUpgrade(t *testing.T) {
	dir := t.TempDir()
	c := legacyConfig(t, dir)
	c.Listen = "localhost:1234"
	old := c.PasscodeHash
	if c.CheckPasscode("wrong") {
		t.Fatal("accepted wrong passcode")
	}
	if disk, err := Load(dir); err != nil || disk.PasscodeHash != old {
		t.Fatal("failed login changed credentials")
	}
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			if !c.HasPasscode() || !c.CheckPasscode("correct") {
				t.Error("legacy login failed")
			}
		})
	}
	wg.Wait()
	disk, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if disk.Listen != DefaultListen || !strings.HasPrefix(disk.PasscodeHash, passcodePrefix) || disk.PasscodeHash != c.PasscodeHash {
		t.Fatal("migration did not preserve settings and upgrade credentials")
	}
	if !disk.CheckPasscode("correct") || disk.CheckPasscode("wrong") {
		t.Fatal("bad upgraded passcode")
	}
	c.SetPasscode("changed")
	if c.CheckPasscode("correct") {
		t.Fatal("cached login survived reset")
	}
}

func TestLegacyUpgradePreservesNewerPasscode(t *testing.T) {
	dir := t.TempDir()
	c := legacyConfig(t, dir)
	replacement := &Config{}
	replacement.SetPasscode("new")
	if err := replacement.Save(dir); err != nil {
		t.Fatal(err)
	}
	c.CheckPasscode("correct")
	if disk, err := Load(dir); err != nil || disk.PasscodeHash != replacement.PasscodeHash {
		t.Fatal("overwrote a newer passcode")
	}
}
