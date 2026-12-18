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

const MaxSearchImageBytes = 32 << 20
const VisionPrefix = "vision2-"
const VisualPrefix = "visual2-"
const MaxImageTopics = 16
const MaxImageTopicBytes = 128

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

// Desktop workers key both caches by SHA-256 of the original attachment.
// Never export vectors or editor-only suggestions.
type imageCache string

// SearchImageDigest only accepts regular files within the recognition limit.
func SearchImageDigest(path string) string {
	return searchImageDigest(path, path)
}

func searchImageDigest(source, path string) string {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > MaxSearchImageBytes {
		return ""
	}
	if source != path {
		original, err := os.Lstat(source)
		if err != nil || !original.Mode().IsRegular() || original.Size() != info.Size() {
			return ""
		}
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(f, info.Size()+1))
	if err != nil || n != info.Size() {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}

func (cache imageCache) add(post *PublicPost, edits store.ImageSearchOverrides, src, pub string) {
	if cache == "" && len(edits) == 0 {
		return
	}
	var count int
	for _, name := range post.Attachments {
		if !IsSearchImage(name) {
			continue
		}
		count++
		// Hash the actual copy being published, even when an attachment was
		// replaced under the same name or a saved CID is out of date.
		digest := searchImageDigest(filepath.Join(src, name), filepath.Join(pub, name))
		if digest == "" {
			continue
		}
		record, ok := edits[name]
		if !ok || record.Digest != digest {
			record, ok = ReadImageAnalysis(string(cache), digest)
			if !ok {
				continue
			}
		}
		firstLabel, firstByte := len(post.ImageTopics), len(post.ImageText)
		for _, label := range record.Labels {
			if len(post.ImageTopics) >= MaxImageTopics {
				break
			}
			if label != "" && len(label) <= MaxImageTopicBytes && !slices.Contains(post.ImageTopics, label) {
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

// ReadImageAnalysis reads automatic metadata only. Corrections belong to the
// individual post, even when another post uses exactly the same image.
func ReadImageAnalysis(cache, digest string) (store.ImageSearchOverride, bool) {
	var result store.ImageSearchOverride
	if cache == "" || len(digest) != sha256.Size*2 {
		return result, false
	}
	if _, err := hex.DecodeString(digest); err != nil {
		return result, false
	}
	for _, prefix := range []string{VisualPrefix, VisionPrefix} {
		path := filepath.Join(cache, prefix+digest)
		stamp, err := os.Lstat(path)
		if err != nil || !stamp.Mode().IsRegular() || stamp.Size() > 1<<20 {
			continue
		}
		data, err := os.ReadFile(path)
		var record store.ImageSearchOverride
		if err != nil || json.Unmarshal(data, &record) != nil {
			continue
		}
		result.Digest = digest
		for _, label := range record.Labels {
			if !slices.ContainsFunc(result.Labels, func(s string) bool { return strings.EqualFold(s, label) }) {
				result.Labels = append(result.Labels, label)
			}
		}
		if record.Text != "" {
			result.Text = record.Text
		}
	}
	return result, result.Digest != ""
}
