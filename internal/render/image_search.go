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

// ImageMatch attributes a subset of a post's public search fields to an attachment.
type ImageMatch struct {
	Filename string   `json:"filename"`
	Topics   []string `json:"topics,omitempty"`
	Text     string   `json:"text,omitempty"`
}

func IsSearchImage(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return filepath.IsLocal(name) && !strings.ContainsAny(name, "/\\\x00") && (store.IsImage(name) || ext == ".heic" || ext == ".avif")
}

// ImageArchive.swift writes vision2 records keyed by the SHA-256 of the
// original attachment. Never export its OCR-derived editor suggestions.
type imageCache string

func (cache imageCache) add(post *PublicPost, src, pub string) {
	if cache == "" {
		return
	}
	var count int
	for _, name := range post.Attachments {
		if !IsSearchImage(name) {
			continue
		}
		count++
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
		firstLabel, firstByte := len(post.ImageTopics), len(post.ImageText)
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
		match := ImageMatch{Filename: name, Topics: post.ImageTopics[firstLabel:], Text: strings.TrimSpace(post.ImageText[firstByte:])}
		if len(match.Topics) > 0 || match.Text != "" {
			post.ImageMatches = append(post.ImageMatches, match)
		}
	}
	if count == 1 && len(post.ImageMatches) == 1 && post.HeroImageFilename != nil && *post.HeroImageFilename == post.ImageMatches[0].Filename {
		post.ImageMatches = nil
	}
}
