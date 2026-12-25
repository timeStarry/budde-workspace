import { type ApiErrorEnvelope, parseApiError } from './errorCodes';

export class ApiError<TDetails = Record<string, unknown>> extends Error {
  readonly envelope: ApiErrorEnvelope<TDetails>;

  constructor(envelope: ApiErrorEnvelope<TDetails>) {
    super(envelope.message || envelope.code);
    this.name = 'ApiError';
    this.envelope = envelope;
  }

  get status(): number {
    return this.envelope.status;
  }

  get code() {
    return this.envelope.code;
  }

  get details(): TDetails {
    return this.envelope.details;
  }
}

let inMemoryCsrfToken = '';
let onUnauthorized: (() => void) | null = null;

function generateTabClientId(): string {
  const bytes = new Uint8Array(12);
  if (typeof crypto !== 'undefined' && typeof crypto.getRandomValues === 'function') {
    crypto.getRandomValues(bytes);
  }
  return Array.from(bytes, (b) => b.toString(16).padStart(2, '0')).join('');
}

export const TAB_CLIENT_ID = `tab-${generateTabClientId()}`;

export function setCsrfToken(token: string | undefined | null): void {
  inMemoryCsrfToken = token ?? '';
}

export function getCsrfToken(): string {
  return inMemoryCsrfToken;
}

export function setUnauthorizedHandler(handler: (() => void) | null): void {
  onUnauthorized = handler;
}

const MUTATING = new Set(['POST', 'PUT', 'PATCH', 'DELETE']);

export async function apiFetch<T>(path: string, init: RequestInit = {}): Promise<T> {
  const method = (init.method ?? 'GET').toUpperCase();
  const headers = new Headers(init.headers);
  headers.set('X-Budde-Client-Id', TAB_CLIENT_ID);

  if (MUTATING.has(method) && inMemoryCsrfToken && !headers.has('X-Budde-CSRF')) {
    headers.set('X-Budde-CSRF', inMemoryCsrfToken);
  }
  const isFormData = typeof FormData !== 'undefined' && init.body instanceof FormData;
  if (init.body && !isFormData && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json');
  }

  const res = await fetch(path, {
    ...init,
    method,
    headers,
    credentials: 'same-origin',
  });

  if (!res.ok) {
    const envelope = await parseApiError(res);
    if (res.status === 401 && !path.startsWith('/api/v1/auth/')) {
      onUnauthorized?.();
    }
    throw new ApiError(envelope);
  }

  if (res.status === 204) {
    return undefined as T;
  }
  return (await res.json()) as T;
}
