export const CANONICAL_COLOR_TOKENS = [
  'blue',
  'teal',
  'green',
  'amber',
  'orange',
  'rose',
  'purple',
  'slate',
] as const;

export type CanonicalColorToken = (typeof CANONICAL_COLOR_TOKENS)[number];

const VALID_SET = new Set<string>(CANONICAL_COLOR_TOKENS);

/**
 * Single-point normalization for Space/ItemType/LifecycleStage color tokens.
 * Accepts both short names ("blue") and prefixed backend enums ("accent-blue"),
 * falling back cleanly to "slate" on invalid values.
 */
export function normalizeColorToken(raw: string | null | undefined): CanonicalColorToken {
  if (!raw) return 'slate';
  const stripped = raw.trim().toLowerCase().replace(/^accent-/, '');
  return VALID_SET.has(stripped) ? (stripped as CanonicalColorToken) : 'slate';
}
