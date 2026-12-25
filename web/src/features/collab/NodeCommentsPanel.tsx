import { type FormEvent, useEffect, useMemo, useRef, useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Check, MessageSquareQuote, Send, X } from 'lucide-react';
import { artifactsApi, commentsApi } from '../../shared/api/endpoints';
import type { InlineCommentDTO, NodeDetail, PendingCommentQuote } from '../../shared/api/types';
import { AgentAvatar } from '../../shared/ui/AgentAvatar';
import { Button } from '../../shared/ui/Button';
import { Select } from '../../shared/ui/Select';
import { SegmentedTabs } from '../../shared/ui/Tabs';
import { useToastStore } from '../../shared/ui/Toast';
import { highlightQuoteInProse } from '../editor/components/outlineUtils';

type CommentFilter = 'open' | 'resolved' | 'all';

function extractHeadingAnchors(md: string): Array<{ value: string; label: string }> {
  const out: Array<{ value: string; label: string }> = [];
  let inFence = false;
  for (const line of md.split('\n')) {
    if (/^```|^~~~/.test(line.trim())) {
      inFence = !inFence;
      continue;
    }
    if (inFence) continue;
    const m = /^(#{1,3})\s+(.+?)\s*$/.exec(line);
    if (m) {
      const text = m[2]!.replace(/\s+#+$/, '').trim();
      const slug = text.toLowerCase().replace(/[^a-z0-9\u4e00-\u9fa5-]+/g, '-').replace(/^-+|-+$/g, '');
      out.push({ value: slug || text, label: `${m[1]} ${text}` });
    }
  }
  return out;
}

export function NodeCommentsPanel({
  node,
  pendingQuote = null,
  onClearPendingQuote,
}: {
  node: NodeDetail | null;
  pendingQuote?: PendingCommentQuote | null;
  onClearPendingQuote?: () => void;
}) {
  const queryClient = useQueryClient();
  const pushToast = useToastStore((s) => s.push);
  const textareaRef = useRef<HTMLTextAreaElement>(null);
  const [body, setBody] = useState('');
  const [selectedAnchor, setSelectedAnchor] = useState('');
  const [filter, setFilter] = useState<CommentFilter>('open');
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (pendingQuote) {
      requestAnimationFrame(() => textareaRef.current?.focus());
    }
  }, [pendingQuote]);

  const commentsQuery = useQuery({
    queryKey: ['node-comments', node?.id],
    queryFn: () => commentsApi.list(node!.id),
    enabled: Boolean(node?.id),
  });

  const artifactFilesQuery = useQuery({
    queryKey: ['artifact-files-anchor', node?.id],
    queryFn: () => artifactsApi.files(node!.id),
    enabled: Boolean(node?.id && node.node_kind === 'html_artifact'),
  });

  const anchorOptions = useMemo(() => {
    if (!node) return [];
    if (node.node_kind === 'html_artifact') {
      return (artifactFilesQuery.data?.files ?? []).map((f) => ({ value: f.relative_path, label: f.relative_path }));
    }
    return extractHeadingAnchors(node.content_md ?? '');
  }, [node, artifactFilesQuery.data?.files]);

  if (!node) {
    return <div style={{ color: 'var(--text-3-aa)', fontSize: '12px' }}>未选中文档</div>;
  }

  const allComments = commentsQuery.data?.comments ?? [];
  const openCount = allComments.filter((c) => c.status === 'open').length;
  const resolvedCount = allComments.filter((c) => c.status === 'resolved').length;
  const visibleComments =
    filter === 'all' ? allComments : allComments.filter((c) => c.status === filter);
  const activeAnchor =
    selectedAnchor || anchorOptions[0]?.value || (node.node_kind === 'html_artifact' ? 'index.html' : 'document');

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    if (!body.trim() || busy) return;
    setBusy(true);
    try {
      const useQuote = Boolean(pendingQuote && node.node_kind === 'markdown');
      await commentsApi.create(node.id, {
        anchor_revision: node.current_revision,
        anchor_type: useQuote
          ? 'text_quote'
          : node.node_kind === 'html_artifact'
          ? 'artifact_file'
          : 'heading_section',
        anchor_payload: useQuote
          ? {
              quote: pendingQuote!.quote,
              prefix: pendingQuote!.prefix,
              suffix: pendingQuote!.suffix,
            }
          : node.node_kind === 'html_artifact'
          ? { relative_path: activeAnchor }
          : { heading_slug: activeAnchor },
        body_markdown: body.trim(),
      });
      setBody('');
      onClearPendingQuote?.();
      setFilter('open');
      await queryClient.invalidateQueries({ queryKey: ['node-comments', node.id] });
      pushToast(useQuote ? '已添加划线批注' : '已添加批注', 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '发送批注失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  const handleResolve = async (commentId: string) => {
    try {
      await commentsApi.resolve(commentId);
      await queryClient.invalidateQueries({ queryKey: ['node-comments', node.id] });
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '解决批注失败', 'danger');
    }
  };

  const handleLocateQuote = (c: InlineCommentDTO) => {
    const q = typeof c.anchor_payload.quote === 'string' ? c.anchor_payload.quote : '';
    if (!q) return;
    const prefix = typeof c.anchor_payload.prefix === 'string' ? c.anchor_payload.prefix : '';
    const suffix = typeof c.anchor_payload.suffix === 'string' ? c.anchor_payload.suffix : '';
    const found = highlightQuoteInProse(q, prefix, suffix);
    if (!found) {
      pushToast('正文中未找到对应引用原文（可能已被修改）', 'warn');
    }
  };

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: '10px' }}>
      <form className="wb-card" onSubmit={handleSubmit}>
        <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: '6px' }}>
          <span style={{ fontSize: '12px', fontWeight: 600, color: 'var(--text-2)', display: 'inline-flex', alignItems: 'center', gap: '5px' }}>
            <MessageSquareQuote size={13} />
            {pendingQuote ? '划线批注' : '新增批注'}
          </span>
        </div>

        {pendingQuote ? (
          <div className="wb-comment-quote is-draft">
            <span className="wb-comment-quote-text">{pendingQuote.quote}</span>
            <button
              type="button"
              className="budde-icon-btn"
              style={{ width: '20px', height: '20px', flexShrink: 0 }}
              aria-label="取消划线引用"
              title="取消划线引用"
              onClick={() => onClearPendingQuote?.()}
            >
              <X size={12} />
            </button>
          </div>
        ) : anchorOptions.length > 0 ? (
          <Select
            ariaLabel="选择批注锚点"
            value={activeAnchor}
            onValueChange={setSelectedAnchor}
            options={anchorOptions}
          />
        ) : null}

        <textarea
          ref={textareaRef}
          className="budde-input budde-textarea wb-textarea"
          rows={3}
          placeholder={pendingQuote ? '针对上方选中文字输入批注…' : '记录审阅意见或给 Agent 的修改反馈…'}
          value={body}
          onChange={(e) => setBody(e.target.value)}
        />
        <Button type="submit" variant="primary" size="sm" disabled={busy || !body.trim()}>
          <Send size={12} /> 发布批注
        </Button>
      </form>

      <SegmentedTabs<CommentFilter>
        ariaLabel="筛选批注状态"
        value={filter}
        onValueChange={setFilter}
        items={[
          { value: 'open', label: `未解决 ${openCount}`, className: 'tnum' },
          { value: 'resolved', label: `已解决 ${resolvedCount}`, className: 'tnum' },
          { value: 'all', label: `全部 ${allComments.length}`, className: 'tnum' },
        ]}
      />

      {visibleComments.length === 0 ? (
        <div style={{ fontSize: '12px', color: 'var(--text-3-aa)', padding: '6px 2px' }}>
          {filter === 'open' ? '暂无未解决批注；在正文中选中文字即可发起划线批注' : '暂无批注'}
        </div>
      ) : (
        visibleComments.map((c) => {
          const isQuote = c.anchor_type === 'text_quote' && typeof c.anchor_payload.quote === 'string';
          const quoteText = isQuote ? String(c.anchor_payload.quote) : '';
          const anchorText =
            typeof c.anchor_payload.heading_slug === 'string'
              ? `#${c.anchor_payload.heading_slug}`
              : typeof c.anchor_payload.relative_path === 'string'
              ? c.anchor_payload.relative_path
              : c.anchor_type;
          return (
            <div key={c.id} className="wb-card" style={{ opacity: c.status === 'resolved' ? 0.68 : 1 }}>
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: '6px' }}>
                <span style={{ display: 'inline-flex', alignItems: 'center', gap: '6px', fontSize: '12px', fontWeight: 600 }}>
                  {c.author_type === 'agent' ? <AgentAvatar size="xs" name={c.author_label} /> : null}
                  {c.author_label}
                </span>
                <span className={`wb-badge tnum ${c.status === 'resolved' ? 'is-ok' : ''}`}>
                  {c.status === 'resolved' ? '已解决' : `r${c.anchor_revision}`}
                </span>
              </div>
              {isQuote ? (
                <button
                  type="button"
                  className="wb-comment-quote is-clickable"
                  title="点击在正文中定位引用原文"
                  onClick={() => handleLocateQuote(c)}
                >
                  <span className="wb-comment-quote-text">{quoteText}</span>
                </button>
              ) : (
                <div style={{ fontSize: '11px', color: 'var(--text-3-aa)', fontFamily: 'var(--font-mono)' }}>{anchorText}</div>
              )}
              <div style={{ fontSize: '12.5px', color: 'var(--text-1)', whiteSpace: 'pre-wrap', lineHeight: 1.55 }}>
                {c.body_markdown}
              </div>
              {c.status === 'open' ? (
                <Button size="sm" style={{ alignSelf: 'flex-start' }} onClick={() => void handleResolve(c.id)}>
                  <Check size={12} /> 标记已解决
                </Button>
              ) : null}
            </div>
          );
        })
      )}
    </div>
  );
}
