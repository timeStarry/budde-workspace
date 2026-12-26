export function formatActionLabel(actionType: string): string {
  switch (actionType) {
    case 'created':
      return '新建文档';
    case 'patched':
      return '局部修订';
    case 'appended':
      return '追加记录';
    case 'artifact_published':
      return '发布 HTML 产物';
    case 'proposal_submitted':
      return '提交修改提案';
    case 'lifecycle_updated':
      return '更新工作流';
    case 'egress_executed':
      return '执行出站操作';
    case 'egress_approval_required':
      return '申请出站审批';
    default:
      return actionType;
  }
}

export function formatOutcomeLabel(outcome: string): { label: string; tone: 'ok' | 'warn' | 'danger' | 'neutral' } {
  switch (outcome) {
    case 'success':
      return { label: '成功', tone: 'ok' };
    case 'idempotent_replay':
      return { label: '幂等重放', tone: 'ok' };
    case 'proposal_created':
      return { label: '已生成提案', tone: 'warn' };
    case 'rate_limited':
      return { label: '已限流', tone: 'warn' };
    case 'conflict':
    case 'ambiguous_target':
      return { label: '冲突', tone: 'warn' };
    case 'denied_scope':
    case 'denied_egress_policy':
    case 'denied_state':
    case 'denied_sealed':
      return { label: outcome === 'denied_sealed' ? '密文已拦截' : '已拒绝', tone: 'danger' };
    case 'validation_error':
    case 'internal_error':
      return { label: '失败', tone: 'danger' };
    default:
      return { label: outcome, tone: 'neutral' };
  }
}

export function buildMcpClientSnippet(origin: string, tokenPlaceholder = '<YOUR_MCP_TOKEN>'): string {
  const cleanOrigin = origin.replace(/\/+$/, '');
  return JSON.stringify(
    {
      mcpServers: {
        budde: {
          type: 'http',
          url: `${cleanOrigin}/mcp`,
          headers: {
            Authorization: `Bearer ${tokenPlaceholder}`,
          },
        },
      },
    },
    null,
    2
  );
}

/**
 * Lightweight line diff preview comparing current markdown with a proposed snapshot.
 */
export function computeSimpleLineDiff(before: string, after: string): string {
  const a = before.replace(/\r\n/g, '\n').split('\n');
  const b = after.replace(/\r\n/g, '\n').split('\n');
  const maxLen = Math.max(a.length, b.length);
  const out: string[] = [];
  for (let i = 0; i < maxLen; i++) {
    const la = a[i];
    const lb = b[i];
    if (la === lb) {
      if (la !== undefined) out.push(`  ${la}`);
    } else {
      if (la !== undefined) out.push(`- ${la}`);
      if (lb !== undefined) out.push(`+ ${lb}`);
    }
  }
  return out.join('\n');
}

export const MCP_TOOL_OPTIONS = [
  'list_spaces',
  'list_tree',
  'search_nodes',
  'get_node',
  'get_revisions',
  'get_lifecycle_config',
  'list_lifecycle_items',
  'get_node_egress_status',
  'create_node',
  'patch_node',
  'periodic_append',
  'publish_html_artifact',
  'capture_idea',
  'update_lifecycle',
  'checkin_lifecycle_review',
  'create_share_link',
  'revoke_share_link',
  'trigger_publish_target',
  'create_space',
  'update_space',
  'archive_space',
  'get_agent_profile',
  'update_agent_profile',
  'list_secrets',
  'invoke_http_with_secrets',
];

export function resolveAgentDisplayName(
  tokenName: string | null | undefined,
  profile?: { display_name?: string | null } | null
): string {
  const custom = (profile?.display_name ?? '').trim();
  if (custom) return custom;
  const base = (tokenName ?? '').trim();
  return base || 'MCP Agent';
}
