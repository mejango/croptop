import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { webcrypto, generateKeyPairSync, createPublicKey, diffieHellman, createHash, hkdfSync, createCipheriv, randomBytes } from 'node:crypto';
import test from 'node:test';

if (!globalThis.crypto) Object.defineProperty(globalThis, 'crypto', { value: webcrypto });
const source = await readFile(new URL('./pairing.js', import.meta.url), 'utf8');
const { pairingTranscript, receivePairing } = await import(`data:text/javascript;base64,${Buffer.from(source).toString('base64')}`);
const fixture = JSON.parse(await readFile(new URL('../../testdata/mobile-pairing-v1.json', import.meta.url), 'utf8'));
const bytes = value => Buffer.from(value, 'base64');

const vector = JSON.parse(await readFile(new URL('../../testdata/mobile-pairing-v2.json', import.meta.url)));
test('the current receiver rejects the legacy transcript', () => {
  assert.throws(() => pairingTranscript(fixture.info), /Update Croptop/);
});

test('phone receiver erases the capability URL, confirms before consuming, and receives only ciphertext', async () => {
  const previous = { location: globalThis.location, history: globalThis.history, fetch: globalThis.fetch };
  const id = 'B'.repeat(43), capability = 'C'.repeat(43), origin = 'https://app.crop.top';
  globalThis.location = { hash: `#pair=${id}.${capability}`, origin, pathname: '/', search: '' };
  globalThis.history = { replaceState(_state, _title, path) { assert.equal(path, '/'); globalThis.location.hash = ''; } };
  const sender = generateKeyPairSync('x25519');
  const offer = { v: 2, id, origin, ipns: fixture.info.ipns, state: 'waiting',
    expiresAt: Math.floor(Date.now() / 1000) + 600, kemPublicKey: vector.kemPublicKey,
    senderPublicKey: Buffer.from(sender.publicKey.export({ format: 'jwk' }).x, 'base64url').toString('base64') };
  let envelope, expectedCode, didConfirm = false, requestCount = 0;
  const value = JSON.parse(fixture.plaintext);
  globalThis.fetch = async (url, options) => {
    requestCount++;
    assert.equal(globalThis.location.hash, '');
    assert.equal(options.credentials, 'omit');
    assert.equal(options.cache, 'no-store');
    assert.equal(options.referrerPolicy, 'no-referrer');
    assert.equal(options.redirect, 'error');
    assert.equal(options.headers['X-Croptop-Pairing'], capability);
    if (options.method === 'GET') return Response.json(offer);
    assert.ok(!options.body.includes('PRIVATE KEY'));
    const input = JSON.parse(options.body);
    if (url.endsWith('/claim')) {
      assert.equal(didConfirm, false);
      assert.equal(input.v, 2);
      assert.equal(input.kemCiphertext, vector.kemCiphertext);
      const info = { ...offer, ...input, state: 'claimed' };
      const transcript = pairingTranscript(info);
      const publicKey = createPublicKey({ format: 'jwk', key: { kty: 'OKP', crv: 'X25519',
        x: bytes(info.receiverPublicKey).toString('base64url') } });
      const secret = Buffer.concat([diffieHellman({ privateKey: sender.privateKey, publicKey }), bytes(vector.kemSecret)]);
      const salt = createHash('sha256').update(transcript).digest();
      const key = Buffer.from(hkdfSync('sha256', secret, salt, 'croptop-pairing-key-v2', 32));
      expectedCode = String(Buffer.from(hkdfSync('sha256', secret, salt, 'croptop-pairing-code-v2', 4)).readUInt32BE() % 100000000).padStart(8, '0');
      const nonce = randomBytes(12), cipher = createCipheriv('aes-256-gcm', key, nonce);
      cipher.setAAD(transcript);
      const ciphertext = Buffer.concat([cipher.update(JSON.stringify(value)), cipher.final(), cipher.getAuthTag()]);
      envelope = { ...info, nonce: nonce.toString('base64'), ciphertext: ciphertext.toString('base64'), state: 'consumed' };
      return new Response(JSON.stringify(info));
    }
    assert.ok(url.endsWith('/consume'));
    assert.equal(didConfirm, true);
    assert.deepEqual(input, { v: 2, confirmed: true });
    return new Response(JSON.stringify(envelope));
  };
  try {
    const received = await receivePairing({
      encapsulate: async () => ({ ciphertext: bytes(vector.kemCiphertext), sharedKey: bytes(vector.kemSecret) }),
      onConfirm: async info => {
        assert.equal(info.code, expectedCode);
        assert.equal(info.ipns, value.ipns);
        didConfirm = true;
        return true;
      },
    });
    assert.deepEqual(received, { pem: value.pem, ipns: value.ipns, name: value.name, origin });
    assert.equal(requestCount, 3);
  } finally {
    globalThis.location = previous.location; globalThis.history = previous.history; globalThis.fetch = previous.fetch;
  }
});

