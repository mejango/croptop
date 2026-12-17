package render

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/mejango/croptop/internal/store"
)

// ImageArchive.swift writes vision2 records keyed by the SHA-256 of the
// original attachment. Never export its OCR-derived editor suggestions.
type imageCache string

func (cache imageCache) add(post *PublicPost, src, pub string) {
	if cache == "" {
		return
	}
	for _, name := range post.Attachments {
		ext := strings.ToLower(filepath.Ext(name))
		if !filepath.IsLocal(name) || filepath.Base(name) != name || (!store.IsImage(name) && ext != ".heic" && ext != ".avif") {
			continue
		}
		info, err := os.Lstat(filepath.Join(src, name))
		if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > 32<<20 {
			continue
		}
		// Hash the actual copy being published, even when an attachment was
		// replaced under the same name or a saved CID is out of date.
		file, err := os.Open(filepath.Join(pub, name))
		if err != nil {
			continue
		}
		h := sha256.New()
		n, err := io.Copy(h, io.LimitReader(file, info.Size()+1))
		file.Close()
		if err != nil || n != info.Size() {
			continue
		}
		path := filepath.Join(string(cache), "vision2-"+hex.EncodeToString(h.Sum(nil)))
		stamp, err := os.Lstat(path)
		if err != nil || !stamp.Mode().IsRegular() || stamp.Size() > 1<<20 {
			continue
		}
		data, err := os.ReadFile(path)
		var record struct {
			Labels []string
			Text   string
		}
		if err != nil || json.Unmarshal(data, &record) != nil {
			continue
		}
		for _, label := range record.Labels {
			if len(post.ImageTopics) >= 16 {
				break
			}
			if label != "" && len(label) <= 128 && !slices.Contains(post.ImageTopics, label) {
				post.ImageTopics = append(post.ImageTopics, label)
			}
		}
		if len(post.ImageText) < 4096 {
			words := strings.Join(strings.Fields(record.Text), " ")
			post.ImageText = strings.TrimSpace(post.ImageText + " " + words)
			if len(post.ImageText) > 4096 {
				post.ImageText = strings.ToValidUTF8(post.ImageText[:4096], "")
			}
		}
	}
}
