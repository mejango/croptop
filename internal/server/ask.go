package server

import (
	"crypto/sha256"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

var questionWord = regexp.MustCompile("[\\pL\\pN]+(?:[.][\\pL\\pN]+)*")
var sentenceBreak = regexp.MustCompile("[.!?。！？](?:\\s+|$)")

// Keep the original passage for attribution. Normalize only the ranking keys.
func stem(word string) string {
	if utf8.RuneCountInString(word) > 4 {
		for _, suffix := range []string{"ing", "ed", "s"} {
			if strings.HasSuffix(word, suffix) && len(word)-len(suffix) >= 3 {
				return strings.TrimSuffix(word, suffix)
			}
		}
	}
	return word
}
func keywords(question string) map[string]bool {
	terms := map[string]bool{}
	for _, word := range questionWord.FindAllString(strings.ToLower(question), -1) {
		switch word {
		case "a", "the", "an", "and", "as", "at", "by", "in", "on", "is", "am", "are", "was", "were", "can", "could", "do", "does", "did", "for", "from", "how", "if", "i", "me", "my", "of", "to", "be", "this", "that", "it", "its", "which", "what", "where", "when", "who", "why", "would", "will", "should", "you", "your", "about", "with", "we", "our", "have", "has", "there", "show", "find", "tell":
			continue
		}
		terms[stem(word)] = true
	}
	return terms
}

// Count matching terms once per sentence window. Rare terms within the post
// carry more weight than repeated ones such as "site" in publishing guides.
func (d searchDocument) passage(terms map[string]bool) (searchHit, bool) {
	if len(terms) == 0 || d.body == "" {
		return searchHit{}, false
	}
	type sentence struct {
		start, end int
		keys       map[string]bool
	}
	var sentences []sentence
	frequency := map[string]int{}
	start := 0
	add := func(end int) {
		if end <= start {
			return
		}
		keys := map[string]bool{}
		for _, word := range questionWord.FindAllString(strings.ToLower(d.body[start:end]), -1) {
			k := stem(word)
			if terms[k] && !keys[k] {
				frequency[k]++
				keys[k] = true
			}
		}
		sentences = append(sentences, sentence{start, end, keys})
		start = end
	}
	for _, span := range sentenceBreak.FindAllStringIndex(d.body, -1) {
		add(span[1])
	}
	add(len(d.body))
	// A pair of keywords in an unrelated link is weak evidence. Require
	// the source as a whole to cover a majority of the question.
	if len(frequency)*2 <= len(terms) {
		return searchHit{}, false
	}
	best := searchHit{}
	for i, line := range sentences {
		if len(line.keys) == 0 {
			continue
		}
		score := 0
		n := 0
		end := line.end
		for key := range line.keys {
			score += 100/frequency[key] + 1
			n++
		}
		if i+1 < len(sentences) {
			next := sentences[i+1]
			for key := range next.keys {
				if !line.keys[key] {
					score += 100/frequency[key] + 1
					n++
					end = next.end
				}
			}
		}
		if n*2 < len(terms) || len(terms) > 1 && n < 2 || score <= best.score {
			continue
		}
		snippet := strings.TrimSpace(d.body[line.start:end])
		if utf8.RuneCountInString(snippet) > 620 {
			// A long paragraph may have no punctuation. Quote near the match.
			first := len(snippet)
			lower := strings.ToLower(snippet)
			for key := range line.keys {
				if off := strings.Index(lower, key); off >= 0 && off < first {
					first = off
				}
			}
			if first < len(lower) {
				snippet = excerpt(snippet, lower[first:])
			} else {
				continue
			}
		}
		best = searchHit{feedItem: d.item, Match: "Source passage", score: score, Snapshot: postVersion(d.item.Title, d.body)}
		best.Summary = snippet
	}
	return best, best.score > 0
}
func postVersion(title, body string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(title+"\x00"+body)))
}
