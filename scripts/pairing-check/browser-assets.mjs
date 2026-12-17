import { readFile } from 'node:fs/promises';
export const { chromium, webkit } = await import(process.env.PLAYWRIGHT_MODULE || 'playwright');
export const read = path => readFile(new URL(path, import.meta.url), 'utf8');
const worker = await read('../../worker/src/mobile.js');
const policy = worker.match(/"content-security-policy": "([^"]+)"/)[1];

export async function serveAssets(page, { allow, harness, test, wasm, origin = 'http://127.0.0.1', pairingPath }) {
  const workerPolicy = allow ? "default-src 'none'; script-src 'wasm-unsafe-eval'" : policy;
  const modules = new Map();
  for (const name of ['pairing.js', 'protocol.js', 'site-identity.js']) {
    modules.set('/' + name, await read('../../web/mobile/' + name));
  }
  await page.route('**/*', route => {
    const url = new URL(route.request().url());
    if (url.origin !== origin) return route.abort();
    if (pairingPath && [pairingPath, pairingPath + '/claim', pairingPath + '/consume'].includes(url.pathname)) {
      return route.continue();
    }
    if (modules.has(url.pathname)) return route.fulfill({ contentType: 'text/javascript', body: modules.get(url.pathname) });
    switch (url.pathname) {
      case '/': return route.fulfill({ contentType: 'text/html', headers: { 'Content-Security-Policy': policy },
        body: '<script type="module" src="/test.mjs"></script>' });
      case '/test.mjs': return route.fulfill({ contentType: 'text/javascript', body: harness });
      case '/kem-worker.js': return route.fulfill({ contentType: 'text/javascript', body: test,
        headers: { 'Content-Security-Policy': workerPolicy } });
      case '/kem.bin': return route.fulfill({ contentType: 'application/wasm', body: wasm });
      default: return route.abort();
    }
  });
}
