// Only disposable Go loopback fixtures. Write the code and PEM digest to stdout.
import { createInterface } from 'node:readline';
import { chromium, webkit, read, moduleLoader, serveAssets } from './browser-assets.mjs';
import { loadModule } from './load.mjs';

const lines = createInterface({ input: process.stdin })[Symbol.asyncIterator]();
const url = new URL((await lines.next()).value);
if (url.protocol !== 'http:' || url.hostname !== '127.0.0.1') throw new Error('Expected loopback fixture');
const pairingPath = '/v0/mobile/pairings/' + url.hash.slice(6).split('.')[0];
const wasm = await loadModule(process.env.CROPTOP_TEST_MLKEM_WASM);
const test = `
  ${await read('./encapsulate.mjs')}
  self.onmessage = async ({data}) => {
    try {
      const result = await encapsulate(await WebAssembly.compile(data.wasm), data.key);
      postMessage(result, [result.sharedKey.buffer, result.ciphertext.buffer]);
    } catch { postMessage(null); }
  };
`;
const harness = `
  ${moduleLoader}
  import { receivePairing } from '/pairing.js';
  async function encapsulate(key, signal) {
    const wasm = await fetchModule(signal);
    signal?.throwIfAborted();
    const worker = new Worker('/kem-worker.mjs', {type: 'module'});
    let abort;
    try {
      return await new Promise((resolve, reject) => {
        abort = () => reject(new Error('Cancelled'));
        signal?.addEventListener('abort', abort, {once: true});
        worker.onerror = abort;
        worker.onmessage = ({data}) => data ? resolve(data) : abort();
        worker.postMessage({wasm, key}, [wasm]);
      });
    } finally {
      signal?.removeEventListener('abort', abort);
      worker.terminate();
    }
  }
  try {
    const { pem } = await receivePairing({ encapsulate, onConfirm: ({code}) => localConfirm(code) });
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
