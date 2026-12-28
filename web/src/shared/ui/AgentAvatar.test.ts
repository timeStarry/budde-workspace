import { describe, expect, it } from 'vitest';
import { resolveAgentAvatarModel } from './AgentAvatar';

describe('resolveAgentAvatarModel', () => {
  it('renders image mode when avatar_kind is image and url is valid', () => {
    const model = resolveAgentAvatarModel('Agent', {
      avatar_kind: 'image',
      avatar_url: '/api/v1/mcp/tokens/01ABC/avatar?v=123',
      avatar_color_token: 'teal',
      display_name: 'agy-pc',
    });
    expect(model.mode).toBe('image');
    expect(model.avatarUrl).toBe('/api/v1/mcp/tokens/01ABC/avatar?v=123');
    expect(model.color).toBe('teal');
    expect(model.display).toBe('agy-pc');
  });

  it('falls back to initials when image url fails to load', () => {
    const url = '/api/v1/mcp/tokens/01ABC/avatar?v=bad';
    const model = resolveAgentAvatarModel(
      'agy-pc',
      { avatar_kind: 'image', avatar_url: url, display_name: 'agy-pc' },
      url
    );
    expect(model.mode).toBe('initials');
    expect(model.initials).toBe('AG');
  });

  it('renders emoji mode when avatar_kind is emoji and emoji is non-empty', () => {
    const model = resolveAgentAvatarModel('Bot', {
      avatar_kind: 'emoji',
      avatar_emoji: '🤖',
      avatar_color_token: 'purple',
    });
    expect(model.mode).toBe('emoji');
    expect(model.emoji).toBe('🤖');
    expect(model.color).toBe('purple');
  });

  it('defaults invalid color tokens to blue and falls back to initials', () => {
    const model = resolveAgentAvatarModel('Code Reviewer', {
      avatar_kind: 'initials',
      avatar_color_token: 'neon-pink',
    });
    expect(model.mode).toBe('initials');
    expect(model.color).toBe('blue');
    expect(model.initials).toBe('CR');
  });
});
