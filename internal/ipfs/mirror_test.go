package ipfs

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ipfs/boxo/ipld/merkledag"
)

func mirrorTestNode(t *testing.T) *Embedded {
	t.Helper()
	e := NewEmbedded(t.TempDir())
	e.Offline = true
	if err := e.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { e.Stop() })
	return e
}

func TestMirrorRepairsMissingFileChunkAndRejectsTamper(t *testing.T) {
	ctx := context.Background()
	source, dest := mirrorTestNode(t), mirrorTestNode(t)
	payload := bytes.Repeat([]byte("a real movie frame"), 45000)
	dir := writeTree(t, map[string]string{"video.mp4": string(payload)})
	if err := os.Mkdir(filepath.Join(dir, "empty"), 0755); err != nil {
		t.Fatal(err)
	}
	root, err := source.AddDir(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	folders, err := source.DirBlocks(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	fc, err := source.FileCID(ctx, filepath.Join(dir, "video.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	header, err := source.Block(ctx, fc)
	if err != nil {
		t.Fatal(err)
	}
	if err := dest.PutBlock(ctx, fc, header); err != nil {
		t.Fatal(err)
	}
	nd, err := merkledag.DecodeProtobuf(header)
	if err != nil {
		t.Fatal(err)
	}
	// Seed all but one distinct chunk. A visible file root is insufficient.
	last := nd.Links()[len(nd.Links())-1].Cid
	for _, link := range nd.Links() {
		if link.Cid.Equals(last) {
			continue
		}
		data, err := source.Block(ctx, link.Cid.String())
		if err != nil {
			t.Fatal(err)
		}
		if err := dest.PutBlock(ctx, link.Cid.String(), data); err != nil {
			t.Fatal(err)
		}
	}
	body := bytes.Clone(payload)
	body[len(body)-1] ^= 1
	temp := t.TempDir()
	folderRequests, payloadRequests := 0, 0
	attempt := func() error {
		return dest.MirrorFiles(ctx, root, []string{"video.mp4"}, temp, func(ctx context.Context, c string) ([]byte, error) {
			folderRequests++
			b, ok := folders[c]
			if !ok {
				return nil, fmt.Errorf("unexpected directory %s", c)
			}
			return b, nil
		}, func(ctx context.Context, path string) (io.ReadCloser, error) {
			payloadRequests++
			if path != "video.mp4" {
				return nil, fmt.Errorf("unexpected path %s", path)
			}
			return io.NopCloser(bytes.NewReader(body)), nil
		})
	}
	if err := attempt(); err == nil {
		t.Fatal("accepted tampered video")
	}
	if ok, err := dest.HasLocalTree(ctx, root); err != nil || ok {
		t.Fatalf("incomplete tree: %v, %v", ok, err)
	}
	if entries, _ := os.ReadDir(temp); len(entries) != 0 {
		t.Fatalf("left provisional files: %v", entries)
	}
	// A response can start with the entire correct payload and then continue
	// indefinitely. Stop at the signed cumulative link size plus one byte.
	rootNode, err := merkledag.DecodeProtobuf(folders[root])
	if err != nil {
		t.Fatal(err)
	}
	videoLink, err := rootNode.GetNodeLink("video.mp4")
	if err != nil {
		t.Fatal(err)
	}
	oversized := bytes.NewReader(bytes.Repeat(payload, 2))
	if err := dest.importMirrorFile(ctx, temp, videoLink, oversized); err == nil {
		t.Fatal("accepted oversized response")
	}
	read := oversized.Size() - int64(oversized.Len())
	if read != int64(videoLink.Size)+1 {
		t.Fatalf("read %d bytes, authenticated bound %d", read, videoLink.Size)
	}
	body = payload
	if err := attempt(); err != nil {
		t.Fatal(err)
	}
	if err := attempt(); err != nil {
		t.Fatal(err)
	}
	if folderRequests != len(folders) || payloadRequests != 2 {
		t.Fatalf("folder requests %d/%d, payload requests %d", folderRequests, len(folders), payloadRequests)
	}
	if ok, err := dest.HasLocalTree(ctx, root); err != nil || !ok {
		t.Fatalf("complete tree: %v, %v", ok, err)
	}
}

func TestMirrorTransfersShardsAndDeduplicatesIdenticalFiles(t *testing.T) {
	ctx := context.Background()
	source, dest := mirrorTestNode(t), mirrorTestNode(t)
	files := map[string]string{}
	var paths []string
	for i := 0; i < 1400; i++ {
		path := fmt.Sprintf("image-%04d-%s", i, strings.Repeat("n", 165))
		files[path] = "image"
		paths = append(paths, path)
	}
	dir := writeTree(t, files)
	root, err := source.AddDir(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	got, err := MirrorDirectoryCID(ctx, dir)
	if err != nil || got != root {
		t.Fatalf("legacy staging hash %q, expected %q: %v", got, root, err)
	}
	blocks, err := source.DirBlocks(ctx, root)
	if err != nil || len(blocks) < 2 {
		t.Fatalf("fixture needs directory shards: %d, %v", len(blocks), err)
	}
	folderRequests, payloadRequests := 0, 0
	err = dest.MirrorFiles(ctx, root, paths, t.TempDir(), func(ctx context.Context, c string) ([]byte, error) {
		folderRequests++
		b, ok := blocks[c]
		if !ok {
			return nil, fmt.Errorf("unknown directory %s", c)
		}
		return b, nil
	}, func(context.Context, string) (io.ReadCloser, error) {
		payloadRequests++
		return io.NopCloser(strings.NewReader("image")), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if folderRequests != len(blocks) || payloadRequests != 1 {
		t.Fatalf("shards %d/%d, file requests %d", folderRequests, len(blocks), payloadRequests)
	}
}
