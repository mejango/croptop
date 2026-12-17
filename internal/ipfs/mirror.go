package ipfs

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/ipfs/boxo/ipld/merkledag"
	uio "github.com/ipfs/boxo/ipld/unixfs/io"
	"github.com/ipfs/go-cid"
	ipld "github.com/ipfs/go-ipld-format"
	"golang.org/x/sync/errgroup"
)

// HasLocalTree checks every block reachable from root using local storage only.
// File leaves were verified when imported; testing their presence avoids reading
// the entire site's media again on each publish.
func (e *Embedded) HasLocalTree(ctx context.Context, root string) (bool, error) {
	id, err := cid.Decode(root)
	if err != nil {
		return false, err
	}
	if e.bstore == nil {
		return false, fmt.Errorf("node not started")
	}
	return e.hasLocalTree(ctx, e.localDAG(), id, make(map[cid.Cid]bool))
}

func (e *Embedded) hasLocalTree(ctx context.Context, dag ipld.DAGService, id cid.Cid, seen map[cid.Cid]bool) (bool, error) {
	if seen[id] {
		return true, nil
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	switch id.Type() {
	case cid.Raw:
		ok, err := e.bstore.Has(ctx, id)
		if !ok || err != nil {
			return false, err
		}
	case cid.DagProtobuf:
		n, err := dag.Get(ctx, id)
		if ipld.IsNotFound(err) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		for _, link := range n.Links() {
			ok, err := e.hasLocalTree(ctx, dag, link.Cid, seen)
			if !ok || err != nil {
				return false, err
			}
		}
	default:
		return false, fmt.Errorf("unsupported site block codec %d", id.Type())
	}
	seen[id] = true
	return true, nil
}

// FetchMirrorTree fills the blockstore from IPFS when historical publications
// lack directory metadata. Do not expand a second copy of the site onto disk.
func (e *Embedded) FetchMirrorTree(ctx context.Context, root string) error {
	id, err := cid.Decode(root)
	if err != nil {
		return err
	}
	session := merkledag.NewSession(ctx, e.dag)
	return merkledag.Walk(ctx, func(ctx context.Context, c cid.Cid) ([]*ipld.Link, error) {
		if c.Type() == cid.Raw {
			present, err := e.bstore.Has(ctx, c)
			if err != nil || present {
				return nil, err
			}
		}
		node, err := session.Get(ctx, c)
		if err != nil {
			return nil, err
		}
		return node.Links(), nil
	}, id, cid.NewSet().Visit)
}

// mirrorDirectories supplies just the missing directory and HAMT shard blocks
// while enumerating a signed root. All fetched bytes are verified before use.
type mirrorDirectories struct {
	ipld.DAGService
	engine *Embedded
	fetch  func(context.Context, string) ([]byte, error)
}

func (d mirrorDirectories) Get(ctx context.Context, id cid.Cid) (ipld.Node, error) {
	n, err := d.DAGService.Get(ctx, id)
	if !ipld.IsNotFound(err) {
		return n, err
	}
	b, err := d.fetch(ctx, id.String())
	if err != nil {
		return nil, err
	}
	if err := d.engine.PutBlock(ctx, id.String(), b); err != nil {
		return nil, err
	}
	return d.DAGService.Get(ctx, id)
}

// MirrorFiles fills missing file DAGs under a signed root. The file list is
// only a hint about which links are files. The root controls paths and CIDs.
// Directories absent from the list (including empty directories) are retained.
func (e *Embedded) MirrorFiles(ctx context.Context, root string, paths []string, tempDir string,
	fetchDirectory func(context.Context, string) ([]byte, error),
	fetchFile func(context.Context, string) (io.ReadCloser, error)) error {
	id, err := cid.Decode(root)
	if err != nil {
		return err
	}
	if e.bstore == nil {
		return fmt.Errorf("node not started")
	}
	local := e.localDAG()
	dirs := mirrorDirectories{local, e, fetchDirectory}
	files := make(map[string]bool, len(paths))
	for _, p := range paths {
		files[p] = true
	}
	seen := make(map[cid.Cid]bool)
	type file struct {
		path string
		link *ipld.Link
	}
	var missing []file
	queued := make(map[cid.Cid]bool)
	visitedDirectories := make(map[cid.Cid]bool)
	var walk func(string, cid.Cid) error
	walk = func(path string, dir cid.Cid) error {
		if visitedDirectories[dir] {
			return nil
		}
		visitedDirectories[dir] = true
		node, err := dirs.Get(ctx, dir)
		if err != nil {
			return err
		}
		d, err := uio.NewDirectoryFromNode(dirs, node)
		if err != nil {
			return err
		}
		// ForEachLink also resolves any absent intermediate HAMT shards via dirs.Get.
		return d.ForEachLink(ctx, func(l *ipld.Link) error {
			if !fs.ValidPath(l.Name) || l.Name == "." || strings.ContainsAny(l.Name, "/\\\x00") {
				return fmt.Errorf("invalid site link %q", l.Name)
			}
			child := joinRel(path, l.Name)
			if !files[child] {
				return walk(child, l.Cid)
			}
			if queued[l.Cid] {
				return nil
			}
			ok, err := e.hasLocalTree(ctx, local, l.Cid, seen)
			if err != nil {
				return err
			}
			if !ok {
				queued[l.Cid] = true
				missing = append(missing, file{child, l})
			}
			return nil
		})
	}
	if err := walk("", id); err != nil {
		return err
	}
	group, work := errgroup.WithContext(ctx)
	group.SetLimit(4)
	for _, f := range missing {
		if work.Err() != nil {
			break
		}
		group.Go(func() error {
			if err := work.Err(); err != nil {
				return err
			}
			body, err := fetchFile(work, f.path)
			if err != nil {
				return err
			}
			defer body.Close()
			if err := e.importMirrorFile(work, tempDir, f.link, body); err != nil {
				return fmt.Errorf("%s: %w", f.path, err)
			}
			return nil
		})
	}
	if err := group.Wait(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// Every download was verified. The final check also detects an incomplete
	// starting blockstore and any data removed while the job ran.
	ok, err := e.HasLocalTree(ctx, root)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("mirror lacks blocks of %s", root)
	}
	return nil
}

// MirrorDirectoryCID hashes a legacy mirror's provisional files before any
// enter the blockstore. Only directory links and HAMT shards live in memory.
func MirrorDirectoryCID(ctx context.Context, dir string) (string, error) {
	t := &tree{kids: make(map[string]*tree)}
	hashes := hashOnlyDAG()
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		nd, err := addFile(ctx, hashes, path, true, v1Builder)
		if err != nil {
			return err
		}
		size, err := nd.Size()
		if err != nil {
			return err
		}
		return t.put(filepath.ToSlash(rel), &tree{node: linkOnly{nd.Cid(), size}})
	})
	if err != nil {
		return "", err
	}
	nd, err := t.build(ctx, memoryDAG())
	if err != nil {
		return "", err
	}
	return nd.Cid().String(), nil
}

func (e *Embedded) importMirrorFile(ctx context.Context, dir string, link *ipld.Link, body io.Reader) error {
	if link.Size >= math.MaxInt64 {
		return fmt.Errorf("invalid file link size")
	}
	f, err := os.CreateTemp(dir, "mirror-file-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	// A UnixFS link's cumulative size includes block framing, so it is a
	// signed upper bound on the full response. Stage before adding anything
	// to permanent storage so a bad source cannot fill it on retries.
	limited := &io.LimitedReader{R: body, N: int64(link.Size) + 1}
	node, err := addReader(hashOnlyDAG(), io.TeeReader(limited, f), true, v1Builder)
	if err != nil {
		return err
	}
	if limited.N == 0 || !node.Cid().Equals(link.Cid) {
		return fmt.Errorf("file does not match %s", link.Cid)
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	_, err = addReader(e.localDAG(), f, true, v1Builder)
	return err
}
