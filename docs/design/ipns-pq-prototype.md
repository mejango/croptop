# Co-signing IPNS updates for existing Ed25519 names

Croptop shipped this extension in 0.13.36. Version 0.13.37 adds signed hosted updates for unchanged content. Production checks verified both signatures on public IPNS records and hosted copies. Version 0.13.35 does not enforce this profile. The [upstream discussion](https://github.com/ipfs/specs/issues/448#issuecomment-7817256552) covers the initial experiment. This field is not an IPFS standard.

## Original note for the IPFS specification discussion

Could IPNS standardize an optional post-quantum co-signature for existing names? A reader that already trusts a site's ML-DSA-65 public key should be able to authenticate the destination of each IPNS update. The reader can retain the current address while implementations add support for new key types.

We tried this using a single custom field in the V2 signed data. Go and JavaScript verified each other's updates. Stock Kubo 0.36.0 accepted both with offline `name inspect --verify`. The sample grew from 211 to 3,538 bytes. The extra proof needs no separate fetch when the reader already has a trusted binding.

One problem remains with record selection. Boxo v0.42.2 preferred a higher sequence signed with Ed25519 even when the ML-DSA proof still covered the earlier sequence. A strict reader rejected the selected record. Readers need a way to find other candidates before advancing their saved sequence.

Would implementers prefer a shared experimental field and test vectors for existing names? Can resolvers expose candidates for local verification before selecting a winner? How should an application carry a previously authenticated pin into a future native IPNS name?

## Context

The [IPNS specification](https://specs.ipfs.tech/ipns/ipns-record/) describes custom fields in signed DAG-CBOR and a 10 KiB interoperability limit. The field below is experimental and unregistered. The related discussions cover [new IPNS keys](https://github.com/ipfs/specs/issues/448), [Kubo support](https://github.com/ipfs/kubo/issues/11281), [ML-DSA peer identities](https://github.com/libp2p/specs/pull/710) and [key formats](https://github.com/libp2p/specs/pull/711).

## Wire profile

1. Start with the canonical lowercase base36 CIDv1 libp2p-key name containing an inline Ed25519 key. Use its binary CID bytes as N. The verifier obtains the corresponding ML-DSA-65 key from a separately trusted [site binding](site-identity.md). Other implementations can use the same public key without adopting Croptop's binding format.
2. Encode the standard five fields as canonical DAG-CBOR B. TTL is 60,000,000,000 nanoseconds. Value is the byte string `/ipfs/<cid>` with a canonical lowercase unpadded base32 CIDv1, raw or dag-pb codec and a 32-byte SHA-256 digest. Sequence is an integer from 1 through 2^63 − 1. Validity is a UTC RFC3339Nano byte string with Z and no trailing fractional zeros. ValidityType is 0.
3. Define D as the ASCII bytes of `ipns-ml-dsa-65-v1` and P as the ASCII bytes of `ipns-signature:`. Use pure ML-DSA-65 with context D on `D || 0x00 || N || P || B`. Insert the 3,309-byte signature as the byte string field `_ipnsMLDSA65v1` and canonically encode the resulting six-field map as C.
4. Sign `P || C` with Ed25519. Serialize only protobuf fields 8 (SignatureV2) and 9 (Data = C), in that order with minimal lengths. This deliberately narrow profile requires byte-for-byte reconstruction. A relay that reserializes the protobuf differently could break strict verification.

## Reader and recovery rules

- Start with a trusted binding per name. Never promote a key supplied only by the record under examination. First contact without a pin has no such guarantee.
- Check the size, name, canonical encoding, expiry and both signatures. Require a sequence above the saved checkpoint or the same sequence and CID for a renewal. Reject conflicting destinations at the same sequence. Persist the verified pair atomically per name before using it. The embedded experimental resolver owns this step. Callers of the standalone verifiers and JavaScript selector own persistence and concurrency.
- An invalid candidate cannot advance the checkpoint. Look for other valid records. If none are available, report that the update cannot be verified. Keep the last verified CID available as explicitly historical content. Never silently drop the pin or accept a classical fallback.
- Restore trust and checkpoints from independent backups. Use the existing dual-authorized rotation or move rules. Losing a signing key without recovery can require establishing a new identity independently. Lost checkpoints also weaken rollback protection.

## Reproduce

Use the repository Go toolchain, Node and the locked Worker dependencies. The [Go fixture](../../testdata/ipns-pq-v1.json) contains **public test private keys** reused from the site identity tests. Never publish under this name. The [JavaScript fixture](../../testdata/ipns-pq-js.b64) uses the same name at sequence 43, after Go sequence 42.

```sh
go test -race ./internal/ipfs -run '^TestExperimentalIPNS' -v
(cd worker && node --test test/ipns-pq.test.mjs)
export IPFS_PATH=$(mktemp -d)
name=$(node -p "require('./testdata/ipns-pq-v1.json').name")
node -p "require('./testdata/ipns-pq-v1.json').record" | openssl base64 -d -A | ipfs --offline name inspect --dump=false --verify="$name"
openssl base64 -d -A -in testdata/ipns-pq-js.b64 | ipfs --offline name inspect --dump=false --verify="$name"
```

The [Go implementation](../../internal/ipfs/experimental_ipns.go) uses Boxo. The [JavaScript implementation](../../worker/src/ipns-pq.js) uses WebCrypto and Noble. Both signers verify their own output. Tests include changed destinations, expiry, TTL, proof and sequence under a fresh Ed25519 signature, missing trust, rollback and conflicting updates. Croptop's offline embedded node returned the original Go record byte for byte. Kubo checked the outer signature only.

## Recovering an update when sources disagree

The [experimental embedded resolver](../../internal/ipfs/experimental_resolver.go) takes an IPNS name, a previously trusted binding and up to four routing service origins selected by the caller. It collects up to 16 records from the existing DHT search alongside one independent response per origin. It sends no writes to the routing services. Each service learns which name the caller is looking up. Origins must use HTTPS except for loopback tests. Offline mode permits only numeric loopback origins. Redirects are disabled. Each HTTP request has an eight-second timeout and the IPNS size limit. The DHT retains its existing routing-table wait and search timeouts.

The resolver verifies both signatures before comparing sequences. Conflicting destinations at the highest authenticated sequence stop the lookup. A higher authenticated update supersedes conflicts in older history. A failed lookup never returns a saved destination as current. The [JavaScript selector](../../worker/src/ipns-pq.js) applies the same policy to a caller-supplied set of up to 20 records.

The Go resolver stores the binding digest and verified sequence and CID per name in the embedded node's LevelDB. After network reads finish, it locks the node, rereads the checkpoint, checks expiry and commits the result before returning. A changed binding, malformed checkpoint or failed write blocks acceptance. An authorized rotation still needs a separate migration. Deleting or restoring an old datastore can remove rollback protection. A first lookup requires independent trust in the supplied key and cannot establish freshness by itself.

Run the [recovery test](../../internal/ipfs/experimental_resolver_test.go) locally with disposable keys and storage.

```sh
go test -race ./internal/ipfs ./internal/host -run '^TestExperimentalIPNS(Recovery|ConcurrentCheckpoint|RoutingLimits|FailedWrite|Relay)$' -v
```

The offline DHT returned an Ed25519-only record at sequence 9000. An independent loopback service supplied a valid dual-signed update at 43. The reader accepted 43 and after restarting refused both 42 and a different destination at 43.

The [two-node relay test](../../internal/host/host_test.go) sends the JavaScript fixture through the real hosting PUT endpoint, checks byte preservation and retrieves it through the routing GET endpoint. The reader moves from the Go fixture at 42 to the JavaScript update at 43. Without that relay the stale DHT record cannot roll the reader back.

No fallback can recover an update withheld by every source. The public DHT retains its existing ranking rules.

## Integration and migration

- **Desktop.** The embedded engine co-signs with both stored keys on publication, key-only posting with a bound backup, renewal and site moves. The hosted move and network announcement can have different signature bytes for the same head. Renewals check the saved binding. An unbound legacy import retains classical signing.
- **Owner sync.** Once this machine has co-signed, its private site metadata requires verification of the remote CID and sequence before merging posts. A signed record can come from the DHT or the configured host under the owner's storage settings. A copied binding alone cannot authorize that merge. Explicit first adoption remains a separate trust decision. Concurrent writers still need to coordinate. A valid signature does not prove that a server showed the newest version.
- **Phones.** Web, iOS and Android validate the same [five-field proposal](mobile-api.md) before signing locally. A bound device sends the complete extended record in `signedRecord`. The Go service verifies it against the pinned binding and reconstructs the exact saved unsigned proposal. Older bound clients need to update. Unbound devices keep the old `recordSignature` path. The [iOS](../../testdata/ipns-pq-ios.b64) and [Android](../../testdata/ipns-pq-android.b64) test records use the Go fixture at sequence 42.
- **Hosts.** The Go host and gateway Worker verify extended records against the authorized binding and head. Hosting also accepts older, separately authorized versions during migration. A generic routing relay has no independent site pin. The relay can still forward classical records.
- **Followers.** First contact uses the observed binding. An existing site can continue publishing classical records until the embedded reader has authenticated its first co-signed update. It then saves a per-name checkpoint and records the requirement in the subscription. Missing or invalid updates leave the verified copy in place. Active strict subscriptions reject a switch to the stock Kubo reader. A remaining embedded checkpoint also protects a re-follow through that node. A new installation or a separate backend without either record cannot recover this history automatically.
- **Privacy.** The follower can ask crop.top for another candidate when following a site identified as hosted there. Peer-to-peer follows do not add a routing service. The resolver never treats a URL from the remote site as an arbitrary routing endpoint.

## Rollout and recovery

1. Upgrade the Go host and gateway Worker before publishers. Confirm the hosting response, raw routing bytes and renewed expiry for a disposable site.
2. Coordinate the phone service, phone Worker, browser cache and native updates. A bound phone cannot submit its new record to an older service. Verify a physical device and a saved draft across the transition.
3. Upgrade all writers of the same site together. Use the embedded engine for publishing. Older writers and the stock Kubo sidecar can still produce classical records that upgraded readers refuse. Verify moves, backups, owner sync and follower restart before public promotion.
4. Preserve both private keys, the public binding, subscription data and embedded datastore during rollback. Restoring keys alone does not restore reader checkpoints. Use compatible software to recover. An in-place binding change still needs an authenticated checkpoint migration.

Independent protocol review and live interoperability testing remain open. A normal browser gateway, ENS resolver or ordinary IPNS reader can still depend on classical authentication. Neither a valid proof nor an IPNS sequence guarantees availability or knowledge of the latest update.
