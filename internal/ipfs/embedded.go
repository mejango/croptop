package ipfs

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ipfs/boxo/bitswap"
	bsnet "github.com/ipfs/boxo/bitswap/network/bsnet"
	"github.com/ipfs/boxo/blockservice"
	"github.com/ipfs/boxo/blockstore"
	"github.com/ipfs/boxo/ipld/merkledag"
	"github.com/ipfs/boxo/ipns"
	"github.com/ipfs/go-cid"
	"github.com/ipfs/go-datastore"
	"github.com/ipfs/go-datastore/mount"
	dssync "github.com/ipfs/go-datastore/sync"
	flatfs "github.com/ipfs/go-ds-flatfs"
	leveldb "github.com/ipfs/go-ds-leveldb"
	ipld "github.com/ipfs/go-ipld-format"
	"github.com/libp2p/go-libp2p"
	dht "github.com/libp2p/go-libp2p-kad-dht"
	pubsub "github.com/libp2p/go-libp2p-pubsub"
	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/peer"
	drouting "github.com/libp2p/go-libp2p/p2p/discovery/routing"
	"github.com/libp2p/go-libp2p/p2p/host/autorelay"
	"github.com/libp2p/go-libp2p/p2p/net/connmgr"
	"github.com/multiformats/go-multiaddr"
	ma "github.com/multiformats/go-multiaddr"
)

const EmbeddedVersion = "boxo v0.42.2"

// Embedded is an IPFS node inside the croptop process, built on boxo.
// Blocks live in flatfs under <data>/node/blocks, DHT and provider state
// in leveldb under <data>/node/datastore. Site keys stay in the shared
// keystore under <data>/ipfs/keystore so both engines see them.
type Embedded struct {
	DataDir string
	Log     func(string)
	// Offline skips bootstrap and peering and listens on loopback only (tests).
	Offline bool
	// Private implies Offline and disables every network listener and local
	// peer discovery. Use it for unpublished staging blocks; loopback-only
	// listeners could otherwise be discovered by a public node on this host.
	Private bool
	// Announce lists public multiaddrs to advertise instead of guessing, for a
	// node behind a fixed port mapping or a TCP proxy (Railway, Fly): e.g.
	// /dns4/host.proxy.rlwy.net/tcp/12345. A node that announces is treated as
	// publicly reachable and serves the DHT.
	Announce []string
	// Hosting disables IPNS pubsub and limits repeated tree announcements on
	// always-on gateway nodes. Desktop publishers keep both behaviors.
	Hosting bool
	// RoutingPuts are Delegated Routing endpoints (…/routing/v1/ipns/) each
	// published record is also sent to, in the background. Empty for a host:
	// it is the endpoint.
	RoutingPuts []string
	// PeersURL lists a host's peers to dial at start (crop.top's node); empty to skip.
	PeersURL string

	mu      sync.Mutex
	running bool
	lastErr string
	cancel  context.CancelFunc

	host   host.Host
	dht    *dht.IpfsDHT
	ps     *pubsub.PubSub
	topics map[string]*pubsub.Topic
	// records: the last IPNS record signed per site key, for pushing to hosts
	records map[string][]byte
	ds      datastore.Batching
	blocks  datastore.Batching
	mds     datastore.Batching
	bstore  blockstore.Blockstore
	bswap   *bitswap.Bitswap
	bserv   blockservice.BlockService
	dag     ipld.DAGService
	port    int
	trees   map[cid.Cid]time.Time
}

func NewEmbedded(dataDir string) *Embedded {
	return &Embedded{DataDir: dataDir, Log: func(string) {}}
}

func (e *Embedded) nodeDir() string { return filepath.Join(e.DataDir, "node") }
func (e *Embedded) Keystore() *Keystore {
	return &Keystore{Dir: filepath.Join(e.DataDir, "ipfs", "keystore")}
}

func (e *Embedded) identity() (crypto.PrivKey, error) {
	path := filepath.Join(e.nodeDir(), "identity.key")
	if b, err := os.ReadFile(path); err == nil {
		return crypto.UnmarshalPrivateKey(b)
	}
	priv, _, err := crypto.GenerateEd25519Key(nil)
	if err != nil {
		return nil, err
	}
	b, err := crypto.MarshalPrivateKey(priv)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(e.nodeDir(), 0o700); err != nil {
		return nil, err
	}
	return priv, os.WriteFile(path, b, 0o600)
}

