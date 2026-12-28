import { type RefObject, useEffect, useRef, useState } from 'react';
import { ImagePlus, Lock, LockOpen, Plus, ShieldCheck, SmilePlus, Trash2, Upload, X } from 'lucide-react';
import type { DocType, DocumentCover, ItemTypeDTO, NodeDetail, SpaceIcon } from '../../../shared/api/types';
import { AgentAvatar } from '../../../shared/ui/AgentAvatar';
import { Button } from '../../../shared/ui/Button';
import {
  COVER_GRADIENTS,
  CURATED_EMOJIS,
  CURATED_LUCIDE_NAMES,
  DocIcon,
  ICON_COLOR_TOKENS,
  ICON_DOT_VAR,
  resolveCoverAssetUrl,
  resolveCoverGradientCss,
} from '../../../shared/ui/DocIcon';
import { Input } from '../../../shared/ui/Field';
import { Popover } from '../../../shared/ui/Popover';
import { Select } from '../../../shared/ui/Select';
import { Slider } from '../../../shared/ui/Slider';
import { SegmentedTabs } from '../../../shared/ui/Tabs';
import { Switch } from '../../../shared/ui/Primitives';
import { useToastStore } from '../../../shared/ui/Toast';
import { uploadMediaFile } from '../upload/mediaUpload';

