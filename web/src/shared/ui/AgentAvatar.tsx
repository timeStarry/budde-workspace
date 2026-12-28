import { useEffect, useState } from 'react';
import type { AgentProfile } from '../api/types';

const ALLOWED_COLORS = new Set(['blue', 'teal', 'green', 'amber', 'orange', 'rose', 'purple', 'slate']);

/**
 * Strict avatar profile contract requiring the `avatar_kind` discriminator so callers
 * can never silently pass `avatar_url` or `avatar_emoji` without declaring its kind.
 */
export type AgentAvatarProfile = Pick<AgentProfile, 'avatar_kind'> &
  Partial<Pick<AgentProfile, 'display_name' | 'avatar_emoji' | 'avatar_color_token' | 'avatar_url'>>;

export function getAgentInitials(label: string): string {
  const clean = label.trim();
  if (!clean) return 'A';
  const parts = clean.split(/\s+/).filter(Boolean);
  if (parts.length >= 2) {
    const a = Array.from(parts[0]!)[0] ?? '';
    const b = Array.from(parts[1]!)[0] ?? '';
    return (a + b).toUpperCase();
  }
  const chars = Array.from(clean);
  if (chars.length >= 2 && /[a-zA-Z0-9]/.test(chars[0]!) && /[a-zA-Z0-9]/.test(chars[1]!)) {
    return (chars[0]! + chars[1]!).toUpperCase();
  }
  return (chars[0] ?? 'A').toUpperCase();
}

export function resolveAgentAvatarModel(
  name: string,
  profile?: AgentAvatarProfile | null,
  failedUrl: string | null = null
): {
  mode: 'image' | 'emoji' | 'initials';
  color: string;
  display: string;
  avatarUrl: string;
  emoji: string;
  initials: string;
} {
  const rawColor = (profile?.avatar_color_token ?? 'blue').toLowerCase();
  const color = ALLOWED_COLORS.has(rawColor) ? rawColor : 'blue';
  const display = (profile?.display_name ?? '').trim() || name || 'Agent';
  const avatarUrl = profile?.avatar_kind === 'image' ? (profile.avatar_url ?? '') : '';
  const emoji = profile?.avatar_emoji?.trim() ?? '';

  if (avatarUrl && failedUrl !== avatarUrl) {
    return { mode: 'image', color, display, avatarUrl, emoji: '', initials: '' };
  }
  if (profile?.avatar_kind === 'emoji' && emoji) {
    return { mode: 'emoji', color, display, avatarUrl: '', emoji, initials: '' };
  }
  return { mode: 'initials', color, display, avatarUrl: '', emoji: '', initials: getAgentInitials(display) };
}

export function AgentAvatar({
  name,
  profile,
  size = 'sm',
  title,
}: {
  name: string;
  profile?: AgentAvatarProfile | null;
  size?: 'xs' | 'sm' | 'md' | 'lg';
  title?: string;
}) {
  const [failedUrl, setFailedUrl] = useState<string | null>(null);
  const rawUrl = profile?.avatar_kind === 'image' ? (profile.avatar_url ?? '') : '';

  useEffect(() => {
    setFailedUrl(null);
  }, [rawUrl]);

  const model = resolveAgentAvatarModel(name, profile, failedUrl);

  return (
    <span
      className={`wb-agent-avatar is-${size} is-${model.color}`}
      title={title ?? model.display}
      aria-hidden="true"
    >
      {model.mode === 'image' ? (
        <img
          src={model.avatarUrl}
          alt=""
          loading="lazy"
          decoding="async"
          onError={() => setFailedUrl(model.avatarUrl)}
        />
      ) : model.mode === 'emoji' ? (
        <span className="wb-agent-avatar-emoji">{model.emoji}</span>
      ) : (
        <span className="wb-agent-avatar-initials">{model.initials}</span>
      )}
    </span>
  );
}
