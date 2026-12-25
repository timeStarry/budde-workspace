/**
 * Blocks open redirects when capturing or restoring deep links (e.g. /w/space/n/ulid?diff=8#intro).
 */
export function sanitizeReturnTo(raw: string | null | undefined): string {
  if (!raw) return '/';
  if (
    !raw.startsWith('/') ||
    raw.startsWith('//') ||
    raw.startsWith('/\\') ||
    /[\u0000-\u001f\u007f]/.test(raw)
  ) {
    return '/';
  }
  try {
    const base = typeof window !== 'undefined' ? window.location.origin : 'http://localhost';
    const resolved = new URL(raw, base);
    if (resolved.origin !== base) return '/';
    return `${resolved.pathname}${resolved.search}${resolved.hash}`;
  } catch {
    return '/';
  }
}
