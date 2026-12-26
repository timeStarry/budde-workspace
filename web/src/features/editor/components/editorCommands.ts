import type { Editor } from '@tiptap/react';

export type SlashCommandId =
  | 'paragraph'
  | 'h1'
  | 'h2'
  | 'h3'
  | 'ol'
  | 'ul'
  | 'task'
  | 'code'
  | 'quote'
  | 'hr'
  | 'table'
  | 'callout'
  | 'toggle'
  | 'image'
  | 'mermaid'
  | 'canvas'
  | 'artifact'
  | 'wikilink'
  | 'secret';

export type SlashGroup = 'basic' | 'advanced';
export type SlashColorTone = 'blue' | 'purple' | 'teal' | 'green' | 'orange' | 'amber';

export interface SlashCommandItem {
  id: SlashCommandId;
  group: SlashGroup;
  label: string;
  hint: string;
  shortGlyph: string;
  aliases: string[];
  colorTone: SlashColorTone;
}

export const SLASH_GROUPS: Array<{ id: SlashGroup; label: string }> = [
  { id: 'basic', label: '基础' },
  { id: 'advanced', label: '结构与媒体' },
];

export const SLASH_COMMAND_ITEMS: SlashCommandItem[] = [
  {
    id: 'paragraph',
    group: 'basic',
    label: '文本',
    hint: 'Text',
    shortGlyph: 'T',
    aliases: ['text', 'p', 'paragraph', 'zhengwen', 'wenben', 'duanluo', '文本', '正文', '段落'],
    colorTone: 'blue',
  },
  {
    id: 'h1',
    group: 'basic',
    label: '一级标题',
    hint: '#',
    shortGlyph: 'H1',
    aliases: ['h1', 'title', 'heading1', 'biaoti', '1', '标题', '一级标题'],
    colorTone: 'blue',
  },
  {
    id: 'h2',
    group: 'basic',
    label: '二级标题',
    hint: '##',
    shortGlyph: 'H2',
    aliases: ['h2', 'heading2', 'biaoti', '2', '标题', '二级标题'],
    colorTone: 'blue',
  },
  {
    id: 'h3',
    group: 'basic',
    label: '三级标题',
    hint: '###',
    shortGlyph: 'H3',
    aliases: ['h3', 'heading3', 'biaoti', '3', '标题', '三级标题'],
    colorTone: 'blue',
  },
  {
    id: 'ol',
    group: 'basic',
    label: '有序列表',
    hint: '1.',
    shortGlyph: '1.',
    aliases: ['ol', 'ordered', 'numbered', 'list', 'youxu', 'bianhao', '有序', '编号', '列表'],
    colorTone: 'purple',
  },
  {
    id: 'ul',
    group: 'basic',
    label: '无序列表',
    hint: '-',
    shortGlyph: '•',
    aliases: ['ul', 'bullet', 'list', 'wuxu', '无序', '列表'],
    colorTone: 'purple',
  },
  {
    id: 'task',
    group: 'basic',
    label: '任务列表',
    hint: '- [ ]',
    shortGlyph: '☑',
    aliases: ['todo', 'task', 'check', 'checkbox', 'renwu', 'daiban', '任务', '待办', '复选'],
    colorTone: 'teal',
  },
  {
    id: 'code',
    group: 'basic',
    label: '代码块',
    hint: '```',
    shortGlyph: '{}',
    aliases: ['code', 'fence', 'pre', 'daima', '代码', '代码块'],
    colorTone: 'green',
  },
  {
    id: 'quote',
    group: 'basic',
    label: '引用',
    hint: '>',
    shortGlyph: '“',
    aliases: ['quote', 'blockquote', 'yinyong', '引用'],
    colorTone: 'blue',
  },
  {
    id: 'hr',
    group: 'basic',
    label: '分隔线',
    hint: '---',
    shortGlyph: '—',
    aliases: ['hr', 'divider', 'rule', 'line', 'fengexian', '分隔', '分割', '线'],
    colorTone: 'orange',
  },
  {
    id: 'table',
    group: 'advanced',
    label: '表格',
    hint: '3×3',
    shortGlyph: '⊞',
    aliases: ['table', 'grid', 'biaoge', '表格'],
    colorTone: 'teal',
  },
  {
    id: 'callout',
    group: 'advanced',
    label: '提示高亮块',
    hint: '[!NOTE]',
    shortGlyph: '!',
    aliases: ['callout', 'note', 'tip', 'alert', 'gaoliang', 'tishi', '提示', '高亮', '标注'],
    colorTone: 'amber',
  },
  {
    id: 'toggle',
    group: 'advanced',
    label: '折叠块',
    hint: 'Toggle',
    shortGlyph: '▸',
    aliases: ['toggle', 'details', 'collapse', 'zhedie', '折叠', '展开'],
    colorTone: 'blue',
  },
  {
    id: 'image',
    group: 'advanced',
    label: '上传图片',
    hint: 'IMG',
    shortGlyph: '图',
    aliases: ['image', 'img', 'pic', 'photo', 'upload', 'tupian', '图片'],
    colorTone: 'green',
  },
  {
    id: 'mermaid',
    group: 'advanced',
    label: 'Mermaid 图表',
    hint: 'mermaid',
    shortGlyph: 'M',
    aliases: ['mermaid', 'diagram', 'chart', 'flowchart', 'sequence', 'liuchengtu', '图表', '流程图', '时序图'],
    colorTone: 'teal',
  },
  {
    id: 'canvas',
    group: 'advanced',
    label: '画板图表',
    hint: 'Canvas',
    shortGlyph: 'C',
    aliases: ['canvas', 'whiteboard', 'excalidraw', 'draw', 'huaban', '画板', '白板', '架构图'],
    colorTone: 'orange',
  },
  {
    id: 'artifact',
    group: 'advanced',
    label: '交互 HTML 块',
    hint: 'HTML',
    shortGlyph: '<>',
    aliases: ['html', 'artifact', 'embed', 'zip', 'sandbox', 'chanwu', '产物', '网页', '交互'],
    colorTone: 'purple',
  },
  {
    id: 'wikilink',
    group: 'advanced',
    label: '文档内链',
    hint: '[[ULID]]',
    shortGlyph: '链',
    aliases: ['link', 'wikilink', 'ref', 'doc', 'neilian', 'yinyong', '内链', '文档链接', '双向链接'],
    colorTone: 'blue',
  },
  {
    id: 'secret',
    group: 'advanced',
    label: '密文凭据引用',
    hint: '{{secret}}',
    shortGlyph: '密',
    aliases: ['secret', 'miwen', 'pingju', 'key', 'token', 'password', '密文', '凭据', '密钥'],
    colorTone: 'amber',
  },
];

