import { TAB_CLIENT_ID } from './client';
import type { WorkspaceRealtimeEvent } from './types';

export type SseStatus = 'connecting' | 'connected' | 'reconnecting' | 'offline';

export interface RealtimeCallbacks {
  onStatus: (status: SseStatus) => void;
  onEvent: (evt: WorkspaceRealtimeEvent) => void;
  onFullResync: () => void;
  onUnauthorized?: () => void;
}

/**
 * Fetch-based SSE client using HttpOnly same-origin cookies (no query tokens).
 * Supports Last-Event-ID catch-up and skips self-origin echoes cleanly.
 */
export function startRealtimeStream(callbacks: RealtimeCallbacks): () => void {
  let stopped = false;
  let lastEventSeq = 0;
  let abortCtrl: AbortController | null = null;
  let backoffTimer: ReturnType<typeof setTimeout> | null = null;
  let backoffMs = 500;
  const seenIds = new Set<string>();

  const recordSeen = (id: string) => {
    if (seenIds.size > 1024) {
      const first = seenIds.values().next().value;
      if (first) seenIds.delete(first);
    }
    seenIds.add(id);
  };

  async function loop() {
    while (!stopped) {
      callbacks.onStatus(lastEventSeq > 0 ? 'reconnecting' : 'connecting');
      abortCtrl = new AbortController();
      try {
        const headers: Record<string, string> = {};
        if (lastEventSeq > 0) {
          headers['Last-Event-ID'] = String(lastEventSeq);
        }
        const res = await fetch('/api/v1/events/stream', {
          headers,
          credentials: 'same-origin',
          signal: abortCtrl.signal,
        });
        if (res.status === 401) {
          stopped = true;
          callbacks.onStatus('offline');
          callbacks.onUnauthorized?.();
          return;
        }
        if (!res.ok || !res.body) {
          throw new Error(`SSE HTTP ${res.status}`);
        }
        callbacks.onStatus('connected');
        backoffMs = 500;

        const reader = res.body.getReader();
        const decoder = new TextDecoder();
        let buffer = '';
        let curEvent = '';
        let curData = '';
        let curId = '';

        const dispatchFrame = () => {
          if (curEvent === 'sync.full_resync_required') {
            callbacks.onFullResync();
          } else if (curData) {
            try {
              const parsed = JSON.parse(curData) as WorkspaceRealtimeEvent;
              if (parsed.event_seq > lastEventSeq) {
                lastEventSeq = parsed.event_seq;
              }
              if (parsed.event_id && !seenIds.has(parsed.event_id)) {
                recordSeen(parsed.event_id);
                if (parsed.origin_client_id !== TAB_CLIENT_ID) {
                  callbacks.onEvent(parsed);
                }
              }
            } catch {
              // ignore malformed frame
            }
          }
          if (curId) {
            const parsedId = Number(curId);
            if (Number.isFinite(parsedId) && parsedId > lastEventSeq) {
              lastEventSeq = parsedId;
            }
          }
          curEvent = '';
          curData = '';
          curId = '';
        };

        while (!stopped) {
          const { done, value } = await reader.read();
          if (done) break;
          buffer += decoder.decode(value, { stream: true });
          let nlIdx: number;
          while ((nlIdx = buffer.indexOf('\n')) !== -1) {
            const line = buffer.slice(0, nlIdx).replace(/\r$/, '');
            buffer = buffer.slice(nlIdx + 1);
            if (line === '') {
              dispatchFrame();
            } else if (line.startsWith(':')) {
              // Heartbeat comment frame
            } else if (line.startsWith('event:')) {
              curEvent = line.slice(6).trim();
            } else if (line.startsWith('data:')) {
              curData += (curData ? '\n' : '') + line.slice(5).trim();
            } else if (line.startsWith('id:')) {
              curId = line.slice(3).trim();
            }
          }
        }
      } catch {
        if (stopped) return;
        callbacks.onStatus(navigator.onLine ? 'reconnecting' : 'offline');
        await new Promise<void>((resolve) => {
          backoffTimer = setTimeout(() => {
            backoffTimer = null;
            resolve();
          }, backoffMs);
        });
        if (stopped) return;
        backoffMs = Math.min(backoffMs * 2, 10_000);
      }
    }
  }

  void loop();
  return () => {
    stopped = true;
    if (backoffTimer !== null) {
      clearTimeout(backoffTimer);
      backoffTimer = null;
    }
    abortCtrl?.abort();
  };
}
