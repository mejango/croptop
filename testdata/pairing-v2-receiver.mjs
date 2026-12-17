// Disposable loopback integration test. Exchange only the code and a digest
// with the desktop test harness. Never print the link or the decrypted key.
import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { createInterface } from 'node:readline';
import { derivePairingV2 } from './pairing-v2-crypto.mjs';

const lines = createInterface({ input: process.stdin })[Symbol.asyncIterator]();
const url = new URL((await lines.next()).value);
assert.equal(url.hostname, '127.0.0.1');
const [id, capability] = url.hash.slice(6).split('.');
const route = url.origin + '/v0/mobile/pairings/' + id;
async function request(action, body, status = 200, token = capability) {
  const response = await fetch(route + action, {
    method: body ? 'POST' : 'GET', redirect: 'error',
    headers: { 'X-Croptop-Pairing': token, 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
  assert.equal(response.status, status, action || 'offer');
  return response.json();
}

await request('', undefined, 403, 'invalid');
const offer = await request('');
assert.equal(offer.v, 2);
assert.equal(offer.origin, url.origin);
assert.equal(offer.id, id);
assert.equal(offer.state, 'waiting');
const now = Math.floor(Date.now() / 1000);
assert.ok(offer.expiresAt > now && offer.expiresAt <= now + 600);
const { subtle } = crypto;
const bytes = value => Buffer.from(value, 'base64');
const encode = value => Buffer.from(value).toString('base64');
const keys = await subtle.generateKey('X25519', false, ['deriveBits']);
const peer = await subtle.importKey('raw', bytes(offer.senderPublicKey), 'X25519', false, []);
const classic = await subtle.deriveBits({ name: 'X25519', public: peer }, keys.privateKey, 256);
async function encapsulate(publicKey) {
  if (process.env.CROPTOP_TEST_MLKEM_WASM) {
    const { loadModule } = await import('../scripts/pairing-check/load.mjs');
    const { encapsulate: runWasm } = await import('../scripts/pairing-check/encapsulate.mjs');
    const module = await WebAssembly.compile(await loadModule(process.env.CROPTOP_TEST_MLKEM_WASM));
    return runWasm(module, publicKey);
  }
  const kem = await subtle.importKey('raw-public', publicKey, 'ML-KEM-768', false, ['encapsulateBits']);
  return subtle.encapsulateBits('ML-KEM-768', kem);
}
const { sharedKey, ciphertext } = await encapsulate(bytes(offer.kemPublicKey));
const receiverPublicKey = encode(await subtle.exportKey('raw', keys.publicKey));
const claim = { v: 2, receiverPublicKey, kemCiphertext: encode(ciphertext) };
await request('/claim', { receiverPublicKey }, 400);
await request('/claim', { ...claim, kemCiphertext: 'invalid' }, 400);
const claimed = await request('/claim', claim);
assert.deepEqual(claimed, { ...offer, ...claim, state: 'claimed' });
assert.deepEqual(await request('/claim', claim), claimed);
const changed = new Uint8Array(ciphertext);
changed[0] ^= 1;
await request('/claim', { ...claim, kemCiphertext: encode(changed) }, 409);
const { code, decrypt } = await derivePairingV2(claimed, classic, sharedKey);
const consume = { v: 2, confirmed: true };
await request('/consume', consume, 409);
console.log(code);
assert.equal((await lines.next()).value, 'confirmed');
await request('/consume', { ...consume, confirmed: false }, 400);
await request('/consume', { confirmed: true }, 400);
const { nonce, ciphertext: sealed, ...metadata } = await request('/consume', consume);
assert.deepEqual(metadata, { ...claimed, state: 'consumed' });
const site = JSON.parse(await decrypt({ nonce, ciphertext: sealed }));
assert.equal(site.version, 1);
assert.equal(site.origin, url.origin);
assert.equal(site.ipns, offer.ipns);
await request('/consume', consume, 410);
console.log(createHash('sha256').update(site.pem).digest('hex'));
