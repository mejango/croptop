import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { readFile } from 'node:fs/promises';

export async function loadModule(path) {
  const pin = await readFile(new URL('kem.sha256', import.meta.url), 'utf8');
  const wasm = await readFile(path);
  assert.equal(createHash('sha256').update(wasm).digest('hex'), pin.split(' ')[0], 'Unexpected Wasm artifact');
  return wasm;
}
