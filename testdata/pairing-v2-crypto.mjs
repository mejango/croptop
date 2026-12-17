// Test-only WebCrypto reference shared by the static vector and local exchange.
const { subtle } = crypto;
export async function derivePairingV2(i, classic, pq) {
  if (i.v !== 2) throw new Error('Unsupported version');
  const aad = Buffer.from(['croptop-pairing-v2', i.origin, i.id, i.ipns, i.expiresAt,
    i.senderPublicKey, i.kemPublicKey, i.receiverPublicKey, i.kemCiphertext].join('\n'));
  const salt = await subtle.digest('SHA-256', aad);
  const ikm = await subtle.importKey('raw', Buffer.concat([Buffer.from(classic), Buffer.from(pq)]), 'HKDF', false, ['deriveBits']);
  const derive = (label, bits) => subtle.deriveBits({
    name: 'HKDF', hash: 'SHA-256', salt, info: Buffer.from('croptop-pairing-' + label + '-v2'),
  }, ikm, bits);
  const key = await derive('key', 256);
  const code = new DataView(await derive('code', 32)).getUint32(0) % 100000000;
  const aes = await subtle.importKey('raw', key, 'AES-GCM', false, ['decrypt']);
  const decrypt = async envelope => {
    const plaintext = await subtle.decrypt({ name: 'AES-GCM', iv: Buffer.from(envelope.nonce, 'base64'),
      additionalData: aad }, aes, Buffer.from(envelope.ciphertext, 'base64'));
    return Buffer.from(plaintext).toString();
  };
  return { decrypt, code: String(code).padStart(8, '0'), key };
}
