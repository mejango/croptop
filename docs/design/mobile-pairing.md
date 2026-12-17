# Phone pairing v2

All requests use the service origin and `/v0/mobile/pairings`. HTTPS is required except loopback development. The existing publisher authenticates with its site session. The relay never receives the private key or either shared secret. It keeps bounded, ephemeral entries in memory; a restart requires pairing again. Entries expire after ten minutes. Phone posting and drafts do not depend on retaining a pairing entry.

## Transport

All binary fields are standard padded base64. `id` and `capability` are independent random 32-byte base64url (unpadded) values. Only the capability SHA-256 is stored. Secrets stay out of URL query strings, logs and referrers.

All pairing POSTs include numeric `v:2`. A missing or different version requires an update and a fresh link. Previously connected devices with only Ed25519 must reconnect once a site is bound.

1. The desktop generates ephemeral X25519 and ML-KEM-768 keys. Authenticated `POST /pairings` sends `{v,senderPublicKey,kemPublicKey}`. The relay returns the offer with `id`, `capability`, `origin`, `ipns`, `expiresAt` and state `waiting`. The phone link remains `<origin>/#pair=<id>.<capability>`.
2. The browser removes the fragment from history. The phone reads `GET /pairings/{id}` with the capability in `X-Croptop-Pairing`. It validates the offer, generates an X25519 key and encapsulates to the desktop's ML-KEM key. It sends `{v,receiverPublicKey,kemCiphertext}` to `POST /pairings/{id}/claim` with the same header. The claimed response must echo the offer and the exact receiver fields. X25519 keys are 32 bytes each. The ML-KEM encapsulation key is 1,184 bytes and its ciphertext is 1,088 bytes.
3. Sender polls authenticated `GET /pairings/{id}` to obtain the same public fields. Both devices derive the eight-digit confirmation code below. Phone shows site identity and code. User enters the phone's code on the original publisher and explicitly confirms transferring this site's full-authority key. The original publisher compares the code locally before encrypting; no code is sent to the relay.
4. Sender calls authenticated `POST /pairings/{id}/complete` with `{v,nonce,ciphertext}`. This freezes the envelope; identical retry is allowed, different ciphertext is rejected. Response has `state:"ready"`.
5. After the phone user confirms the site and matching code, phone calls `POST /pairings/{id}/consume` with the capability header and `{confirmed:true}`. Before sender completion this returns `409 pairing_pending`; poll by retrying without discarding the ephemeral key. Once ready, response includes public fields and `{nonce,ciphertext,state:"consumed"}`. Ciphertext and capability are then discarded by the relay and replay returns `410 pairing_consumed`. A lost consumption response requires a fresh pairing. Never automatically report the phone connected before decrypting, checking the key identity, and safely storing the key.

Sender endpoints require a session for the exact pairing IPNS; another site's session cannot inspect or complete it. Receiver endpoints authorize only with the capability. Invalid/expired capability returns a generic error. All replies use `Cache-Control: no-store` and `Referrer-Policy: no-referrer`.

## Cryptography and canonical bytes

Use the exact [v2 transcript and key derivation](mobile-pairing-v2.md#exchange) and the [shared conformance vector](../../testdata/mobile-pairing-v2.json). The vector contains public test seeds and a synthetic plaintext. Never use its keys for a live connection. Display the confirmation code grouped as `1234 5678` and compare the ungrouped digits.

Encryption is AES-256-GCM with a fresh random 12-byte nonce and the full transcript as AAD. `ciphertext` includes the appended 16-byte authentication tag. Plaintext is UTF-8 JSON `{version:1,origin,ipns,name,pem}`, where `pem` carries the [site identity](site-identity.md). A complete bundle has two PKCS#8 PRIVATE KEY blocks in order, Ed25519 and ML-DSA-65, followed by a CROPTOP BINDING block. Verify both public keys, the binding signatures and the expected IPNS identity before storing. A single Ed25519 block only works for an unbound site. Never send plaintext private keys to the service.

## Local publisher adapter

`GET /mobile-connect#<site UUID>` opens the local setup page. `POST /v0/croptop/sites/{id}/phone` takes `{enableHosting:boolean}`. Without prior hosted consent, false returns `409 hosting_required`; true records the explicit storage choice and publishes the supported template/compatibility descriptor. The adapter verifies the service's readiness response, opts into the service, creates a pairing, and returns `{id,url,expiresAt,state,ipns,name}`. `GET /v0/croptop/sites/{id}/phone/{pairid}` returns state and locally derived code once claimed. `POST /v0/croptop/sites/{id}/phone/{pairid}/confirm` takes `{code}` and encrypts/transfers only after the code matches. Local endpoints enforce the console's existing same-origin protections. Local pending ECDH keys expire with their pairing and are never persisted.
