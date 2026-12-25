import { RotateCcw } from 'lucide-react';
import {
  EDITOR_CUSTOM_WIDTH_MAX,
  EDITOR_CUSTOM_WIDTH_MIN,
  resolveDocStageMaxWidth,
  useLayoutStore,
  type DefaultEditorMode,
  type EditorFontFamily,
  type EditorFontSize,
  type EditorLineHeight,
  type EditorWidthMode,
} from '../../app/stores/layoutStore';
import { Switch } from '../../shared/ui/Primitives';

const WIDTH_PRESETS: Array<{ id: Exclude<EditorWidthMode, 'custom'>; label: string; hint: string }> = [
  { id: 'standard', label: '标准', hint: '800px' },
  { id: 'medium', label: '适中', hint: '960px' },
  { id: 'wide', label: '宽页', hint: '1160px' },
  { id: 'full', label: '铺满', hint: '100%' },
];

const FONT_SIZE_OPTIONS: EditorFontSize[] = [14, 15, 16, 18];

const LINE_HEIGHT_OPTIONS: Array<{ value: EditorLineHeight; label: string }> = [
  { value: 1.6, label: '紧凑 1.6' },
  { value: 1.75, label: '舒适 1.75' },
  { value: 1.95, label: '宽松 1.95' },
];

const FONT_FAMILY_OPTIONS: Array<{ value: EditorFontFamily; label: string }> = [
  { value: 'sans', label: '无衬线' },
  { value: 'serif', label: '衬线' },
  { value: 'mono', label: '等宽' },
];

const EDITOR_MODE_OPTIONS: Array<{ value: DefaultEditorMode; label: string }> = [
  { value: 'edit', label: '富文本' },
  { value: 'split', label: '分屏' },
  { value: 'source', label: '源码' },
];

