import {
  BookOpen,
  Calendar,
  Compass,
  Cpu,
  Database,
  FileCode2,
  FileText,
  Flame,
  Folder,
  Globe,
  Hash,
  Layers,
  Lightbulb,
  Map,
  Rocket,
  Sparkles,
  Shapes,
  Star,
  StickyNote,
  Target,
  Wrench,
} from 'lucide-react';
import type { DocType, DocumentCover, NodeKind, SpaceIcon } from '../api/types';
import { normalizeColorToken } from '../utils/colorToken';

export const DOC_TYPE_META: Record<DocType, { label: string; description: string }> = {
  document: { label: '通用文档', description: '适合长期沉淀的知识与文章' },
  note: { label: '随记', description: '轻量记录灵感与摘录' },
  spec: { label: '方案评审', description: '带结构化属性的技术/产品方案' },
  journal: { label: '日志', description: '按日期组织的日记、周报或复盘' },
  artifact_page: { label: '交互页', description: '沙箱隔离的交互式 HTML 文档' },
  canvas: { label: '画板', description: '可拖拽协作与 Agent 语义绘图的无限白板' },
};

export const LUCIDE_ICON_MAP = {
  'file-text': FileText,
  'sticky-note': StickyNote,
  'book-open': BookOpen,
  'file-code-2': FileCode2,
  compass: Compass,
  lightbulb: Lightbulb,
  layers: Layers,
  rocket: Rocket,
  calendar: Calendar,
  target: Target,
  sparkles: Sparkles,
  star: Star,
  flame: Flame,
  cpu: Cpu,
  database: Database,
  globe: Globe,
  map: Map,
  wrench: Wrench,
  'folder': Folder,
  'hash': Hash,
  'shapes': Shapes,
} as const;

export type CuratedLucideName = keyof typeof LUCIDE_ICON_MAP;
export const CURATED_LUCIDE_NAMES = Object.keys(LUCIDE_ICON_MAP) as CuratedLucideName[];

export const CURATED_EMOJIS = [
  '🚀', '💡', '🎯', '🧭', '📚', '✨', '🔥', '🧪',
  '🛠️', '📌', '🗂️', '📊', '🎨', '🧩', '🤖', '💎',
  '🌊', '🌿', '🌙', '☀️', '📅', '📦', '⚙️', '🔐',
  '💬', '🏷️', '⭐', '🏁', '🔍', '🎧', '📝', '📄',
];

export const ICON_COLOR_TOKENS = [
  'slate', 'blue', 'teal', 'green', 'amber', 'orange', 'rose', 'purple',
] as const;

export type IconColorToken = (typeof ICON_COLOR_TOKENS)[number];

export const ICON_DOT_VAR: Record<IconColorToken, string> = {
  slate: 'var(--tag-slate-dot)',
  blue: 'var(--tag-blue-dot)',
  teal: 'var(--tag-teal-dot)',
  green: 'var(--tag-green-dot)',
  amber: 'var(--tag-amber-dot)',
  orange: 'var(--tag-orange-dot)',
  rose: 'var(--tag-rose-dot)',
  purple: 'var(--tag-purple-dot)',
};

export const ICON_TEXT_VAR: Record<IconColorToken, string> = {
  slate: 'var(--tag-slate-text)',
  blue: 'var(--tag-blue-text)',
  teal: 'var(--tag-teal-text)',
  green: 'var(--tag-green-text)',
  amber: 'var(--tag-amber-text)',
  orange: 'var(--tag-orange-text)',
  rose: 'var(--tag-rose-text)',
  purple: 'var(--tag-purple-text)',
};

export interface CoverGradientPreset {
  id: string;
  label: string;
  css: string;
}

export const COVER_GRADIENTS: CoverGradientPreset[] = [
  { id: 'ocean', label: '海湾蓝', css: 'linear-gradient(120deg, #1d4ed8 0%, #0ea5e9 55%, #38bdf8 100%)' },
  { id: 'sunset', label: '暮霞橙', css: 'linear-gradient(120deg, #f97316 0%, #ec4899 60%, #8b5cf6 100%)' },
  { id: 'forest', label: '松林绿', css: 'linear-gradient(120deg, #065f46 0%, #0d9488 55%, #34d399 100%)' },
  { id: 'slate', label: '雾灰', css: 'linear-gradient(120deg, #334155 0%, #475569 55%, #94a3b8 100%)' },
  { id: 'aurora', label: '极光', css: 'linear-gradient(120deg, #0f766e 0%, #2563eb 50%, #7c3aed 100%)' },
  { id: 'amber', label: '暖琥珀', css: 'linear-gradient(120deg, #b45309 0%, #d97706 55%, #fbbf24 100%)' },
  { id: 'rose', label: '玫瑰', css: 'linear-gradient(120deg, #9f1239 0%, #e11d48 55%, #fb7185 100%)' },
  { id: 'midnight', label: '子夜', css: 'linear-gradient(120deg, #0f172a 0%, #1e293b 55%, #334155 100%)' },
];

export function resolveCoverGradientCss(preset?: string): string {
  return COVER_GRADIENTS.find((g) => g.id === preset)?.css ?? COVER_GRADIENTS[0]!.css;
}

export function resolveCoverAssetUrl(spaceId: string, cover: DocumentCover): string | null {
  if (cover.type !== 'asset' || !cover.asset_ref) return null;
  const m = /^assets\/[0-9a-f]{2}\/([0-9a-f]{64})\.[a-z0-9]{1,16}$/i.exec(cover.asset_ref);
  if (!m) return null;
  return `/api/v1/spaces/${spaceId}/media/by-hash/${m[1]}`;
}

export function DocIcon({
  icon,
  docType,
  nodeKind,
  size = 14,
}: {
  icon?: SpaceIcon | null;
  docType?: DocType | null;
  nodeKind?: NodeKind;
  size?: number;
}) {
  if (icon?.type === 'emoji' && icon.value) {
    return (
      <span
        className="wb-doc-emoji"
        style={{ fontSize: `${Math.max(12, Math.round(size * 0.96))}px`, lineHeight: 1 }}
        aria-hidden="true"
      >
        {icon.value}
      </span>
    );
  }
  if (icon?.type === 'lucide' && icon.value in LUCIDE_ICON_MAP) {
    const Comp = LUCIDE_ICON_MAP[icon.value as CuratedLucideName];
    const color = icon.color_token ? ICON_TEXT_VAR[normalizeColorToken(icon.color_token) as IconColorToken] : undefined;
    return <Comp size={size} aria-hidden="true" style={color ? { color, flexShrink: 0 } : { flexShrink: 0 }} />;
  }
  if (nodeKind === 'html_artifact' || docType === 'artifact_page') {
    return <FileCode2 size={size} aria-hidden="true" style={{ flexShrink: 0 }} />;
  }
  if (docType === 'canvas') return <Shapes size={size} aria-hidden="true" style={{ flexShrink: 0 }} />;
  if (docType === 'journal') return <Calendar size={size} aria-hidden="true" style={{ flexShrink: 0 }} />;
  if (docType === 'spec') return <Compass size={size} aria-hidden="true" style={{ flexShrink: 0 }} />;
  if (docType === 'note') return <StickyNote size={size} aria-hidden="true" style={{ flexShrink: 0 }} />;
  return <FileText size={size} aria-hidden="true" style={{ flexShrink: 0 }} />;
}
