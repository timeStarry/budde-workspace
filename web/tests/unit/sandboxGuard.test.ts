import { describe, expect, it, vi } from 'vitest';
import { isSafeHttpUrl, validateSandboxAttributes } from '../../src/features/artifacts/bridge/sandboxOriginGuard.ts';
import {
  ARTIFACT_INLINE_CARD_MAX,
  ARTIFACT_STANDALONE_MAX,
  clampArtifactHeight,
  handleArtifactMessageEvent,
} from '../../src/features/artifacts/bridge/postMessageBridge.ts';

describe('sandboxOriginGuard', () => {
  it('permits allow-same-origin only for multi_file Track A on disjoint origin and strips dangerous flags', () => {
    const res = validateSandboxAttributes(
      {
        bundle_kind: 'multi_file',
        isolation_track: 'ephemeral_subdomain',
        entry_url: 'https://art-abc.artifacts-sandbox.example/index.html',
        sandbox_attr: 'allow-scripts allow-same-origin allow-forms allow-top-navigation allow-popups allow-downloads',
      },
      'https://app.budde.example'
    );
    expect(res.sandboxAttr).toBe('allow-scripts allow-downloads allow-same-origin');
    expect(res.expectedMessageOrigin).toBe('https://art-abc.artifacts-sandbox.example');
  });

  it('strips allow-same-origin for single_file even on Track A', () => {
    const res = validateSandboxAttributes(
      {
        bundle_kind: 'single_file',
        isolation_track: 'ephemeral_subdomain',
        entry_url: 'https://art-abc.artifacts-sandbox.example/index.html',
        sandbox_attr: 'allow-scripts allow-same-origin',
      },
      'https://app.budde.example'
    );
    expect(res.sandboxAttr).toBe('allow-scripts');
    expect(res.expectedMessageOrigin).toBe('null');
  });

  it('strips allow-same-origin for Track B opaque null origin or parent/child domain overlap', () => {
    const trackB = validateSandboxAttributes(
      {
        bundle_kind: 'multi_file',
        isolation_track: 'opaque_null_origin',
        entry_url: 'https://sandbox.example/index.html',
        sandbox_attr: 'allow-scripts allow-same-origin allow-forms',
      },
      'https://app.budde.example'
    );
    expect(trackB.sandboxAttr).toBe('allow-scripts');
    expect(trackB.expectedMessageOrigin).toBe('null');

    const overlap = validateSandboxAttributes(
      {
        bundle_kind: 'multi_file',
        isolation_track: 'ephemeral_subdomain',
        entry_url: 'https://art.app.budde.example/index.html',
        sandbox_attr: 'allow-scripts allow-same-origin',
      },
      'https://app.budde.example'
    );
    expect(overlap.sandboxAttr).toBe('allow-scripts');
    expect(overlap.expectedMessageOrigin).toBe('null');
  });

  it('rejects non-http(s) URLs in isSafeHttpUrl and validateSandboxAttributes', () => {
    expect(isSafeHttpUrl('https://sbx.example.com/a/index.html')).toBe(true);
    expect(isSafeHttpUrl('http://127.0.0.1:8082/a/index.html')).toBe(true);
    expect(isSafeHttpUrl('javascript:alert(1)')).toBe(false);
    expect(isSafeHttpUrl('data:text/html,<script>alert(1)</script>')).toBe(false);
    expect(isSafeHttpUrl('vbscript:msgbox(1)')).toBe(false);
    expect(isSafeHttpUrl('')).toBe(false);

    const badProto = validateSandboxAttributes(
      {
        bundle_kind: 'multi_file',
        isolation_track: 'ephemeral_subdomain',
        entry_url: 'javascript:alert(1)',
        sandbox_attr: 'allow-scripts allow-same-origin',
      },
      'https://app.budde.example'
    );
    expect(badProto.sandboxAttr).toBe('allow-scripts');
    expect(badProto.expectedMessageOrigin).toBe('null');
  });
});

describe('postMessageBridge', () => {
  it('clamps resize heights to inline (1600) and standalone (4000) limits', () => {
    expect(clampArtifactHeight(50, 'inline_card')).toBe(180);
    expect(clampArtifactHeight(2500, 'inline_card')).toBe(ARTIFACT_INLINE_CARD_MAX);
    expect(clampArtifactHeight(9000, 'standalone')).toBe(ARTIFACT_STANDALONE_MAX);
  });

  it('rejects messages with wrong source or origin and accepts valid resize frames', () => {
    const fakeIframeWin = {} as Window;
    const otherWin = {} as Window;
    const cb = vi.fn();

    expect(
      handleArtifactMessageEvent(
        { source: otherWin, origin: 'null', data: { type: 'budde:artifact:resize', height: 500 } },
        fakeIframeWin,
        'null',
        'inline_card',
        cb
      )
    ).toBe(false);

    expect(
      handleArtifactMessageEvent(
        { source: fakeIframeWin, origin: 'https://evil.example', data: { type: 'budde:artifact:resize', height: 500 } },
        fakeIframeWin,
        'null',
        'inline_card',
        cb
      )
    ).toBe(false);

    expect(
      handleArtifactMessageEvent(
        { source: fakeIframeWin, origin: 'null', data: { type: 'budde:artifact:resize', height: 2200 } },
        fakeIframeWin,
        'null',
        'inline_card',
        cb
      )
    ).toBe(true);
    expect(cb).toHaveBeenCalledWith(1600);
  });
});
