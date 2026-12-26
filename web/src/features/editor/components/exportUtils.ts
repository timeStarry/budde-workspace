import DOMPurify from 'dompurify';
import { buddeMarked, enhancePreviewHtml, MARKDOWN_PURIFY_CONFIG } from './calloutUtils';

export function buildCleanMarkdownExport(opts: {
  title: string;
  markdown: string;
  docType?: string;
  tags?: string[];
  createdAt?: string;
  updatedAt?: string;
  includeFrontmatter: boolean;
}): string {
  const body = (opts.markdown ?? '').replace(/\r\n/g, '\n').trim();
  if (!opts.includeFrontmatter) {
    return (body ? `${body}\n` : '');
  }
  const lines = ['---', `title: ${JSON.stringify(opts.title || 'Untitled')}`];
  if (opts.docType) lines.push(`doc_type: ${opts.docType}`);
  if (opts.tags && opts.tags.length > 0) {
    lines.push(`tags: [${opts.tags.map((t) => JSON.stringify(t)).join(', ')}]`);
  }
  if (opts.createdAt) lines.push(`created_at: ${opts.createdAt}`);
  if (opts.updatedAt) lines.push(`updated_at: ${opts.updatedAt}`);
  lines.push('---', '');
  if (body) lines.push(body, '');
  return lines.join('\n');
}

function escapeHtml(raw: string): string {
  return raw
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;');
}

export function buildStandaloneHtmlExport(opts: {
  title: string;
  markdown: string;
  createdAt?: string;
  updatedAt?: string;
  spaceId: string;
}): string {
  const rendered = buddeMarked.parse(opts.markdown ?? '', { async: false }) as string;
  const sanitized = DOMPurify.sanitize(rendered, MARKDOWN_PURIFY_CONFIG);
  const cleanBody =
    typeof DOMParser !== 'undefined' ? enhancePreviewHtml(sanitized, { readOnly: true }) : sanitized;
  const metaParts: string[] = [];
  if (opts.createdAt) metaParts.push(`创建于 ${new Date(opts.createdAt).toLocaleString()}`);
  if (opts.updatedAt) metaParts.push(`更新于 ${new Date(opts.updatedAt).toLocaleString()}`);

  return `<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width,initial-scale=1" />
<meta name="referrer" content="no-referrer" />
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src https: http: data:; style-src 'unsafe-inline'; font-src data:;" />
<title>${escapeHtml(opts.title || 'Document')}</title>
<style>
  body { font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC", sans-serif; color: #1f2329; background: #fff; margin: 0; padding: 48px 24px; line-height: 1.75; }
  main { max-width: 780px; margin: 0 auto; }
  h1.doc-title { font-size: 32px; line-height: 1.3; margin: 0 0 10px; }
  .doc-meta { font-size: 12.5px; color: #646a73; margin-bottom: 28px; padding-bottom: 14px; border-bottom: 1px solid #e6e8ec; }
  pre { background: #f6f7f9; padding: 14px 16px; border-radius: 8px; overflow-x: auto; font-size: 13px; }
  code { font-family: "JetBrains Mono", "Cascadia Mono", Consolas, monospace; font-size: 0.92em; }
  blockquote { border-left: 3px solid #d0d5dd; margin: 16px 0; padding: 6px 14px; color: #4e5969; background: #f7f8fa; border-radius: 0 6px 6px 0; }
  blockquote.wb-callout::before { content: attr(data-callout-title); display: block; font-weight: 600; margin-bottom: 4px; color: #1f2329; }
  ul[data-type="taskList"] { list-style: none; padding-left: 0; }
  ul[data-type="taskList"] li[data-type="taskItem"] { display: flex; gap: 8px; align-items: flex-start; }
  .tableWrapper { overflow-x: auto; }
  table { border-collapse: collapse; width: 100%; margin: 16px 0; }
  th, td { border: 1px solid #e6e8ec; padding: 8px 10px; text-align: left; }
  th { background: #f6f7f9; }
  details { border: 1px solid #e6e8ec; border-radius: 8px; padding: 10px 14px; margin: 12px 0; }
  summary { cursor: pointer; font-weight: 600; }
  img { max-width: 100%; border-radius: 6px; }
</style>
</head>
<body>
<main>
  <h1 class="doc-title">${escapeHtml(opts.title || 'Untitled')}</h1>
  ${metaParts.length > 0 ? `<div class="doc-meta">${escapeHtml(metaParts.join(' · '))}</div>` : ''}
  <article>${cleanBody}</article>
</main>
</body>
</html>`;
}

export function triggerDownload(filename: string, content: string, mimeType: string): void {
  const blob = new Blob([content], { type: mimeType });
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  a.remove();
  window.setTimeout(() => URL.revokeObjectURL(url), 1000);
}