export function EditorSettingsPanel() {
  const {
    editorWidthMode,
    editorCustomWidth,
    editorFontSize,
    editorLineHeight,
    editorFontFamily,
    outlineOpen,
    showBlockHandle,
    defaultEditorMode,
    setEditorWidthMode,
    setEditorCustomWidth,
    setEditorFontSize,
    setEditorLineHeight,
    setEditorFontFamily,
    setOutlineOpen,
    setShowBlockHandle,
    setDefaultEditorMode,
    resetEditorPrefs,
  } = useLayoutStore();

  const resolvedWidthLabel =
    editorWidthMode === 'full' ? '铺满' : resolveDocStageMaxWidth(editorWidthMode, editorCustomWidth);
  const sliderValue =
    editorWidthMode === 'medium'
      ? 960
      : editorWidthMode === 'wide'
      ? 1160
      : editorWidthMode === 'standard'
      ? 800
      : editorCustomWidth;

  return (
    <div className="wb-settings-sections">
      <section className="wb-settings-section">
        <h3 className="wb-settings-section-title">版面宽度</h3>
        <div className="wb-settings-card" style={{ gap: '14px' }}>
          <div className="wb-settings-row">
            <div>
              <div className="wb-settings-row-title">正文区域宽度</div>
              <div className="wb-settings-row-hint">标准适合专注阅读，宽页与铺满适合宽表与方案文档</div>
            </div>
            <div className="wb-mode-switch" role="group" aria-label="正文宽度预设">
              {WIDTH_PRESETS.map((p) => (
                <button
                  key={p.id}
                  type="button"
                  title={p.hint}
                  className={`wb-mode-btn ${editorWidthMode === p.id ? 'is-active' : ''}`}
                  onClick={() => setEditorWidthMode(p.id)}
                >
                  {p.label}
                </button>
              ))}
            </div>
          </div>

          <div className="wb-range-row">
            <label htmlFor="editor-custom-width-range" className="wb-range-label">
              自定义宽度
            </label>
            <input
              id="editor-custom-width-range"
              type="range"
              className="wb-range-slider"
              min={EDITOR_CUSTOM_WIDTH_MIN}
              max={EDITOR_CUSTOM_WIDTH_MAX}
              step={20}
              value={sliderValue}
              onChange={(e) => setEditorCustomWidth(Number(e.target.value))}
            />
            <span className="wb-range-value tnum">{resolvedWidthLabel}</span>
          </div>
        </div>
      </section>

      <section className="wb-settings-section">
        <h3 className="wb-settings-section-title">排版样式</h3>
        <div className="wb-settings-card" style={{ gap: '14px' }}>
          <div className="wb-settings-row">
            <div>
              <div className="wb-settings-row-title">正文字号</div>
              <div className="wb-settings-row-hint">实时作用于富文本编辑与分屏预览正文</div>
            </div>
            <div className="wb-mode-switch" role="group" aria-label="正文字号">
              {FONT_SIZE_OPTIONS.map((sz) => (
                <button
                  key={sz}
                  type="button"
                  className={`wb-mode-btn tnum ${editorFontSize === sz ? 'is-active' : ''}`}
                  onClick={() => setEditorFontSize(sz)}
                >
                  {sz}px
                </button>
              ))}
            </div>
          </div>

          <div className="wb-settings-row">
            <div>
              <div className="wb-settings-row-title">正文行高</div>
              <div className="wb-settings-row-hint">调节段落呼吸感与中文长文阅读舒适度</div>
            </div>
            <div className="wb-mode-switch" role="group" aria-label="正文行高">
              {LINE_HEIGHT_OPTIONS.map((opt) => (
                <button
                  key={opt.value}
                  type="button"
                  className={`wb-mode-btn ${editorLineHeight === opt.value ? 'is-active' : ''}`}
                  onClick={() => setEditorLineHeight(opt.value)}
                >
                  {opt.label}
                </button>
              ))}
            </div>
          </div>

          <div className="wb-settings-row">
            <div>
              <div className="wb-settings-row-title">正文字体</div>
              <div className="wb-settings-row-hint">支持在现代无衬线、长文衬线与等宽阅读间切换</div>
            </div>
            <div className="wb-mode-switch" role="group" aria-label="正文字体">
              {FONT_FAMILY_OPTIONS.map((opt) => (
                <button
                  key={opt.value}
                  type="button"
                  className={`wb-mode-btn ${editorFontFamily === opt.value ? 'is-active' : ''}`}
                  onClick={() => setEditorFontFamily(opt.value)}
                >
                  {opt.label}
                </button>
              ))}
            </div>
          </div>
        </div>
      </section>

      <section className="wb-settings-section">
        <h3 className="wb-settings-section-title">编辑行为</h3>
        <div className="wb-settings-card" style={{ gap: '14px' }}>
          <div className="wb-settings-row">
            <div>
              <div className="wb-settings-row-title">新开文档默认视图</div>
              <div className="wb-settings-row-hint">点击目录树打开新的 Markdown 文档时使用的初始模式</div>
            </div>
            <div className="wb-mode-switch" role="group" aria-label="新开文档默认视图">
              {EDITOR_MODE_OPTIONS.map((opt) => (
                <button
                  key={opt.value}
                  type="button"
                  className={`wb-mode-btn ${defaultEditorMode === opt.value ? 'is-active' : ''}`}
                  onClick={() => setDefaultEditorMode(opt.value)}
                >
                  {opt.label}
                </button>
              ))}
            </div>
          </div>

          <div className="wb-settings-row">
            <div>
              <div className="wb-settings-row-title">默认展开文档目录大纲</div>
              <div className="wb-settings-row-hint">宽屏下悬浮于左侧留白区，不侵占居中正文位置</div>
            </div>
            <Switch label="默认展开文档目录大纲" checked={outlineOpen} onChange={setOutlineOpen} />
          </div>

          <div className="wb-settings-row">
            <div>
              <div className="wb-settings-row-title">桌面端显示左侧块操作手柄</div>
              <div className="wb-settings-row-hint">悬停段落时显示 [T ::] 拖拽与块类型转换菜单</div>
            </div>
            <Switch label="桌面端显示左侧块操作手柄" checked={showBlockHandle} onChange={setShowBlockHandle} />
          </div>
        </div>
      </section>

      <div>
        <button type="button" className="budde-btn is-compact" onClick={resetEditorPrefs}>
          <RotateCcw size={12} /> 恢复默认编辑配置
        </button>
      </div>
    </div>
  );
}
