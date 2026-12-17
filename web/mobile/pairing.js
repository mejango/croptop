// Cross-client pairing contract: docs/design/mobile-pairing.md.
const encoder = new TextEncoder();
const encode64 = bytes => btoa(String.fromCharCode(...new Uint8Array(bytes)));
const decode64 = text => Uint8Array.from(atob(text), c => c.charCodeAt(0));

export function hasPairingLink() {
  return /^#pair=[A-Za-z0-9_-]{43}\.[A-Za-z0-9_-]{43}$/.test(location.hash);
}

export function pairingTranscript(info) {
  if (info.v !== 2) throw new Error('Update Croptop on both devices and start a new connection.');
  return encoder.encode(['croptop-pairing-v2', info.origin, info.id, info.ipns, String(info.expiresAt),
    info.senderPublicKey, info.kemPublicKey, info.receiverPublicKey, info.kemCiphertext].join('\n'));
}

export async function fetchModule(signal) {
  const response = await fetch('/kem.bin', {
    integrity: 'sha256-zh8L+ht3BzseKSW2063YVoLwdiMVboQLkZ9yqoHWOtg=', credentials: 'omit', redirect: 'error', cache: 'no-store', signal
  });
  if (!response.ok) throw new Error('Update Croptop and start a new connection.');
  return response.arrayBuffer();
}

async function encapsulateInWorker(key, signal) {
  const wasm = await fetchModule(signal);
  signal?.throwIfAborted();
  const worker = new Worker('/kem-worker.js', {type: 'module'});
  let abort;
  try {
    return await new Promise((resolve, reject) => {
      abort = () => reject(new Error('Cancelled'));
      signal?.addEventListener('abort', abort, {once: true});
      worker.onerror = () => reject(new Error('Could not load secure pairing. Update Croptop and try again.'));
      worker.onmessage = ({data}) => data ? resolve(data) : reject(new Error('Invalid pairing key.'));
      worker.postMessage({wasm, key}, [wasm]);
    });
  } finally {
    signal?.removeEventListener('abort', abort);
    worker.terminate();
  }
}

async function expandPairingKeys(secret, transcript) {
  const root = await crypto.subtle.importKey('raw', secret, 'HKDF', false, ['deriveBits', 'deriveKey']);
  const salt = await crypto.subtle.digest('SHA-256', transcript);
  const algorithm = infoText => ({ name: 'HKDF', hash: 'SHA-256', salt, info: encoder.encode(infoText) });
  const key = await crypto.subtle.deriveKey(algorithm('croptop-pairing-key-v2'), root,
    { name: 'AES-GCM', length: 256 }, false, ['decrypt']);
  const codeBytes = await crypto.subtle.deriveBits(algorithm('croptop-pairing-code-v2'), root, 32);
  const code = String(new DataView(codeBytes).getUint32(0) % 100000000).padStart(8, '0');
  return { key, code };
}

// onConfirm({code,ipns,origin,expiresAt}) must resolve true only after the person
// confirms the destination and matching code. No key import happens before it.
export async function receivePairing({ onStatus = () => {}, onConfirm, signal, encapsulate = encapsulateInWorker } = {}) {
  if (!hasPairingLink()) throw new Error('Open a new Connect phone link from your computer.');
  const [id, capability] = location.hash.slice(6).split('.');
  history.replaceState(null, '', location.pathname + location.search);
  if (typeof onConfirm !== 'function') throw new Error('Connection confirmation is required.');
  const origin = location.origin;
  if (!isTrustedPairingOrigin(origin)) throw new Error('Open Croptop using HTTPS.');
  const request = async (action, body) => {
    const response = await fetch(`${origin}/v0/mobile/pairings/${id}${action ? '/' + action : ''}`, {
      method: action ? 'POST' : 'GET', credentials: 'omit', cache: 'no-store', referrerPolicy: 'no-referrer', redirect: 'error', signal,
      headers: { 'Content-Type': 'application/json', 'X-Croptop-Pairing': capability },
      body: JSON.stringify(body),
    });
    const data = await response.json();
    if (!response.ok) {
      const error = new Error(data.error || 'Could not connect this device.');
      error.code = data.code;
      throw error;
    }
    return data;
  };
  onStatus('Connecting securely…');
  const { info, key, code } = await claimHybrid(request, origin, id, encapsulate, signal);
  signal?.throwIfAborted();
  const confirmed = await onConfirm({ code, ipns: info.ipns, origin, expiresAt: info.expiresAt });
  if (!confirmed) throw new Error('Connection cancelled. Start a new link to try again.');
  onStatus('Confirm the matching code on your computer.');
  while (Date.now() < info.expiresAt * 1000) {
    signal?.throwIfAborted();
    let envelope;
    try {
      envelope = await request('consume', { v: info.v, confirmed: true });
    } catch (error) {
      if (error.code !== 'pairing_pending') throw error;
      await new Promise((resolve, reject) => {
        const finish = () => { signal?.removeEventListener('abort', abort); resolve(); };
        const timer = setTimeout(finish, 1500);
        const abort = () => { clearTimeout(timer); reject(signal.reason || new Error('Connection cancelled.')); };
        signal?.addEventListener('abort', abort, { once: true });
      });
      continue;
    }
    validatePairingInfo(envelope, info);
    if (envelope.senderPublicKey !== info.senderPublicKey) throw new Error('Connection details changed.');
    if (envelope.state !== 'consumed' || envelope.kemPublicKey !== info.kemPublicKey ||
        envelope.kemCiphertext !== info.kemCiphertext) throw new Error('Invalid hybrid envelope.');
    if (encode64(pairingTranscript(envelope)) !== encode64(pairingTranscript(info))) {
      throw new Error('Connection details changed. Start a new link.');
    }
    const nonce = canonicalBytes(envelope.nonce, 12);
    const ciphertext = canonicalBytes(envelope.ciphertext, 17, 16384);
    const plaintext = await crypto.subtle.decrypt({ name: 'AES-GCM', iv: nonce,
      additionalData: pairingTranscript(info), tagLength: 128 }, key, ciphertext);
    const value = JSON.parse(new TextDecoder('utf-8', { fatal: true }).decode(plaintext));
    if (value.version !== 1 || value.origin !== origin || value.ipns !== info.ipns ||
        typeof value.pem !== 'string' || value.pem.length > 12288 || typeof value.name !== 'string') {
      throw new Error('Connection key did not match this site.');
    }
    // The owning key-import module must derive and compare this expected IPNS
    // before storing its non-exportable key and marking the device connected.
    return { pem: value.pem, ipns: value.ipns, name: value.name, origin };
  }
  throw new Error('The connection expired. Start a new Connect phone link.');
}

