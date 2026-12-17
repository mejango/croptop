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

## Client library experiment, 2026-12-17

**Recommendation.** Keep the existing targets. Advance the encapsulation-only build of [mlkem-native v2.1.0](https://github.com/pq-code-package/mlkem-native/releases/tag/v2.1.0) to integration review for older iOS and browsers. Retain platform crypto for X25519, randomness, HKDF and AES-GCM. There is no activation or dependency change in the shipping apps.

The [build check](../../scripts/pairing-check/build.sh) pins the source archive for commit `4d69d6b0358e678e3a694ea1bb8404a41770f68e`. The GitHub tag resolved directly to that commit. GitHub did not mark the commit as verified or the release as immutable. The hash freezes the bytes evaluated here. Independent provenance review is outstanding. Preserve the [upstream copyright and license terms](https://github.com/pq-code-package/mlkem-native/blob/v2.1.0/LICENSE) when packaging. See the project's [verification assumptions](https://github.com/pq-code-package/mlkem-native/blob/v2.1.0/SOUNDNESS.md) before assessing coverage of these builds.

| Test | Local result |
| --- | --- |
| Apple | Swift on macOS matched the fixture ciphertext and shared secret and rejected an invalid encapsulation key. The arm64 iOS binary linked with minimum OS 17.0 and SDK 18.4. No iPhone execution. |
| WebAssembly | Two clean source builds produced the same pinned 8,979 bytes, 4,412 gzip bytes. No runtime imports. The only exported function was encapsulation. An altered artifact failed the digest check. |
| Browser | Chromium 153 and WebKit 26.6 reproduced both fixture outputs, rejected malformed keys and produced distinct ciphertexts with fresh browser randomness. The current policy blocked compilation. A dedicated module worker with its own policy succeeded while the main page still blocked compilation. |
| Exchange | With this module replacing Node's native encapsulation, the independent test receiver passed three fresh exchanges against the Go desktop and relay under the Go race detector. See the receiver tests below for browser exchanges. |

The browser experiment sets `default-src 'none'; script-src 'wasm-unsafe-eval'` only on a dedicated test worker. Its parent passes the verified module bytes. The prototype updates the cached pairing.js digest. Worker routes and the deployed policy are unchanged. Production integration needs a pinned asset served with the app, an integrity check before compilation, and review of the worker boundary and offline updates. Do not expose the test-only fixed coins option to callers. Test on physical devices and review the actual binaries, platform randomness and secret lifetime before enabling v2.

### Repeat the experiment

Use an empty output directory, Go 1.27, Node 24 with Playwright and [WASI SDK 35](https://github.com/WebAssembly/wasi-sdk/releases/tag/wasi-sdk-35). The evaluated arm64 macOS SDK archive SHA-256 was `257b6c4cf1fa06006418c59e7c53a5ccf7d7020a8f18698ddef5550c17db3109`. Set WASI_SDK_PATH to its extracted absolute path. On macOS the script also uses Xcode. PLAYWRIGHT_MODULE can select a local Playwright installation.

```sh
out=$(mktemp -d)
sh scripts/pairing-check/build.sh "$out"
node scripts/pairing-check/browser.mjs "$out/kem.wasm"
CROPTOP_TEST_MLKEM_WASM="$out/kem.wasm" go test -race ./internal/server -run '^TestHybridPairingExchange$' -count=3 -v
```

Confirm the exchange actually ran. Go skips the cross-runtime test without Node. A changed hash requires review of the compiler, source and resulting artifact before updating the pin.

## Relay retention

Run `go test -race ./internal/mobile -run TestHybridPairing` to check expiry on access and while idle. The idle test uses Go’s simulated clock and the shared public fixture. It completes a transfer nine minutes after creation, checks that the envelope remains ready at 9 minutes 59 seconds and checks that the relay table is empty at ten minutes without making another request. This verifies removal from relay state. It makes no claim about physical memory erasure.

## Opt-in receiver integration

The browser and Swift receivers select v2 only when the test supplies an encapsulation provider. Android uses a separate Kotlin receiver with the existing Bouncy Castle dependency. All shipping entry points still use v1. A failed v2 exchange ends without a v1 retry.

After building the artifacts above, select one receiver per invocation. The browser harness intercepts local assets, checks the Wasm digest in Node and supplies the same build pin to browser Fetch integrity verification before passing bytes to a short-lived worker. Chromium and WebKit each rejected a response altered after the Node check. The pin comes from kem.sha256, independently of the fetched response. Only pairing requests reach the loopback relay. The Swift executable runs on macOS. See the [Android JVM instructions](../../apps/android/README.md) for the fourth receiver.

```sh
for engine in chromium webkit; do
  CROPTOP_TEST_BROWSER="$engine" CROPTOP_TEST_MLKEM_WASM="$out/kem.wasm" \
    go test -race ./internal/server -run '^TestHybridPairingExchange$' -count=3 -v
done
CROPTOP_TEST_SWIFT_RECEIVER="$out/macosx-receiver" \
  go test -race ./internal/server -run '^TestHybridPairingExchange$' -count=3 -v
```

Three fresh exchanges per receiver passed with the Go race detector. The desktop rejected a wrong code then accepted the matching code. Swift compared the IPNS name derived from the imported key. Chromium, WebKit and Kotlin compared a SHA-256 digest of the disposable PEM. The browser tests stop before persistent key import. These results cover local interoperability. Physical devices, Android packaging, production asset integrity, version negotiation and independent cryptographic review remain open.
