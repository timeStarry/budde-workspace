import { useState } from 'react';
import { Download, FileCode2, FileText, Printer } from 'lucide-react';
import type { NodeDetail } from '../../../shared/api/types';
import { Button } from '../../../shared/ui/Button';
import { Dialog } from '../../../shared/ui/Dialog';
import { Switch } from '../../../shared/ui/Primitives';
import { useToastStore } from '../../../shared/ui/Toast';
import { buildCleanMarkdownExport, buildStandaloneHtmlExport, triggerDownload } from './exportUtils';

export default function ExportDocumentDialog({
  open,
  onOpenChange,
  node,
  title,
  markdown,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  node: NodeDetail;
  title: string;
  markdown: string;
}) {
  const pushToast = useToastStore((s) => s.push);
  const [includeFrontmatter, setIncludeFrontmatter] = useState(false);

  const safeBase = (node.slug || title || 'document').replace(/[^a-zA-Z0-9\u4e00-\u9fa5-_]+/g, '-').slice(0, 64) || 'document';

  const handleExportMd = () => {
    const out = buildCleanMarkdownExport({
      title,
      markdown,
      docType: node.doc_type,
      tags: node.tags,
      createdAt: node.created_at,
      updatedAt: node.updated_at,
      includeFrontmatter,
    });
    triggerDownload(`${safeBase}.md`, out, 'text/markdown;charset=utf-8');
    pushToast('已导出干净 Markdown', 'ok');
    onOpenChange(false);
  };

  const handleExportHtml = () => {
    const html = buildStandaloneHtmlExport({
      title,
      markdown,
      createdAt: node.created_at,
      updatedAt: node.updated_at,
      spaceId: node.space_id,
    });
    triggerDownload(`${safeBase}.html`, html, 'text/html;charset=utf-8');
    pushToast('已导出独立 HTML 文档', 'ok');
    onOpenChange(false);
  };

  const handlePrintPdf = () => {
    onOpenChange(false);
    window.setTimeout(() => window.print(), 120);
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange} title="导出文档">
      <div className="budde-dialog-body" style={{ gap: '12px' }}>
        <div className="wb-card" style={{ gap: '8px' }}>
          <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: '8px' }}>
            <span style={{ display: 'inline-flex', alignItems: 'center', gap: '6px', fontSize: '13px', fontWeight: 600 }}>
              <FileText size={14} /> 干净 Markdown (.md)
            </span>
            <Button variant="primary" size="sm" onClick={handleExportMd}>
              <Download size={12} /> 下载
            </Button>
          </div>
          <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', fontSize: '12px', color: 'var(--text-2)' }}>
            <span>包含 YAML Frontmatter（类型 / 标签 / 创建时间）</span>
            <Switch
              checked={includeFrontmatter}
              onChange={setIncludeFrontmatter}
              label="包含 YAML Frontmatter"
            />
          </div>
        </div>

        <div className="wb-card" style={{ flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', gap: '8px' }}>
          <div>
            <div style={{ display: 'inline-flex', alignItems: 'center', gap: '6px', fontSize: '13px', fontWeight: 600 }}>
              <FileCode2 size={14} /> 独立 HTML (.html)
            </div>
            <div style={{ fontSize: '12px', color: 'var(--text-3-aa)' }}>包含排版样式、标题与时间信息的单文件网页</div>
          </div>
          <Button size="sm" onClick={handleExportHtml}>
            <Download size={12} /> 下载
          </Button>
        </div>

        <div className="wb-card" style={{ flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', gap: '8px' }}>
          <div>
            <div style={{ display: 'inline-flex', alignItems: 'center', gap: '6px', fontSize: '13px', fontWeight: 600 }}>
              <Printer size={14} /> 打印 / 另存为 PDF
            </div>
            <div style={{ fontSize: '12px', color: 'var(--text-3-aa)' }}>自动隐藏导航栏与编辑控件，仅输出纯净文档</div>
          </div>
          <Button size="sm" onClick={handlePrintPdf}>
            打印
          </Button>
        </div>
      </div>
      <div className="budde-dialog-footer">
        <Button onClick={() => onOpenChange(false)}>关闭</Button>
      </div>
    </Dialog>
  );
}
