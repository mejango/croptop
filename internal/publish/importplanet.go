package publish

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/mejango/croptop/internal/ipfs"
	"github.com/mejango/croptop/internal/store"
)

// DefaultPlanetContainer is where the Croptop Mac app keeps its data.
func DefaultPlanetContainer() string {
	if runtime.GOOS != "darwin" {
		return ""
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "Containers", "xyz.planetable.Lite", "Data")
}

// ImportPlanet copies sites, published files, and IPNS keys out of a
// Planet/Croptop container. It reads files only, so it works while the Mac
// app is running. Generated files (covers, nft.json) are kept as they are so
// CIDs already used onchain stay valid.
func ImportPlanet(st *store.Store, ks *ipfs.Keystore, container string, force bool, log func(string)) ([]string, error) {
	if log == nil {
		log = func(string) {}
	}
	myDir := filepath.Join(container, "Documents", "Planet", "My")
	pubDir := filepath.Join(container, "Documents", "Planet", "Public")
	keyDir := filepath.Join(container, "Library", "Application Support", "ipfs", "keystore")
	entries, err := os.ReadDir(myDir)
	if err != nil {
		return nil, fmt.Errorf("no Planet library at %s: %w", myDir, err)
	}
	var imported []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		id := e.Name()
		if _, err := os.Stat(filepath.Join(myDir, id, "planet.json")); err != nil {
			continue
		}
		if _, err := os.Stat(st.SiteDir(id)); err == nil && !force {
			n, err := mergeLibraryPosts(st, id, filepath.Join(myDir, id), filepath.Join(pubDir, id))
			if err != nil {
				return imported, fmt.Errorf("merge %s: %w", id, err)
			}
			if n > 0 {
				log(fmt.Sprintf("merged %d new or changed posts into %s", n, id))
				imported = append(imported, id)
			}
			continue
		}
		local, err := st.Site(id)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return imported, err
		}
		sourceKeys := &ipfs.Keystore{Dir: keyDir}
		keyName, err := sourceKeys.Name(id)
		if err != nil && !os.IsNotExist(err) {
			return imported, err
		}
		site, err := importLibrarySite(st, id, filepath.Join(myDir, id), local, keyName)
		if err != nil {
			return imported, err
		}
		if _, err := os.Stat(filepath.Join(pubDir, id)); err == nil {
			os.RemoveAll(st.PublicDir(id))
			if err := os.CopyFS(st.PublicDir(id), os.DirFS(filepath.Join(pubDir, id))); err != nil {
				return imported, fmt.Errorf("copy public %s: %w", id, err)
			}
		}
		posts, err := st.Posts(id)
		if err != nil {
			return imported, err
		}
		for _, p := range posts {
			names := append([]string{}, p.Attachments...)
			names = append(names, "_cover.png", "_videoThumbnail.png")
			for _, name := range names {
				src := filepath.Join(st.PublicDir(id), p.ID, name)
				if _, err := os.Stat(src); err != nil {
					continue
				}
				if err := copyFile(src, filepath.Join(st.PostDir(id, p.ID), name)); err != nil {
					return imported, err
				}
			}
		}
		keyFile := filepath.Join(keyDir, ipfs.KeystoreFilename(id))
		if raw, err := os.ReadFile(keyFile); err == nil {
			if err := ks.ImportRaw(id, raw); err != nil {
				return imported, fmt.Errorf("key for %s: %w", site.Name, err)
			}
			if _, err := ks.EnsureSite(site, st.PublicDir(id)); err != nil {
				return imported, fmt.Errorf("key for %s: %w", site.Name, err)
			}
		} else {
			log(fmt.Sprintf("warning: no IPNS key found for %s (%s); import it later with `croptop key import`", site.Name, id))
		}
		log(fmt.Sprintf("imported %s (%d posts)", site.Name, len(posts)))
		imported = append(imported, id)
	}
	return imported, nil
}

// importLibrarySite applies local consent before the imported metadata is
// visible to a publisher, even if another part of the library fails to copy.
func importLibrarySite(st *store.Store, id, source string, local *store.Site, keyName string) (*store.Site, error) {
	if err := os.MkdirAll(st.Root, 0o755); err != nil {
		return nil, err
	}
	tmp, err := os.MkdirTemp(st.Root, "import-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	staged := &store.Store{Root: tmp}
	if err := os.CopyFS(staged.SiteDir(id), os.DirFS(source)); err != nil {
		return nil, fmt.Errorf("copy %s: %w", id, err)
	}
	site, err := staged.Site(id)
	if err != nil {
		return nil, err
	}
	if site.ID != id || (keyName != "" && keyName != site.IPNS) || (local != nil && local.IPNS != site.IPNS) {
		return nil, fmt.Errorf("Planet identity does not match the key or local site for %s", id)
	}
	delete(site.Raw, store.PublishedBindingKey)
	if local != nil && len(local.Raw[store.PublishedBindingKey]) > 0 {
		site.Raw[store.PublishedBindingKey] = local.Raw[store.PublishedBindingKey]
	}
	if err := restoreStorageChoice(site, local); err != nil {
		return nil, err
	}
	site.IPNSSequence = 0 // the first publish learns the real one from the network
	site.PublishedElsewhere = false
	if err := staged.SaveSite(site); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(st.SiteDir(id)), 0o755); err != nil {
		return nil, err
	}
	if err := os.RemoveAll(st.SiteDir(id)); err != nil {
		return nil, err
	}
	if err := os.Rename(staged.SiteDir(id), st.SiteDir(id)); err != nil {
		return nil, err
	}
	return site, nil
}

