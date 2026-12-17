import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { createHash, createPublicKey } from 'node:crypto';
import { importSiteKey, signChallenge, validateProposal, base64, signProposal } from './protocol.js';

const fixture = JSON.parse(await readFile(new URL('../../docs/design/mobile-protocol-fixture.json', import.meta.url)));
const image = new Blob(['test normalized image'], { type: 'image/png' });
const draft = { id: 'C8DD533A-A87D-4C36-9719-253EA72C71CC', ipns: fixture.ipns, title: 'A thought', caption: 'Hello' };
const operation = {
  ...draft, postID: draft.id, mediaType: image.type,
  mediaSHA256: createHash('sha256').update(await image.bytes()).digest('hex'),
  proposal: { id: 'test-proposal', cid: fixture.cid, parent: fixture.cid, sequence: fixture.sequence, host: fixture.host, time: fixture.time, expiresAt: fixture.expiresAt, recordPayload: fixture.recordPayload, pushPayload: fixture.pushPayload },
};
const config = { host: fixture.host };
test('browser key import derives Go IPNS identity and leaves a non-exportable key', async () => {
  const connection = await importSiteKey(fixture.privateKeyPEM);
  assert.equal(connection.ipns, fixture.ipns);
  assert.equal(connection.key.extractable, false);
  await assert.rejects(crypto.subtle.exportKey('pkcs8', connection.key));
  assert.deepEqual(await signChallenge(connection, fixture.sessionChallenge, fixture.origin, fixture.time), { signature: fixture.sessionChallenge.signature });
});
test('all signed bytes conform to the shared Go fixture', async t => {
  const connection = await importSiteKey(fixture.privateKeyPEM);
  t.mock.method(Date, 'now', () => fixture.time * 1000);
  assert.deepEqual(await signProposal(connection, operation, draft, config, image), {
    proposalId: operation.proposal.id, recordSignature: fixture.recordSignature, pushSignature: fixture.pushSignature,
  });
  const verified = await validateProposal(operation, draft, config, image, fixture.time);
  assert.equal(base64(await crypto.subtle.sign('Ed25519', connection.key, verified.record)), fixture.recordSignature);
  assert.equal(base64(await crypto.subtle.sign('Ed25519', connection.key, verified.push)), fixture.pushSignature);
});
test('rejects changed destination, draft, normalized media, host, expiry, sequence and push', async () => {
  for (const changed of [
    { ipns: 'other-site' }, { title: 'not my title' }, { postID: 'other-post' }, { mediaSHA256: '0'.repeat(64) },
    { proposal: { ...operation.proposal, host: 'evil.example' } },
    { proposal: { ...operation.proposal, expiresAt: fixture.time - 1 } },
    { proposal: { ...operation.proposal, sequence: '43' } },
    { proposal: { ...operation.proposal, sequence: '042' } },
    { proposal: { ...operation.proposal, pushPayload: base64(new TextEncoder().encode('sign anything')) } },
  ]) await assert.rejects(validateProposal({ ...operation, ...changed }, draft, config, image, fixture.time));
});
test('rejects record TTL/value/type changes, nonminimal, reordered, truncated and trailing CBOR', async () => {
  const payload = Buffer.from(fixture.recordPayload, 'base64');
  const variants = [
    Buffer.concat([payload, Buffer.from([0])]), payload.subarray(0, -1),
    Buffer.from(payload.toString('hex').replace('0df8475800', '0df8475801'), 'hex'),
    Buffer.from(payload.toString('hex').replace('6853657175656e6365182a', '6853657175656e636519002a'), 'hex'),
    Buffer.from(payload.toString('hex').replace('56616c69646974795479706500', '56616c69646974795479706501'), 'hex'),
    Buffer.from(payload.toString('hex').replace('2f697066732f', '2f69706e732f'), 'hex'),
  ];
  // Reorder the first two entries while keeping all the original values.
  variants.push(Buffer.concat([payload.subarray(0, 16), payload.subarray(29, 102), payload.subarray(16, 29), payload.subarray(102)]));
  for (const variant of variants) {
    assert.notDeepEqual(variant, payload, 'mutation must actually change bytes');
    await assert.rejects(validateProposal({ ...operation, proposal: { ...operation.proposal, recordPayload: variant.toString('base64') } }, draft, config, image, fixture.time));
  }
});
test('challenge audience and identity are checked before signing', async () => {
  const connection = await importSiteKey(fixture.privateKeyPEM);
  await assert.rejects(signChallenge(connection, fixture.sessionChallenge, 'https://other.example', fixture.time));
  await assert.rejects(signChallenge({ ...connection, ipns: 'other-site' }, fixture.sessionChallenge, fixture.origin, fixture.time));
  await assert.rejects(signChallenge(connection, fixture.sessionChallenge, fixture.origin, fixture.sessionChallenge.expiresAt));
});

