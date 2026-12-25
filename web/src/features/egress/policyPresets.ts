import type { PolicyPreset, SpaceEgressPolicy } from '../../shared/api/types';

export interface PolicyPresetMeta {
  preset: PolicyPreset;
  tier: string;
  label: string;
  shortLabel: string;
  description: string;
  isDefault?: boolean;
  tone: 'neutral' | 'warn' | 'ok' | 'accent';
}

export const POLICY_PRESET_LIST: PolicyPresetMeta[] = [
  {
    preset: 'strict_private',
    tier: 'L4',
    label: '严格私密',
    shortLabel: 'L4 严格私密',
    description: '禁止公开分享与外部发布，所有 MCP 写入与出站均需人工审批',
    isDefault: true,
    tone: 'neutral',
  },
  {
    preset: 'standard',
    tier: 'L3',
    label: '受控分享',
    shortLabel: 'L3 受控分享',
    description: '允许带口令的只读分享，禁下载原文，MCP 出站需审批',
    tone: 'warn',
  },
  {
    preset: 'publish_ready',
    tier: 'L2',
    label: '发布就绪',
    shortLabel: 'L2 发布就绪',
    description: '允许公开分享、原文下载与已授权外部目标发布，MCP 出站需审批',
    tone: 'ok',
  },
  {
    preset: 'custom',
    tier: '自定义',
    label: '自定义策略',
    shortLabel: '自定义',
    description: '按需微调每一项出站分享、下载、媒体与 MCP 审批规则',
    tone: 'accent',
  },
];

export function formatPolicyPresetBadge(preset: PolicyPreset): PolicyPresetMeta {
  return POLICY_PRESET_LIST.find((p) => p.preset === preset) ?? POLICY_PRESET_LIST[0]!;
}

export function buildPolicyForPreset(
  preset: Exclude<PolicyPreset, 'custom'>,
  current: SpaceEgressPolicy
): SpaceEgressPolicy {
  switch (preset) {
    case 'strict_private':
      return {
        allow_public_share: false,
        allow_share_subtree: false,
        allowed_publish_targets: [],
        require_share_password: true,
        default_share_ttl_hours: current.default_share_ttl_hours ?? null,
        max_share_ttl_hours: current.max_share_ttl_hours ?? null,
        allow_raw_markdown_download: false,
        allow_artifact_external_media: false,
        require_human_approval_for_mcp_egress: true,
        mcp_draft_requires_approval: true,
        require_approval_for_mcp_writes: true,
        disable_offline_local_drafts: false,
      };
    case 'standard':
      return {
        allow_public_share: true,
        allow_share_subtree: false,
        allowed_publish_targets: [],
        require_share_password: true,
        default_share_ttl_hours: current.default_share_ttl_hours ?? null,
        max_share_ttl_hours: current.max_share_ttl_hours ?? null,
        allow_raw_markdown_download: false,
        allow_artifact_external_media: false,
        require_human_approval_for_mcp_egress: true,
        mcp_draft_requires_approval: false,
        require_approval_for_mcp_writes: false,
        disable_offline_local_drafts: false,
      };
    case 'publish_ready':
      return {
        allow_public_share: true,
        allow_share_subtree: false,
        allowed_publish_targets: [...current.allowed_publish_targets],
        require_share_password: false,
        default_share_ttl_hours: current.default_share_ttl_hours ?? null,
        max_share_ttl_hours: current.max_share_ttl_hours ?? null,
        allow_raw_markdown_download: true,
        allow_artifact_external_media: false,
        require_human_approval_for_mcp_egress: true,
        mcp_draft_requires_approval: false,
        require_approval_for_mcp_writes: false,
        disable_offline_local_drafts: false,
      };
  }
}

export interface PolicyMatrixRow {
  key: keyof SpaceEgressPolicy;
  label: string;
  invert?: boolean; // true means policy value `false` is permissive (✓)
  values: Record<Exclude<PolicyPreset, 'custom'>, boolean | string>;
}

export const POLICY_MATRIX_ROWS: PolicyMatrixRow[] = [
  {
    key: 'allow_public_share',
    label: '公开只读分享',
    values: { strict_private: false, standard: true, publish_ready: true },
  },
  {
    key: 'require_share_password',
    label: '分享强制口令',
    values: { strict_private: true, standard: true, publish_ready: false },
  },
  {
    key: 'allow_raw_markdown_download',
    label: '允许下载原文',
    values: { strict_private: false, standard: false, publish_ready: true },
  },
  {
    key: 'allow_artifact_external_media',
    label: '产物外链媒体',
    values: { strict_private: false, standard: false, publish_ready: false },
  },
  {
    key: 'require_human_approval_for_mcp_egress',
    label: 'MCP 出站需审批',
    values: { strict_private: true, standard: true, publish_ready: true },
  },
  {
    key: 'mcp_draft_requires_approval',
    label: 'MCP 草稿免审',
    invert: true,
    values: { strict_private: false, standard: true, publish_ready: true },
  },
  {
    key: 'require_approval_for_mcp_writes',
    label: 'MCP 写入需审批',
    values: { strict_private: true, standard: false, publish_ready: false },
  },
];

export const CUSTOM_EGRESS_SWITCHES: Array<{ key: keyof SpaceEgressPolicy; label: string; hint: string }> = [
  { key: 'allow_public_share', label: '允许公开分享', hint: '允许生成外部只读分享链接' },
  { key: 'require_share_password', label: '分享强制口令', hint: '新建分享链接必须设置访问口令' },
  { key: 'allow_raw_markdown_download', label: '允许下载原文', hint: '允许查看者下载原始 Markdown' },
  { key: 'allow_artifact_external_media', label: '产物外链媒体', hint: '允许 HTML 产物申请外链 HTTPS 媒体' },
  { key: 'require_human_approval_for_mcp_egress', label: 'MCP 出站需审批', hint: 'Agent 发起分享或发布前需人工确认' },
  { key: 'mcp_draft_requires_approval', label: 'MCP 草稿需审批', hint: 'Agent 推送外部草稿前需人工确认' },
  { key: 'require_approval_for_mcp_writes', label: 'MCP 写入需审批', hint: 'Agent 写入文档前需人工确认' },
  { key: 'disable_offline_local_drafts', label: '禁用离线草稿', hint: '禁止浏览器本地持久化未保存草稿' },
];
