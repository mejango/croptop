import test from 'node:test';
import assert from 'node:assert/strict';
import { resolveENSTarget } from '../src/ens.js';

test('wildcard ENS uses only the trusted host and rejects malformed replies', async t => {
  const env = { NODE: 'https://node.example' };
  let reply;
  const calls = [];
  t.mock.method(globalThis, 'fetch', async (url, opts) => {
    calls.push([url, opts.redirect]);
    return new Response(reply);
  });
  for (reply of ['/ipns/k51example', '/ipfs/bafyexample']) {
    assert.equal(await resolveENSTarget(env, 'sub.site.eth'), reply);
  }
  for (reply of ['/ipns/other.eth', '/ipfs/bafy/file', 'dnslink=/ipns/k51example']) {
    assert.equal(await resolveENSTarget(env, 'sub.site.eth'), null);
  }
  assert.equal(await resolveENSTarget(env, 'bad/path.eth'), null);
  assert.equal(await resolveENSTarget({}, 'sub.site.eth'), null);
  assert.equal(calls.length, 5);
  for (const call of calls) assert.deepEqual(call, ['https://node.example/v0/host/ens/sub.site.eth', 'manual']);
});
