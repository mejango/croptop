// Shared IPNS co-signature profile for phone signing and host verification.
import { ml_dsa65 } from '@noble/post-quantum/ml-dsa.js';
import { base36Decode, checkEd, concat, publicKeyOf, same, utf8, verifyBinding } from './site-identity.js';

const context = utf8('ipns-ml-dsa-65-v1');
const prefix = utf8('ipns-signature:');
const field = '_ipnsMLDSA65v1';
const ttl = 60000000000n;
const sigLen = 3309;
function check(ok) {
  if (!ok) throw new Error('Invalid IPNS co-signature record');
}

function sequenceOf(value) {
  check(typeof value === 'bigint' || (typeof value === 'string' && /^[1-9][0-9]{0,18}$/.test(value)));
  const n = BigInt(value);
  check(n > 0n && n < (1n << 63n));
  return n;
}

// CIDv1 raw or dag-pb with a 32-byte SHA-256 digest, unpadded base32.
// The seventh symbol after b begins with the last two bits of 0x20.
function validCID(cid) {
  return typeof cid === 'string' && /^baf(?:kre|ybe)i[a-h][a-z2-7]{50}[aeimquy4]$/.test(cid);
}

function validate({ name, cid, sequence, validity }) {
  check(publicKeyOf(name) && validCID(cid));
  check(typeof validity === 'string' && /^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d{0,8}[1-9])?Z$/.test(validity));
  const ms = Date.parse(validity);
  check(ms > Date.now() && new Date(ms).toISOString().slice(0, 19) === validity.slice(0, 19));
  return sequenceOf(sequence);
}

// This profile has six ordered DAG-CBOR fields and no optional extensions.
function header(type, n) {
  if (n < 24n) return Uint8Array.of(type | Number(n));
  const width = n <= 255n ? 1 : n <= 65535n ? 2 : n <= 4294967295n ? 4 : 8;
  const bytes = new Uint8Array(8);
  new DataView(bytes.buffer).setBigUint64(0, BigInt(n));
  return concat(Uint8Array.of(type | (24 + Math.log2(width))), bytes.subarray(8 - width));
}
function string(value, type = 0x60) {
  const bytes = utf8(value);
  return concat(header(type, bytes.length), bytes);
}
const fixed = concat(string('TTL'), header(0, ttl), string('Value'));
const seqKey = string('Sequence');
const eolKey = string('Validity');
const validityType = concat(string('ValidityType'), Uint8Array.of(0));
const suffix = concat(validityType, string(field), header(0x40, sigLen));
function body({ cid, validity }, seq) {
  return concat(fixed, string('/ipfs/' + cid, 0x40), seqKey, header(0, seq), eolKey, string(validity, 0x40));
}
function inner(name, fields) {
  return concat(context, Uint8Array.of(0), base36Decode(name.slice(1)), prefix,
    Uint8Array.of(0xa5), fields, validityType);
}
function outer(fields, proof) {
  return concat(Uint8Array.of(0xa6), fields, suffix, proof);
}
function envelope(signature, data) {
  // The only allowed protobuf fields are SignatureV2 (8) and Data (9).
  check(data.length >= 128 && data.length + 69 <= 10240);
  return concat(Uint8Array.of(0x42, 64), signature,
    Uint8Array.of(0x4a, 128 | (data.length & 127), data.length >> 7), data);
}

export async function signRecord(update, edKey, mlSecretKey, trustedBinding) {
  const { name } = update;
  const fields = body(update, validate(update));
  const proof = ml_dsa65.sign(inner(name, fields), mlSecretKey, { context });
  const data = outer(fields, proof);
  const signature = await crypto.subtle.sign('Ed25519', edKey, concat(prefix, data));
  const record = envelope(new Uint8Array(signature), data);
  await verifyRecord(record, name, trustedBinding);
  return record;
}

// Locate the variable fields. Re-encoding and comparing the entire envelope
// below rejects non-minimal lengths, extra fields, wrong types and order.
function parse(data) {
  const view = new DataView(data.buffer, data.byteOffset, data.byteLength);
  let pos = 1 + fixed.length;
  function integer(major) {
    const tag = view.getUint8(pos++);
    check((tag & 0xe0) === major && (tag & 31) <= 27);
    if ((tag & 31) < 24) return BigInt(tag & 31);
    const width = 1 << ((tag & 31) - 24);
    let value = 0n;
    for (let i = 0; i < width; i++) value = (value << 8n) | BigInt(view.getUint8(pos++));
    return value;
  }
  function read() {
    const n = integer(0x40);
    check(n <= 128n);
    const start = pos;
    pos += Number(n);
    return new TextDecoder('utf-8', { fatal: true }).decode(data.subarray(start, pos));
  }
  const cid = read().slice('/ipfs/'.length);
  pos += seqKey.length;
  const sequence = integer(0);
  pos += eolKey.length;
  return { cid, sequence, validity: read() };
}

function checkFloor({ cid, sequence }, previous) {
  if (previous === null) return;
  const floor = sequenceOf(previous.sequence);
  check(validCID(previous.cid) && sequence >= floor);
  if (sequence === floor && cid !== previous.cid) throw new Error('Conflicting authenticated IPNS destinations');
}

// Supply an independently trusted binding, never one fetched with the record.
export async function verifyRecord(raw, name, trustedBinding, previous = null) {
  check(raw instanceof Uint8Array && raw.length <= 10240 && raw.length > sigLen + 69);
  const record = Uint8Array.from(raw);
  const signature = record.subarray(2, 66);
  const data = record.subarray(69);
  const proof = data.subarray(-sigLen);
  const update = { name, ...parse(data) };
  const seq = validate(update);
  const fields = body(update, seq);
  check(same(envelope(signature, outer(fields, proof)), record));
  checkFloor(update, previous);
  check(trustedBinding instanceof Uint8Array && trustedBinding.length <= 24576);
  const binding = Uint8Array.from(trustedBinding);
  await checkEd(name, concat(prefix, data), signature);
  const pin = await verifyBinding(name, binding);
  check(ml_dsa65.verify(proof, inner(name, fields), pin.publicKey, { context }));
  return update;
}

// Select only authenticated destinations. The caller owns durable storage and
// must compare against its latest checkpoint again when committing the result.
export async function selectHead(records, name, trustedBinding, previous = null) {
  check(Array.isArray(records) && records.length <= 20);
  check(trustedBinding instanceof Uint8Array && trustedBinding.length <= 24576);
  const pin = Uint8Array.from(trustedBinding);
  let best = null;
  let conflict = false;
  for (const raw of records) {
    let candidate;
    try {
      candidate = await verifyRecord(raw, name, pin);
    } catch {
      continue;
    }
    if (!best || candidate.sequence > best.sequence) {
      best = candidate;
      conflict = false;
    } else if (candidate.sequence === best.sequence) {
      if (candidate.cid !== best.cid) conflict = true;
      else if (Date.parse(candidate.validity) > Date.parse(best.validity)) best = candidate;
    }
  }
  if (!best || Date.parse(best.validity) <= Date.now()) throw new Error('No current authenticated IPNS update');
  checkFloor(best, previous);
  if (conflict) throw new Error('Conflicting authenticated IPNS destinations');
  return { cid: best.cid, sequence: best.sequence };
}
