import type { ArtifactSessionResponse } from '../../../shared/api/types';

function isParentOrChildDomain(hostA: string, hostB: string): boolean {
  const a = hostA.toLowerCase().replace(/\.$/, '');
  const b = hostB.toLowerCase().replace(/\.$/, '');
  return a === b || a.endsWith(`.${b}`) || b.endsWith(`.${a}`);
}

/**
 * Validates that a URL uses an explicit http: or https: scheme with a non-empty hostname.
 */
export function isSafeHttpUrl(raw: string | null | undefined): boolean {
  if (!raw) return false;
  try {
    const parsed = new URL(raw);
    return (parsed.protocol === 'https:' || parsed.protocol === 'http:') && parsed.hostname.length > 0;
  } catch {
    return false;
  }
}

/**
 * Enforces strict client-side sandbox isolation invariants (DESIGN-06 §4.1):
 * - allow-same-origin is permitted ONLY when bundle_kind === 'multi_file' AND
 *   isolation_track === 'ephemeral_subdomain' AND origin differs with zero parent/child overlap.
 * - allow-forms, allow-top-navigation, allow-popups, allow-modals are unconditionally stripped.
 */
export function validateSandboxAttributes(
  session: Pick<ArtifactSessionResponse, 'bundle_kind' | 'isolation_track' | 'entry_url' | 'sandbox_attr'>,
  hostOrigin?: string
): { sandboxAttr: string; expectedMessageOrigin: string | 'null' } {
  const currentOrigin = hostOrigin ?? (typeof window !== 'undefined' ? window.location.origin : '');
  const currentHost = currentOrigin ? new URL(currentOrigin).hostname : '';

  let canAllowSameOrigin = false;
  let expectedMessageOrigin: string | 'null' = 'null';

  if (
    session.bundle_kind === 'multi_file' &&
    session.isolation_track === 'ephemeral_subdomain' &&
    session.entry_url &&
    currentOrigin
  ) {
    try {
      const parsed = new URL(session.entry_url);
      const isHttp = parsed.protocol === 'https:' || parsed.protocol === 'http:';
      const sameOrigin = parsed.origin === currentOrigin;
      const overlap = isParentOrChildDomain(parsed.hostname, currentHost);
      if (isHttp && parsed.hostname.length > 0 && !sameOrigin && !overlap) {
        canAllowSameOrigin = true;
        expectedMessageOrigin = parsed.origin;
      }
    } catch {
      canAllowSameOrigin = false;
    }
  }

  const requested = new Set(session.sandbox_attr.split(/\s+/).filter(Boolean));
  const allowedTokens = ['allow-scripts'];
  if (requested.has('allow-downloads')) {
    allowedTokens.push('allow-downloads');
  }
  if (canAllowSameOrigin && requested.has('allow-same-origin')) {
    allowedTokens.push('allow-same-origin');
  } else {
    expectedMessageOrigin = 'null';
  }

  return { sandboxAttr: allowedTokens.join(' '), expectedMessageOrigin };
}
