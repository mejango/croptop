package render

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"unicode/utf8"
)

// These files travel together, including in phone publishes over a parent CID.
const FeedFile = "feed.json"
const SearchFile = "search.json"

type searchDocument struct {
	Content      string       `json:"content"`
	ImageMatches []ImageMatch `json:"imageMatches,omitempty"`
	ImageText    string       `json:"imageText,omitempty"`
	ImageTopics  []string     `json:"imageTopics,omitempty"`
}

// Keep the browser's existing Markdown, alt text and passage search semantics
// without shipping embedded media a second time.
var embeddedMedia = regexp.MustCompile(`(?i)data:[a-z0-9.+/-]+(?:;[a-z0-9=._-]+)*;base64,[a-z0-9+/=]+`)
var inlinePreview = regexp.MustCompile(`(?i)<script[^>]+type=["']croptop/preview["'][^>]*>([\s\S]*?)</script>`)

func writeFeed(pub string, site map[string]any, posts []PublicPost) error {
	type card struct {
		PublicPost
		Preview string `json:"previewDigest,omitempty"`
	}
	cards := make([]card, 0, len(posts))
	docs := make(map[string]searchDocument, len(posts))
	for _, p := range posts {
		body := p.Content
		// The attachment may be absent or older than the inline module.
		// Let the reader reuse it only if the two are byte-identical.
		var preview string
		if match := inlinePreview.FindStringSubmatchIndex(body); match != nil {
			preview = fmt.Sprintf("%x", sha256.Sum256([]byte(body[match[2]:match[3]])))
			body = body[:match[0]] + " " + body[match[1]:]
		}
		if embeddedMedia.MatchString(body) {
			body = embeddedMedia.ReplaceAllString(body, "data:,")
		}
		docs[p.ID] = searchDocument{body, p.ImageMatches, p.ImageText, p.ImageTopics}
		// The longest excerpt in the template is 200 characters.
		end := 0
		for i := 0; i < 200 && end < len(body); i++ {
			_, n := utf8.DecodeRuneInString(body[end:])
			end += n
		}
		p.Content, p.ContentRendered = body[:end], ""
		p.ImageMatches, p.ImageText, p.ImageTopics = nil, "", nil
		cards = append(cards, card{p, preview})
	}
	data, err := marshalNoHTML(docs)
	if err != nil {
		return err
	}
	version := fmt.Sprintf("%x", sha256.Sum256(data))
	// Identify the search generation even on gateways serving mutable names.
	index, err := marshalNoHTML(map[string]any{"version": version, "documents": json.RawMessage(data)})
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(pub, SearchFile), index, 0644); err != nil {
		return err
	}
	feed := make(map[string]any, len(site)+2)
	for k, v := range site {
		feed[k] = v
	}
	feed["articles"], feed["searchVersion"] = cards, version
	data, err = marshalNoHTML(feed)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(pub, FeedFile), data, 0644)
}
