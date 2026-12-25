import { useEffect, useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Layers, Settings2 } from 'lucide-react';
import { lifecycleApi, spacesApi } from '../../shared/api/endpoints';
import type { SpaceSummary } from '../../shared/api/types';
import { Button } from '../../shared/ui/Button';
import { ColorDot, Switch } from '../../shared/ui/Primitives';
import { useToastStore } from '../../shared/ui/Toast';

export function LifecycleSettingsPanel({
  spaces,
  initialSpaceId,
  onSelectActiveSpace,
  onSpaceUpdated,
  onOpenLifecycleConfig,
}: {
  spaces: SpaceSummary[];
  initialSpaceId: string | null;
  onSelectActiveSpace: (spaceId: string) => void;
  onSpaceUpdated: (updated: SpaceSummary) => void;
  onOpenLifecycleConfig: (space: SpaceSummary) => void;
}) {
  const queryClient = useQueryClient();
  const pushToast = useToastStore((s) => s.push);
  const [selectedId, setSelectedId] = useState<string | null>(initialSpaceId ?? spaces[0]?.id ?? null);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (initialSpaceId && spaces.some((s) => s.id === initialSpaceId)) {
      setSelectedId(initialSpaceId);
    } else if (!selectedId || !spaces.some((s) => s.id === selectedId)) {
      setSelectedId(spaces[0]?.id ?? null);
    }
  }, [initialSpaceId, spaces, selectedId]);

  const space = spaces.find((s) => s.id === selectedId) ?? spaces[0] ?? null;
  const enabled = Boolean(space?.enabled_modules.lifecycle);

  const configQuery = useQuery({
    queryKey: ['lifecycle-config', space?.id],
    queryFn: () => lifecycleApi.getConfig(space!.id),
    enabled: Boolean(space?.id && enabled),
  });

  if (!space) {
    return <div className="wb-empty-state">暂无可配置的空间</div>;
  }

  const itemTypes = configQuery.data?.item_types ?? [];

  const handleToggle = async (next: boolean) => {
    setBusy(true);
    try {
      const updated = await spacesApi.update(space.id, {
        enabled_modules: { lifecycle: next },
      });
      onSpaceUpdated(updated);
      if (next) {
        await queryClient.invalidateQueries({ queryKey: ['lifecycle-config', space.id] });
      }
      pushToast(next ? '已启用生命周期工作流' : '已隐藏生命周期工作流（数据已保留）', 'ok');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '更新工作流开关失败', 'danger');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="wb-settings-sections">
      <div className="wb-space-picker-strip">
        <div className="wb-space-picker-pills" role="tablist" aria-label="选择空间">
          {spaces.map((sp) => (
            <button
              key={sp.id}
              type="button"
              role="tab"
              aria-selected={sp.id === space.id}
              className={`wb-space-picker-pill ${sp.id === space.id ? 'is-active' : ''}`}
              onClick={() => {
                setSelectedId(sp.id);
                onSelectActiveSpace(sp.id);
              }}
            >
              <ColorDot token={sp.icon.color_token} size={7} />
              <span>{sp.name}</span>
              {sp.enabled_modules.lifecycle ? <span className="wb-badge is-ok">已启用</span> : null}
            </button>
          ))}
        </div>
      </div>

      <section className="wb-settings-section">
        <h3 className="wb-settings-section-title">模块开关</h3>
        <div className="wb-settings-card">
          <div className="wb-settings-row">
            <div>
              <div className="wb-settings-row-title">正交生命周期工作流</div>
              <div className="wb-settings-row-hint">
                为当前空间启用想法池、阶段看板与回顾提醒；关闭仅隐藏入口，既有推进数据完整保留
              </div>
            </div>
            <Switch
              label="启用正交生命周期工作流"
              checked={enabled}
              disabled={busy}
              onChange={(next) => void handleToggle(next)}
            />
          </div>
        </div>
      </section>

      {enabled ? (
        <section className="wb-settings-section">
          <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: '8px' }}>
            <h3 className="wb-settings-section-title" style={{ margin: 0 }}>条目类型与阶段流转</h3>
            <Button
              variant="secondary"
              size="sm"
              onClick={() => onOpenLifecycleConfig(space)}
            >
              <Settings2 size={13} /> 配置类型与阶段…
            </Button>
          </div>

          {configQuery.isLoading ? (
            <div className="wb-settings-card" style={{ fontSize: '12.5px', color: 'var(--text-3-aa)' }}>
              正在加载条目类型与阶段配置…
            </div>
          ) : itemTypes.length === 0 ? (
            <div className="wb-settings-card" style={{ gap: '8px' }}>
              <div style={{ fontSize: '13px', color: 'var(--text-2)' }}>当前空间尚未配置条目类型。</div>
              <Button
                variant="secondary"
                size="sm"
                style={{ alignSelf: 'flex-start' }}
                onClick={() => onOpenLifecycleConfig(space)}
              >
                <Layers size={13} /> 立即添加类型
              </Button>
            </div>
          ) : (
            <div className="wb-lc-list">
              {itemTypes.map((type) => (
                <div key={type.id} className="wb-settings-card" style={{ gap: '8px' }}>
                  <div className="wb-settings-row">
                    <span style={{ display: 'inline-flex', alignItems: 'center', gap: '7px', fontWeight: 600, fontSize: '13.5px' }}>
                      <ColorDot token={type.color_token} size={8} />
                      <span>{type.name}</span>
                      {type.is_default ? <span className="wb-badge is-ok">默认</span> : null}
                    </span>
                    <span className="wb-badge tnum">
                      {type.default_review_days ? `每 ${type.default_review_days} 天回顾` : '无定期回顾'}
                    </span>
                  </div>
                  <div style={{ display: 'flex', alignItems: 'center', gap: '6px', flexWrap: 'wrap' }}>
                    {type.stages.map((st, idx) => (
                      <span key={st.id} style={{ display: 'inline-flex', alignItems: 'center', gap: '6px' }}>
                        <span className="wb-badge" style={{ display: 'inline-flex', alignItems: 'center', gap: '5px' }}>
                          <ColorDot token={st.color_token} size={6} />
                          <span>{st.name}</span>
                        </span>
                        {idx < type.stages.length - 1 ? (
                          <span style={{ color: 'var(--text-4)', fontSize: '11px' }} aria-hidden="true">→</span>
                        ) : null}
                      </span>
                    ))}
                  </div>
                </div>
              ))}
            </div>
          )}
        </section>
      ) : null}
    </div>
  );
}
