import type { SealedPayload } from '../../../shared/api/types';

export const SEALED_PBKDF2_ITERATIONS = 600_000;
export const SEALED_IDLE_LOCK_MS = 15 * 60 * 1000;

export interface SealedCryptoContext {
  spaceId: string;
  nodeId: string;
  sealedRev: number;
}

function bytesToBase64(bytes: Uint8Array): string {
  let binary = '';
  const chunkSize = 0x8000;
  for (let i = 0; i < bytes.length; i += chunkSize) {
    binary += String.fromCharCode(...bytes.subarray(i, i + chunkSize));
  }
  return btoa(binary);
}

function base64ToBytes(b64: string): Uint8Array<ArrayBuffer> {
  const binary = atob(b64.trim());
  const buf = new ArrayBuffer(binary.length);
  const out = new Uint8Array(buf);
  for (let i = 0; i < binary.length; i++) {
    out[i] = binary.charCodeAt(i);
  }
  return out;
}

export function buildSealedAad(ctx: SealedCryptoContext): Uint8Array<ArrayBuffer> {
  const raw = new TextEncoder().encode(`budde:sealed:v1|${ctx.spaceId}|${ctx.nodeId}|${ctx.sealedRev}`);
  const copy = new Uint8Array(new ArrayBuffer(raw.byteLength));
  copy.set(raw);
  return copy;
}

async function deriveAesKey(
  passphrase: string,
  salt: Uint8Array<ArrayBuffer>,
  iterations: number,
  usage: KeyUsage
): Promise<CryptoKey> {
  if (!globalThis.crypto?.subtle) {
    throw new Error('当前浏览器环境不支持 WebCrypto（需通过 HTTPS 或 localhost 访问）');
  }
  const passBytes = new TextEncoder().encode(passphrase);
  const keyMaterial = await globalThis.crypto.subtle.importKey('raw', passBytes, 'PBKDF2', false, ['deriveKey']);
  return globalThis.crypto.subtle.deriveKey(
    {
      name: 'PBKDF2',
      salt,
      iterations,
      hash: 'SHA-256',
    },
    keyMaterial,
    { name: 'AES-GCM', length: 256 },
    false,
    [usage]
  );
}

/**
 * Encrypts UTF-8 Markdown content strictly in the browser using PBKDF2-SHA256 + AES-256-GCM
 * with AAD bound to (spaceId, nodeId, sealedRev). Fresh random salt and 96-bit nonce are
 * generated on every call.
 */
export async function encryptSealedContent(
  plaintext: string,
  passphrase: string,
  ctx: SealedCryptoContext,
  opts?: { hint?: string; iterations?: number }
): Promise<SealedPayload> {
  if (!passphrase || passphrase.length < 4) {
    throw new Error('加密口令至少需要 4 位字符');
  }
  const iterations = opts?.iterations ?? SEALED_PBKDF2_ITERATIONS;
  const salt = new Uint8Array(new ArrayBuffer(16));
  const nonce = new Uint8Array(new ArrayBuffer(12));
  globalThis.crypto.getRandomValues(salt);
  globalThis.crypto.getRandomValues(nonce);

  const key = await deriveAesKey(passphrase, salt, iterations, 'encrypt');
  const aad = buildSealedAad(ctx);
  const plainBytes = new TextEncoder().encode(plaintext);

  const cipherBuf = await globalThis.crypto.subtle.encrypt(
    { name: 'AES-GCM', iv: nonce, additionalData: aad },
    key,
    plainBytes
  );

  const hint = opts?.hint?.trim();
  const payload: SealedPayload = {
    v: 1,
    alg: 'AES-256-GCM',
    kdf: 'PBKDF2-SHA256',
    iterations,
    sealed_rev: ctx.sealedRev,
    salt_b64: bytesToBase64(salt),
    nonce_b64: bytesToBase64(nonce),
    ciphertext_b64: bytesToBase64(new Uint8Array(cipherBuf)),
  };
  if (hint) {
    payload.hint = hint.slice(0, 120);
  }
  return payload;
}

/**
 * Decrypts a SealedPayload in the browser using the user's passphrase and AAD context.
 * Rejects wrong passphrases, corrupted ciphertexts, or cross-node/cross-space replay attempts.
 */
export async function decryptSealedContent(
  payload: SealedPayload,
  passphrase: string,
  ctx: { spaceId: string; nodeId: string; currentRevision: number }
): Promise<string> {
  if (!payload || payload.v !== 1 || payload.alg !== 'AES-256-GCM' || payload.kdf !== 'PBKDF2-SHA256') {
    throw new Error('不支持的密文信封格式');
  }
  if (!passphrase) {
    throw new Error('请输入解锁口令');
  }
  const sealedRev = payload.sealed_rev ?? ctx.currentRevision;
  const salt = base64ToBytes(payload.salt_b64);
  const nonce = base64ToBytes(payload.nonce_b64);
  const ciphertext = base64ToBytes(payload.ciphertext_b64);

  const key = await deriveAesKey(passphrase, salt, payload.iterations, 'decrypt');
  const aad = buildSealedAad({
    spaceId: ctx.spaceId,
    nodeId: ctx.nodeId,
    sealedRev,
  });

  try {
    const plainBuf = await globalThis.crypto.subtle.decrypt(
      { name: 'AES-GCM', iv: nonce, additionalData: aad },
      key,
      ciphertext
    );
    return new TextDecoder().decode(plainBuf);
  } catch {
    throw new Error('口令错误或密文完整性校验失败');
  }
}
