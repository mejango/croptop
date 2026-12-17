// Only disposable Go loopback fixtures. Write the code and PEM digest to stdout.
import { createInterface } from 'node:readline';
import { chromium, webkit, read, serveAssets } from './browser-assets.mjs';
import { loadModule } from './load.mjs';

const lines = createInterface({ input: process.stdin })[Symbol.asyncIterator]();
const url = new URL((await lines.next()).value);
if (url.protocol !== 'http:' || url.hostname !== '127.0.0.1') throw new Error('Expected loopback fixture');
const pairingPath = '/v0/mobile/pairings/' + url.hash.slice(6).split('.')[0];
const wasm = await loadModule(new URL('../../web/mobile/kem.bin', import.meta.url));
const test = await read('../../web/mobile/kem-worker.js');
const harness = `
  import { importSiteKey } from '/protocol.js';
  import { receivePairing } from '/pairing.js';
  try {
    const { pem, ipns } = await receivePairing({ onConfirm: ({code}) => localConfirm(code) });
    const imported = await importSiteKey(pem);
    if (imported.ipns !== ipns || imported.pq?.wrappingKey?.extractable !== false) throw new Error('Invalid key bundle');
    const digest = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(pem));
    document.title = Array.from(new Uint8Array(digest), x => x.toString(16).padStart(2, '0')).join('');
  } catch (error) { document.title = error.name; }
`;
const engine = { chromium, webkit }[process.argv[2]];
const browser = await engine.launch(engine === webkit ? { executablePath: process.env.WEBKIT_PATH } : {});
try {
  const page = await browser.newPage();
  await page.exposeFunction('localConfirm', async code => {
    if (new URL(page.url()).hash || !/^\d{8}$/.test(code)) throw new Error('Invalid confirmation');
    console.log(code);
    return (await lines.next()).value === 'confirmed';
  });
  await serveAssets(page, { allow: true, harness, test, wasm, origin: url.origin, pairingPath });
  await page.goto(url.href).catch(() => { throw new Error('Fixture navigation failed'); });
  await page.waitForFunction(() => document.title.length > 0, null, {timeout: 15000});
  const result = await page.title();
  if (!/^[0-9a-f]{64}$/.test(result)) throw new Error('Browser pairing failed: ' + result);
  console.log(result);
} finally { await browser.close(); }