function canonicalBytes(text, min, max = min) {
  if (typeof text === 'string' && text.length <= Math.ceil(max / 3) * 4) {
    const bytes = decode64(text);
    if (bytes.length >= min && bytes.length <= max && encode64(bytes) === text) return bytes;
  }
  throw new Error('Invalid pairing data.');
}

async function claimHybrid(request, origin, id, encapsulate, signal) {
  const offer = await request();
  if (offer.v !== 2) throw new Error('Update Croptop on both devices and start a new connection.');
  validatePairingInfo(offer, { origin, id, v: 2 });
  if (offer.state !== 'waiting' || offer.kemCiphertext !== undefined ||
      offer.nonce !== undefined || offer.ciphertext !== undefined) throw new Error('Invalid hybrid offer.');
  const sender = canonicalBytes(offer.senderPublicKey, 32);
  const kem = canonicalBytes(offer.kemPublicKey, 1184);
  const keys = await crypto.subtle.generateKey('X25519', false, ['deriveBits']);
  const peer = await crypto.subtle.importKey('raw', sender, 'X25519', false, []);
  const receiverPublicKey = encode64(await crypto.subtle.exportKey('raw', keys.publicKey));
  signal?.throwIfAborted();
  const { ciphertext, sharedKey } = await encapsulate(kem, signal);
  const secret = new Uint8Array(64);
  try {
    signal?.throwIfAborted();
    if (!(ciphertext instanceof Uint8Array) || ciphertext.length !== 1088 ||
        !(sharedKey instanceof Uint8Array) || sharedKey.length !== 32) throw new Error('Invalid ML-KEM output.');
    const classic = new Uint8Array(await crypto.subtle.deriveBits({ name: 'X25519', public: peer }, keys.privateKey, 256));
    secret.set(classic);
    classic.fill(0);
    secret.set(sharedKey, 32);
    const claim = { v: 2, receiverPublicKey, kemCiphertext: encode64(ciphertext) };
    const info = await request('claim', claim);
    validatePairingInfo(info, { origin, id, ...claim });
    if (info.state !== 'claimed' || info.ipns !== offer.ipns || info.expiresAt !== offer.expiresAt ||
        info.senderPublicKey !== offer.senderPublicKey || info.kemPublicKey !== offer.kemPublicKey ||
        info.kemCiphertext !== claim.kemCiphertext || info.nonce !== undefined || info.ciphertext !== undefined) {
      throw new Error('Hybrid connection details changed.');
    }
    return { info, ...await expandPairingKeys(secret, pairingTranscript(info)) };
  } finally {
    secret.fill(0);
    if (sharedKey instanceof Uint8Array) sharedKey.fill(0);
  }
}

function isTrustedPairingOrigin(origin) {
  const url = new URL(origin);
  return url.protocol === 'https:' || (url.protocol === 'http:' &&
    ['localhost', '127.0.0.1', '[::1]'].includes(url.hostname));
}

function validatePairingInfo(info, expected) {
  const now = Math.floor(Date.now() / 1000);
  if (typeof info.ipns !== 'string' || info.ipns.length > 128 ||
      info.v !== expected.v || info.origin !== expected.origin || info.id !== expected.id ||
      info.receiverPublicKey !== expected.receiverPublicKey || !/^k51[a-z0-9]+$/.test(info.ipns) ||
      !Number.isSafeInteger(info.expiresAt) || info.expiresAt <= now || info.expiresAt > now + 660) {
    throw new Error('This connection link is invalid or expired.');
  }
}
