// Serve only local assets through Playwright. The browser enforces the policy
// on an external module script, including compilation of the actual Wasm.
import { loadModule } from './load.mjs';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
const { chromium, webkit } = await import(process.env.PLAYWRIGHT_MODULE || 'playwright');
const read = path => readFile(new URL(path, import.meta.url), 'utf8');
const worker = await read('../../worker/src/mobile.js');
const policy = worker.match(/"content-security-policy": "([^"]+)"/)[1];
const wasm = await loadModule(process.argv[2]);
const fixture = JSON.parse(await read('../../testdata/mobile-pairing-v2.json'));
const source = await read('./encapsulate.mjs');
const test = `
  ${source}
  self.onmessage = async ({data}) => {
    const bytes = s => Uint8Array.from(atob(s), c => c.charCodeAt(0));
    const encode = a => btoa(String.fromCharCode(...a));
    const vector = ${JSON.stringify(fixture)};
    try {
      const m = await WebAssembly.compile(data);
      const pk = bytes(vector.kemPublicKey);
      const result = await encapsulate(m, pk, bytes(vector.kemRandomness));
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
  const wasm = await (await fetch('/kem.wasm')).arrayBuffer();
  let blocked = false;
  try { await WebAssembly.compile(wasm); } catch (e) { blocked = e.name === 'CompileError'; }
  const worker = new Worker('/kem-worker.mjs', {type: 'module'});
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
    for (const allow of [false, true]) {
      const page = await browser.newPage();
      const workerPolicy = allow ? "default-src 'none'; script-src 'wasm-unsafe-eval'" : policy;
      await page.route('**/*', route => {
        const url = new URL(route.request().url());
        if (url.origin !== 'http://127.0.0.1') return route.abort();
        switch (url.pathname) {
          case '/': return route.fulfill({ contentType: 'text/html', headers: { 'Content-Security-Policy': policy },
            body: '<script type="module" src="/test.mjs"></script>' });
          case '/test.mjs': return route.fulfill({ contentType: 'text/javascript', body: harness });
          case '/kem-worker.mjs': return route.fulfill({ contentType: 'text/javascript', body: test,
            headers: { 'Content-Security-Policy': workerPolicy } });
          case '/kem.wasm': return route.fulfill({ contentType: 'application/wasm', body: wasm });
          default: return route.abort();
        }
      });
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