func copyFile(src, dst string) error {
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return os.WriteFile(dst, b, 0o644)
}

// mergePosts copies posts the Mac app wrote after our copy of them (or that
// we do not have) into an existing site, with their attachments. Posts only:
// site settings stay as they are here, so the two writers never fight over
// planet.json.
// ponytail: newer-mtime wins per post; no three-way merge, no deletions.
func mergeLibraryPosts(st *store.Store, id, myDir, pubDir string) (int, error) {
	n := 0
	for _, name := range newerLibraryPosts(st, id, myDir) {
		if err := copyFile(filepath.Join(myDir, "Articles", name), filepath.Join(st.ArticlesDir(id), name)); err != nil {
			return n, err
		}
		pid := strings.TrimSuffix(name, ".json")
		if p, err := st.Post(id, pid); err == nil {
			for _, name := range append([]string{"_cover.png", "_videoThumbnail.png"}, p.Attachments...) {
				from := filepath.Join(pubDir, pid, name)
				if _, err := os.Stat(from); err != nil {
					continue
				}
				if err := copyFile(from, filepath.Join(st.PostDir(id, pid), name)); err != nil {
					return n, err
				}
				if err := copyFile(from, filepath.Join(st.PublicDir(id), pid, name)); err != nil {
					return n, err
				}
			}
		}
		n++
	}
	return n, nil
}

// newerLibraryPosts lists the article files in a Planet library that this
// store lacks or that the Mac app wrote after our copy.
func newerLibraryPosts(st *store.Store, id, myDir string) []string {
	entries, err := os.ReadDir(filepath.Join(myDir, "Articles"))
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		si, _ := os.Stat(filepath.Join(myDir, "Articles", e.Name()))
		if di, err := os.Stat(filepath.Join(st.ArticlesDir(id), e.Name())); err == nil && !si.ModTime().After(di.ModTime()) {
			continue
		}
		names = append(names, e.Name())
	}
	return names
}

// Legacy is a site the old Croptop Mac app still holds alongside this node.
// Two apps publishing one IPNS name overwrite each other, so the console
// offers to import and retire it.
type Legacy struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Newer int    `json:"newer"` // posts the old app has that this node lacks or that are newer here
}

// LegacySites lists the sites of this store that the Planet container at
// container also has, unless they were already retired.
func LegacySites(st *store.Store, container string) []Legacy {
	if container == "" {
		return nil
	}
	sites, _ := st.Sites()
	var out []Legacy
	for _, site := range sites {
		myDir := filepath.Join(container, "Documents", "Planet", "My", site.ID)
		if _, err := os.Stat(filepath.Join(myDir, "planet.json")); err != nil {
			continue
		}
		if _, err := os.Stat(retiredMarker(st, site.ID)); err == nil {
			continue
		}
		out = append(out, Legacy{ID: site.ID, Name: site.Name, Newer: len(newerLibraryPosts(st, site.ID, myDir))})
	}
	return out
}

// RetireLegacy merges the old app's newer posts for one site into this store,
// then renames the site's folder in the Planet container so the old app stops
// loading and republishing it. Renaming back undoes it.
func RetireLegacy(st *store.Store, container, id string) (int, error) {
	myDir := filepath.Join(container, "Documents", "Planet", "My", id)
	if _, err := os.Stat(filepath.Join(myDir, "planet.json")); err != nil {
		return 0, fmt.Errorf("the old Croptop app does not have %s", id)
	}
	n, err := mergeLibraryPosts(st, id, myDir, filepath.Join(container, "Documents", "Planet", "Public", id))
	if err != nil {
		return n, err
	}
	if _, err := os.Stat(retiredMarker(st, id)); err == nil {
		return n, fmt.Errorf("%s is already retired", id)
	}
	err = os.Rename(myDir, myDir+".retired")
	if !errors.Is(err, fs.ErrPermission) {
		return n, err
	}
	// macOS 14+ keeps other apps out of a sandbox container, so remember the
	// retirement here. The old app would still load the site if run again.
	if err := os.MkdirAll(filepath.Dir(retiredMarker(st, id)), 0o755); err != nil {
		return n, err
	}
	return n, os.WriteFile(retiredMarker(st, id), nil, 0o644)
}

func retiredMarker(st *store.Store, id string) string {
	return filepath.Join(st.Root, "planet-retired", id)
}

// RetireAll retires every site the old app holds that this store also has,
// then remembers that the old app is dealt with. Reading the container is
// what makes macOS ask about other apps' data, so only a user's click calls it.
func RetireAll(st *store.Store, container string) (sites []string, merged int, err error) {
	for _, l := range LegacySites(st, container) {
		n, err := RetireLegacy(st, container, l.ID)
		if err != nil {
			return sites, merged, fmt.Errorf("%s: %w", l.Name, err)
		}
		sites, merged = append(sites, l.ID), merged+n
	}
	if err := os.MkdirAll(filepath.Dir(appRetiredMarker(st)), 0o755); err != nil {
		return sites, merged, err
	}
	return sites, merged, os.WriteFile(appRetiredMarker(st), nil, 0o644)
}

// AppRetired reports whether RetireAll has run here. ponytail: sites made in
// the old app afterwards are not noticed; import-planet still covers them.
func AppRetired(st *store.Store) bool {
	_, err := os.Stat(appRetiredMarker(st))
	return err == nil
}

func appRetiredMarker(st *store.Store) string {
	return filepath.Join(st.Root, "planet-retired", ".app")
}
