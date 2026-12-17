package ipfs

import (
	"github.com/ipfs/boxo/blockstore"
	leveldb "github.com/ipfs/go-ds-leveldb"
)

// OfflineBlocks opens an isolated UnixFS reader for verified gateway blocks.
// It never starts a network node or reads from the user's blockstore.
func OfflineBlocks(dir string) (*Embedded, func() error, error) {
	ds, err := leveldb.NewDatastore(dir, nil)
	if err != nil {
		return nil, nil, err
	}
	e := &Embedded{bstore: blockstore.NewBlockstore(ds)}
	e.dag = e.localDAG()
	return e, ds.Close, nil
}
