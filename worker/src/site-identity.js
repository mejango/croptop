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
  if (!ipns || ipns[0] !== "k") return null;
  const b = base36Decode(ipns.slice(1));
  // 01 72 | 00 <len> | 08 01 12 20 <32 bytes>
  if (b[0] !== 0x01 || b[1] !== 0x72 || b[2] !== 0x00 || b[4] !== 0x08 || b[5] !== 0x01 || b[6] !== 0x12 || b[7] !== 0x20) return null;
  const key = b.slice(8, 40);
  return key.length === 32 ? key : null;
}

async function verify(ipns, message, sigB64) {
  try {
    const pub = publicKeyOf(ipns);
    if (!pub || !sigB64) return false;
    const key = await crypto.subtle.importKey("raw", pub, { name: "Ed25519" }, false, ["verify"]);
    const sig = Uint8Array.from(atob(sigB64), (c) => c.charCodeAt(0));
    return crypto.subtle.verify({ name: "Ed25519" }, key, sig, new TextEncoder().encode(message));
  } catch (e) {
    console.log("verify failed:", e.message);
    return false;
  }
}

export { publicKeyOf, verify, base36Decode };
