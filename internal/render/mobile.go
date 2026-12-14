package render

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"

	"github.com/mejango/croptop/internal/store"
)

const MobileDescriptorKey = "croptopMobile"

// MobileDescriptor binds keyless rendering to the template whose assets and
// existing pages the published tree carries. It is covered by the site's CID.
type MobileDescriptor struct {
	Version        int    `json:"version"`
	TemplateDigest string `json:"templateDigest"`
}

// MobileTemplateDigest includes exactly the source consumed by the renderer.
// WalkDir has lexical order, and lengths disambiguate both names and contents.
func MobileTemplateDigest(fsys fs.FS) (string, error) {
	if fsys == nil {
		return "", errors.New("template is unavailable")
	}
	h := sha256.New()
	foundMeta := false
	err := fs.WalkDir(fsys, ".", func(name string, ent fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if ent.IsDir() {
			if name != "." && name != "templates" && name != "assets" && !strings.HasPrefix(name, "templates/") && !strings.HasPrefix(name, "assets/") {
				return fs.SkipDir
			}
			return nil
		}
		if name != "template.json" && !strings.HasPrefix(name, "templates/") && !strings.HasPrefix(name, "assets/") {
			return nil
		}
		if !ent.Type().IsRegular() {
			return fmt.Errorf("template source is not a regular file: %s", name)
		}
		f, err := fsys.Open(name)
		if err != nil {
			return err
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("template source is not a regular file: %s", name)
		}
		fmt.Fprintf(h, "%d:%s:%d:", len(name), name, info.Size())
		if _, err = io.Copy(h, f); err != nil {
			return err
		}
		foundMeta = foundMeta || name == "template.json"
		return nil
	})
	if err != nil {
		return "", err
	}
	if !foundMeta {
		return "", errors.New("template.json is missing")
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// MobileTemplates holds only operator-supplied templates. The same lookup
// selects the rendering source and checks eligibility against the signed site.
type MobileTemplates map[string]fs.FS

func NewMobileTemplates(sources ...fs.FS) (MobileTemplates, error) {
	available := make(MobileTemplates, len(sources))
	for _, source := range sources {
		digest, err := MobileTemplateDigest(source)
		if err != nil {
			return nil, err
		}
		available[digest] = source
	}
	return available, nil
}

func (available MobileTemplates) For(site *store.Site) (fs.FS, error) {
	var descriptor MobileDescriptor
	if site == nil || json.Unmarshal(site.Raw[MobileDescriptorKey], &descriptor) != nil || descriptor.Version != 1 {
		return nil, errors.New("connect this site from an updated Croptop publisher and publish it once to enable phone posting")
	}
	source := available[descriptor.TemplateDigest]
	if len(descriptor.TemplateDigest) != sha256.Size*2 || source == nil {
		return nil, errors.New("this site's template differs from the phone publisher; update and publish the supported Croptop template before connecting")
	}
	return source, nil
}
