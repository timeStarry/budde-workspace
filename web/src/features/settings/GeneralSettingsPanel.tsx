import { useQuery } from '@tanstack/react-query';
import { Keyboard, LogOut, Monitor, Moon, Sun } from 'lucide-react';
import { authApi } from '../../shared/api/endpoints';
import { useLayoutStore, type ThemeScheme } from '../../app/stores/layoutStore';

const THEME_CHOICES: Array<{ id: ThemeScheme; label: string; hint: string; icon: typeof Sun }> = [
  { id: 'system', label: '跟随系统', hint: '自动匹配操作系统深浅色', icon: Monitor },
  { id: 'light', label: '浅色', hint: '明亮清爽的日光工作台', icon: Sun },
  { id: 'dark', label: '深色', hint: '低眩光沉浸式夜间阅读', icon: Moon },
];

const SHORTCUTS: Array<{ keys: string[]; label: string }> = [
  { keys: ['⌘', 'K'], label: '命令面板与全局搜索' },
  { keys: ['⌘', '\\'], label: '展开 / 收起左侧目录' },
  { keys: ['⌘', '⇧', 'O'], label: '展开 / 收起文档大纲' },
  { keys: ['⌘', '.'], label: '展开 / 收起右侧检查器' },
  { keys: ['⌘', 'S'], label: '手动保存检查点' },
  { keys: ['⌥', '⇧', 'T'], label: '恢复最近关闭的标签页' },
];

export function GeneralSettingsPanel({ onLoggedOut }: { onLoggedOut: () => void }) {
  const themeScheme = useLayoutStore((s) => s.themeScheme);
  const setThemeScheme = useLayoutStore((s) => s.setThemeScheme);
  const widePage = useLayoutStore((s) => s.widePage);
  const setWidePage = useLayoutStore((s) => s.setWidePage);

  const sessionQuery = useQuery({
    queryKey: ['auth-session'],
    queryFn: () => authApi.session(),
  });
  const user = sessionQuery.data?.user ?? null;
  const initial = (user?.display_name || user?.email || 'B').slice(0, 1).toUpperCase();

  return (
    <div className="wb-settings-sections">
      <section className="wb-settings-section">
        <h3 className="wb-settings-section-title">我的账号</h3>
        <div className="wb-settings-card wb-settings-account-row">
          <div className="wb-settings-avatar" aria-hidden="true">{initial}</div>
          <div className="wb-settings-account-meta">
            <strong>{user?.display_name ?? 'Owner'}</strong>
            <span>{user?.email ?? '已登录'}</span>
          </div>
          <button type="button" className="budde-btn is-compact" onClick={onLoggedOut}>
            <LogOut size={13} /> 退出登录
          </button>
        </div>
      </section>

      <section className="wb-settings-section">
        <h3 className="wb-settings-section-title">通用外观</h3>
        <div className="wb-settings-field-label">主题模式</div>
        <div className="wb-theme-grid" role="radiogroup" aria-label="主题模式">
          {THEME_CHOICES.map((ch) => {
            const Icon = ch.icon;
            const active = themeScheme === ch.id;
            return (
              <button
                key={ch.id}
                type="button"
                role="radio"
                aria-checked={active}
                className={`wb-theme-card ${active ? 'is-selected' : ''}`}
                onClick={() => setThemeScheme(ch.id)}
              >
                <span className={`wb-theme-preview is-${ch.id}`} aria-hidden="true">
                  <span className="wb-theme-preview-rail" />
                  <span className="wb-theme-preview-lines">
                    <span className="wb-theme-preview-bar" />
                    <span className="wb-theme-preview-bar is-short" />
                  </span>
                </span>
                <span className="wb-theme-card-label">
                  <Icon size={13} aria-hidden="true" />
                  <strong>{ch.label}</strong>
                </span>
                <span className="wb-theme-card-hint">{ch.hint}</span>
              </button>
            );
          })}
        </div>

        <div className="wb-settings-card" style={{ marginTop: '14px' }}>
          <div className="wb-settings-row">
            <div>
              <div className="wb-settings-row-title">编辑器默认页宽</div>
              <div className="wb-settings-row-hint">标准模式适合专注阅读，宽页适合表格与长文档</div>
            </div>
            <div className="wb-mode-switch" role="group" aria-label="默认页宽">
              <button
                type="button"
                className={`wb-mode-btn ${!widePage ? 'is-active' : ''}`}
                onClick={() => setWidePage(false)}
              >
                标准
              </button>
              <button
                type="button"
                className={`wb-mode-btn ${widePage ? 'is-active' : ''}`}
                onClick={() => setWidePage(true)}
              >
                宽页
              </button>
            </div>
          </div>
        </div>
      </section>

      <section className="wb-settings-section">
        <h3 className="wb-settings-section-title" style={{ display: 'inline-flex', alignItems: 'center', gap: '6px' }}>
          <Keyboard size={14} aria-hidden="true" /> 快捷键速查
        </h3>
        <div className="wb-settings-card wb-shortcut-grid">
          {SHORTCUTS.map((sc) => (
            <div key={sc.label} className="wb-shortcut-row">
              <span>{sc.label}</span>
              <span className="wb-kbd-group">
                {sc.keys.map((k) => (
                  <kbd key={k} className="wb-kbd">{k}</kbd>
                ))}
              </span>
            </div>
          ))}
        </div>
      </section>
    </div>
  );
}
