package ipfs

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"strings"

	"github.com/ipfs/boxo/ipns"
	"github.com/ipfs/go-cid"
	"github.com/mejango/croptop/internal/shop"
	mc "github.com/multiformats/go-multicodec"
)

// Resolve the first name component before delegating any non-ENS path to
// Kubo. In particular, /ipns/name.eth/subpath must not bypass the RPC.
func ensPath(ctx context.Context, rpc shop.RPC, p string) (string, bool, error) {
	name, rest, sub := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(p, "/ipns/"), "ipns/"), "/")
	if !strings.HasSuffix(strings.ToLower(strings.TrimRight(name, ".")), ".eth") {
		return "", false, nil
	}
	rec, err := shop.ResolveENS(ctx, rpc, name)
	if err != nil {
		return "", true, err
	}
	path, err := ensTarget(rec.Contenthash)
	if err == nil && sub {
		path += "/" + rest
	}
	return path, true, err
}

func ensTarget(value []byte) (string, error) {
	code, n := binary.Uvarint(value)
	if n <= 0 || !bytes.Equal(binary.AppendUvarint(nil, code), value[:n]) {
		return "", errors.New("invalid ENS contenthash codec")
	}
	c, err := cid.Cast(value[n:])
	if err != nil || c.Version() != 1 {
		return "", errors.New("invalid ENS contenthash CID")
	}
	switch mc.Code(code) {
	case mc.Ipfs:
		return "/ipfs/" + c.String(), nil
	case mc.Ipns:
		name, err := ipns.NameFromCid(c)
		if err != nil {
			return "", err
		}
		return "/ipns/" + name.String(), nil
	}
	return "", errors.New("ENS contenthash is neither IPFS nor IPNS")
}

type ENSUpdate struct {
	ChainID int    `json:"chainId"`
	To      string `json:"to"`
	Data    string `json:"data"`
	Value   string `json:"value"`
}

// PrepareENSUpdate returns an unsigned request for the user's wallet to review.
// Never redirect a name that has since moved elsewhere.
func PrepareENSUpdate(ctx context.Context, name, from, to string) (*ENSUpdate, error) {
	return prepareENSUpdate(ctx, shop.Call, name, from, to)
}

func prepareENSUpdate(ctx context.Context, rpc shop.RPC, name, from, to string) (*ENSUpdate, error) {
	next, err := ipns.NameFromString(to)
	if err != nil || next.String() != to || from == to {
		return nil, errors.New("invalid ENS move destination")
	}
	rec, err := shop.ResolveENS(ctx, rpc, name)
	if err != nil {
		return nil, err
	}
	current, err := ensTarget(rec.Contenthash)
	if err != nil || current != "/ipns/"+from {
		return nil, errors.New("ENS record does not point to the original site")
	}
	value := append(binary.AppendUvarint(nil, uint64(mc.Ipns)), next.Cid().Bytes()...)
	return &ENSUpdate{ChainID: 1, To: rec.Resolver, Data: rec.SetContenthash(value), Value: "0x0"}, nil
}
