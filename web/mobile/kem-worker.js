/* kem.bin uses mlkem-native v2.1.0 under the ISC license.
Copyright (c) 2021-2022 Arm Limited
Copyright (c) 2022 Arm Limited
Copyright (c) 2022 Hanno Becker
Copyright (c) 2022 Matthias Kannwischer
Copyright (c) 2023 Amin Abdulrahman, Matthias Kannwischer
Copyright (c) 2025 Arm Limited
Copyright (c) 2026 Arm Limited
Copyright (c) IBM Corp. 2025, 2026
Copyright (c) The mldsa-native project authors
Copyright (c) The mlkem-native project authors

Permission to use, copy, modify, and/or distribute this software for any purpose
with or without fee is hereby granted, provided that the above copyright notice
and this permission notice appear in all copies.

THE SOFTWARE IS PROVIDED "AS IS" AND THE AUTHOR DISCLAIMS ALL WARRANTIES WITH
REGARD TO THIS SOFTWARE INCLUDING ALL IMPLIED WARRANTIES OF MERCHANTABILITY AND
FITNESS. IN NO EVENT SHALL THE AUTHOR BE LIABLE FOR ANY SPECIAL, DIRECT,
INDIRECT, OR CONSEQUENTIAL DAMAGES OR ANY DAMAGES WHATSOEVER RESULTING FROM LOSS
OF USE, DATA OR PROFITS, WHETHER IN AN ACTION OF CONTRACT, NEGLIGENCE OR OTHER
TORTIOUS ACTION, ARISING OUT OF OR IN CONNECTION WITH THE USE OR PERFORMANCE OF
THIS SOFTWARE.
*/
export async function encapsulate(wasm, publicKey) {
  if (publicKey.byteLength !== 1184) {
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
    crypto.getRandomValues(memory.subarray(seed, ct));
    if (exports.mlkem_enc_derand(ct, ss, pk, seed) !== 0) throw new Error('ML-KEM rejected key');
    return { ciphertext: memory.slice(ct, ss), sharedKey: memory.slice(ss, ss + 32) };
  } finally {
    memory.fill(0);
  }
}

// One module worker per exchange. No network access or caller-supplied randomness.
if (typeof self !== 'undefined') self.onmessage = async ({data}) => {
  try {
    const result = await encapsulate(await WebAssembly.compile(data.wasm), data.key);
    self.postMessage(result, [result.sharedKey.buffer, result.ciphertext.buffer]);
  } catch {
    self.postMessage(null);
  }
};
