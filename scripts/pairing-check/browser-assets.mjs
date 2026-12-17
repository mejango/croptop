import { integrity } from './load.mjs';
import { readFile } from 'node:fs/promises';
export const { chromium, webkit } = await import(process.env.PLAYWRIGHT_MODULE || 'playwright');
export const read = path => readFile(new URL(path, import.meta.url), 'utf8');
const worker = await read('../../worker/src/mobile.js');
const policy = worker.match(/"content-security-policy": "([^"]+)"/)[1];

// Embed the trusted build pin in the harness, independently of the response.
export const moduleLoader = `
  async function fetchModule(signal) {
    const response = await fetch('/kem.wasm', {
      integrity: '${integrity}', credentials: 'omit', redirect: 'error', cache: 'no-store', signal
    });
    if (!response.ok) throw new Error('Module unavailable');
    return response.arrayBuffer();
  }
`;

export async function serveAssets(page, { allow, harness, test, wasm, origin = 'http://127.0.0.1', pairingPath }) {
  const workerPolicy = allow ? "default-src 'none'; script-src 'wasm-unsafe-eval'" : policy;
  const pairing = pairingPath && await read('../../web/mobile/pairing.js');
  await page.route('**/*', route => {
    const url = new URL(route.request().url());
    if (url.origin !== origin) return route.abort();
    if (pairingPath && [pairingPath, pairingPath + '/claim', pairingPath + '/consume'].includes(url.pathname)) {
      return route.continue();
    }
    if (pairing && url.pathname === '/pairing.js') return route.fulfill({ contentType: 'text/javascript', body: pairing });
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
}
