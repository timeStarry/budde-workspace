import type { PublicationDTO, ShareDTO } from '../../shared/api/types';

export function formatShareStatus(status: ShareDTO['status']): { label: string; tone: 'ok' | 'warn' | 'danger' | 'neutral' } {
  switch (status) {
    case 'active':
      return { label: '已启用', tone: 'ok' };
    case 'suspended_by_policy':
      return { label: '策略暂停', tone: 'warn' };
    case 'expired':
      return { label: '已过期', tone: 'neutral' };
    case 'revoked':
      return { label: '已撤销', tone: 'danger' };
  }
}

export function formatRemoteState(state: PublicationDTO['remote_state']): { label: string; tone: 'ok' | 'warn' | 'neutral' } {
  switch (state) {
    case 'published':
      return { label: '远端已发布', tone: 'ok' };
    case 'draft':
      return { label: '远端草稿', tone: 'warn' };
    case 'unpublished':
      return { label: '远端已下线', tone: 'neutral' };
    case 'none':
      return { label: '未发布', tone: 'neutral' };
  }
}

export function formatDeliveryState(state: PublicationDTO['delivery_state']): { label: string; tone: 'ok' | 'warn' | 'danger' } {
  switch (state) {
    case 'pending':
      return { label: '投递中', tone: 'warn' };
    case 'failed':
      return { label: '投递失败', tone: 'danger' };
    case 'idle':
      return { label: '空闲', tone: 'ok' };
  }
}

export function formatApprovalAction(kind: 'create_share_link' | 'trigger_publish_target'): string {
  return kind === 'create_share_link' ? '请求创建公开分享' : '请求外部发布';
}

export function parseCustomHeadersText(raw: string): { headers: Record<string, string>; error?: string } {
  const out: Record<string, string> = {};
  const lines = raw.split('\n');
  for (const line of lines) {
    const trimmed = line.trim();
    if (!trimmed) continue;
    const idx = trimmed.indexOf(':');
    if (idx <= 0) {
      return { headers: {}, error: `格式错误（需为 Key: Value）：${trimmed}` };
    }
    const key = trimmed.slice(0, idx).trim();
    const val = trimmed.slice(idx + 1).trim();
    if (!key) {
      return { headers: {}, error: `Header 名称不能为空：${trimmed}` };
    }
    out[key] = val;
  }
  return { headers: out };
}
