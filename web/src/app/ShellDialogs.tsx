import { type FormEvent, useEffect, useState } from 'react';
import type { TreeNodeSummary } from '../shared/api/types';
import { Button } from '../shared/ui/Button';
import { Dialog } from '../shared/ui/Dialog';
import { FormField, Input } from '../shared/ui/Field';
import { ColorSwatchPicker } from '../shared/ui/Primitives';
import type { CanonicalColorToken } from '../shared/utils/colorToken';

export function CreateSpaceDialog({
  open,
  onOpenChange,
  onSubmit,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSubmit: (name: string, slug: string, colorToken: CanonicalColorToken) => Promise<void> | void;
}) {
  const [name, setName] = useState('');
  const [slug, setSlug] = useState('');
  const [colorToken, setColorToken] = useState<CanonicalColorToken>('blue');

  useEffect(() => {
    if (!open) {
      setName('');
      setSlug('');
      setColorToken('blue');
    }
  }, [open]);

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault();
    void onSubmit(name, slug, colorToken);
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange} title="新建空间">
      <form onSubmit={handleSubmit}>
        <div className="budde-dialog-body">
          <FormField label="空间名称" htmlFor="create-space-name">
            <Input id="create-space-name" required value={name} onChange={(e) => setName(e.target.value)} />
          </FormField>
          <FormField label="Slug（可选，URL 标识）" htmlFor="create-space-slug">
            <Input
              id="create-space-slug"
              placeholder="e.g. engineering"
              value={slug}
              onChange={(e) => setSlug(e.target.value)}
            />
          </FormField>
          <FormField label="标识色">
            <ColorSwatchPicker value={colorToken} onChange={setColorToken} ariaLabel="选择新空间标识色" />
          </FormField>
        </div>
        <div className="budde-dialog-footer">
          <Button onClick={() => onOpenChange(false)}>取消</Button>
          <Button type="submit" variant="primary">创建</Button>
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
          <Input
            required
            autoFocus
            value={title}
            onChange={(e) => setTitle(e.target.value)}
          />
        </div>
        <div className="budde-dialog-footer">
          <Button onClick={onClose}>取消</Button>
          <Button type="submit" variant="primary">保存</Button>
        </div>
      </form>
    </Dialog>
  );
}
