// Package render turns a site's source files into the public tree the
// Croptop template's JavaScript expects, matching the Mac app's output.
package render

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"io/fs"
	"mime"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	_ "golang.org/x/image/webp"

	"github.com/mejango/croptop/internal/ctxlock"
	"github.com/mejango/croptop/internal/ipfs"
	"github.com/mejango/croptop/internal/siteidentity"
	"github.com/mejango/croptop/internal/store"
)

type CIDer interface {
	FileCIDv0(ctx context.Context, path string) (string, error)
}

type Renderer struct {
	Store     *store.Store
	Templates fs.FS // default template: template.json, templates/, assets/
	// TemplateFor picks a site's template (fork, installed, or default). nil = Templates.
	TemplateFor func(*store.Site) (fs.FS, error)
	CIDs        CIDer
	FFmpeg      string // path to ffmpeg, "" when unavailable
	Log         func(string)
	// Only renders the pages of this one post; the others go into planet.json
	// and the feed as they are. A post added without the rest of the site's
	// files uses it.
	Only string
	// mu serializes renders: the console's and a background take-in of posts
	// published elsewhere write the same files.
	mu sync.Mutex
}

func (r *Renderer) templateFor(site *store.Site) (fs.FS, error) {
	if r.TemplateFor != nil {
		return r.TemplateFor(site)
	}
	return r.Templates, nil
}

func (r *Renderer) log(format string, a ...any) {
	if r.Log != nil {
		r.Log(fmt.Sprintf(format, a...))
	}
}

