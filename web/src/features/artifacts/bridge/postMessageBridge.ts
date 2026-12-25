import type { RefObject } from 'react';

export const ARTIFACT_HEIGHT_MIN = 180;
export const ARTIFACT_INLINE_CARD_MAX = 1600;
export const ARTIFACT_STANDALONE_MAX = 4000;

export function clampArtifactHeight(
  height: number,
  context: 'inline_card' | 'standalone'
): number {
  const max = context === 'inline_card' ? ARTIFACT_INLINE_CARD_MAX : ARTIFACT_STANDALONE_MAX;
  return Math.min(max, Math.max(ARTIFACT_HEIGHT_MIN, Math.round(height)));
}

/**
 * Validates and handles budde:artifact:resize messages without mutating Markdown
 * or setting dirty state.
 */
export function handleArtifactMessageEvent(
  event: Pick<MessageEvent, 'source' | 'origin' | 'data'>,
  iframeWin: Window | null,
  expectedOrigin: string | 'null',
  context: 'inline_card' | 'standalone',
  onEphemeralResize: (clampedHeight: number) => void
): boolean {
  if (!iframeWin || event.source !== iframeWin) return false;
  if (event.origin !== expectedOrigin) return false;
  const data = event.data as unknown;
  if (
    typeof data === 'object' &&
    data !== null &&
    (data as { type?: unknown }).type === 'budde:artifact:resize' &&
    typeof (data as { height?: unknown }).height === 'number' &&
    Number.isFinite((data as { height: number }).height)
  ) {
    onEphemeralResize(clampArtifactHeight((data as { height: number }).height, context));
    return true;
  }
  return false;
}

export function attachArtifactMessageBridge(
  iframeRef: RefObject<HTMLIFrameElement | null>,
  expectedOrigin: string | 'null',
  context: 'inline_card' | 'standalone',
  onEphemeralResize: (clampedHeight: number) => void
): () => void {
  const listener = (event: MessageEvent) => {
    handleArtifactMessageEvent(
      event,
      iframeRef.current?.contentWindow ?? null,
      expectedOrigin,
      context,
      onEphemeralResize
    );
  };
  window.addEventListener('message', listener);
  return () => window.removeEventListener('message', listener);
}

export function postThemeSyncToArtifact(
  iframe: HTMLIFrameElement | null,
  targetOrigin: string | 'null',
  theme: 'light' | 'dark'
): void {
  if (!iframe?.contentWindow) return;
  const resolved = targetOrigin === 'null' ? '*' : targetOrigin;
  iframe.contentWindow.postMessage({ type: 'budde:theme:sync', theme }, resolved);
}
