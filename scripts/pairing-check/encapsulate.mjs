// Standalone evaluation module. Only the public test vector supplies fixed coins.
export async function encapsulate(wasm, publicKey, fixtureCoins) {
  if (publicKey.byteLength !== 1184 || (fixtureCoins && fixtureCoins.byteLength !== 32)) {
    throw new RangeError('Unexpected ML-KEM-768 input size');
  }
  const { exports } = await WebAssembly.instantiate(wasm);
  const pk = exports.__heap_base.value;
  const seed = pk + 1184;
  const ct = seed + 32;
  const ss = ct + 1088;
  const memory = new Uint8Array(exports.memory.buffer);
  try {
    memory.set(publicKey, pk);
    if (fixtureCoins) memory.set(fixtureCoins, seed);
    else crypto.getRandomValues(memory.subarray(seed, ct));
    if (exports.mlkem_enc_derand(ct, ss, pk, seed) !== 0) throw new Error('ML-KEM rejected key');
    return { ciphertext: memory.slice(ct, ss), sharedKey: memory.slice(ss, ss + 32) };
  } finally {
    memory.fill(0);
  }
}
