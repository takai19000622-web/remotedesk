/**
 * Web Crypto PBKDF2-HMAC-SHA256 + HMAC-SHA256 implementation matching Go pkg/protocol/auth.go.
 * Keeps plaintext passwords completely off the wire — even the Signaling Server cannot see them.
 */

function hexToBytes(hex: string): Uint8Array {
  const clean = hex.trim();
  const out = new Uint8Array(clean.length / 2);
  for (let i = 0; i < out.length; i++) {
    out[i] = parseInt(clean.slice(i * 2, i * 2 + 2), 16);
  }
  return out;
}

function bytesToHex(bytes: Uint8Array): string {
  return Array.from(bytes, (b) => b.toString(16).padStart(2, '0')).join('');
}

export async function computeAuthProof(
  password: string,
  saltHex: string,
  iterations: number,
  nonceHex: string,
  sessionId: string
): Promise<string> {
  const subtle = globalThis.crypto.subtle;
  const encoder = new TextEncoder();

  const baseKey = await subtle.importKey(
    'raw',
    encoder.encode(password),
    'PBKDF2',
    false,
    ['deriveBits']
  );

  const saltBytes = hexToBytes(saltHex);
  const derivedBits = await subtle.deriveBits(
    {
      name: 'PBKDF2',
      salt: saltBytes.buffer as ArrayBuffer,
      iterations: iterations > 0 ? iterations : 100_000,
      hash: 'SHA-256',
    },
    baseKey,
    256
  );

  const hmacKey = await subtle.importKey(
    'raw',
    derivedBits,
    { name: 'HMAC', hash: 'SHA-256' },
    false,
    ['sign']
  );

  const message = encoder.encode(`${nonceHex}:${sessionId}`);
  const sig = await subtle.sign('HMAC', hmacKey, message);
  return bytesToHex(new Uint8Array(sig));
}
