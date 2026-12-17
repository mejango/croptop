package ipfs

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ipfs/go-cid"
	"github.com/mejango/croptop/internal/shop"
)

const fooNode = "de9b09fd7c5f901e23a3f19fecc54828e9c848539801e86591bd9801b019f84f"

func ensReply(data []byte) string {
	padded := (len(data) + 31) / 32 * 32
	return fmt.Sprintf("0x%064x%064x%064x%064x%064x%x", 64, 123, 64+padded, 32, len(data), append(data, make([]byte, padded-len(data))...))
}

func ensRPC(t *testing.T, reply string) shop.RPC {
	t.Helper()
	return func(ctx context.Context, chain int, method string, params any, out any) error {
		args := params.([]any)
		call := args[0].(map[string]string)
		data := call["data"]
		if chain != 1 || method != "eth_call" || args[1] != "latest" || call["to"] != "0xeeeeeeee14d718c2b47d9923deab1335e144eeee" ||
			!strings.HasPrefix(data, "0x9061b923") || !strings.Contains(data, "03666f6f0365746800") || !strings.Contains(data, "bc1c58d1"+fooNode) {
			t.Fatalf("unexpected RPC %d %s %v", chain, method, params)
		}
		if reply == "" {
			return context.DeadlineExceeded
		}
		*out.(*string) = reply
		return nil
	}
}

func TestENSAuthority(t *testing.T) {
	ctx := t.Context()
	raw, _ := hex.DecodeString("e3010170122029f2d17be6139079dc48696d1f582a8530eb9805b561eda517e22a892c7e3f1f")
	c, err := cid.Cast(raw[2:])
	if err != nil {
		t.Fatal(err)
	}
	reply := ensReply(raw)
	got, handled, err := ensPath(ctx, ensRPC(t, reply), "/ipns/Foo.ETH./index.html")
	if err != nil || !handled || got != "/ipfs/"+c.String()+"/index.html" {
		t.Fatalf("%q %t %v", got, handled, err)
	}
	for _, bad := range []string{"", "0x", reply[:66], reply[:len(reply)-1] + "1", ensReply(nil), ensReply([]byte{0xe3, 1}), ensReply(append([]byte{0xe5, 1}, raw[2:]...)), ensReply(append([]byte{0xff, 1}, raw[2:]...))} {
		if got, handled, err := ensPath(ctx, ensRPC(t, bad), "/ipns/foo.eth"); err == nil || !handled || got != "" {
			t.Fatalf("bad RPC response allowed fallback %q %t %v", got, handled, err)
		}
	}
	if _, handled, err := ensPath(ctx, nil, "/ipns/foo.example"); handled || err != nil {
		t.Fatal("non-ENS name intercepted")
	}
	if _, handled, err := ensPath(ctx, nil, "/ipns/foo..eth"); !handled || err == nil {
		t.Fatal("invalid name allowed fallback")
	}
}

func TestENSUpdate(t *testing.T) {
	name := func(b byte) (string, []byte) {
		id := ipnsName(ed25519.PublicKey(bytes.Repeat([]byte{b}, 32)))
		c, err := cid.Decode(id)
		if err != nil {
			t.Fatal(err)
		}
		return id, append([]byte{0xe5, 1}, c.Bytes()...)
	}
	from, old := name(1)
	to, next := name(2)
	rpc := ensRPC(t, ensReply(old))
	tx, err := prepareENSUpdate(t.Context(), rpc, "foo.eth", from, to)
	if err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("0x304e6ade%s%064x%064x%x", fooNode, 64, len(next), append(next, make([]byte, 64-len(next))...))
	if tx.ChainID != 1 || tx.To != fmt.Sprintf("0x%040x", 123) || tx.Value != "0x0" || tx.Data != want {
		t.Fatalf("wrong transaction %+v", tx)
	}
	for _, pair := range [][2]string{{from, from}, {to, from}, {from, "other.eth"}} {
		if tx, err := prepareENSUpdate(t.Context(), rpc, "foo.eth", pair[0], pair[1]); err == nil || tx != nil {
			t.Fatal("unsafe move accepted")
		}
	}
}

func TestENSEngines(t *testing.T) {
	raw, _ := hex.DecodeString("e3010170122029f2d17be6139079dc48696d1f582a8530eb9805b561eda517e22a892c7e3f1f")
	c, err := cid.Cast(raw[2:])
	if err != nil {
		t.Fatal(err)
	}
	rpc := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"id":1,"result":%q}`, ensReply(raw))
	}))
	defer rpc.Close()
	original := shop.Networks[0].RPC
	shop.Networks[0].RPC = rpc.URL
	defer func() { shop.Networks[0].RPC = original }()
	for _, engine := range []Engine{&Node{}, &Embedded{}} {
		got, err := engine.Resolve(t.Context(), "/ipns/k51foo.ETH")
		if err != nil || got != "/ipfs/"+c.String() {
			t.Fatalf("%T: %q %v", engine, got, err)
		}
	}
	rpc.Close()
	for _, engine := range []Engine{&Node{}, &Embedded{}} {
		if got, err := engine.Resolve(t.Context(), "/ipns/k51foo.ETH"); err == nil || got != "" || !strings.Contains(err.Error(), "ENS contenthash via Ethereum") {
			t.Fatalf("%T fallback: %q %v", engine, got, err)
		}
	}
}
