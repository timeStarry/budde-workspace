import { useMemo, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { Flame, Keyboard, LogOut, Monitor, Moon, Sun } from 'lucide-react';
import { authApi } from '../../shared/api/endpoints';
import type { ActivityDayDTO } from '../../shared/api/types';
import { Button } from '../../shared/ui/Button';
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

const WEEKDAY_LABELS = ['', '一', '', '三', '', '五', ''];

function formatWordCount(words: number): string {
  if (words >= 10000) {
    return `${(words / 10000).toFixed(words >= 100000 ? 1 : 2)} 万`;
  }
  return words.toLocaleString();
}

function buildHeatmapColumns(daily: ActivityDayDTO[]) {
  if (daily.length === 0) {
    return { weeks: [] as Array<Array<ActivityDayDTO | null>>, monthMarkers: [] as Array<{ col: number; label: string }> };
  }
  const first = daily[0]!;
  const [fy, fm, fd] = first.date.split('-').map(Number);
  const firstDow = new Date(fy!, (fm ?? 1) - 1, fd ?? 1).getDay(); // 0=Sun..6=Sat

  const padded: Array<ActivityDayDTO | null> = [];
  for (let i = 0; i < firstDow; i++) padded.push(null);
  for (const d of daily) padded.push(d);
  while (padded.length % 7 !== 0) padded.push(null);

  const weeks: Array<Array<ActivityDayDTO | null>> = [];
  const monthMarkers: Array<{ col: number; label: string }> = [];
  let lastMonth = -1;

  for (let col = 0; col < padded.length / 7; col++) {
    const slice = padded.slice(col * 7, col * 7 + 7);
    weeks.push(slice);
    const anchor = slice.find((cell) => cell !== null);
    if (anchor) {
      const m = Number(anchor.date.slice(5, 7));
      if (m !== lastMonth) {
        // Avoid crowding the first month label if it's only 1–2 columns before the next month.
        const prev = monthMarkers[monthMarkers.length - 1];
        if (!prev || col - prev.col >= 3) {
          monthMarkers.push({ col, label: `${m}月` });
        }
        lastMonth = m;
      }
    }
  }
  return { weeks, monthMarkers };
}

function AccountActivityHeatmap() {
  const [hovered, setHovered] = useState<ActivityDayDTO | null>(null);
  const tzOffset = useMemo(() => -new Date().getTimezoneOffset(), []);
  const heatmapQuery = useQuery({
    queryKey: ['auth-activity-heatmap', 365, tzOffset],
    queryFn: () => authApi.activityHeatmap(365, tzOffset),
    staleTime: 60_000,
  });

  const data = heatmapQuery.data;
  const { weeks, monthMarkers } = useMemo(
    () => buildHeatmapColumns(data?.daily ?? []),
    [data?.daily]
  );

  const monthByCol = useMemo(() => {
    const map = new Map<number, string>();
    for (const m of monthMarkers) map.set(m.col, m.label);
    return map;
  }, [monthMarkers]);

  return (
    <section className="wb-settings-section">
      <div className="wb-heatmap-head">
        <h3 className="wb-settings-section-title" style={{ display: 'inline-flex', alignItems: 'center', gap: '6px' }}>
          <Flame size={14} aria-hidden="true" style={{ color: 'var(--accent-text)' }} />
          写作活跃热力图
        </h3>
        {data ? (
          <span className="wb-heatmap-range tnum">
            {data.start_date} – {data.end_date}
          </span>
        ) : null}
      </div>

      <div className="wb-settings-card wb-heatmap-card">
        {heatmapQuery.isLoading ? (
          <div className="wb-heatmap-loading">正在统计近一年创作与编辑记录…</div>
        ) : heatmapQuery.isError || !data ? (
          <div className="wb-heatmap-loading">暂无法加载活跃度数据</div>
        ) : (
          <>
            <div className="wb-heatmap-kpis">
              <div className="wb-heatmap-kpi">
                <span className="wb-heatmap-kpi-label">文档总数</span>
                <strong className="wb-heatmap-kpi-val tnum">{data.summary.total_docs.toLocaleString()}</strong>
              </div>
              <div className="wb-heatmap-kpi">
                <span className="wb-heatmap-kpi-label">累计字数</span>
                <strong className="wb-heatmap-kpi-val tnum">{formatWordCount(data.summary.total_words)}</strong>
              </div>
              <div className="wb-heatmap-kpi">
                <span className="wb-heatmap-kpi-label">近一年活跃</span>
                <strong className="wb-heatmap-kpi-val tnum">{data.summary.active_days} 天</strong>
              </div>
              <div
                className="wb-heatmap-kpi"
                title={`近一年最长连续写作 ${data.summary.longest_streak} 天`}
              >
                <span className="wb-heatmap-kpi-label">连续写作</span>
                <strong className="wb-heatmap-kpi-val tnum">
                  {data.summary.current_streak} 天
                  {data.summary.longest_streak > data.summary.current_streak ? (
                    <span className="wb-heatmap-kpi-sub"> / 最长 {data.summary.longest_streak}</span>
                  ) : null}
                </strong>
              </div>
            </div>

            <div className="wb-heatmap-scroll">
              <div className="wb-heatmap-matrix">
                <div className="wb-heatmap-weekdays" aria-hidden="true">
                  <span className="wb-heatmap-month-spacer" />
                  {WEEKDAY_LABELS.map((lbl, idx) => (
                    <span key={idx} className="wb-heatmap-weekday">
                      {lbl}
                    </span>
                  ))}
                </div>

                <div className="wb-heatmap-weeks" role="grid" aria-label="近一年每日写作活跃热力图">
                  {weeks.map((week, colIdx) => (
                    <div key={colIdx} className="wb-heatmap-week" role="row">
                      <span className="wb-heatmap-month-label" aria-hidden="true">
                        {monthByCol.get(colIdx) ?? ''}
                      </span>
                      {week.map((day, rowIdx) =>
                        day ? (
                          <button
                            key={day.date}
                            type="button"
                            role="gridcell"
                            className={`wb-heatmap-cell is-l${day.level}`}
                            aria-label={`${day.date}：新建 ${day.created_count} 篇，编辑 ${day.edit_count} 次`}
                            title={`${day.date} · 共 ${day.count} 次活动（新建 ${day.created_count} 篇 / 编辑 ${day.edit_count} 次）`}
                            onMouseEnter={() => setHovered(day)}
                            onMouseLeave={() => setHovered((cur) => (cur?.date === day.date ? null : cur))}
                            onFocus={() => setHovered(day)}
                            onBlur={() => setHovered((cur) => (cur?.date === day.date ? null : cur))}
                          />
                        ) : (
                          <span key={`pad-${colIdx}-${rowIdx}`} className="wb-heatmap-cell is-pad" aria-hidden="true" />
                        )
                      )}
                    </div>
                  ))}
                </div>
              </div>
            </div>

            <div className="wb-heatmap-footer">
              <span className="wb-heatmap-readout tnum">
                {hovered
                  ? `${hovered.date}：新建 ${hovered.created_count} 篇 · 编辑 ${hovered.edit_count} 次（共 ${hovered.count} 次）`
                  : `近 365 天共 ${data.summary.total_activities.toLocaleString()} 次新建与修订，单日峰值 ${data.summary.max_daily_count} 次`}
              </span>
              <span className="wb-heatmap-legend" aria-hidden="true">
                <span>少</span>
                <span className="wb-heatmap-swatch is-l0" />
                <span className="wb-heatmap-swatch is-l1" />
                <span className="wb-heatmap-swatch is-l2" />
                <span className="wb-heatmap-swatch is-l3" />
                <span className="wb-heatmap-swatch is-l4" />
                <span>多</span>
              </span>
            </div>
          </>
        )}
      </div>
    </section>
  );
}

export function GeneralSettingsPanel({ onLoggedOut }: { onLoggedOut: () => void }) {
  const themeScheme = useLayoutStore((s) => s.themeScheme);
  const setThemeScheme = useLayoutStore((s) => s.setThemeScheme);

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
          <Button size="sm" onClick={onLoggedOut}>
            <LogOut size={13} /> 退出登录
          </Button>
        </div>
      </section>

      <AccountActivityHeatmap />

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
