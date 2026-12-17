# Co-signing IPNS updates for existing Ed25519 names

Offline experiment, 17 December 2026. No public network writes or real site keys are needed. Croptop 0.13.35 does not enforce this profile.

## Proposed note for the IPFS specification discussion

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
- Check the size, name, canonical encoding, expiry and both signatures. Require a sequence above the saved checkpoint or the same sequence and CID for a renewal. Reject conflicting destinations at the same sequence. Persist the verified pair atomically per name before using it. Callers own persistence and concurrency.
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

The [Go implementation](../../internal/ipfs/experimental_ipns.go) uses Boxo. The [Node implementation](../../worker/experimental/ipns-pq.mjs) uses WebCrypto and Noble. Both signers verify their own output. Tests include changed destinations, expiry, TTL, proof and sequence under a fresh Ed25519 signature, missing trust, rollback and conflicting updates. Croptop's offline embedded node returned the original Go record byte for byte. Kubo checked the outer signature only.

## Before production

Test preservation across live relays and gateways using dedicated test identities. Resolve candidate discovery and checkpoint persistence, including concurrent writers and backup recovery. Update every publisher, phone signing flow, renewal path, hosted validator and reader before requiring this profile. Obtain independent protocol review and agree on versioning with implementers. An ordinary gateway or existing IPNS reader still relies on classical authentication. Neither a valid proof nor an IPNS sequence guarantees availability or knowledge of the latest update.