function formatCompactTime(iso?: string): string {
  if (!iso) return '—';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '—';
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

function CustomMetaTextInput({
  type,
  value,
  placeholder,
  readOnly,
  width,
  onCommit,
}: {
  type: 'text' | 'url' | 'date';
  value: string;
  placeholder?: string;
  readOnly: boolean;
  width: string;
  onCommit: (nextVal: string) => void;
}) {
  const [draft, setDraft] = useState(value);
  useEffect(() => {
    setDraft(value);
  }, [value]);

  const commit = (val: string) => {
    if (val !== value) onCommit(val);
  };

  return (
    <Input
      inputSize="sm"
      type={type}
      placeholder={placeholder}
      readOnly={readOnly}
      value={draft}
      style={{ width, height: '28px' }}
      onChange={(e) => {
        const next = e.target.value;
        setDraft(next);
        if (type === 'date' && (next === '' || /^\d{4}-\d{2}-\d{2}$/.test(next))) {
          commit(next);
        }
      }}
      onBlur={() => commit(draft)}
      onKeyDown={(e) => {
        if (e.key === 'Enter' && !e.nativeEvent.isComposing) {
          e.preventDefault();
          commit(draft);
          (e.currentTarget as HTMLInputElement).blur();
        }
      }}
    />
  );
}

export function DocumentHeader({
  node,
  title,
  titleInputRef,
  readOnly,
  docTypes = [],
  onTitleChange,
  onTitleEnter,
  onUpdateMeta,
  onManageDocTypes,
  onAutoEnrollWorkflow,
  isSealed = false,
  isUnlocked = false,
  onRequestSeal,
  onRequestLock,
  onRequestUnseal,
}: {
  node: NodeDetail;
  title: string;
  titleInputRef: RefObject<HTMLTextAreaElement | null>;
  readOnly: boolean;
  docTypes?: ItemTypeDTO[];
  onTitleChange: (nextTitle: string) => void;
  onTitleEnter: () => void;
  onUpdateMeta: (patch: {
    doc_type?: DocType;
    item_type_id?: string | null;
    icon?: SpaceIcon | null;
    cover?: DocumentCover | null;
    meta?: Record<string, unknown>;
    tags?: string[];
  }) => Promise<void>;
  onManageDocTypes?: () => void;
  onAutoEnrollWorkflow?: (itemTypeId: string) => Promise<void>;
  isSealed?: boolean;
  isUnlocked?: boolean;
  onRequestSeal?: () => void;
  onRequestLock?: () => void;
  onRequestUnseal?: () => void;
}) {
  const pushToast = useToastStore((s) => s.push);
  const coverInputRef = useRef<HTMLInputElement>(null);
  const [iconTab, setIconTab] = useState<'emoji' | 'lucide'>('emoji');
  const [iconColor, setIconColor] = useState<string>(node.icon?.color_token || 'blue');
  const [tagDraft, setTagDraft] = useState('');
  const [addingTag, setAddingTag] = useState(false);
  const [uploadingCover, setUploadingCover] = useState(false);

  const cover = node.cover ?? null;
  const coverUrl = cover ? resolveCoverAssetUrl(node.space_id, cover) : null;
  const coverPosY = cover?.position_y ?? 50;
  const meta = (node.meta ?? {}) as Record<string, unknown>;
  const docType: DocType = node.doc_type ?? 'document';
  const activeType = docTypes.find((t) => t.id === node.item_type_id) ?? null;
  const typeSelectOptions = [
    { value: '__none__', label: '通用文档', description: '无自定义结构化属性' },
    ...docTypes.map((t) => ({
      value: t.id,
      label: t.name,
      description: t.custom_fields?.length
        ? `${t.custom_fields.length} 个属性字段${t.workflow_enabled ? ' · 关联工作流' : ''}`
        : t.workflow_enabled
        ? '关联工作流阶段'
        : '自定义文档类型',
    })),
  ];

  const handleCoverUpload = async (file: File | null) => {
    if (!file) return;
    setUploadingCover(true);
    try {
      const up = await uploadMediaFile(node.space_id, file);
      await onUpdateMeta({
        cover: { type: 'asset', asset_ref: up.assetRef, position_y: 50 },
      });
      pushToast('头图已更新', 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '上传头图失败', 'danger');
    } finally {
      setUploadingCover(false);
    }
  };

  const handleAddTag = async () => {
    const clean = tagDraft.trim();
    if (!clean) {
      setAddingTag(false);
      return;
    }
    const next = Array.from(new Set([...(node.tags ?? []), clean]));
    setTagDraft('');
    setAddingTag(false);
    await onUpdateMeta({ tags: next });
  };

  const coverPopoverContent = (
    <div style={{ width: '252px', display: 'flex', flexDirection: 'column', gap: '10px', padding: '4px' }}>
      <div style={{ fontSize: '12px', fontWeight: 600, color: 'var(--text-1)' }}>渐变头图</div>
      <div className="wb-cover-grid">
        {COVER_GRADIENTS.map((g) => (
          <button
            key={g.id}
            type="button"
            className={`wb-cover-swatch ${cover?.type === 'gradient' && cover.preset === g.id ? 'is-selected' : ''}`}
            style={{ background: g.css }}
            title={g.label}
            aria-label={`选择渐变 ${g.label}`}
            onClick={() => void onUpdateMeta({ cover: { type: 'gradient', preset: g.id, position_y: 50 } })}
          />
        ))}
      </div>
      <Button size="sm" disabled={uploadingCover} onClick={() => coverInputRef.current?.click()}>
        <Upload size={12} /> {uploadingCover ? '上传中…' : '上传图片头图'}
      </Button>
      {cover?.type === 'asset' ? (
        <div style={{ display: 'flex', flexDirection: 'column', gap: '4px' }}>
          <div style={{ fontSize: '11.5px', color: 'var(--text-3-aa)' }}>垂直焦点：{coverPosY}%</div>
          <Slider
            ariaLabel="头图垂直焦点"
            min={0}
            max={100}
            step={5}
            value={coverPosY}
            onValueChange={(v) =>
              void onUpdateMeta({ cover: { ...cover, position_y: Math.round(v) } })
            }
          />
        </div>
      ) : null}
      {cover ? (
        <Button variant="danger" size="sm" onClick={() => void onUpdateMeta({ cover: null })}>
          <Trash2 size={12} /> 移除头图
        </Button>
      ) : null}
    </div>
  );

  const iconPopoverContent = (
    <div style={{ width: '268px', display: 'flex', flexDirection: 'column', gap: '8px', padding: '4px' }}>
      <SegmentedTabs
        ariaLabel="选择图标类型"
        value={iconTab}
        onValueChange={setIconTab}
        items={[
          { value: 'emoji', label: 'Emoji' },
          { value: 'lucide', label: '线稿图标' },
        ]}
      />
      {iconTab === 'emoji' ? (
        <div className="wb-emoji-grid">
          {CURATED_EMOJIS.map((em) => (
            <button
              key={em}
              type="button"
              className={`wb-emoji-btn ${node.icon?.type === 'emoji' && node.icon.value === em ? 'is-selected' : ''}`}
              onClick={() => void onUpdateMeta({ icon: { type: 'emoji', value: em, color_token: iconColor } })}
            >
              {em}
            </button>
          ))}
        </div>
      ) : (
        <>
          <div style={{ display: 'flex', gap: '6px', flexWrap: 'wrap' }}>
            {ICON_COLOR_TOKENS.map((tok) => (
              <button
                key={tok}
                type="button"
                className={`wb-icon-color-btn ${iconColor === tok ? 'is-selected' : ''}`}
                style={{ background: ICON_DOT_VAR[tok] }}
                aria-label={`颜色 ${tok}`}
                onClick={() => setIconColor(tok)}
              />
            ))}
          </div>
          <div className="wb-emoji-grid">
            {CURATED_LUCIDE_NAMES.map((name) => (
              <button
                key={name}
                type="button"
                className={`wb-emoji-btn ${node.icon?.type === 'lucide' && node.icon.value === name ? 'is-selected' : ''}`}
                aria-label={name}
                onClick={() =>
                  void onUpdateMeta({ icon: { type: 'lucide', value: name, color_token: iconColor } })
                }
              >
                <DocIcon icon={{ type: 'lucide', value: name, color_token: iconColor }} size={16} />
              </button>
            ))}
          </div>
        </>
      )}
      {node.icon ? (
        <Button variant="ghost" size="sm" onClick={() => void onUpdateMeta({ icon: null })}>
          移除图标
        </Button>
      ) : null}
    </div>
  );

  return (
    <div className="wb-doc-header">
      <input
        ref={coverInputRef}
        type="file"
        accept="image/*"
        hidden
        onChange={(e) => {
          void handleCoverUpload(e.target.files?.[0] ?? null);
          e.target.value = '';
        }}
      />

      {cover ? (
        <div
          className="wb-doc-cover"
          style={
            coverUrl
              ? undefined
              : { background: resolveCoverGradientCss(cover.preset) }
          }
        >
          {coverUrl ? (
            <img
              src={coverUrl}
              alt=""
              className="wb-doc-cover-img"
              style={{ objectPosition: `center ${coverPosY}%` }}
            />
          ) : null}
          {!readOnly ? (
            <div className="wb-doc-cover-actions">
              <Popover
                ariaLabel="更换头图"
                trigger={
                  <span className="budde-btn is-compact">
                    <ImagePlus size={12} /> 更换头图
                  </span>
                }
              >
                {coverPopoverContent}
              </Popover>
              <Button size="sm" onClick={() => void onUpdateMeta({ cover: null })}>
                移除
              </Button>
            </div>
          ) : null}
        </div>
      ) : null}

      {!readOnly ? (
        <div className="wb-doc-header-actions">
          {!node.icon ? (
            <Popover
              ariaLabel="添加图标"
              trigger={
                <span className="wb-doc-meta-action">
                  <SmilePlus size={13} /> 添加图标
                </span>
              }
            >
              {iconPopoverContent}
            </Popover>
          ) : null}
          {!cover ? (
            <Popover
              ariaLabel="添加头图"
              trigger={
                <span className="wb-doc-meta-action">
                  <ImagePlus size={13} /> 添加头图
                </span>
              }
            >
              {coverPopoverContent}
            </Popover>
          ) : null}
          {node.node_kind === 'markdown' ? (
            <Select
              ariaLabel="选择文档类型"
              value={node.item_type_id ?? '__none__'}
              className="wb-doc-type-select"
              onValueChange={(v) => {
                const nextTypeId = v === '__none__' ? null : v;
                void (async () => {
                  await onUpdateMeta({ item_type_id: nextTypeId });
                  if (nextTypeId && onAutoEnrollWorkflow) {
                    const chosen = docTypes.find((t) => t.id === nextTypeId);
                    if (chosen?.workflow_enabled) {
                      await onAutoEnrollWorkflow(nextTypeId);
                    }
                  }
                })();
              }}
              options={typeSelectOptions}
            />
          ) : null}
          {node.node_kind === 'markdown' && onManageDocTypes ? (
            <button type="button" className="wb-doc-meta-action" onClick={onManageDocTypes}>
              配置类型
            </button>
          ) : null}
          {node.node_kind === 'markdown' && !isSealed && onRequestSeal ? (
            <button type="button" className="wb-doc-meta-action" onClick={onRequestSeal}>
              <Lock size={12} /> 端到端加密
            </button>
          ) : null}
          {node.node_kind === 'markdown' && isSealed && isUnlocked ? (
            <>
              <span className="wb-sealed-badge">
                <ShieldCheck size={12} /> 端到端加密 · 已解锁
              </span>
              {onRequestLock ? (
                <button type="button" className="wb-doc-meta-action" onClick={onRequestLock}>
                  <Lock size={12} /> 立即锁定
                </button>
              ) : null}
              {onRequestUnseal ? (
                <button type="button" className="wb-doc-meta-action" onClick={onRequestUnseal}>
                  <LockOpen size={12} /> 解除加密
                </button>
              ) : null}
            </>
          ) : null}
        </div>
      ) : null}

      <div className="wb-doc-title-row">
        {node.icon ? (
          readOnly ? (
            <span className="wb-doc-title-icon">
              <DocIcon icon={node.icon} docType={docType} nodeKind={node.node_kind} size={30} />
            </span>
          ) : (
            <Popover
              ariaLabel="更换文档图标"
              trigger={
                <span className="wb-doc-title-icon" title="更换图标">
                  <DocIcon icon={node.icon} docType={docType} nodeKind={node.node_kind} size={30} />
                </span>
              }
            >
              {iconPopoverContent}
            </Popover>
          )
        ) : null}
        <textarea
          ref={titleInputRef}
          rows={1}
          className="wb-doc-title-input"
          value={title}
          placeholder="无标题文档"
          readOnly={readOnly}
          aria-label="文档标题"
          onChange={(e) => onTitleChange(e.target.value.replace(/\r?\n/g, ' '))}
          onKeyDown={(e) => {
            if (e.key === 'Enter' && !e.nativeEvent.isComposing) {
              e.preventDefault();
              onTitleEnter();
            }
          }}
        />
      </div>

      <div className="wb-doc-meta-bar tnum">
        <span className="wb-doc-meta-item">创建于 {formatCompactTime(node.created_at)}</span>
        <span className="wb-doc-meta-dot" aria-hidden="true">·</span>
        <span className="wb-doc-meta-item">更新于 {formatCompactTime(node.updated_at)}</span>
        {node.last_edited_by ? (
          <>
            <span className="wb-doc-meta-dot" aria-hidden="true">·</span>
            <span className="wb-doc-meta-item wb-doc-meta-author">
              {node.last_edited_by.author_type === 'agent' ? (
                <AgentAvatar
                  size="xs"
                  name={node.last_edited_by.display_name}
                  profile={{
                    avatar_kind:
                      node.last_edited_by.avatar_kind ??
                      (node.last_edited_by.avatar_url ? 'image' : 'initials'),
                    avatar_emoji: node.last_edited_by.avatar_emoji,
                    avatar_color_token: node.last_edited_by.avatar_color_token,
                    avatar_url: node.last_edited_by.avatar_url,
                    display_name: node.last_edited_by.display_name,
                  }}
                />
              ) : null}
              <span>{node.last_edited_by.display_name}</span>
            </span>
          </>
        ) : null}
        <span className="wb-doc-meta-dot" aria-hidden="true">·</span>
        <span className="wb-doc-meta-item">{node.word_count} 字</span>

        {(node.tags ?? []).map((tag) => (
          <span key={tag} className="wb-doc-tag-chip">
            #{tag}
            {!readOnly ? (
              <button
                type="button"
                className="wb-doc-tag-remove"
                aria-label={`移除标签 ${tag}`}
                onClick={() => void onUpdateMeta({ tags: (node.tags ?? []).filter((t) => t !== tag) })}
              >
                <X size={10} />
              </button>
            ) : null}
          </span>
        ))}
        {!readOnly ? (
          addingTag ? (
            <Input
              inputSize="sm"
              autoFocus
              placeholder="输入标签回车"
              value={tagDraft}
              style={{ width: '110px', height: '22px', fontSize: '11.5px' }}
              onChange={(e) => setTagDraft(e.target.value)}
              onBlur={() => void handleAddTag()}
              onKeyDown={(e) => {
                if (e.key === 'Enter') {
                  e.preventDefault();
                  void handleAddTag();
                } else if (e.key === 'Escape') {
                  setTagDraft('');
                  setAddingTag(false);
                }
              }}
            />
          ) : (
            <button type="button" className="wb-doc-tag-add" onClick={() => setAddingTag(true)}>
              <Plus size={10} /> 标签
            </button>
          )
        ) : null}
      </div>

      {activeType && (activeType.custom_fields?.length ?? 0) > 0 ? (
        <div className="wb-doc-type-props">
          {activeType.custom_fields.map((field) => {
            const rawVal = meta[field.key];
            if (field.type === 'select') {
              const opts = [
                { value: '__unset__', label: '未选择' },
                ...(field.options ?? []).map((o) => ({ value: o, label: o })),
              ];
              return (
                <div key={field.key} className="wb-doc-prop">
                  <span className="wb-doc-prop-label">{field.label}</span>
                  <Select
                    ariaLabel={field.label}
                    value={typeof rawVal === 'string' && rawVal ? rawVal : '__unset__'}
                    disabled={readOnly}
                    onValueChange={(v) =>
                      void onUpdateMeta({ meta: { ...meta, [field.key]: v === '__unset__' ? '' : v } })
                    }
                    options={opts}
                  />
                </div>
              );
            }
            if (field.type === 'date') {
              return (
                <div key={field.key} className="wb-doc-prop">
                  <span className="wb-doc-prop-label">{field.label}</span>
                  <CustomMetaTextInput
                    type="date"
                    readOnly={readOnly}
                    value={typeof rawVal === 'string' ? rawVal : ''}
                    width="150px"
                    onCommit={(nextVal) => void onUpdateMeta({ meta: { ...meta, [field.key]: nextVal } })}
                  />
                </div>
              );
            }
            if (field.type === 'checkbox') {
              return (
                <div key={field.key} className="wb-doc-prop">
                  <span className="wb-doc-prop-label">{field.label}</span>
                  <Switch
                    label={field.label}
                    checked={Boolean(rawVal)}
                    disabled={readOnly}
                    onChange={(checked) => void onUpdateMeta({ meta: { ...meta, [field.key]: checked } })}
                  />
                </div>
              );
            }
            return (
              <div key={field.key} className="wb-doc-prop">
                <span className="wb-doc-prop-label">{field.label}</span>
                <CustomMetaTextInput
                  type={field.type === 'url' ? 'url' : 'text'}
                  placeholder={field.placeholder || '未填写'}
                  readOnly={readOnly}
                  value={typeof rawVal === 'string' ? rawVal : ''}
                  width={field.type === 'url' ? '210px' : '150px'}
                  onCommit={(nextVal) => void onUpdateMeta({ meta: { ...meta, [field.key]: nextVal } })}
                />
              </div>
            );
          })}
        </div>
      ) : null}
    </div>
  );
}
