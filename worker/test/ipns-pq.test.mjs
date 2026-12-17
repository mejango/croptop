import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import { ml_dsa65 } from '@noble/post-quantum/ml-dsa.js';
import { signRecord, verifyRecord } from '../experimental/ipns-pq.mjs';

const fixture = JSON.parse(readFileSync(new URL('../../testdata/ipns-pq-v1.json', import.meta.url)));
const { name, cid, validity, pem } = fixture;
const pin = Buffer.from(fixture.binding, 'base64');
const go = Buffer.from(fixture.record, 'base64');
const js = Buffer.from(readFileSync(new URL('../../testdata/ipns-pq-js.b64', import.meta.url), 'utf8'), 'base64');
const update = { name, cid, validity, sequence: BigInt(fixture.sequence) };
const [ed, pq] = Array.from(pem.matchAll(/-----BEGIN PRIVATE KEY-----([^-]+)-----END PRIVATE KEY-----/g),
  m => Buffer.from(m[1], 'base64'));
const edKey = await crypto.subtle.importKey('pkcs8', ed, 'Ed25519', false, ['sign']);
const { secretKey } = ml_dsa65.keygen(pq.subarray(-32));

test('Go and JavaScript records advance the same checkpoint', async () => {
  const first = await verifyRecord(go, name, pin);
  assert.deepEqual(first, update);
  const next = await verifyRecord(js, name, pin, first);
  assert.deepEqual(next, { ...update, sequence: 43n });
  assert.deepEqual(await verifyRecord(js, name, pin, next), next);
  await assert.rejects(verifyRecord(go, name, pin, next));
  await assert.rejects(verifyRecord(go, name, pin, { ...first, cid: cid.replace('kre', 'ybe') }));
});

test('signer preserves nanoseconds and large sequences and checks the pinned key', async () => {
  const latest = { name, cid: cid.replace('kre', 'ybe'), validity: '2099-01-02T03:04:05.123456789Z', sequence: (1n << 63n) - 1n };
  const raw = await signRecord(latest, edKey, secretKey, pin);
  assert.deepEqual(await verifyRecord(raw, name, pin, update), latest);
  await assert.rejects(signRecord(update, edKey, ml_dsa65.keygen().secretKey, pin));
});

test('rejects invalid destinations, sequence and expiry before signing', async () => {
  for (const change of [
    { cid: cid + '/path' }, { cid: cid.slice(0, -1) + 'b' }, { sequence: 0n }, { sequence: 1n << 63n },
    { validity: '2000-01-01T00:00:00Z' }, { validity: '2099-02-31T00:00:00Z' }, { validity: '2099-01-01T00:00:00.10Z' },
  ]) await assert.rejects(signRecord({ ...update, ...change }, edKey, secretKey, pin));
});

test('rejects missing or invalid trust, classical downgrade, malformed envelopes and bad Ed25519', async () => {
  await assert.rejects(verifyRecord(go, name));
  await assert.rejects(verifyRecord(go, name, pin.subarray(1)));
  await assert.rejects(verifyRecord(go, name.slice(0, -1) + '7', pin));
  const broken = Buffer.from(go);
  broken[2] ^= 1;
  for (const raw of [broken, Buffer.from(fixture.legacy, 'base64'), go.subarray(1),
    Buffer.concat([go, Buffer.of(0)]), Buffer.alloc(10241)]) {
    await assert.rejects(verifyRecord(raw, name, pin));
  }
});

test('a fresh Ed25519 signature cannot authorize changed fields or a changed proof', async () => {
  for (const offset of [
    go.indexOf('TTL') + 11, go.indexOf(cid) + 10, go.indexOf('Sequence') + 9,
    go.indexOf(validity) + 18, go.length - 1,
  ]) {
    const copy = Buffer.from(go);
    assert.ok(offset >= 69);
    copy[offset] ^= 1;
    // The canonical envelope starts with a 64-byte signature and the Data header.
    const payload = Buffer.concat([Buffer.from('ipns-signature:'), copy.subarray(69)]);
    copy.set(new Uint8Array(await crypto.subtle.sign('Ed25519', edKey, payload)), 2);
    await assert.rejects(verifyRecord(copy, name, pin));
  }
});
