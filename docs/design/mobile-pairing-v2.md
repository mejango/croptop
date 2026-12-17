# Pairing v2 proposal for review

The [shared test vector](../../testdata/mobile-pairing-v2.json) uses public test seeds and a synthetic payload. The deployed relay and the shipping clients still use v1. Never use these seeds or the deterministic encapsulation API for a real transfer.

## Exchange

1. The desktop generates fresh X25519 and ML-KEM-768 keys. The proposed offer contains `v=2`, `senderPublicKey` and `kemPublicKey`. The QR link retains its short-lived capability. No public keys need to fit in the QR.
2. The phone generates its X25519 key and encapsulates to the desktop's ML-KEM key. The claim carries `v=2`, `receiverPublicKey` and `kemCiphertext`. Both sides must validate version, lengths, canonical standard base64, context and peer keys before confirmation.
3. The desktop decapsulates. Each peer combines the 32-byte X25519 result followed by the 32-byte ML-KEM secret. Keep the current two confirmations, single consumption and ten-minute expiry. On mismatch or expiry discard ephemeral state and start over.

For the proposed transcript, join these UTF-8 lines with LF and no trailing newline. Values must not contain line breaks.

```
croptop-pairing-v2
origin
id
ipns
expiresAt
senderPublicKey
kemPublicKey
receiverPublicKey
kemCiphertext
```

Use decimal Unix seconds for expiry. The SHA-256 transcript digest is the HKDF-SHA256 salt. Derive 32 bytes with info `croptop-pairing-key-v2` for AES-256-GCM and four with `croptop-pairing-code-v2` for the unsigned big-endian number modulo 100000000, padded to eight decimal digits. Authenticate the transcript itself as additional data. Use a fresh 12-byte nonce.

The example offer and claim are 1,670 and 1,545 bytes of compact JSON. Each fits the existing 4,096-byte request limit separately. A consume response with the fixture metadata and a 2,048-byte ciphertext is about 6.2 KB. Check client response limits and remeasure before adding any site identity material.

## Evidence and rollout gates

- Go recomputes the fixture. Node WebCrypto independently decapsulates and decrypts. Android's JVM test reproduces deterministic phone encapsulation with Bouncy Castle 1.80. Swift checks X25519, derivation and decryption with the fixture KEM secret and separately tests native decapsulation on OS 26.
- Node coverage does not establish browser support. Check target browsers and decide how to support iOS 17 through 25 before enabling this protocol. Real phone encapsulation and end-to-end confirmation are still required.
- Review the proposed combiner and transcript before use. Decide whether older clients must update. Reject a version mismatch within a v2 exchange. A relay rollout, client activation and changes to v1 support each need explicit approval.

## Prototype transport

The phone needs the public offer before it can encapsulate. For v2 only, it reads the pairing resource with GET and the existing X-Croptop-Pairing capability header before submitting a claim. The relay returns public metadata without the encrypted envelope. The Worker already forwards this method and header. The phone checks the origin, ID, expiry, site and version, then verifies that the claim response preserves the offer and echoes its exact key and ciphertext. Send v=2 on every POST in this flow. A v2 relay accepts only v2 and the desktop checks the echoed version and keys. The encrypted site export retains its independent version 1 payload schema.

The prototype runs only when explicitly selected by the local test harness. Run `go test ./internal/server -run TestHybridPairingExchange -count=1 -v` with a Node 24 build that supports ML-KEM WebCrypto. The test sends a disposable QR link through stdin, confirms the derived code and compares a digest of the decrypted identity. It does not install a phone key. The production relay, desktop, Worker and phone clients have no activation change.

## Compatibility evaluation (2026-12-17)

Keep iOS 17, Android API 26 and the current browser targets pending implementation review. Local Chromium 153.0.8010.12 and WebKit 26.6 generated X25519 keys but exposed no WebCrypto encapsulateBits. Node 24.24.0 completed the exchange. The iOS 26 CryptoKit test still needs an OS 26 runtime. The existing Android Bouncy Castle 1.80 JVM fixture is evidence for encapsulation only.

- [Swift Crypto](https://github.com/apple/swift-crypto#implementation) re-exports CryptoKit on Apple platforms, so adding it alone does not backport the missing algorithm.
- [mlkem-native](https://github.com/pq-code-package/mlkem-native) is a candidate for a shared encapsulation implementation compiled for iOS and WebAssembly. Its verification work does not automatically cover a WebAssembly build, randomness bridge, Swift wrapper or shipped artifacts. Measure build size and test exact artifacts on supported devices before adoption.
- [Noble post-quantum](https://github.com/paulmillr/noble-post-quantum#security) reports a self-audit and no independent audit. Do not describe it as independently audited.

For any fallback, record an immutable source revision, artifact hashes, license, review scope and update procedure. Verify both the shared vector and fresh desktop exchange with packaged clients before enabling v2. Never silently retry v1 after a failed v2 offer.
