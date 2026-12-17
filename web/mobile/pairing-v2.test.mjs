// Proposal only. Exercise the desktop side using Node WebCrypto independently
// of the Go fixture. This does not imply browser support for ML-KEM.
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { derivePairingV2 } from '../../testdata/pairing-v2-crypto.mjs';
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
  const { decrypt, code, key } = await derivePairingV2({ ...i, v: v.v,
    kemPublicKey: v.kemPublicKey, kemCiphertext: v.kemCiphertext }, classic, pq);
  return { plaintext: await decrypt(v), code, key, classic, pq };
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
