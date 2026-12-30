/**
 * Blocks open redirects when capturing or restoring deep links (e.g. /w/space/n/ulid?diff=8#intro).
 */
export function sanitizeReturnTo(raw: string | null | undefined): string {
  if (!raw) return '/';
  if (
    !raw.startsWith('/') ||
    raw.startsWith('//') ||
    raw.includes('\\') ||
    /[\u0000-\u001f\u007f]/.test(raw)
  ) {
    return '/';
  }
  try {
    const base = typeof window !== 'undefined' ? window.location.origin : 'http://localhost';
    const resolved = new URL(raw, base);
    if (resolved.origin !== base) return '/';
    const lowerPath = resolved.pathname.toLowerCase();
    if (lowerPath === '/api/v1/auth' || lowerPath.startsWith('/api/v1/auth/')) {
      return '/';
    }
    return `${resolved.pathname}${resolved.search}${resolved.hash}`;
  } catch {
    return '/';
  }
}
