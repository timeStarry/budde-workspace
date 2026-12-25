import { type FormEvent, useEffect, useState } from 'react';
import type { TreeNodeSummary } from '../shared/api/types';
import { Dialog } from '../shared/ui/Dialog';

export function CreateSpaceDialog({
  open,
  onOpenChange,
  onSubmit,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSubmit: (name: string, slug: string) => Promise<void> | void;
}) {
  const [name, setName] = useState('');
  const [slug, setSlug] = useState('');

  useEffect(() => {
    if (!open) {
      setName('');
      setSlug('');
    }
  }, [open]);

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault();
    void onSubmit(name, slug);
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange} title="新建空间">
      <form onSubmit={handleSubmit}>
        <div className="budde-dialog-body">
          <label className="auth-field">
            <span className="auth-label">空间名称</span>
            <input className="budde-input" required value={name} onChange={(e) => setName(e.target.value)} />
          </label>
          <label className="auth-field">
            <span className="auth-label">Slug（可选，URL 标识）</span>
            <input
              className="budde-input"
              placeholder="e.g. engineering"
              value={slug}
              onChange={(e) => setSlug(e.target.value)}
            />
          </label>
        </div>
        <div className="budde-dialog-footer">
          <button type="button" className="budde-btn" onClick={() => onOpenChange(false)}>
            取消
          </button>
          <button type="submit" className="budde-btn is-primary">
            创建
          </button>
        </div>
      </form>
    </Dialog>
  );
}

export function RenameNodeDialog({
  target,
  onClose,
  onSubmit,
}: {
  target: TreeNodeSummary | null;
  onClose: () => void;
  onSubmit: (target: TreeNodeSummary, nextTitle: string) => Promise<void> | void;
}) {
  const [title, setTitle] = useState(target?.title ?? '');

  useEffect(() => {
    setTitle(target?.title ?? '');
  }, [target]);

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault();
    if (!target || !title.trim()) return;
    void onSubmit(target, title.trim());
  };

  return (
    <Dialog open={target !== null} onOpenChange={(v) => !v && onClose()} title="重命名文档">
      <form onSubmit={handleSubmit}>
        <div className="budde-dialog-body">
          <input
            className="budde-input"
            required
            autoFocus
            value={title}
            onChange={(e) => setTitle(e.target.value)}
          />
        </div>
        <div className="budde-dialog-footer">
          <button type="button" className="budde-btn" onClick={onClose}>
            取消
          </button>
          <button type="submit" className="budde-btn is-primary">
            保存
          </button>
        </div>
      </form>
    </Dialog>
  );
}