// Render writes the whole site into Store.PublicDir(siteID).
func (r *Renderer) Render(ctx context.Context, siteID string) error {
	if err := ctxlock.Lock(ctx, &r.mu); err != nil {
		return err
	}
	defer r.mu.Unlock()
	site, err := r.Store.Site(siteID)
	if err != nil {
		return err
	}
	posts, err := r.Store.Posts(siteID)
	if err != nil {
		return err
	}
	tfs, err := r.templateFor(site)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	meta, err := LoadMeta(tfs)
	if err != nil {
		return err
	}
	pub := r.Store.PublicDir(siteID)
	if err := os.MkdirAll(pub, 0o755); err != nil {
		return err
	}
	// Incremental phone posts inherit the parent's binding. Never use
	// the service's local keys for a site ID supplied by another author.
	if engine, ok := r.CIDs.(interface{ Keystore() *ipfs.Keystore }); ok && r.Only == "" {
		ks := engine.Keystore()
		if ks.Has(siteID) {
			if err := renderBinding(pub, ks, site); err != nil {
				return err
			}
		}
	}
	if err := copyFS(tfs, "assets", filepath.Join(pub, "assets")); err != nil {
		return err
	}
	for _, f := range []string{"avatar.png", "favicon.ico"} {
		src := filepath.Join(r.Store.SiteDir(siteID), f)
		if _, err := os.Stat(src); err == nil {
			if err := copyFile(src, filepath.Join(pub, f)); err != nil {
				return err
			}
		}
	}
	stored, err := r.Store.TemplateSettings(siteID)
	if err != nil {
		return err
	}
	settings := meta.SettingsWithDefaults(stored)
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := writeSwiftJSON(filepath.Join(pub, "templateSettings.json"), settings); err != nil {
		return err
	}

	eng := newEngine(tfs)
	base := r.baseContext(site, posts, meta, settings, pub, tfs)

	SortForIndex(posts)
	articles := make([]map[string]any, 0, len(posts))
	pubPosts := make([]PublicPost, 0, len(posts))
	for _, p := range posts {
		if err := ctx.Err(); err != nil {
			return err
		}
		var pp PublicPost
		if r.Only == "" || r.Only == p.ID {
			if pp, err = r.renderPost(ctx, eng, site, p, meta, base); err != nil {
				return fmt.Errorf("post %s: %w", p.ID, err)
			}
		} else {
			pp = NewPublicPost(site, p)
		}
		if p.ArticleType == 1 {
			continue // pages are rendered and linked from the navigation, but Planet keeps them out of the feed
		}
		articles = append(articles, contextArticle(pp))
		pubPosts = append(pubPosts, pp)
	}

	// planet.json with articles inline
	if err := ctx.Err(); err != nil {
		return err
	}
	planet := site.Public()
	planetMap := map[string]any{}
	for k, v := range planet {
		planetMap[k] = v
	}
	planetMap["articles"] = pubPosts
	digest, err := MobileTemplateDigest(tfs)
	if err != nil {
		return fmt.Errorf("template compatibility: %w", err)
	}
	planetMap[MobileDescriptorKey] = MobileDescriptor{Version: 1, TemplateDigest: digest}
	if err := writeSwiftJSON(filepath.Join(pub, "planet.json"), planetMap); err != nil {
		return err
	}
	if err := r.writeRSS(site, pub, base["planet"].(map[string]any), articles); err != nil {
		return fmt.Errorf("rss: %w", err)
	}

	// index and tag pages
	base["articles"] = articles
	idx := merge(base, map[string]any{
		"assets_prefix":     "./",
		"page_title":        site.Name,
		"current_item_type": "index",
		"current_page":      1,
		"total_pages":       1,
	})
	html, err := eng.render("index.html", idx)
	if err != nil {
		return err
	}
	for _, name := range []string{"index.html", "page1.html"} {
		if err := os.WriteFile(filepath.Join(pub, name), []byte(html), 0o644); err != nil {
			return err
		}
	}
	if meta.GenerateTagPages {
		byTag := map[string][]map[string]any{}
		for _, a := range articles {
			if tags, ok := a["tags"].(map[string]any); ok {
				for k := range tags {
					byTag[k] = append(byTag[k], a)
				}
			}
		}
		for key, list := range byTag {
			if err := ctx.Err(); err != nil {
				return err
			}
			name := TagPage(key)
			if name == "" {
				continue
			}
			value := key
			if site.Tags != nil && site.Tags[key] != "" {
				value = site.Tags[key]
			}
			tctx := merge(idx, map[string]any{
				"tag_key": key, "tag_value": value, "current_item_type": "tags",
				"articles": list, "page_title": site.Name + " - " + value,
			})
			html, err := eng.render("index.html", tctx)
			if err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(pub, name), []byte(html), 0o644); err != nil {
				r.log("tag page %s: %v", name, err) // one tag's page is not worth the whole site
			}
		}
		if eng.has("tags.html") {
			html, err := eng.render("tags.html", merge(idx, map[string]any{"current_item_type": "tags", "tags": site.Tags}))
			if err != nil {
				return err
			}
			os.WriteFile(filepath.Join(pub, "tags.html"), []byte(html), 0o644)
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	robots := ""
	if v, ok := site.Raw["doNotIndex"]; ok && string(v) == "true" {
		robots = "User-agent: *\nDisallow: /"
	}
	return os.WriteFile(filepath.Join(pub, "robots.txt"), []byte(robots), 0o644)
}

// TagPage is the file a tag's page is written to, or "" when the tag cannot
// have one: its name would reach outside the site's folder, replace one of
// the site's own pages (case-insensitive file systems included), or break out
// of the page's markup, where the template writes the tag unescaped. Tags
// arrive from other machines too, through sync and contributors.
func TagPage(key string) string {
	if key == "" || strings.ContainsAny(key, "/\\'\"<>`") || strings.IndexFunc(key, func(r rune) bool { return r < 0x20 }) >= 0 {
		return ""
	}
	switch strings.ToLower(key) {
	case "index", "page1", "tags":
		return ""
	}
	return key + ".html"
}

// RenderPost re-renders one post (and planet.json) without touching the others.
func (r *Renderer) RenderPost(ctx context.Context, siteID, postID string) error {
	// ponytail: full render is fast enough for a few hundred posts; per-post rendering later if needed
	return r.Render(ctx, siteID)
}

func (r *Renderer) baseContext(site *store.Site, posts []*store.Post, meta *Meta, settings map[string]any, pub string, tfs fs.FS) map[string]any {
	planet := toMap(site.Public())
	tagKeys := []string{}
	for k := range site.Tags {
		tagKeys = append(tagKeys, k)
	}
	sort.Strings(tagKeys)
	planet["tags"] = tagKeys // {% for tag in planet.tags %} prints keys

	nav := []map[string]any{}
	for _, p := range posts {
		if p.IsIncludedInNavigation == nil || !*p.IsIncludedInNavigation {
			continue
		}
		weight := 1
		if p.NavigationWeight != nil {
			weight = *p.NavigationWeight
		}
		ext := ""
		if p.ExternalLink != nil {
			ext = *p.ExternalLink
		}
		nav = append(nav, map[string]any{"id": p.ID, "title": p.Title, "slug": p.Dir(), "externalLink": ext, "weight": weight})
	}
	sort.SliceStable(nav, func(i, j int) bool { return nav[i]["weight"].(int) < nav[j]["weight"].(int) })

	hasAvatar := false
	if _, err := os.Stat(filepath.Join(pub, "avatar.png")); err == nil {
		hasAvatar = true
	}
	hasPodcast := false
	for _, p := range posts {
		if p.AudioFilename != nil && *p.AudioFilename != "" {
			hasPodcast = true
		}
	}
	styleHash := ""
	if css, err := fs.ReadFile(tfs, "assets/style.css"); err == nil {
		sum := sha256.Sum256(css)
		styleHash = hex.EncodeToString(sum[:])
	}
	tmplSettings := map[string]any{}
	for k, s := range meta.Settings {
		tmplSettings[k] = toMap(s)
	}
	userSettings := map[string]any{}
	for k, v := range settings {
		userSettings[k] = v
		if strings.HasSuffix(k, "Color") {
			userSettings[k+"Filter"] = "" // ponytail: Planet solves a CSS filter for colors; the Croptop template never reads it
		}
	}
	ctx := map[string]any{
		"planet":                planet,
		"planet_ipns":           site.IPNS,
		"site_navigation":       nav,
		"has_avatar":            hasAvatar,
		"has_podcast":           hasPodcast,
		"og_image_url":          SiteURL(site) + "avatar.png",
		"page_description":      site.About,
		"page_description_html": Markdown(site.About),
		"template_settings":     tmplSettings,
		"user_settings":         userSettings,
		"build_timestamp":       buildStamp(tfs, pub),
		"style_css_sha256":      styleHash,
	}
	for _, slot := range []string{"Head", "BodyStart", "BodyEnd"} {
		key := "custom_code_" + strings.ToLower(strings.ReplaceAll(slot, "Body", "body_"))
		ctx[key] = ""
		if en, ok := site.Raw["customCode"+slot+"Enabled"]; ok && string(en) == "true" {
			if v, ok := site.Raw["customCode"+slot]; ok {
				var s string
				if err := jsonUnmarshal(v, &s); err == nil {
					ctx[key] = s
				}
			}
		}
	}
	return ctx
}

func (r *Renderer) renderPost(ctx context.Context, eng *engine, site *store.Site, p *store.Post, meta *Meta, base map[string]any) (PublicPost, error) {
	if err := ctx.Err(); err != nil {
		return PublicPost{}, err
	}
	dir := filepath.Join(r.Store.PublicDir(site.ID), p.ID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return PublicPost{}, err
	}
	dirty := false
	src := r.Store.PostDir(site.ID, p.ID)
	for _, a := range p.Attachments {
		if err := ctx.Err(); err != nil {
			return PublicPost{}, err
		}
		if _, err := os.Stat(filepath.Join(src, a)); err == nil {
			if err := copyFile(filepath.Join(src, a), filepath.Join(dir, a)); err != nil {
				return PublicPost{}, err
			}
		}
	}
	// cover image for text-only and audio posts
	cover := filepath.Join(dir, "_cover.png")
	needsCover := p.TextOnly() || (p.AudioFilename != nil && *p.AudioFilename != "")
	if needsCover {
		text := p.Title
		// Preview posts contain executable code and may embed media. Their
		// fallback cover should show the title, never wrap that source as text.
		hasPreview := contains(p.Attachments, "preview.js") || strings.Contains(p.Content, "croptop/preview")
		if !hasPreview && strings.TrimSpace(p.Content) != "" {
			text = p.Content
		}
		if p.AudioFilename != nil && *p.AudioFilename != "" {
			text = p.Title + "\n\n(audio)"
		}
		if p.VideoFilename != nil && *p.VideoFilename != "" {
			text = p.Title + "\n\n(video)"
		}
		if _, err := os.Stat(cover); err != nil { // generated once; editing a post deletes it so it is redrawn
			if err := WriteCover(cover, text); err != nil {
				return PublicPost{}, err
			}
			delete(p.CIDs, "_cover.png")
		}
		if p.TextOnly() && !contains(p.Attachments, "_cover.png") {
			p.Attachments = append(p.Attachments, "_cover.png")
			dirty = true
		}
	}

	// video thumbnail
	if p.VideoFilename != nil && *p.VideoFilename != "" {
		thumb := filepath.Join(dir, "_videoThumbnail.png")
		if _, err := os.Stat(thumb); err != nil && r.FFmpeg != "" {
			cmd := exec.CommandContext(ctx, r.FFmpeg, "-y", "-i", filepath.Join(dir, *p.VideoFilename), "-frames:v", "1", thumb)
			if out, err := cmd.CombinedOutput(); err != nil {
				r.log("ffmpeg thumbnail failed for %s: %s", p.ID, strings.TrimSpace(string(out)))
			}
		}
	}

	// attachment CIDs (CIDv0, like Planet)
	if p.CIDs == nil {
		p.CIDs = map[string]string{}
	}
	for _, a := range p.Attachments {
		if err := ctx.Err(); err != nil {
			return PublicPost{}, err
		}
		path := filepath.Join(dir, a)
		if _, err := os.Stat(path); err != nil {
			continue
		}
		if _, ok := p.CIDs[a]; ok {
			continue
		}
		cid, err := r.CIDs.FileCIDv0(ctx, path)
		if err != nil {
			return PublicPost{}, err
		}
		p.CIDs[a] = cid
		dirty = true
	}

	// hero image dimensions
	if hero := HeroImage(p); hero != "" && p.HeroImageWidth == nil {
		if f, err := os.Open(filepath.Join(dir, hero)); err == nil {
			if cfg, _, err := image.DecodeConfig(f); err == nil {
				w, h := cfg.Width, cfg.Height
				p.HeroImageWidth, p.HeroImageHeight = &w, &h
				dirty = true
			}
			f.Close()
		}
	}

	// markdown
	if err := ctx.Err(); err != nil {
		return PublicPost{}, err
	}
	html := Markdown(p.Content)
	if p.ContentRendered == nil || *p.ContentRendered != html {
		p.ContentRendered = &html
		dirty = true
	}

	pp := NewPublicPost(site, p)
	if thumb := EnsureFeedThumbnail(dir, HeroImage(p)); thumb != "" {
		pp.HeroThumbnailFilename = &thumb
	}
	if err := writeSwiftJSON(filepath.Join(dir, "article.json"), pp); err != nil {
		return pp, err
	}
	if err := os.WriteFile(filepath.Join(dir, "article.md"), []byte(p.Title+"\n\n"+p.Content), 0o644); err != nil {
		return pp, err
	}

	if meta.GenerateNFTMetadata && len(p.CIDs) > 0 {
		if err := r.writeNFT(ctx, dir, site, p, pp); err != nil {
			return pp, err
		}
	}

	article := contextArticle(pp)
	pctx := merge(base, map[string]any{
		"assets_prefix":     "../",
		"article":           article,
		"article_id":        p.ID,
		"article_type":      p.ArticleType,
		"article_title":     p.Title,
		"article_summary":   deref(p.Summary),
		"page_title":        p.Title,
		"content_html":      html,
		"current_item_type": "blog",
		"social_image_url":  firstNonEmpty(deref(pp.HeroImageURL), SiteURL(site)+"avatar.png"),
	})
	for tmpl, out := range map[string]string{"blog.html": "index.html", "simple.html": "simple.html"} {
		if err := ctx.Err(); err != nil {
			return pp, err
		}
		if !eng.has(tmpl) {
			continue
		}
		s, err := eng.render(tmpl, pctx)
		if err != nil {
			return pp, err
		}
		if err := os.WriteFile(filepath.Join(dir, out), []byte(s), 0o644); err != nil {
			return pp, err
		}
	}
	if p.Dir() != p.ID {
		slugDir := filepath.Join(r.Store.PublicDir(site.ID), p.Dir())
		os.RemoveAll(slugDir)
		if err := os.CopyFS(slugDir, os.DirFS(dir)); err != nil {
			return pp, err
		}
	}
	if dirty {
		if err := ctx.Err(); err != nil {
			return pp, err
		}
		if err := r.Store.SavePost(site.ID, p); err != nil {
			return pp, err
		}
	}
	return pp, nil
}

type nftAttribute struct {
	TraitType string `json:"trait_type"`
	Value     string `json:"value"`
}

type nftMetadata struct {
	Name         string         `json:"name"`
	Description  string         `json:"description"`
	Image        string         `json:"image"`
	ExternalURL  string         `json:"external_url"`
	MimeType     string         `json:"mimeType"`
	AnimationURL *string        `json:"animation_url,omitempty"`
	Attributes   []nftAttribute `json:"attributes"`
}

// writeNFT mirrors Planet's processNFTMetadata. The CID of nft.json keys the
// onchain tier, so an existing nft.json is only rewritten when the inputs
// changed, and imported ones are adopted as they are.
func (r *Renderer) writeNFT(ctx context.Context, dir string, site *store.Site, p *store.Post, pp PublicPost) error {
	nftPath := filepath.Join(dir, "nft.json")
	cidPath := filepath.Join(dir, "nft.json.cid.txt")
	if _, err := os.Stat(nftPath); err == nil {
		if _, err := os.Stat(cidPath); err == nil {
			return nil // the CID keys the onchain tier; editing a post deletes this file so it is rebuilt
		}
	}
	first := ""
	for _, a := range p.Attachments {
		if _, ok := p.CIDs[a]; ok {
			first = a
			break
		}
	}
	if first == "" {
		for k := range p.CIDs { // Planet takes an arbitrary "first" here
			first = k
			break
		}
	}
	imageCID := p.CIDs[first]
	var animation *string
	if pp.HasVideo {
		if cid, err := r.CIDs.FileCIDv0(ctx, filepath.Join(dir, "_videoThumbnail.png")); err == nil {
			imageCID = cid
		}
		if cid, ok := p.CIDs[*p.VideoFilename]; ok {
			u := "https://ipfs.io/ipfs/" + cid
			animation = &u
		}
	}
	if pp.HasAudio {
		if cid, err := r.CIDs.FileCIDv0(ctx, filepath.Join(dir, "_cover.png")); err == nil {
			imageCID = cid
		}
		if cid, ok := p.CIDs[*p.AudioFilename]; ok {
			u := "https://ipfs.io/ipfs/" + cid
			animation = &u
		}
	}
	attrs := []nftAttribute{
		{"title", p.Title},
		{"title_sha256", sha256hex(p.Title)},
	}
	if p.Content != "" {
		attrs = append(attrs, nftAttribute{"content_sha256", sha256hex(p.Content)})
	}
	attrs = append(attrs, nftAttribute{"created_at", fmt.Sprint(p.Created.Unix())})
	external := BrowserURL(site, p)
	if p.ExternalLink != nil && *p.ExternalLink != "" {
		external = *p.ExternalLink
	}
	description := first
	if p.Summary != nil {
		description = *p.Summary
	}
	nft := nftMetadata{
		Name: p.Title, Description: description, Image: "https://ipfs.io/ipfs/" + imageCID,
		ExternalURL: external, MimeType: mimeOf(first), AnimationURL: animation, Attributes: attrs,
	}
	if err := writeSwiftJSON(nftPath, nft); err != nil {
		return err
	}
	cid, err := r.CIDs.FileCIDv0(ctx, nftPath)
	if err != nil {
		return err
	}
	return os.WriteFile(cidPath, []byte(cid), 0o644)
}

func mimeOf(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	switch ext { // match macOS UTType for the common cases
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".m4a":
		return "audio/mp4"
	case ".mov":
		return "video/quicktime"
	}
	if t := mime.TypeByExtension(ext); t != "" {
		return strings.Split(t, ";")[0]
	}
	return "application/octet-stream"
}

// contextArticle is a PublicPost as the template sees it, with `created`
// expanded so `article.created.timeIntervalSince1970` resolves.
func contextArticle(pp PublicPost) map[string]any {
	m := toMap(pp)
	m["created"] = dateValue(pp.Created.Unix())
	if pp.Modified != nil {
		m["modified"] = dateValue(pp.Modified.Unix())
	}
	return m
}

func merge(base map[string]any, over map[string]any) map[string]any {
	out := make(map[string]any, len(base)+len(over))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range over {
		out[k] = v
	}
	return out
}

func writeSwiftJSON(path string, v any) error {
	b, err := SwiftJSON(v)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

func copyFS(fsys fs.FS, dir, dest string) error {
	sub, err := fs.Sub(fsys, dir)
	if err != nil {
		return err
	}
	return fs.WalkDir(sub, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		target := filepath.Join(dest, filepath.FromSlash(p))
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		b, err := fs.ReadFile(sub, p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, b, 0o644)
	})
}

// copyFile copies src to dst unless dst already has src's size and
// modification time. The copy keeps src's modification time, so the next
// render skips it: big attachments are not copied again on every render.
func copyFile(src, dst string) error {
	si, err := os.Stat(src)
	if err != nil {
		return err
	}
	if di, err := os.Stat(dst); err == nil && di.Size() == si.Size() && di.ModTime().Equal(si.ModTime()) {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Chtimes(dst, si.ModTime(), si.ModTime())
}

// buildStamp stands in for a build time: templates add it to asset URLs to
// bust caches. It hashes what those URLs point at (template assets, avatar,
// favicon, template settings), so two renders of the same site give the same
// bytes on any machine. Six bytes keep it under 2^53 for templates that do
// arithmetic on it.
func buildStamp(tfs fs.FS, pub string) int64 {
	var paths []string
	fs.WalkDir(tfs, "assets", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			paths = append(paths, p)
		}
		return nil
	})
	sort.Strings(paths)
	h := sha256.New()
	for _, p := range paths {
		b, err := fs.ReadFile(tfs, p)
		if err != nil {
			continue
		}
		fmt.Fprintf(h, "%s\x00%d\x00", filepath.ToSlash(p), len(b))
		h.Write(b)
	}
	// Also hash avatar, favicon, and template settings from the public dir
	for _, f := range []string{"avatar.png", "favicon.ico", "templateSettings.json"} {
		p := filepath.Join(pub, f)
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		fmt.Fprintf(h, "%s\x00%d\x00", f, len(b))
		h.Write(b)
	}
	var n int64
	for _, b := range h.Sum(nil)[:6] {
		n = n<<8 | int64(b)
	}
	return n
}