test('bound backups sign sessions and commits with both keys while preserving IPNS', async t => {
  const { verifyBinding, verifyRecord, ml_dsa65 } = await import('./site-identity.js');
  const { name, pem, binding } = JSON.parse(await readFile(new URL('../../testdata/site-identity-v1.json', import.meta.url)));
  const connection = structuredClone(await importSiteKey(pem));
  assert.equal(connection.ipns, name);
  assert.equal(connection.key.extractable, false);
  assert.equal(connection.pq.wrappingKey.extractable, false);
  assert.equal(connection.pq.ciphertext.byteLength, 48);
  assert.equal(base64(connection.pq.binding), binding);
  await assert.rejects(crypto.subtle.exportKey('raw', connection.pq.wrappingKey));
  const { publicKey } = await verifyBinding(name, connection.pq.binding);
  const edPublic = await crypto.subtle.importKey('spki',
    createPublicKey(pem).export({ type: 'spki', format: 'der' }), 'Ed25519', false, ['verify']);
  const verifyEd = (message, sig) => crypto.subtle.verify('Ed25519', edPublic, Buffer.from(sig, 'base64'), message);
  async function check(domain, message, proof) {
    const payload = Buffer.concat([Buffer.from('croptop-site-auth-v1\0'), createHash('sha256').update(connection.pq.binding).digest(), message]);
    assert.equal(proof.binding, binding);
    assert.ok(await verifyEd(payload, proof.signature || proof.pushSignature));
    assert.ok(!await verifyEd(message, proof.signature || proof.pushSignature));
    const context = Buffer.from(domain);
    const transcript = Buffer.concat([context, Buffer.of(0), payload]);
    assert.ok(ml_dsa65.verify(Buffer.from(proof.sig_mldsa, 'base64'), transcript, publicKey, { context }));
  }
  const challenge = { ...fixture.sessionChallenge, message: fixture.sessionChallenge.message.replace(fixture.ipns, name) };
  const session = () => signChallenge(connection, challenge, fixture.origin, fixture.time);
  await check('croptop-site-session-v1', Buffer.from(challenge.message), await session());
  const push = Buffer.from(Buffer.from(operation.proposal.pushPayload, 'base64').toString().replace(fixture.ipns, name));
  const bound = { ...operation, ipns: name, proposal: { ...operation.proposal, pushPayload: push.toString('base64') } };
  t.mock.method(Date, 'now', () => fixture.time * 1000);
  const proof = await signProposal(connection, bound, { ...draft, ipns: name }, config, image);
  assert.ok(!('recordSignature' in proof));
  assert.ok(Buffer.byteLength(JSON.stringify(proof)) <= 32768);
  const signed = Buffer.from(proof.signedRecord, 'base64');
  const update = await verifyRecord(signed, name, connection.pq.binding);
  assert.equal(update.sequence, BigInt(fixture.sequence));
  assert.equal(update.cid, fixture.cid);
  assert.ok(Buffer.from(fixture.recordPayload, 'base64').includes(update.validity));
  signed[signed.length - 1] ^= 1;
  await assert.rejects(verifyRecord(signed, name, connection.pq.binding));
  await check('croptop-site-push-v1', push, proof);
  new Uint8Array(connection.pq.ciphertext)[0] ^= 1;
  await assert.rejects(session());
  new Uint8Array(connection.pq.ciphertext)[0] ^= 1;
  connection.pq.binding[0] ^= 1;
  await assert.rejects(session());
});

test('reject incomplete, tampered and mismatched bound key backups', async () => {
  const { pem } = JSON.parse(await readFile(new URL('../../testdata/site-identity-v1.json', import.meta.url)));
  const [first, second, binding] = pem.trim().split(/\s+(?=-----BEGIN )/);
  for (const bad of [
    [first, second], [first, binding], [fixture.privateKeyPEM, second, binding],
    [first, second.replace(/\n(.{38})([A-Za-z0-9+/])/, (_, prefix, c) => '\n' + prefix + (c === 'A' ? 'B' : 'A')), binding],
    [first, second, binding.replace(/\n([A-Za-z0-9+/])/, (_, c) => '\n' + (c === 'A' ? 'B' : 'A'))],
    [first, second, binding, binding],
  ]) await assert.rejects(importSiteKey(bad.join('\n')));
});
