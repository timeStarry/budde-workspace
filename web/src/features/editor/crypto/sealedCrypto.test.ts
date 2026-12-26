import { describe, expect, it } from 'vitest';
import {
  decryptSealedContent,
  encryptSealedContent,
  SEALED_PBKDF2_ITERATIONS,
} from './sealedCrypto';

describe('sealedCrypto (WebCrypto PBKDF2-SHA256 + AES-256-GCM)', () => {
  const ctx = {
    spaceId: '01SPACE0000000000000000001',
    nodeId: '01NODE00000000000000000001',
    sealedRev: 2,
  };

  it('uses 600,000 PBKDF2 iterations by default', () => {
    expect(SEALED_PBKDF2_ITERATIONS).toBe(600_000);
  });

  it('round-trips UTF-8 Markdown with CJK and emoji cleanly', async () => {
    const sample = '# 绝密笔记 🔐\n\n恢复助记词与内部密钥备注。\n';
    const payload = await encryptSealedContent(sample, 'correct-horse-battery', ctx, {
      hint: '主口令',
      iterations: 1000,
    });
    expect(payload.v).toBe(1);
    expect(payload.alg).toBe('AES-256-GCM');
    expect(payload.kdf).toBe('PBKDF2-SHA256');
    expect(payload.sealed_rev).toBe(2);
    expect(payload.hint).toBe('主口令');
    expect(payload.ciphertext_b64).not.toContain('绝密');

    const decoded = await decryptSealedContent(payload, 'correct-horse-battery', {
      spaceId: ctx.spaceId,
      nodeId: ctx.nodeId,
      currentRevision: 5, // title metadata rename bumped currentRevision without touching payload
    });
    expect(decoded).toBe(sample);
  });

  it('rejects wrong passphrase cleanly', async () => {
    const payload = await encryptSealedContent('secret body', 'passphrase-A', ctx, {
      iterations: 1000,
    });
    await expect(
      decryptSealedContent(payload, 'passphrase-B', {
        spaceId: ctx.spaceId,
        nodeId: ctx.nodeId,
        currentRevision: 2,
      })
    ).rejects.toThrow('口令错误或密文完整性校验失败');
  });

  it('rejects cross-node or cross-space AAD replay attacks', async () => {
    const payload = await encryptSealedContent('bound to node 1', 'strong-pass', ctx, {
      iterations: 1000,
    });
    await expect(
      decryptSealedContent(payload, 'strong-pass', {
        spaceId: ctx.spaceId,
        nodeId: '01NODE00000000000000000099',
        currentRevision: 2,
      })
    ).rejects.toThrow('口令错误或密文完整性校验失败');
    await expect(
      decryptSealedContent(payload, 'strong-pass', {
        spaceId: '01SPACE0000000000000000099',
        nodeId: ctx.nodeId,
        currentRevision: 2,
      })
    ).rejects.toThrow('口令错误或密文完整性校验失败');
  });
});
