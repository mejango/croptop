# Release manifests

This workflow is for the release operator on the signing Mac. It first applies
to a release built from this branch. Versions through 0.13.37 have no signed
manifest. Users do not create or store release signing keys.

## Trust and recovery

The source of trust is the [public key file](../internal/releasemanifest/public.json)
in a reviewed checkout. The initial file's SHA-256 is
`7ef2e1538087f5a867bd83b16f60f82340f40279e9eac15ee5e4c0279869a09b`.
The Go verifier embeds it and the installer Worker bundles it. Neither accepts
keys supplied by a release.

The operator uses a Developer ID signed build of `./cmd/release-sign` with the
identifier `org.croptop.release-signing`. The installed tool is
`~/Documents/croptop-signing/release-sign`. Its one-time `init` operation
already ran. It stores two independently random seeds together in a local
Keychain item named `org.croptop.release-signing.v1` for `mejango/croptop`.
It cannot overwrite the item. The two signatures share one custody boundary.
Someone controlling this signing environment could sign with both keys.

Keep an encrypted offline backup of the signing environment, including the
login keychain and its recovery credentials. Before relying on these keys,
test a restore on a separate Mac and compare the restored public output with
the reviewed public key file. Never place seeds or a keychain in CI. Losing
access to the item without a working backup stops releases trusted by these
clients. Stop promotion if the keys are lost or compromised. A new trust root
requires independent distribution and verification. There is no automatic
rotation or single-signature fallback.

## Approve Windows inputs

Run these commands in a clean, reviewed checkout of the release tag. Use a
fresh private staging directory. Set TAG to the approved version including v.
This step runs after the workflow has staged the ten CLI packages and
checksums.txt. Check the exact CI commit and the build results before signing.
The signature records operator approval of those bytes. It cannot establish
that a compromised builder produced trustworthy code.

```sh
set -eu
COMMIT=$(git rev-parse HEAD)
SIGNER="$HOME/Documents/croptop-signing/release-sign"
PIN=internal/releasemanifest/public.json
WORK=$(mktemp -d)
"$SIGNER" public > "$WORK/public.json"
cmp "$WORK/public.json" "$PIN"
DRAFT=$(python3 installer/release_guard.py "$TAG" --commit "$COMMIT" --json | jq -er 'select(.assets | length == 11) | .id')
gh release download "$TAG" --dir "$WORK/cli" --pattern 'croptop_*' --pattern checksums.txt
(cd "$WORK/cli" && test "$(grep -c . checksums.txt)" -eq 10 && shasum -a 256 -c checksums.txt)
mkdir "$WORK/inputs"
cp "$WORK/cli/checksums.txt" "$WORK/inputs/"
(cd "$WORK/inputs" && shasum -a 256 checksums.txt > SHA256SUMS.txt)
"$SIGNER" sign "$TAG" "$COMMIT" "$WORK/inputs" "$PIN"
mv "$WORK/inputs/manifest.json" "$WORK/inputs/windows-inputs.json"
mv "$WORK/inputs/manifest.json.sig" "$WORK/inputs/windows-inputs.json.sig"
go run ./cmd/release-verify stage "$TAG" "$COMMIT" "$WORK/inputs"
python3 installer/release_guard.py "$TAG" --commit "$COMMIT" --release-id "$DRAFT"
gh release upload "$TAG" "$WORK/inputs/windows-inputs.json" "$WORK/inputs/windows-inputs.json.sig"
```

There should be 15 assets after Windows staging, including the two approvals.
The Windows job requires both signatures on an inventory containing only the
checksum file. It checks the tag, source revision and each Windows ZIP before
extraction. The staging job waits up to 30 minutes. If that expires, upload
the approval and rerun only the failed jobs against the same tag and draft.

## Approve the complete release

After Windows packaging and Mac notarization, prepare the reviewed directory
STAGE with all release payloads and SHA256SUMS.txt. Include all six CLI archives,
Linux packages, Windows installers, both DMGs, the signed appcast, provenance
and source archive. Exclude checksum lists, staging approvals, and the manifest
and its signatures from that inventory. Check that every expected payload is
listed exactly once. Run the following on the signing Mac.

```sh
"$SIGNER" rehearse "$TAG" "$COMMIT" "$STAGE"
"$SIGNER" sign "$TAG" "$COMMIT" "$STAGE" "$PIN"
go run ./cmd/release-verify release "$TAG" "$COMMIT" "$STAGE"
python3 installer/release_guard.py "$TAG" --commit "$COMMIT" --release-id "$DRAFT"
gh release upload "$TAG" "$STAGE/manifest.json" "$STAGE/manifest.json.sig"
```

Rehearsal uses disposable in-memory keys and writes no release assets. The
signer refuses to overwrite an existing manifest or signature. Verify the
24 draft assets (17 payloads, three checksum lists and four signed metadata files)
and downloaded copies again before public promotion. Run the
verifier on the exact-tag downloads before setting latest. Deploy the new
installer Worker **after** the first signed stable release is available.
Until then its installer routes would return 503. Test both routes after
deployment. A rollback to an unsigned latest release also blocks new installs
and signed CLI upgrades.

## What the checks cover

The signed body is compact UTF-8 JSON with repository, tag, full commit SHA
and a sorted map of payload names to lowercase SHA-256. The detached JSON
contains Ed25519 and ML-DSA-65 signatures over the UTF-8 domain
`croptop-release-manifest-v1`, a zero byte and the exact body. ML-DSA also
uses that domain as its context. Both are required.

The CLI checks for a newer version and verifies the manifest before downloading
the archive. The installer Worker checks the stable release and embeds its
verified hashes into the scripts served over HTTPS. First installation still
trusts the script origin. Direct downloads and package managers need their
own checks. Sparkle continues to verify the Mac feed and disk image using its
existing key. Apple signing and notarization remain separate.
