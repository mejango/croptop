// Package config is config.json in the data directory.
package config

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"golang.org/x/crypto/argon2"
)

type Config struct {
	dir      string
	mu       sync.Mutex
	verified []byte

	Listen       string `json:"listen"`
	PasscodeSalt string `json:"passcodeSalt,omitempty"`
	PasscodeHash string `json:"passcodeHash,omitempty"`
	KuboBin      string `json:"kuboBin,omitempty"` // use a system kubo instead of the downloaded one
	Engine       string `json:"engine,omitempty"`  // "kubo" (downloaded sidecar) or "embedded" (boxo in-process)
}

const DefaultEngine = "embedded"

func (c *Config) EngineName() string {
	if c.Engine == "" {
		return DefaultEngine
	}
	return c.Engine
}

const DefaultListen = "127.0.0.1:8086"

func path(dir string) string { return filepath.Join(dir, "config.json") }

func Load(dir string) (*Config, error) {
	c := &Config{Listen: DefaultListen, dir: dir}
	b, err := os.ReadFile(path(dir))
	if os.IsNotExist(err) {
		return c, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, c); err != nil {
		return nil, err
	}
	if c.Listen == "" {
		c.Listen = DefaultListen
	}
	return c, nil
}

func (c *Config) Save(dir string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	// Interrupted migration must leave the old passcode intact.
	f, err := os.CreateTemp(dir, ".config-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(append(b, '\n'))
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path(dir))
}

func (c *Config) HasPasscode() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.PasscodeHash != ""
}

const passcodePrefix = "argon2id-v1$"

func hash(salt, plain string) string {
	key := argon2.IDKey([]byte(plain), []byte(salt), 3, 64*1024, 4, 32)
	return passcodePrefix + hex.EncodeToString(key)
}

func (c *Config) SetPasscode(plain string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.verified = nil
	salt := make([]byte, 16)
	rand.Read(salt)
	c.PasscodeSalt = hex.EncodeToString(salt)
	c.PasscodeHash = hash(c.PasscodeSalt, plain)
}

// HTTP Basic repeats credentials on every request. Cache only a process-keyed
// tag of a successful login, and serialize expensive checks to bound memory.
var cacheKey = []byte(rand.Text())

func (c *Config) CheckPasscode(plain string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.PasscodeHash == "" {
		return false
	}
	mac := hmac.New(sha256.New, cacheKey)
	mac.Write([]byte(plain))
	tag := mac.Sum(nil)
	if hmac.Equal(tag, c.verified) {
		return true
	}

	if strings.HasPrefix(c.PasscodeHash, passcodePrefix) {
		if subtle.ConstantTimeCompare([]byte(hash(c.PasscodeSalt, plain)), []byte(c.PasscodeHash)) != 1 {
			return false
		}
	} else {
		sum := sha256.Sum256([]byte(c.PasscodeSalt + ":" + plain))
		if subtle.ConstantTimeCompare([]byte(hex.EncodeToString(sum[:])), []byte(c.PasscodeHash)) != 1 {
			return false
		}
		if c.dir != "" {
			if err := c.upgradePasscode(plain); err != nil {
				log.Printf("passcode upgrade failed, will retry after restart: %v", err)
			}
		}
	}
	c.verified = tag
	return true
}

// Keep transient command-line overrides out of config.json and avoid
// restoring a passcode the user has since changed through the CLI.
func (c *Config) upgradePasscode(plain string) error {
	updated := hash(c.PasscodeSalt, plain)
	disk, err := Load(c.dir)
	if err != nil {
		return err
	}
	if disk.PasscodeHash != c.PasscodeHash || disk.PasscodeSalt != c.PasscodeSalt {
		return nil
	}
	disk.PasscodeHash = updated
	if err := disk.Save(c.dir); err != nil {
		return err
	}
	c.PasscodeHash = updated
	return nil
}

// DefaultDir is os.UserConfigDir()/croptop.
func DefaultDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "croptop"), nil
}
