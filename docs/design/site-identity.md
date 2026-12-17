# Site identity and recovery

A site keeps its Ed25519 IPNS address and gains one ML-DSA-65 key. The first binding relies on Ed25519 and a self-signature from the new key. Once a host or follower has saved that binding, it requires continuity with the saved key. Protect those saved records alongside the site files. A fresh client without a pin still relies on the first binding it sees.

Croptop 0.13.36 introduced an [ML-DSA-65 signature over each IPNS update](ipns-pq-prototype.md) alongside the standard Ed25519 signature. The embedded follower enforces both after verifying its first co-signed update. Version 0.13.35 and ordinary IPNS readers still use classical IPNS verification. A copied binding alone cannot authenticate a destination. Direct gateway access, ENS and software updates have their own trust assumptions.

## Quantum readiness

Phone [pairing v2](mobile-pairing.md) combines X25519 and ML-KEM-768 to transfer the site keys. Co-signing authenticates the destination of an update after trust is established. Content IDs let readers verify fetched bytes. They do not hide the contents or keep peers online.

Since 0.13.37, the desktop can refresh both signatures on a hosted site without uploading unchanged files. A public gateway may still lag the IPFS network. A browser reading ordinary gateway pages relies on that gateway. Stock IPNS clients, wallet authorization and Sparkle use their existing verification rules. The [release manifest workflow](../release-manifests.md) is separate from site identity and starts after 0.13.37.

## Upgrade and back up

The desktop creates both keys for new sites. At startup it upgrades locally held legacy identities. If multiple computers hold an old key, upgrade one publisher first, save the complete backup, then use that bundle on the others. Independent upgrades can generate different second keys. A conflicting local key stops import. Keep both copies and recover into a clean library using the backup matching the published identity.

Use an interactive terminal. Choose a strong unique passphrase, keep it separately and save the encrypted file off the publishing device. Record the public IPNS address too.

```sh
croptop key backup <site> <file.age>
croptop key restore <site> <file.age>
croptop adopt <ipns-name> --key <file.age>
```

The first command creates a new file and refuses to overwrite one. The second restores keys for an existing local site. The third retrieves a published site on a new computer. Back up unpublished content and drafts separately. The CLI uses passphrase-based age encryption. The desktop download and `key export` produce **unencrypted** PEM. Anyone with the complete file can publish and authorize a move. The old single-key export cannot recover a bound identity.

Pair updated phones again once the site is bound. Pairing transfers full authority. Deleting one device's copy does not revoke any other copy.

## Move a site

Publish both sites with the new version. Allow followers to refresh and save the old site's binding before moving. Save encrypted backups of both sites. In settings choose **Move this site**, or run the following command.

```sh
croptop move <old-ipns> <new-ipns> --backed-up
```

The command permanently redirects the old identity. It does not copy posts. Backup confirmation is an acknowledgment. The app cannot prove a separate backup is readable. If interrupted, retry the same destination. Keep the original data directory so the publisher can reuse its signed intent.

The old site signs a final redirect containing the successor's verified binding. Hosts retain the original alias and redirect it. Followers use the previously saved source key, preserve the local subscription, and retry if the destination is offline. An unpinned follower cannot safely auto-follow a move. A conflicting valid move stops automatic updates when detected. Checks of retired addresses depend on reachability. The first accepted redirect stays in place.

**Both original private keys are required.** Restore a missing key from a complete backup before moving. Without a recoverable copy, a verified move is impossible. There is no single-key or operator override.

For an ENS name, the web console can prepare unsigned contenthash calldata when the existing record points to the source. Review and submit the transaction in your wallet. Resolution trusts the configured Ethereum mainnet RPC and Universal Resolver. Offchain CCIP-Read replies are unsupported.

## Protocol v1

The [Go verifier](../../internal/siteidentity/identity.go) and [public test vector](../../testdata/site-identity-v1.json) define the shared bytes. Never use fixture keys for a live site. Statements use deterministic CBOR with definite lengths and integer map keys. Unknown fields, duplicate keys and noncanonical encodings fail verification.

| Object | Fields in integer key order starting at 1 |
| --- | --- |
| Envelope | Encoded body bytes, Ed25519 signature, ML-DSA signature, optional previous ML-DSA signature for rotation |
| Binding | Version 1, IPNS CID bytes, text ML-DSA-65, raw public key, Unix seconds, sequence starting at 1 |
| Succession | Version 1, source CID bytes, destination CID bytes, complete destination binding bytes, Unix seconds, reason |

The root contains `.well-known/croptop/binding.cbor` and a final move also contains `.well-known/croptop/succession.cbor`. Sign the ASCII domain, one zero byte and encoded body together. Domains are `croptop-site-binding-v1` and `croptop-site-succession-v1`. ML-DSA also uses the domain as its signing context. Changing the bound key requires a higher sequence and a signature from the previous ML-DSA key as well as both current signatures.

For a bound request let A be the concatenation of ASCII `croptop-site-auth-v1`, one zero byte, SHA-256 of the complete binding envelope, and the original claim, push or session message. Ed25519 signs A. ML-DSA signs its domain, one zero byte and A with the same domain as context. The domains are `croptop-site-claim-v1`, `croptop-site-push-v1` and `croptop-site-session-v1`. Removing the additional fields invalidates the Ed25519 signature. Unbound legacy messages keep the original signing bytes.

Use padded standard base64 for `binding` and `sig_mldsa` in JSON. Host pushes use `X-Croptop-Binding`, `X-Croptop-Sig-MLDSA` and, for a move, `X-Croptop-Succession`. GET the binary statements at `/v0/host/keys/<ipns>/binding` and `/v0/host/keys/<ipns>/succession`.

## Rollout

Upgrade the Go host and gateway Worker first, then the phone service and phone Worker, followed by updated clients. Verify a disposable site's binding, dual authorization, backup recovery and move before migrating active sites. Preserve host registry data, Worker heads and client pins through rollback. Once sites are bound, use a compatible release for recovery. Older software cannot enforce the recorded authority.
