import { useEffect, useState } from 'react';
import type { AgentProfile } from '../api/types';

const ALLOWED_COLORS = new Set(['blue', 'teal', 'green', 'amber', 'orange', 'rose', 'purple', 'slate']);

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

export function AgentAvatar({
  name,
  profile,
  size = 'sm',
  title,
}: {
  name: string;
  profile?: Partial<AgentProfile> | null;
  size?: 'xs' | 'sm' | 'md' | 'lg';
  title?: string;
}) {
  const [failedUrl, setFailedUrl] = useState<string | null>(null);
  const avatarUrl = profile?.avatar_kind === 'image' ? (profile.avatar_url ?? '') : '';

  useEffect(() => {
    setFailedUrl(null);
  }, [avatarUrl]);

  const rawColor = (profile?.avatar_color_token ?? 'blue').toLowerCase();
  const color = ALLOWED_COLORS.has(rawColor) ? rawColor : 'blue';
  const display = (profile?.display_name ?? '').trim() || name || 'Agent';
  const showImage = Boolean(avatarUrl) && failedUrl !== avatarUrl;
  const showEmoji = !showImage && profile?.avatar_kind === 'emoji' && Boolean(profile.avatar_emoji?.trim());

  return (
    <span
      className={`wb-agent-avatar is-${size} is-${color}`}
      title={title ?? display}
      aria-hidden="true"
    >
      {showImage ? (
        <img
          src={avatarUrl}
          alt=""
          loading="lazy"
          decoding="async"
          onError={() => setFailedUrl(avatarUrl)}
        />
      ) : showEmoji ? (
        <span className="wb-agent-avatar-emoji">{profile!.avatar_emoji}</span>
      ) : (
        <span className="wb-agent-avatar-initials">{getAgentInitials(display)}</span>
      )}
    </span>
  );
}