func (e *Embedded) Start(ctx context.Context) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.running {
		return nil
	}
	if e.Private {
		e.Offline = true
	}
	if err := os.MkdirAll(e.nodeDir(), 0o755); err != nil {
		return err
	}
	priv, err := e.identity()
	if err != nil {
		return fmt.Errorf("node identity: %w", err)
	}
	lds, err := leveldb.NewDatastore(filepath.Join(e.nodeDir(), "datastore"), nil)
	if err != nil {
		return fmt.Errorf("datastore: %w", err)
	}
	shard, _ := flatfs.ParseShardFunc("/repo/flatfs/shard/v1/next-to-last/2")
	fds, err := flatfs.CreateOrOpen(filepath.Join(e.nodeDir(), "blocks"), shard, false)
	if err != nil {
		lds.Close()
		return fmt.Errorf("blocks: %w", err)
	}
	// kubo's layout: /blocks on flatfs, everything else in leveldb
	mds := mount.New([]mount.Mount{
		{Prefix: datastore.NewKey("/blocks"), Datastore: fds},
		{Prefix: datastore.NewKey("/"), Datastore: lds},
	})
	e.ds, e.blocks = lds, fds
	e.mds = dssync.MutexWrap(mds)
	e.bstore = blockstore.NewBlockstore(e.mds)

	if !e.Private {
		if e.port, err = freePort(swarmPortLow, swarmPortHigh); err != nil {
			return err
		}
	}
	listen := []string{
		fmt.Sprintf("/ip4/0.0.0.0/tcp/%d", e.port), fmt.Sprintf("/ip6/::/tcp/%d", e.port),
		fmt.Sprintf("/ip4/0.0.0.0/udp/%d/quic-v1", e.port), fmt.Sprintf("/ip6/::/udp/%d/quic-v1", e.port),
	}
	if e.Offline {
		listen = []string{fmt.Sprintf("/ip4/127.0.0.1/tcp/%d", e.port)}
	}
	cm, err := connmgr.NewConnManager(32, 96, connmgr.WithGracePeriod(20*time.Second)) // kubo defaults: enough peers for gateways and pubsub, fewer than a server
	if err != nil {
		return err
	}
	opts := []libp2p.Option{
		libp2p.Identity(priv),
		libp2p.ConnectionManager(cm),
	}
	if e.Private {
		opts = append(opts, libp2p.NoListenAddrs, libp2p.DisableRelay())
	} else {
		opts = append(opts, libp2p.ListenAddrStrings(listen...))
	}
	if len(e.Announce) > 0 && !e.Private {
		var announce []ma.Multiaddr
		for _, a := range e.Announce {
			m, err := ma.NewMultiaddr(strings.TrimSpace(a))
			if err != nil {
				return fmt.Errorf("announce %q: %w", a, err)
			}
			announce = append(announce, m)
		}
		// advertise only the public addresses; private ones would just fail for peers
		opts = append(opts, libp2p.AddrsFactory(func([]ma.Multiaddr) []ma.Multiaddr { return announce }), libp2p.ForceReachabilityPublic())
	}
	if !e.Offline {
		opts = append(opts, libp2p.NATPortMap(), libp2p.EnableHolePunching(),
			libp2p.EnableAutoRelayWithPeerSource(e.relaySource, autorelay.WithMinInterval(30*time.Second)))
	}
	h, err := libp2p.New(opts...)
	if err != nil {
		return fmt.Errorf("libp2p: %w", err)
	}
	e.host = h

	// Client mode unless we announce public addresses: in auto mode a reachable
	// laptop becomes a DHT server and answers lookups for the whole network.
	// Publishing, providing and resolving all work as a client.
	dopts := []dht.Option{
		dht.Mode(dht.ModeClient),
		dht.NamespacedValidator("ipns", ipns.Validator{KeyBook: h.Peerstore()}),
		dht.Datastore(e.mds),
	}
	if e.Offline {
		dopts = append(dopts, dht.BootstrapPeers(), dht.Mode(dht.ModeServer))
	} else {
		// the public bootstrap nodes may be gone: crop.top's node and the peers
		// this node was connected to last time also bootstrap the table
		boot := append(dht.GetDefaultBootstrapPeerAddrInfos(), peeringInfos()...)
		boot = append(boot, e.loadPeers()...)
		dopts = append(dopts, dht.BootstrapPeers(boot...))
		if len(e.Announce) > 0 {
			dopts = append(dopts, dht.Mode(dht.ModeServer))
		}
	}
	d, err := dht.New(h, dopts...)
	if err != nil {
		h.Close()
		return fmt.Errorf("dht: %w", err)
	}
	e.dht = d

	runCtx, cancel := context.WithCancel(context.Background())
	e.cancel = cancel
	if !e.Offline && !e.Hosting {
		// IPNS over pubsub: gateways that resolve names this way only see updates
		// as pubsub messages, so publish there as well as in the DHT. Peers on a
		// record's topic are found through DHT rendezvous, as kubo does.
		ps, err := pubsub.NewGossipSub(runCtx, h, pubsub.WithDiscovery(drouting.NewRoutingDiscovery(d)))
		if err != nil {
			e.Log("pubsub: " + err.Error())
		} else {
			e.ps = ps
			e.topics = map[string]*pubsub.Topic{}
		}
	}
	net := bsnet.NewFromIpfsHost(h)
	e.bswap = bitswap.New(runCtx, net, d, e.bstore)
	e.bserv = blockservice.New(e.bstore, e.bswap)
	e.dag = merkledag.NewDAGService(e.bserv)

	if !e.Offline {
		dial := func(ai peer.AddrInfo) {
			c, cancel := context.WithTimeout(runCtx, 30*time.Second)
			defer cancel()
			h.Connect(c, ai)
		}
		// the defaults, then crop.top's node and the content providers, then last
		// time's peers: with the public bootstrap nodes gone, a fresh install
		// would otherwise reach the fixed peers only through the sequential peer loop
		dials := append(dht.GetDefaultBootstrapPeerAddrInfos(), peeringInfos()...)
		for _, ai := range append(dials, e.loadPeers()...) {
			go dial(ai)
		}
		go func() {
			for _, ai := range e.hostPeers(runCtx) {
				go dial(ai)
			}
		}()
		go func() { // remember peers soon after joining, then every ten minutes, so a crash or a hard kill does not lose them
			wait := time.Minute
			for {
				select {
				case <-runCtx.Done():
					return
				case <-time.After(wait):
					e.savePeers()
					wait = 10 * time.Minute
				}
			}
		}()
		if err := d.Bootstrap(runCtx); err != nil {
			e.Log("dht bootstrap: " + err.Error())
		}
		go e.peer(runCtx)
		go func() {
			for _, wait := range []time.Duration{30 * time.Second, 2 * time.Minute} {
				select {
				case <-runCtx.Done():
					return
				case <-time.After(wait):
				}
				var addrs []string
				for _, a := range h.Addrs() {
					addrs = append(addrs, a.String())
				}
				e.Log(fmt.Sprintf("addresses: %s", strings.Join(addrs, " ")))
			}
		}()
	}
	e.running = true
	e.Log(fmt.Sprintf("embedded ipfs node %s on port %d", h.ID(), e.port))
	if !e.Offline {
		e.waitForRoutingTable(ctx, 4, 45*time.Second)
	}
	return nil
}

