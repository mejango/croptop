// Serve only local assets through Playwright. The browser enforces the policy
// on an external module script, including compilation of the actual Wasm.
import { loadModule } from './load.mjs';
import assert from 'node:assert/strict';
import { chromium, webkit, read, serveAssets } from './browser-assets.mjs';
const wasm = await loadModule(process.argv[2]);
const fixture = JSON.parse(await read('../../testdata/mobile-pairing-v2.json'));
const source = await read('../../web/mobile/kem-worker.js');
const test = `
  ${source}
  self.onmessage = async ({data}) => {
    const bytes = s => Uint8Array.from(atob(s), c => c.charCodeAt(0));
    const encode = a => btoa(String.fromCharCode(...a));
    const vector = ${JSON.stringify(fixture)};
    try {
      const m = await WebAssembly.compile(data);
      const pk = bytes(vector.kemPublicKey);
      const random = crypto.getRandomValues;
      crypto.getRandomValues = dest => dest.set(bytes(vector.kemRandomness));
      const result = await encapsulate(m, pk);
      crypto.getRandomValues = random;
      const a = await encapsulate(m, pk);
      const b = await encapsulate(m, pk);
      const rejects = key => encapsulate(m, key).then(() => false, () => true);
      postMessage({
        ciphertext: encode(result.ciphertext) === vector.kemCiphertext,
        secret: encode(result.sharedKey) === vector.kemSecret,
        random: encode(a.ciphertext) !== encode(b.ciphertext),
        short: await rejects(pk.slice(1)),
        invalid: await rejects(new Uint8Array(1184).fill(255))
      });
    } catch (e) { postMessage(e.name + ' ' + e.message); }
  };
`;
const harness = `
  import { fetchModule } from '/pairing.js';
  const wasm = await fetchModule();
  let blocked = false;
  try { await WebAssembly.compile(wasm); } catch (e) { blocked = e.name === 'CompileError'; }
  const worker = new Worker('/kem-worker.js', {type: 'module'});
  worker.onerror = () => { document.title = 'Worker failed'; };
  worker.onmessage = ({data}) => {
    document.title = JSON.stringify({blocked, data});
    worker.terminate();
  };
  worker.postMessage(wasm, [wasm]);
`;
for (const engine of [chromium, webkit]) {
  const browser = await engine.launch(engine === webkit ? { executablePath: process.env.WEBKIT_PATH } : {});
  try {
    const altered = Buffer.from(wasm);
    altered[altered.length - 1] ^= 1;
    const check = await browser.newPage();
    await serveAssets(check, { allow: true, wasm: altered, harness: `
      import { fetchModule } from '/pairing.js';
      try { await fetchModule(); document.title = 'accepted'; }
      catch (error) { document.title = error.name; }
    ` });
    await check.goto('http://127.0.0.1/');
    await check.waitForFunction(() => document.title.length > 0, null, { timeout: 5000 });
    assert.equal(await check.title(), 'TypeError', 'Browser must reject an altered Wasm response');
    await check.close();
    for (const allow of [false, true]) {
      const page = await browser.newPage();
      await serveAssets(page, { allow, harness, test, wasm });
      await page.goto('http://127.0.0.1/');
      await page.waitForFunction(() => document.title.length > 0, null, { timeout: 5000 });
      const { blocked, data: result } = JSON.parse(await page.title());
      assert.ok(blocked, "Main page must continue to block WebAssembly");
      console.log(engine.name(), browser.version(), allow ? 'isolated worker' : 'current CSP', result);
      if (allow) assert.deepEqual(result, { ciphertext: true, secret: true, random: true, short: true, invalid: true });
      else assert.match(result, /CompileError|EvalError|Content Security Policy/i);
      await page.close();
    }
  } finally { await browser.close(); }
}
