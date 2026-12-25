import { type FormEvent, useMemo, useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Check, Send } from 'lucide-react';
import { artifactsApi, commentsApi } from '../../shared/api/endpoints';
import type { NodeDetail } from '../../shared/api/types';
import { AgentAvatar } from '../../shared/ui/AgentAvatar';
import { Dropdown } from '../../shared/ui/Primitives';
import { useToastStore } from '../../shared/ui/Toast';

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

export function NodeCommentsPanel({ node }: { node: NodeDetail | null }) {
  const queryClient = useQueryClient();
  const pushToast = useToastStore((s) => s.push);
  const [body, setBody] = useState('');
  const [selectedAnchor, setSelectedAnchor] = useState('');
  const [busy, setBusy] = useState(false);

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

  const comments = commentsQuery.data?.comments ?? [];
  const activeAnchor = selectedAnchor || anchorOptions[0]?.value || (node.node_kind === 'html_artifact' ? 'index.html' : 'document');

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    if (!body.trim() || busy) return;
    setBusy(true);
    try {
      await commentsApi.create(node.id, {
        anchor_revision: node.current_revision,
        anchor_type: node.node_kind === 'html_artifact' ? 'artifact_file' : 'heading_section',
        anchor_payload:
          node.node_kind === 'html_artifact'
            ? { relative_path: activeAnchor }
            : { heading_slug: activeAnchor },
        body_markdown: body.trim(),
      });
      setBody('');
      await queryClient.invalidateQueries({ queryKey: ['node-comments', node.id] });
      pushToast('已添加评论', 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '发送评论失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  const handleResolve = async (commentId: string) => {
    try {
      await commentsApi.resolve(commentId);
      await queryClient.invalidateQueries({ queryKey: ['node-comments', node.id] });
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '解决评论失败', 'danger');
    }
  };

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: '10px' }}>
      <form className="wb-card" onSubmit={handleSubmit}>
        <span style={{ fontSize: '12px', fontWeight: 600, color: 'var(--text-2)' }}>新增批注</span>
        {anchorOptions.length > 0 ? (
          <Dropdown
            ariaLabel="选择批注锚点"
            trigger={
              <span className="budde-btn is-compact" style={{ width: '100%', justifyContent: 'space-between' }}>
                <span style={{ overflow: 'hidden', textOverflow: 'ellipsis' }}>
                  {anchorOptions.find((a) => a.value === activeAnchor)?.label ?? activeAnchor}
                </span>
                <span>▾</span>
              </span>
            }
            options={anchorOptions}
            onSelect={setSelectedAnchor}
          />
        ) : null}
        <textarea
          className="budde-input wb-textarea"
          rows={3}
          placeholder="记录审阅意见或给 Agent 的修改反馈…"
          value={body}
          onChange={(e) => setBody(e.target.value)}
        />
        <button type="submit" className="budde-btn is-primary is-compact" disabled={busy || !body.trim()}>
          <Send size={12} /> 发布批注
        </button>
      </form>

      <div style={{ fontSize: '12px', fontWeight: 600, color: 'var(--text-2)' }} className="tnum">
        批注线程（{comments.length}）
      </div>

      {comments.length === 0 ? (
        <div style={{ fontSize: '12px', color: 'var(--text-3-aa)' }}>暂无批注</div>
      ) : (
        comments.map((c) => {
          const anchorText =
            typeof c.anchor_payload.heading_slug === 'string'
              ? `#${c.anchor_payload.heading_slug}`
              : typeof c.anchor_payload.relative_path === 'string'
              ? c.anchor_payload.relative_path
              : c.anchor_type;
          return (
            <div key={c.id} className="wb-card" style={{ opacity: c.status === 'resolved' ? 0.65 : 1 }}>
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: '6px' }}>
                <span style={{ display: 'inline-flex', alignItems: 'center', gap: '6px', fontSize: '12px', fontWeight: 600 }}>
                  {c.author_type === 'agent' ? <AgentAvatar size="xs" name={c.author_label} /> : null}
                  {c.author_label}
                </span>
                <span className={`wb-badge tnum ${c.status === 'resolved' ? 'is-ok' : ''}`}>
                  {c.status === 'resolved' ? '已解决' : `r${c.anchor_revision}`}
                </span>
              </div>
              <div style={{ fontSize: '11px', color: 'var(--text-3-aa)', fontFamily: 'var(--font-mono)' }}>{anchorText}</div>
              <div style={{ fontSize: '12.5px', color: 'var(--text-1)', whiteSpace: 'pre-wrap' }}>{c.body_markdown}</div>
              {c.status === 'open' ? (
                <button type="button" className="budde-btn is-compact" style={{ alignSelf: 'flex-start' }} onClick={() => void handleResolve(c.id)}>
                  <Check size={11} /> 标记已解决
                </button>
              ) : null}
            </div>
          );
        })
      )}
    </div>
  );
}