export const BLOCK_CONVERT_IDS: SlashCommandId[] = [
  'paragraph',
  'h1',
  'h2',
  'h3',
  'ol',
  'ul',
  'task',
  'code',
  'quote',
  'table',
];

export const BLOCK_CONVERT_ITEMS: SlashCommandItem[] = BLOCK_CONVERT_IDS.map(
  (id) => SLASH_COMMAND_ITEMS.find((it) => it.id === id)!
);

export function filterSlashCommands(query: string): SlashCommandItem[] {
  const q = query.trim().toLowerCase();
  if (!q) return SLASH_COMMAND_ITEMS;
  return SLASH_COMMAND_ITEMS.filter(
    (it) =>
      it.label.toLowerCase().includes(q) ||
      it.id.toLowerCase().includes(q) ||
      it.hint.toLowerCase().includes(q) ||
      it.aliases.some((alias) => alias.toLowerCase().includes(q))
  );
}

export interface ActiveBlockInfo {
  id: SlashCommandId;
  shortLabel: string;
}

export function describeActiveBlock(editor: Editor | null): ActiveBlockInfo {
  if (!editor) return { id: 'paragraph', shortLabel: 'T' };
  if (editor.isActive('heading', { level: 1 })) return { id: 'h1', shortLabel: 'H1' };
  if (editor.isActive('heading', { level: 2 })) return { id: 'h2', shortLabel: 'H2' };
  if (editor.isActive('heading', { level: 3 })) return { id: 'h3', shortLabel: 'H3' };
  if (editor.isActive('taskList')) return { id: 'task', shortLabel: '☑' };
  if (editor.isActive('orderedList')) return { id: 'ol', shortLabel: '1.' };
  if (editor.isActive('bulletList')) return { id: 'ul', shortLabel: '•' };
  if (editor.isActive('codeBlock')) return { id: 'code', shortLabel: '{}' };
  if (editor.isActive('blockquote')) return { id: 'quote', shortLabel: '“' };
  if (editor.isActive('table')) return { id: 'table', shortLabel: '⊞' };
  return { id: 'paragraph', shortLabel: 'T' };
}

