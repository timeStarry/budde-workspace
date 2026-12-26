import { describe, expect, it } from 'vitest';
import { MCP_ROLE_PRESETS, summarizeCapGroups, toggleCapability } from './mcpPermissions';

describe('mcpPermissions', () => {
  it('enforces read prerequisite when toggling higher capabilities', () => {
    expect(toggleCapability([], 'space_admin').sort()).toEqual(['read', 'space_admin']);
    expect(toggleCapability(['read', 'write', 'space_admin'], 'read')).toEqual([]);
    expect(toggleCapability(['read', 'write', 'space_admin'], 'space_admin').sort()).toEqual(['read', 'write']);
  });

  it('summarizes capability sets into concise group chips', () => {
    expect(summarizeCapGroups(['read'])).toEqual(['只读']);
    expect(summarizeCapGroups(['read', 'write', 'lifecycle', 'space_admin'])).toEqual([
      '文档读写',
      '空间管理',
      '工作流',
    ]);
    expect(summarizeCapGroups(['read', 'share', 'publish'])).toEqual(['只读', '分享与发布']);
  });

  it('includes global and per-space space_admin on the full_assistant preset', () => {
    const preset = MCP_ROLE_PRESETS.find((p) => p.id === 'full_assistant');
    expect(preset?.globalCaps).toContain('space_admin');
    expect(preset?.perSpace).toContain('space_admin');
  });

  it('keeps secret_use strictly opt-in across all default presets', () => {
    for (const preset of MCP_ROLE_PRESETS) {
      expect(preset.perSpace).not.toContain('secret_use');
    }
    expect(toggleCapability([], 'secret_use').sort()).toEqual(['read', 'secret_use']);
    expect(summarizeCapGroups(['read', 'secret_use'])).toEqual(['只读', '凭据代调用']);
  });
});
