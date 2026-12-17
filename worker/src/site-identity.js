import { ml_dsa65 } from "@noble/post-quantum/ml-dsa.js";
// ---------- crypto: the site's ed25519 key lives inside its IPNS name

const B36 = "0123456789abcdefghijklmnopqrstuvwxyz";
function base36Decode(s) {
  let n = 0n;
  for (const c of s) {
    const d = B36.indexOf(c);
    if (d < 0) throw new Error("bad base36");
    n = n * 36n + BigInt(d);
  }
  const out = [];
  while (n > 0n) { out.unshift(Number(n & 255n)); n >>= 8n; }
  return Uint8Array.from(out);
}

// k51... = base36 of CIDv1(libp2p-key, identity multihash(protobuf PublicKey{Ed25519, 32 bytes}))
function publicKeyOf(ipns) {
  if (typeof ipns !== "string" || !/^k51[a-z0-9]{59}$/.test(ipns)) return null;
  const b = base36Decode(ipns.slice(1));
  // 01 72 | 00 <len> | 08 01 12 20 <32 bytes>
  if (b.length !== 40 || b[3] !== 36 || b[0] !== 0x01 || b[1] !== 0x72 || b[2] !== 0x00 || b[4] !== 0x08 || b[5] !== 0x01 || b[6] !== 0x12 || b[7] !== 0x20) return null;
  const key = b.slice(8, 40);
  return key.length === 32 ? key : null;
}

const utf8 = (s) => new TextEncoder().encode(s);
const concat = (...parts) => {
  const out = new Uint8Array(parts.reduce((size, p) => size + p.length, 0));
  let offset = 0;
  for (const part of parts) { out.set(part, offset); offset += part.length; }
  return out;
};
const same = (a, b) => a.length === b.length && a.every((byte, i) => b[i] === byte);
function requireValid(ok) {
  if (!ok) throw new Error("Invalid site identity");
}
function unpack(value) {
  requireValid(typeof value === "string" && value.length <= 32768);
  const bytes = Uint8Array.from(atob(value), c => c.charCodeAt(0));
  requireValid(btoa(String.fromCharCode(...bytes)) === value);
  return bytes;
}
async function checkEd(ipns, message, signature) {
  const pub = publicKeyOf(ipns);
  requireValid(pub && signature.length === 64);
  const key = await crypto.subtle.importKey("raw", pub, { name: "Ed25519" }, false, ["verify"]);
  requireValid(await crypto.subtle.verify("Ed25519", key, signature, message));
}
async function verify(ipns, message, sigB64) {
  try {
    await checkEd(ipns, utf8(message), unpack(sigB64));
    return true;
  } catch { return false; }
}
export { publicKeyOf, verify, base36Decode, concat, same, utf8, checkEd, unpack, prefixed, checkPQ };

// Both envelopes and bodies have short, fixed maps with consecutive integer
// keys. Read fields in canonical order. No tags, floats or indefinite lengths.
function reader(bytes) {
  requireValid(bytes instanceof Uint8Array && bytes.length <= 24576);
  let pos = 0;
  function take(n) {
    requireValid(n <= bytes.length - pos);
    pos += n;
    return bytes.subarray(pos - n, pos);
  }
  function number(major) {
    const first = take(1)[0];
    requireValid((first >> 5) === major);
    const low = first & 31;
    if (low < 24) return low;
    requireValid(low <= 27);
    let value = 0;
    for (const b of take(1 << (low - 24))) value = value * 256 + b;
    requireValid(Number.isSafeInteger(value) && value >= [24, 256, 65536, 4294967296][low - 24]);
    return value;
  }
  const size = number(5);
  return {
    size,
    key(n) { requireValid(number(0) === n); },
    bytes() { return take(number(2)); },
    string() { return new TextDecoder("utf-8", { fatal: true, ignoreBOM: true }).decode(take(number(3))); },
    uint() { return number(0); },
    end() { requireValid(pos === bytes.length); },
  };
}
function envelope(raw, rebind) {
  const r = reader(raw);
  requireValid(r.size === 3 || (rebind && r.size === 4));
  r.key(1); const body = r.bytes();
  r.key(2); const ed = r.bytes();
  r.key(3); const pq = r.bytes();
  let previous;
  if (r.size === 4) { r.key(4); previous = r.bytes(); requireValid(previous.length === 3309); }
  r.end();
  return { body, ed, pq, previous };
}
const prefixed = (domain, message) => concat(utf8(domain), Uint8Array.of(0), message);
function checkPQ(domain, message, signature, publicKey) {
  requireValid(signature.length === 3309 && ml_dsa65.verify(signature, prefixed(domain, message), publicKey, { context: utf8(domain) }));
}
const bindingDomain = "croptop-site-binding-v1";
export async function verifyBinding(ipns, raw) {
  const { body, ed, pq, previous } = envelope(raw, true);
  const r = reader(body);
  requireValid(r.size === 6 && publicKeyOf(ipns));
  r.key(1); requireValid(r.uint() === 1);
  r.key(2); requireValid(same(r.bytes(), base36Decode(ipns.slice(1))));
  r.key(3); requireValid(r.string() === "ML-DSA-65");
  r.key(4); const publicKey = r.bytes();
  r.key(5); const created = r.uint();
  r.key(6); const seq = r.uint();
  r.end();
  requireValid(publicKey.length === 1952 && created > 0 && seq > 0 && (seq > 1) === !!previous);
  await checkEd(ipns, prefixed(bindingDomain, body), ed);
  checkPQ(bindingDomain, body, pq, publicKey);
  return { publicKey, seq, created, body, previous };
}
export async function authorization(binding, msg) {
  if (!binding?.length) return msg;
  const digest = await crypto.subtle.digest("SHA-256", binding);
  return prefixed("croptop-site-auth-v1", concat(new Uint8Array(digest), msg));
}