// waitForRoutingTable blocks until the DHT knows some peers, so the first
// IPNS query does not come back "not found" from an empty table.
func (e *Embedded) waitForRoutingTable(ctx context.Context, min int, max time.Duration) {
	deadline := time.Now().Add(max)
	for time.Now().Before(deadline) {
		if n := e.dht.RoutingTable().Size(); n >= min {
			e.Log(fmt.Sprintf("dht routing table has %d peers", n))
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(500 * time.Millisecond):
		}
	}
	e.Log(fmt.Sprintf("dht routing table still small (%d peers) after %s", e.dht.RoutingTable().Size(), max))
}

// relaySource offers connected peers that run the circuit relay v2 hop
// protocol, so a node behind NAT gets a relayed address and hole punching.
func (e *Embedded) relaySource(ctx context.Context, num int) <-chan peer.AddrInfo {
	out := make(chan peer.AddrInfo)
	go func() {
		defer close(out)
		if e.host == nil {
			return
		}
		for _, p := range e.host.Network().Peers() {
			if num <= 0 {
				return
			}
			ok, err := e.host.Peerstore().SupportsProtocols(p, "/libp2p/circuit/relay/0.2.0/hop")
			if err != nil || len(ok) == 0 {
				continue
			}
			select {
			case out <- e.host.Peerstore().PeerInfo(p):
				num--
			case <-ctx.Done():
				return
			}
		}
	}()
	return out
}

// peer keeps connections to crop.top's node and the content providers Planet
// peers with, and to any IPFS node on this machine, retrying in the background.
func (e *Embedded) peer(ctx context.Context) {
	infos := peeringInfos()
	for {
		for _, info := range infos {
			if e.host.Network().Connectedness(info.ID) == 1 {
				continue
			}
			c, cancel := context.WithTimeout(ctx, 20*time.Second)
			e.host.Connect(c, info)
			cancel()
		}
		e.ConnectLocalNodes(ctx)
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Minute):
		}
	}
}

