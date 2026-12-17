// Proposal only. Exercise the desktop side using Node WebCrypto independently
// of the Go fixture. This does not imply browser support for ML-KEM.
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { test } from 'node:test';

const f = JSON.parse(await readFile(new URL('../../testdata/mobile-pairing-v2.json', import.meta.url)));
const bytes = value => Buffer.from(value, 'base64');
const url = value => bytes(value).toString('base64url');
const { subtle } = crypto;

async function open(v) {
  if (v.v !== 2) throw new Error('Unsupported version');
  const i = v.info;
  const priv = await subtle.importKey('jwk', {
    kty: 'OKP', crv: 'X25519', x: url(i.senderPublicKey), d: url(v.senderPrivateKey),
  }, 'X25519', false, ['deriveBits']);
  const peer = await subtle.importKey('raw', bytes(i.receiverPublicKey), 'X25519', false, []);
  const classic = await subtle.deriveBits({ name: 'X25519', public: peer }, priv, 256);
  const kem = await subtle.importKey('raw-seed', bytes(v.kemSeed), 'ML-KEM-768', false, ['decapsulateBits']);
  const pq = await subtle.decapsulateBits('ML-KEM-768', kem, bytes(v.kemCiphertext));
  const aad = Buffer.from(['croptop-pairing-v2', i.origin, i.id, i.ipns, i.expiresAt,
    i.senderPublicKey, v.kemPublicKey, i.receiverPublicKey, v.kemCiphertext].join('\n'));
  const salt = await subtle.digest('SHA-256', aad);
  const ikm = await subtle.importKey('raw', Buffer.concat([Buffer.from(classic), Buffer.from(pq)]), 'HKDF', false, ['deriveBits']);
  const derive = (label, bits) => subtle.deriveBits({
    name: 'HKDF', hash: 'SHA-256', salt, info: Buffer.from('croptop-pairing-' + label + '-v2'),
  }, ikm, bits);
  const key = await derive('key', 256);
  const code = new DataView(await derive('code', 32)).getUint32(0) % 100000000;
  const aes = await subtle.importKey('raw', key, 'AES-GCM', false, ['decrypt']);
  const plaintext = await subtle.decrypt({ name: 'AES-GCM', iv: bytes(v.nonce), additionalData: aad }, aes, bytes(v.ciphertext));
  return { plaintext: Buffer.from(plaintext).toString(), code: String(code).padStart(8, '0'), key, classic, pq };
}

test('v2 proposal agrees on both secrets, envelope and confirmation code', async () => {
  const result = await open(f);
  assert.equal(result.plaintext, f.plaintext);
  assert.equal(result.code, f.confirmationCode);
  assert.deepEqual(Buffer.from(result.key), bytes(f.aesKey));
  assert.deepEqual(Buffer.from(result.classic), bytes(f.x25519Secret));
  assert.deepEqual(Buffer.from(result.pq), bytes(f.kemSecret));
});

test('v2 proposal rejects downgrade and modified transcript', async () => {
  await assert.rejects(open({ ...f, v: 1 }), /Unsupported version/);
  const ct = bytes(f.kemCiphertext);
  ct[0] ^= 1;
  await assert.rejects(open({ ...f, kemCiphertext: ct.toString('base64') }), { name: 'OperationError' });
  await assert.rejects(open({ ...f, info: { ...f.info, expiresAt: f.info.expiresAt + 1 } }), { name: 'OperationError' });
});