func sha256hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// PublishedBindingKey is private site metadata. Preserve the pin across
// deletion or regeneration of the rendered public directory.
const PublishedBindingKey = "croptopPublishedBinding"

// CheckPublishedBinding protects a local publisher's last accepted
// identity, even when the rendered tree is absent.
func CheckPublishedBinding(site *store.Site, incoming []byte) error {
	raw := site.Raw[PublishedBindingKey]
	if len(raw) == 0 {
		return nil
	}
	var pin []byte
	if err := json.Unmarshal(raw, &pin); err != nil {
		return err
	}
	return siteidentity.CheckBinding(site.IPNS, pin, incoming)
}

// OwnerBinding creates a binding only for sites with no previous pin.
func OwnerBinding(site *store.Site, ks *ipfs.Keystore, previous []byte) ([]byte, error) {
	var binding []byte
	var err error
	if len(site.Raw[PublishedBindingKey]) > 0 || len(previous) > 0 {
		binding, err = ks.StoredBinding(site.ID)
	} else {
		binding, err = ks.Binding(site.ID)
	}
	if err != nil {
		return nil, err
	}
	if err := CheckPublishedBinding(site, binding); err != nil {
		return nil, err
	}
	return binding, siteidentity.CheckBinding(site.IPNS, previous, binding)
}

func renderBinding(dir string, ks *ipfs.Keystore, site *store.Site) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	previous, err := root.ReadFile(siteidentity.BindingPath)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	binding, err := OwnerBinding(site, ks, previous)
	if err != nil {
		return err
	}
	if bytes.Equal(previous, binding) {
		return nil
	}
	if err := root.MkdirAll(filepath.Dir(siteidentity.BindingPath), 0755); err != nil {
		return err
	}
	return root.WriteFile(siteidentity.BindingPath, binding, 0644)
}
