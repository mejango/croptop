package shop

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"github.com/adraffy/go-ens-normalize/ensip15"
	"golang.org/x/crypto/sha3"
)

// ENS DAO proxy. resolve(bytes,bytes) handles direct and wildcard records in
// one eth_call at one block. https://docs.ens.domains/resolvers/universal/
const universalResolver = "0xeeeeeeee14d718c2b47d9923deab1335e144eeee"

type ENSRecord struct {
	Contenthash []byte
	Resolver    string
	node        string
}

// SetContenthash returns calldata only. No wallet or transaction submission.
func (r ENSRecord) SetContenthash(value []byte) string {
	return abiCall("setContenthash(bytes32,bytes)", r.node, abiN(64), abiBytes(value))
}

func abiBytes(b []byte) string {
	return abiN(uint64(len(b))) + hex.EncodeToString(b) + strings.Repeat("00", (-len(b))&31)
}

func ensName(name string) ([]byte, string, error) {
	if len(name) > 1024 {
		return nil, "", errors.New("ENS name too long")
	}
	name, err := ensip15.Shared().Normalize(strings.TrimSuffix(name, "."))
	if err != nil || !strings.HasSuffix(name, ".eth") {
		return nil, "", errors.New("invalid .eth name")
	}
	labels := strings.Split(name, ".")
	var dns []byte
	for _, label := range labels {
		if len(label) == 0 || len(label) > 255 {
			return nil, "", errors.New("invalid ENS label length")
		}
		dns = append(dns, byte(len(label)))
		dns = append(dns, label...)
	}
	node := make([]byte, 32)
	h := sha3.NewLegacyKeccak256()
	for i := len(labels) - 1; i >= 0; i-- {
		h.Reset()
		h.Write([]byte(labels[i]))
		hash := h.Sum(nil)
		h.Reset()
		h.Write(node)
		h.Write(hash)
		node = h.Sum(node[:0])
	}
	return append(dns, 0), hex.EncodeToString(node), nil
}

// ResolveENS reads the mainnet contenthash using the same RPC trust boundary
// as shop receipts. CCIP-Read reverts fail closed; never follow arbitrary URLs.
func ResolveENS(ctx context.Context, rpc RPC, name string) (ENSRecord, error) {
	dns, node, err := ensName(name)
	if err != nil {
		return ENSRecord{}, err
	}
	query, err := hex.DecodeString(abiCall("contenthash(bytes32)", node)[2:])
	if err != nil {
		return ENSRecord{}, err
	}
	first := abiBytes(dns)
	data := abiCall("resolve(bytes,bytes)", abiN(64), abiN(64+uint64(len(first)/2)), first, abiBytes(query))
	w, err := rpcWords(ctx, rpc, 1, universalResolver, data, "latest")
	if err != nil {
		return ENSRecord{}, fmt.Errorf("ENS contenthash via Ethereum: %w", err)
	}
	// (bytes,address), where the bytes are themselves ABI-encoded bytes.
	bad := errors.New("invalid or missing on-chain ENS contenthash")
	if len(w) < 6 || len(w) > 37 || w[0] != abiN(64) || w[2] != abiN(uint64(len(w)-3)*32) || w[3] != abiN(32) {
		return ENSRecord{}, bad
	}
	addr, ok := wordAddress(w[1])
	size, err := checkedUint(w[4], 16)
	if err != nil || !ok || size == 0 || (size+31)/32 != uint64(len(w)-5) {
		return ENSRecord{}, bad
	}
	raw, err := hex.DecodeString(strings.Join(w[5:], ""))
	if err != nil || strings.Trim(string(raw[size:]), "\x00") != "" {
		return ENSRecord{}, bad
	}
	return ENSRecord{Contenthash: raw[:size], Resolver: addr, node: node}, nil
}