async function checkPin(ipns, pinned, raw) {
  const next = await verifyBinding(ipns, raw);
  if (pinned && !same(raw, pinned)) {
    const old = await verifyBinding(ipns, pinned);
    if (!same(next.body, old.body)) {
      requireValid(next.seq > old.seq && next.created >= old.created && next.previous);
      checkPQ(bindingDomain, next.body, next.previous, old.publicKey);
    }
  }
  return next;
}

export async function verifyRequest(ipns, domain, msg, sig, binding, sigPQ, pin) {
  if ((binding === undefined || binding === "") && (sigPQ === undefined || sigPQ === "") && !pin) return verify(ipns, msg, sig);
  try {
    const raw = unpack(binding);
    const payload = await authorization(raw, utf8(msg));
    await checkEd(ipns, payload, unpack(sig));
    const next = await checkPin(ipns, pin && unpack(pin), raw);
    checkPQ(domain, payload, unpack(sigPQ), next.publicKey);
    return true;
  } catch { return false; }
}

export async function verifyMove(from, pin, statement) {
  const old = await verifyBinding(from, unpack(pin));
  const { body, ed, pq } = envelope(unpack(statement), false);
  const domain = "croptop-site-succession-v1";
  await checkEd(from, prefixed(domain, body), ed);
  checkPQ(domain, body, pq, old.publicKey);
  const r = reader(body);
  requireValid(r.size === 6);
  r.key(1); requireValid(r.uint() === 1);
  r.key(2); requireValid(same(r.bytes(), base36Decode(from.slice(1))));
  r.key(3); const cid = r.bytes();
  requireValid(cid.length === 40);
  let n = 0n;
  for (const byte of cid) n = (n << 8n) | BigInt(byte);
  const to = "k" + n.toString(36);
  requireValid(to !== from && publicKeyOf(to) && same(cid, base36Decode(to.slice(1))));
  r.key(4); const binding = r.bytes();
  r.key(5); const created = r.uint();
  r.key(6); requireValid(["rotate", "compromise", "upgrade"].includes(r.string()));
  r.end();
  const next = await verifyBinding(to, binding);
  requireValid(created >= old.created && created >= next.created);
  return { to, binding: btoa(String.fromCharCode(...binding)) };
}

export async function compatibleBinding(ipns, pin, binding) {
  try {
    await checkPin(ipns, pin && unpack(pin), unpack(binding));
    return true;
  } catch { return false; }
}

// SignatureV2 covers Data, not the optional legacy protobuf fields. Both
// desktop (V1+V2) and phone (V2 only) must agree with the dual-signed head.
export async function matchesRecord(ipns, cid, seq, record) {
  try {
    const { signature, data, value, sequence } = record;
    requireValid(data && signature);
    await checkEd(ipns, concat(utf8("ipns-signature:"), data), signature);
    const r = reader(data);
    requireValid(r.size === 5 && r.string() === "TTL");
    r.uint();
    requireValid(r.string() === "Value" && same(r.bytes(), utf8("/ipfs/" + cid)));
    requireValid(r.string() === "Sequence" && r.uint() === seq);
    requireValid(r.string() === "Validity" && Date.parse(new TextDecoder().decode(r.bytes())) > Date.now());
    requireValid(r.string() === "ValidityType" && r.uint() === 0);
    r.end();
    return (value === undefined || value === "/ipfs/" + cid) && (sequence === undefined || sequence === seq);
  } catch { return false; }
}

export function sameBindingBody(left, right) {
  return same(envelope(unpack(left), true).body, envelope(unpack(right), true).body);
}
