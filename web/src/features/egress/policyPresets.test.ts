import { describe, expect, it } from 'vitest';
import type { SpaceEgressPolicy } from '../../shared/api/types';
import { buildPolicyForPreset, formatPolicyPresetBadge, POLICY_MATRIX_ROWS } from './policyPresets';

const basePolicy: SpaceEgressPolicy = {
  allow_public_share: true,
  allow_share_subtree: false,
  allowed_publish_targets: ['target-1'],
  require_share_password: false,
  default_share_ttl_hours: 24,
  max_share_ttl_hours: 168,
  allow_raw_markdown_download: true,
  allow_artifact_external_media: false,
  require_human_approval_for_mcp_egress: true,
  mcp_draft_requires_approval: false,
  require_approval_for_mcp_writes: false,
  disable_offline_local_drafts: false,
};

describe('policyPresets', () => {
  it('formats distinct tier badges for all presets', () => {
    expect(formatPolicyPresetBadge('strict_private').shortLabel).toBe('L4 严格私密');
    expect(formatPolicyPresetBadge('standard').shortLabel).toBe('L3 受控分享');
    expect(formatPolicyPresetBadge('publish_ready').shortLabel).toBe('L2 发布就绪');
    expect(formatPolicyPresetBadge('custom').shortLabel).toBe('自定义');
  });

  it('builds strict_private policy with zero shares and cleared targets', () => {
    const next = buildPolicyForPreset('strict_private', basePolicy);
    expect(next.allow_public_share).toBe(false);
    expect(next.allowed_publish_targets).toEqual([]);
    expect(next.require_share_password).toBe(true);
    expect(next.require_approval_for_mcp_writes).toBe(true);
    expect(next.allow_share_subtree).toBe(false);
  });

  it('retains existing publish targets on publish_ready', () => {
    const next = buildPolicyForPreset('publish_ready', basePolicy);
    expect(next.allow_public_share).toBe(true);
    expect(next.allowed_publish_targets).toEqual(['target-1']);
    expect(next.allow_raw_markdown_download).toBe(true);
  });

  it('keeps matrix rows aligned with built preset values', () => {
    const presets = ['strict_private', 'standard', 'publish_ready'] as const;
    const expectedLabel = (key: string, val: boolean): string => {
      switch (key) {
        case 'allow_public_share':
        case 'allow_raw_markdown_download':
        case 'allow_artifact_external_media':
          return val ? '允许' : '禁止';
        case 'require_share_password':
          return val ? '强制' : '可选';
        case 'require_human_approval_for_mcp_egress':
        case 'mcp_draft_requires_approval':
        case 'require_approval_for_mcp_writes':
          return val ? '需审批' : '免审批';
        default:
          return String(val);
      }
    };
    for (const preset of presets) {
      const built = buildPolicyForPreset(preset, basePolicy);
      for (const row of POLICY_MATRIX_ROWS) {
        const raw = Boolean(built[row.key]);
        expect(row.values[preset].label).toBe(expectedLabel(row.key, raw));
      }
    }
  });
});
