import type { McpCapability, McpGlobalCapability } from '../../shared/api/types';

export interface CapabilityGroupDef {
  id: 'content' | 'space' | 'lifecycle' | 'egress' | 'secrets';
  label: string;
  description: string;
  items: Array<{ key: McpCapability; label: string; hint: string }>;
}

export const MCP_CAPABILITY_GROUPS: CapabilityGroupDef[] = [
  {
    id: 'content',
    label: '文档内容',
    description: '读取与编辑空间内的 Markdown 与 HTML 产物',
    items: [
      { key: 'read', label: '读取', hint: '列出目录、搜索与读取文档' },
      { key: 'write', label: '写入', hint: '创建、局部修订与发布产物' },
    ],
  },
  {
    id: 'space',
    label: '空间管理',
    description: '管理当前空间基础信息与归档（不可修改密级与外发策略）',
    items: [
      { key: 'space_admin', label: '空间管理', hint: '更新名称/描述、启停工作流与归档' },
    ],
  },
  {
    id: 'lifecycle',
    label: '工作流',
    description: '操作想法池、阶段推进与回顾打卡',
    items: [
      { key: 'lifecycle', label: '工作流', hint: '捕获想法、变更阶段与打卡' },
    ],
  },
  {
    id: 'egress',
    label: '对外出站',
    description: '受空间密级约束的分享与外部目标发布（仍受人工审批控制）',
    items: [
      { key: 'share', label: '公开分享', hint: '申请创建/撤销公开分享链接' },
      { key: 'publish', label: '外部发布', hint: '触发外部发布目标推送' },
    ],
  },
  {
    id: 'secrets',
    label: '凭据代调用',
    description: '默认关闭；开启后仅允许经服务端零明文代理在白名单域名上代调用已授权凭据，Agent 永不获取明文',
    items: [
      { key: 'secret_use', label: '密文代调用', hint: '通过 invoke_http_with_secrets 代调用已授权凭据' },
    ],
  },
];

export type McpPresetId = 'reader' | 'writer' | 'full_assistant' | 'custom';

export interface McpPresetDef {
  id: Exclude<McpPresetId, 'custom'>;
  label: string;
  hint: string;
  perSpace: McpCapability[];
  globalCaps: McpGlobalCapability[];
}

export const MCP_ROLE_PRESETS: McpPresetDef[] = [
  {
    id: 'reader',
    label: '只读检索',
    hint: '仅允许读取与检索授权空间',
    perSpace: ['read'],
    globalCaps: [],
  },
  {
    id: 'writer',
    label: '协作写作',
    hint: '允许读写文档与管理工作流',
    perSpace: ['read', 'write', 'lifecycle'],
    globalCaps: [],
  },
  {
    id: 'full_assistant',
    label: '全权助手',
    hint: '含空间管理（可创建/更新/归档空间）',
    perSpace: ['read', 'write', 'lifecycle', 'space_admin'],
    globalCaps: ['space_admin'],
  },
];

/** Normalizes a capability toggle so non-read capabilities always imply read. */
export function toggleCapability(current: McpCapability[], cap: McpCapability): McpCapability[] {
  const next = new Set(current);
  if (next.has(cap)) {
    next.delete(cap);
    if (cap === 'read') {
      next.clear();
    }
  } else {
    next.add(cap);
    next.add('read');
  }
  return Array.from(next);
}

/** Summarizes granted capabilities into compact group labels for non-expanded rows. */
export function summarizeCapGroups(caps: McpCapability[]): string[] {
  const set = new Set(caps);
  const labels: string[] = [];
  if (set.has('read') && set.has('write')) labels.push('文档读写');
  else if (set.has('read')) labels.push('只读');
  else if (set.has('write')) labels.push('写入');
  if (set.has('space_admin')) labels.push('空间管理');
  if (set.has('lifecycle')) labels.push('工作流');
  if (set.has('share') && set.has('publish')) labels.push('分享与发布');
  else if (set.has('share')) labels.push('分享');
  else if (set.has('publish')) labels.push('发布');
  if (set.has('secret_use')) labels.push('凭据代调用');
  return labels;
}
