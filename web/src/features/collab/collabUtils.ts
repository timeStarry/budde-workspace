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

export function buildMcpConnectionPrompt(
  origin: string,
  options?: {
    token?: string;
    tokenName?: string;
    authorizedSpaces?: string[];
  }
): string {
  const cleanOrigin = origin.replace(/\/+$/, '');
  const endpoint = `${cleanOrigin}/mcp`;
  const hasToken = Boolean(options?.token && options.token.trim());
  const scopeNote =
    options?.authorizedSpaces && options.authorizedSpaces.length > 0
      ? `\n- 已授权空间范围：${options.authorizedSpaces.join('、')}`
      : '';

  if (hasToken) {
    const tokenVal = options!.token!.trim();
    const label = options?.tokenName?.trim() ? `（令牌：${options.tokenName.trim()}）` : '';
    return [
      `请帮我将当前工具/IDE 接入我的 Budde Workspace MCP 服务${label}：`,
      '',
      `- 传输协议：Streamable HTTP（MCP 2025-03-26）`,
      `- 端点 URL：\`${endpoint}\``,
      `- 认证方式：HTTP Header \`Authorization: Bearer ${tokenVal}\`${scopeNote}`,
      '',
      '参考客户端配置片段（按你当前工具的配置格式适配 `url` 或 `serverUrl` 字段）：',
      '```json',
      buildMcpClientSnippet(cleanOrigin, tokenVal),
      '```',
      '',
      '接入与验收要求：',
      '1. 将上述配置写入本机 MCP 配置文件（切勿提交到任何 Git 仓库或打印到公开日志）。',
      '2. 接入后调用 `list_spaces` 验证连通性与可见空间权限，向我回报当前可见空间列表。',
      '3. 日常读写文档时遵守 OCC 并发控制（`patch_node` 传 `expected_revision`），写入后用 `get_node` 做写后读取校验。',
    ].join('\n');
  }

  return [
    '请帮我将当前工具/IDE 接入我的 Budde Workspace MCP 服务：',
    '',
    `- 传输协议：Streamable HTTP（MCP 2025-03-26）`,
    `- 端点 URL：\`${endpoint}\``,
    `- 认证方式：优先使用 OAuth 2.1（服务端已提供 \`${cleanOrigin}/.well-known/oauth-protected-resource\` 自动发现与 PKCE 授权）；若客户端暂不支持 OAuth，请提示我提供在「设置 → MCP 与 Agent」签发的 Bearer Token 并配置 \`Authorization: Bearer <TOKEN>\`。`,
    '',
    'OAuth 2.1 免密配置示例：',
    '```json',
    JSON.stringify(
      {
        mcpServers: {
          'budde-workspace': {
            url: endpoint,
          },
        },
      },
      null,
      2
    ),
    '```',
    '',
    '接入与验收要求：',
    '1. 将该 Streamable HTTP MCP 节点写入本机客户端全局配置（切勿把凭据写入任何代码仓库）。',
    '2. 完成连接/授权后，调用 `list_spaces` 验证连通性与授权空间列表并向我回报结果。',
    '3. 后续更新文档优先使用 `patch_node`（携带 `expected_revision`）或 `periodic_append`（带 `dedupe_key`），写后执行 `get_node` 读取核验。',
  ].join('\n');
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
  'get_canvas_diagram',
  'upsert_canvas_diagram',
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

export function formatProposalMergeError(err: unknown): string {
  const raw = err instanceof Error ? err.message : String(err ?? '');
  const code = (err as { code?: string } | null)?.code ?? '';
  if (
    code === 'ERR_REVISION_CONFLICT' ||
    /expected_revision mismatch|node changed since proposal|proposal conflicts with latest revision/i.test(raw)
  ) {
    return '文档版本已更新，已刷新该提案的最新合并状态，请确认后再操作';
  }
  return raw || '批准失败（文档可能已被修改）';
}