// ConnectLocalNodes dials other kubo or croptop nodes on this machine by
// asking the kubo API ports for their identity.
func (e *Embedded) ConnectLocalNodes(ctx context.Context) int {
	if e.Private {
		return 0
	}
	if e.host == nil {
		return 0
	}
	connected := 0
	for p := apiPortLow; p <= apiPortHigh; p++ {
		c, cancel := context.WithTimeout(ctx, 2*time.Second)
		req, _ := http.NewRequestWithContext(c, "POST", fmt.Sprintf("http://127.0.0.1:%d/api/v0/id", p), nil)
		resp, err := http.DefaultClient.Do(req)
		cancel()
		if err != nil {
			continue
		}
		var id struct {
			ID        string   `json:"ID"`
			Addresses []string `json:"Addresses"`
		}
		json.NewDecoder(resp.Body).Decode(&id)
		resp.Body.Close()
		pid, err := peer.Decode(id.ID)
		if err != nil || pid == e.host.ID() {
			continue
		}
		info := peer.AddrInfo{ID: pid}
		for _, a := range id.Addresses {
			if strings.HasPrefix(a, "/ip4/127.0.0.1/") {
				if m, err := multiaddr.NewMultiaddr(strings.TrimSuffix(a, "/p2p/"+id.ID)); err == nil {
					info.Addrs = append(info.Addrs, m)
				}
			}
		}
		if len(info.Addrs) == 0 {
			continue
		}
		c, cancel = context.WithTimeout(ctx, 10*time.Second)
		if err := e.host.Connect(c, info); err == nil {
			e.Log("peered with local ipfs node " + id.ID)
			connected++
		}
		cancel()
	}
	return connected
}

func (e *Embedded) Stop() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.running {
		return nil
	}
	e.running = false
	e.savePeers()
	if e.cancel != nil {
		e.cancel()
	}
	if e.bswap != nil {
		e.bswap.Close()
	}
	if e.dht != nil {
		e.dht.Close()
	}
	if e.host != nil {
		e.host.Close()
	}
	if e.blocks != nil {
		e.blocks.Close()
	}
	if e.ds != nil {
		e.ds.Close()
	}
	return nil
}

func (e *Embedded) Running() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.running
}

func (e *Embedded) LastError() string { return e.lastErr }

func (e *Embedded) Info(ctx context.Context) (Info, error) {
	if e.host == nil {
		return Info{Version: EmbeddedVersion}, fmt.Errorf("node not started")
	}
	return Info{PeerID: e.host.ID().String(), Version: "embedded " + EmbeddedVersion, Peers: len(e.host.Network().Peers())}, nil
}

// Provide announces a CID to the DHT so other nodes can find this one.
func (e *Embedded) Provide(ctx context.Context, c string) error {
	id, err := cid.Decode(c)
	if err != nil {
		return err
	}
	pctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	if err := e.dht.Provide(pctx, id, true); err != nil {
		return err
	}
	if e.claimTree(id, time.Now()) {
		go e.provideTree(id)
	}
	return nil
}

// treeReprovide is how often one version's blocks are all announced again:
// kubo's reprovide interval, well inside the DHT's 48-hour record expiry.
const treeReprovide = 22 * time.Hour

// claimTree reports whether root's blocks are due to be announced, and if so
// marks them announced now. The root itself is cheap and provided every call.
func (e *Embedded) claimTree(root cid.Cid, now time.Time) bool {
	if !e.Hosting {
		return true
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if at, ok := e.trees[root]; ok && now.Sub(at) < treeReprovide {
		return false
	}
	if e.trees == nil {
		e.trees = map[cid.Cid]time.Time{}
	}
	for c, at := range e.trees { // old versions drop out once due
		if now.Sub(at) >= treeReprovide {
			delete(e.trees, c)
		}
	}
	e.trees[root] = now
	return true
}

// provideTree announces every block under root, as kubo's reprovider does,
// so a gateway fetching one file deep in the site finds this node for that
// block directly instead of only for the root. Best effort, in the background.
func (e *Embedded) provideTree(root cid.Cid) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	var cids []cid.Cid
	err := merkledag.Walk(ctx, merkledag.GetLinksDirect(e.dag), root, func(c cid.Cid) bool {
		if c.Equals(root) {
			return true
		}
		cids = append(cids, c)
		return true
	})
	if err != nil {
		e.Log("provide tree walk: " + err.Error())
	}
	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup
	var failed int64
	start := time.Now()
	for _, c := range cids {
		c := c
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			pctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
			defer cancel()
			if err := e.dht.Provide(pctx, c, true); err != nil {
				atomic.AddInt64(&failed, 1)
			}
		}()
	}
	wg.Wait()
	e.Log(fmt.Sprintf("provided %d blocks under %s (%d failed) in %s", len(cids)-int(failed), root, failed, time.Since(start).Round(time.Second)))
}

// BlockService exposes the node's block service for gateway serving.
func (e *Embedded) BlockService() blockservice.BlockService { return e.bserv }

// FindProviders lists peers announcing the CID, up to 20 within 20 seconds.
func (e *Embedded) FindProviders(ctx context.Context, c string) ([]string, error) {
	if e.dht == nil {
		return nil, fmt.Errorf("node not started")
	}
	id, err := cid.Decode(c)
	if err != nil {
		return nil, err
	}
	fctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	var ids []string
	for p := range e.dht.FindProvidersAsync(fctx, id, 20) {
		ids = append(ids, p.ID.String())
	}
	return ids, nil
}
