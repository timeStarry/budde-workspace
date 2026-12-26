import { useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { FileText, Search } from 'lucide-react';
import { nodesApi } from '../../../shared/api/endpoints';
import { Button } from '../../../shared/ui/Button';
import { Dialog } from '../../../shared/ui/Dialog';
import { Input } from '../../../shared/ui/Field';

export default function InsertWikiLinkDialog({
  open,
  onOpenChange,
  spaceId,
  onInsert,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  spaceId: string;
  onInsert: (nodeId: string, title: string) => void;
}) {
  const [query, setQuery] = useState('');
  const trimmed = query.trim();

  const searchQuery = useQuery({
    queryKey: ['wikilink-search', trimmed],
    queryFn: () => nodesApi.search(trimmed, { limit: 20 }),
    enabled: open && trimmed.length > 0,
  });

  const treeQuery = useQuery({
    queryKey: ['tree', spaceId],
    queryFn: () => nodesApi.tree(spaceId),
    enabled: open && trimmed.length === 0 && Boolean(spaceId),
  });

  const results = trimmed.length > 0
    ? (searchQuery.data?.items ?? []).map((it) => ({
        id: it.node_id,
        title: it.title,
        hint: it.snippet || '',
      }))
    : (treeQuery.data?.items ?? []).slice(0, 25).map((it) => ({
        id: it.id,
        title: it.title,
        hint: '',
      }));

  return (
    <Dialog open={open} onOpenChange={onOpenChange} title="插入文档内链（[[ULID]]）">
      <div style={{ display: 'flex', flexDirection: 'column', gap: '12px' }}>
        <div style={{ display: 'flex', alignItems: 'center', gap: '6px' }}>
          <Search size={14} style={{ color: 'var(--text-3-aa)', flexShrink: 0 }} aria-hidden="true" />
          <Input
            autoFocus
            placeholder="搜索任意空间文档标题或正文关键词…"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            style={{ flex: 1 }}
          />
        </div>

        <div style={{ display: 'flex', flexDirection: 'column', gap: '6px', maxHeight: '300px', overflowY: 'auto' }}>
          {searchQuery.isLoading || treeQuery.isLoading ? (
            <div style={{ padding: '16px', textAlign: 'center', fontSize: '12.5px', color: 'var(--text-3-aa)' }}>
              正在检索文档…
            </div>
          ) : results.length === 0 ? (
            <div style={{ padding: '16px', textAlign: 'center', fontSize: '12.5px', color: 'var(--text-3-aa)' }}>
              未找到匹配文档
            </div>
          ) : (
            results.map((item) => (
              <button
                key={item.id}
                type="button"
                className="wb-card"
                style={{
                  flexDirection: 'row',
                  alignItems: 'center',
                  justifyContent: 'space-between',
                  gap: '8px',
                  cursor: 'pointer',
                  textAlign: 'left',
                }}
                onClick={() => {
                  onInsert(item.id, item.title);
                  setQuery('');
                  onOpenChange(false);
                }}
              >
                <span style={{ display: 'inline-flex', alignItems: 'center', gap: '7px', minWidth: 0 }}>
                  <FileText size={13} style={{ color: 'var(--accent-text)', flexShrink: 0 }} />
                  <strong style={{ fontSize: '13px', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                    {item.title}
                  </strong>
                </span>
                <code className="wb-mono-chip">{item.id.slice(-6)}</code>
              </button>
            ))
          )}
        </div>

        <div style={{ display: 'flex', justifyContent: 'flex-end' }}>
          <Button type="button" size="sm" onClick={() => onOpenChange(false)}>
            关闭
          </Button>
        </div>
      </div>
    </Dialog>
  );
}
