import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { readFile } from 'node:fs/promises';

const pin = (await readFile(new URL('kem.sha256', import.meta.url), 'utf8')).split(' ')[0];
assert.match(pin, /^[a-f0-9]{64}$/);
export const integrity = 'sha256-' + Buffer.from(pin, 'hex').toString('base64');

export async function loadModule(path) {
  const wasm = await readFile(path);
  assert.equal(createHash('sha256').update(wasm).digest('hex'), pin, 'Unexpected Wasm artifact');
  return wasm;
}