export function describeDomBlock(el: Element): ActiveBlockInfo {
  const tag = el.tagName.toLowerCase();
  if (tag === 'h1') return { id: 'h1', shortLabel: 'H1' };
  if (tag === 'h2') return { id: 'h2', shortLabel: 'H2' };
  if (tag === 'h3') return { id: 'h3', shortLabel: 'H3' };
  if (tag === 'ol') return { id: 'ol', shortLabel: '1.' };
  if (tag === 'ul') {
    return el.getAttribute('data-type') === 'taskList'
      ? { id: 'task', shortLabel: '☑' }
      : { id: 'ul', shortLabel: '•' };
  }
  if (tag === 'pre') return { id: 'code', shortLabel: '{}' };
  if (tag === 'blockquote') return { id: 'quote', shortLabel: '“' };
  if (tag === 'table') return { id: 'table', shortLabel: '⊞' };
  if (tag === 'hr') return { id: 'hr', shortLabel: '—' };
  return { id: 'paragraph', shortLabel: 'T' };
}

export interface ExecuteBlockCallbacks {
  onRequestUploadImage: () => void;
  onRequestUploadArtifact: () => void;
  onRequestInsertCanvas?: () => void;
  onRequestInsertWikiLink?: () => void;
  onRequestInsertSecret?: () => void;
}

export function normalizeTableCellMarkdown(raw: string): string {
  // Collapse block newlines inside a table cell to <br> so GFM pipe tables stay intact.
  return raw
    .trim()
    .replace(/\n{2,}/g, '<br>')
    .replace(/\n/g, '<br>')
    .replace(/(?<!\\)\|/g, '\\|');
}

export function executeBlockCommand(
  editor: Editor,
  id: SlashCommandId,
  callbacks: ExecuteBlockCallbacks
): void {
  switch (id) {
    case 'paragraph':
      editor.chain().focus().setParagraph().run();
      break;
    case 'h1':
      editor.chain().focus().toggleHeading({ level: 1 }).run();
      break;
    case 'h2':
      editor.chain().focus().toggleHeading({ level: 2 }).run();
      break;
    case 'h3':
      editor.chain().focus().toggleHeading({ level: 3 }).run();
      break;
    case 'ol':
      editor.chain().focus().toggleOrderedList().run();
      break;
    case 'ul':
      editor.chain().focus().toggleBulletList().run();
      break;
    case 'task':
      editor.chain().focus().toggleTaskList().run();
      break;
    case 'code':
      editor.chain().focus().toggleCodeBlock().run();
      break;
    case 'quote':
      editor.chain().focus().toggleBlockquote().run();
      break;
    case 'hr':
      editor.chain().focus().setHorizontalRule().run();
      break;
    case 'table':
      editor.chain().focus().insertTable({ rows: 3, cols: 3, withHeaderRow: true }).run();
      break;
    case 'callout':
      editor
        .chain()
        .focus()
        .insertContent({
          type: 'blockquote',
          attrs: { 'data-callout': 'note', 'data-callout-title': '说明' },
          content: [{ type: 'paragraph', content: [{ type: 'text', text: '在此输入提示内容…' }] }],
        })
        .run();
      break;
    case 'toggle':
      editor
        .chain()
        .focus()
        .insertContent({
          type: 'detailsBlock',
          attrs: { summary: '点击展开详情' },
          content: [{ type: 'paragraph', content: [{ type: 'text', text: '在此输入折叠内容…' }] }],
        })
        .run();
      break;
    case 'image':
      callbacks.onRequestUploadImage();
      break;
    case 'mermaid':
      editor
        .chain()
        .focus()
        .insertContent({
          type: 'codeBlock',
          attrs: { language: 'mermaid' },
          content: [
            {
              type: 'text',
              text: 'flowchart LR\n    A[输入] --> B{处理}\n    B --> C[输出]',
            },
          ],
        })
        .run();
      break;
    case 'canvas':
      callbacks.onRequestInsertCanvas?.();
      break;
    case 'artifact':
      callbacks.onRequestUploadArtifact();
      break;
    case 'wikilink':
      callbacks.onRequestInsertWikiLink?.();
      break;
    case 'secret':
      callbacks.onRequestInsertSecret?.();
      break;
  }
}