test('hybrid receiver rejects invalid offers, changes and cancellation without falling back', async t => {
  const { id, origin, senderPublicKey, ipns } = vector.info;
  const capability = 'C'.repeat(43);
  const previous = { location: globalThis.location, history: globalThis.history, fetch: globalThis.fetch };
  t.after(() => Object.assign(globalThis, previous));
  for (const [scenario, expected] of [
    ['downgrade', ['offer']], ['short key', ['offer']], ['abort', ['offer', 'kem']],
    ['changed claim', ['offer', 'kem', 'claim']], ['cancel', ['offer', 'kem', 'claim', 'confirm']],
    ['changed envelope', ['offer', 'kem', 'claim', 'confirm', 'consume']],
  ]) {
    const events = [];
    const controller = new AbortController();
    globalThis.location = { hash: '#pair=' + id + '.' + capability, origin, pathname: '/', search: '' };
    globalThis.history = { replaceState() { globalThis.location.hash = ''; } };
    const offer = { id, origin, senderPublicKey, ipns, state: 'waiting', expiresAt: Math.floor(Date.now()/1000) + 600,
      v: scenario === 'downgrade' ? 1 : 2, kemPublicKey: scenario === 'short key' ? 'AA==' : vector.kemPublicKey };
    let claim;
    globalThis.fetch = async (url, options) => {
      assert.equal(location.hash, '');
      assert.equal(options.headers['X-Croptop-Pairing'], capability);
      if (options.method === 'GET') {
        events.push('offer');
        assert.equal(url, origin + '/v0/mobile/pairings/' + id);
        return Response.json(offer);
      }
      const body = JSON.parse(options.body);
      assert.equal(body.v, 2);
      if (url.endsWith('/claim')) {
        events.push('claim');
        claim = { ...offer, ...body, state: 'claimed' };
        if (scenario === 'changed claim') claim.expiresAt--;
        return Response.json(claim);
      }
      events.push('consume');
      assert.deepEqual(body, { v: 2, confirmed: true });
      return Response.json({ ...claim, state: 'consumed', kemCiphertext: 'AA==' });
    };
    const sharedKey = new Uint8Array(bytes(vector.kemSecret));
    await assert.rejects(receivePairing({
      signal: controller.signal,
      encapsulate: async key => {
        events.push('kem');
        assert.deepEqual(Buffer.from(key), bytes(vector.kemPublicKey));
        if (scenario === 'abort') controller.abort();
        return { sharedKey, ciphertext: bytes(vector.kemCiphertext) };
      },
      onConfirm: () => { events.push('confirm'); return scenario !== 'cancel'; },
    }), /update croptop|invalid|changed|cancelled|aborted/i);
    assert.deepEqual(events, expected, scenario);
    if (events.includes('kem')) assert.ok(sharedKey.every(byte => byte === 0));
  }
});
