import { useEffect, useState } from 'react';
import { CalendarClock, Pencil, Play, Plus, Trash2 } from 'lucide-react';
import { api, shortTime, type Schedule } from '../api';
import {
  Badge,
  Button,
  Empty,
  Field,
  IconButton,
  Modal,
  PageToolbar,
  SectionTitle,
} from '../components/ui';
import { useConfirm } from '../confirm';

type Draft = {
  name: string;
  cron: string;
  task_type: string;
  payload: string;
  enabled: boolean;
};

const taskTypeLabel: Record<string, string> = {
  scan_library: '扫描媒体库',
  feed_fetch: '拉取全部订阅',
  cleanup: '清理未引用资源',
};

const cronPresets = [
  { label: '每天 03:00', cron: '0 3 * * *' },
  { label: '每 6 小时', cron: '0 */6 * * *' },
  { label: '每周一 04:00', cron: '0 4 * * 1' },
];

export default function SchedulesPage({ notify }: { notify: (text: string) => void }) {
  const [items, setItems] = useState<Schedule[]>([]);
  const [editing, setEditing] = useState<Schedule | 'new' | null>(null);
  const [draft, setDraft] = useState<Draft>({
    name: '',
    cron: '0 3 * * *',
    task_type: 'scan_library',
    payload: '{}',
    enabled: true,
  });
  const [refresh, setRefresh] = useState(0);
  const confirm = useConfirm();

  useEffect(() => {
    api<{ items: Schedule[] }>('/api/schedules')
      .then((res) => setItems(res.items))
      .catch((err: Error) => notify(err.message));
  }, [refresh, notify]);

  const save = async () => {
    let payload: Record<string, unknown>;
    try {
      payload = JSON.parse(draft.payload) as Record<string, unknown>;
    } catch {
      notify('任务参数不是合法 JSON');
      return;
    }
    try {
      const body = { ...draft, payload };
      if (editing === 'new') {
        await api('/api/schedules', { method: 'POST', body: JSON.stringify(body) });
      } else if (editing) {
        await api(`/api/schedules/${editing.id}`, { method: 'PATCH', body: JSON.stringify(body) });
      }
      setEditing(null);
      setRefresh((v) => v + 1);
      notify('计划任务已保存');
    } catch (err) {
      notify((err as Error).message);
    }
  };

  return (
    <div className="flex h-full min-h-0 flex-col gap-4">
      <PageToolbar>
        <span className="flex items-center gap-2 text-[12.5px] text-ink-soft">
          <CalendarClock size={15} className="text-violet-ink" />
          <span className="font-semibold text-ink">{items.length}</span> 条定时计划
        </span>
        <span className="hidden text-[11px] text-ink-mute sm:inline">
          由 cron 驱动，到点自动向队列投递任务
        </span>
        <Button
          variant="primary"
          className="ml-auto"
          onClick={() => {
            setDraft({
              name: '',
              cron: '0 3 * * *',
              task_type: 'scan_library',
              payload: '{}',
              enabled: true,
            });
            setEditing('new');
          }}
        >
          <Plus size={14} /> 新建计划
        </Button>
      </PageToolbar>

      <div className="min-h-0 flex-1 overflow-y-auto">
        {items.length === 0 ? (
          <div className="panel">
            <Empty
              text="还没有计划任务，可以定时扫描媒体库或拉取订阅"
              icon={<CalendarClock size={20} />}
            />
          </div>
        ) : (
          <div className="grid grid-cols-1 gap-3 md:grid-cols-[repeat(auto-fit,minmax(320px,1fr))]">
            {items.map((sc) => (
              <div key={sc.id} className="panel flex flex-col p-4">
                <div className="flex items-start gap-3">
                  <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-gradient-to-br from-violet-500/20 to-indigo-500/10 text-violet-ink">
                    <CalendarClock size={17} />
                  </span>
                  <div className="min-w-0 flex-1">
                    <div className="flex items-center gap-1.5">
                      <span className="truncate text-[14px] font-semibold text-ink">{sc.name}</span>
                      <Badge dot tone={sc.enabled ? 'green' : 'slate'}>
                        {sc.enabled ? '启用' : '停用'}
                      </Badge>
                    </div>
                    <div className="mt-1 text-[11px] text-ink-mute">
                      {taskTypeLabel[sc.task_type] ?? sc.task_type}
                    </div>
                  </div>
                  <div className="flex gap-1">
                    <IconButton
                      title="编辑"
                      onClick={() => {
                        setDraft({
                          name: sc.name,
                          cron: sc.cron,
                          task_type: sc.task_type,
                          payload: JSON.stringify(sc.payload ?? {}, null, 2),
                          enabled: sc.enabled,
                        });
                        setEditing(sc);
                      }}
                    >
                      <Pencil size={13} />
                    </IconButton>
                    <IconButton
                      title="删除"
                      onClick={() =>
                        confirm.ask({
                          title: `删除计划「${sc.name}」？`,
                          description: '删除后不再按此 cron 投递任务；已入队的任务不受影响。',
                          confirmLabel: '删除计划',
                          action: async () => {
                            try {
                              await api(`/api/schedules/${sc.id}`, { method: 'DELETE' });
                              setRefresh((v) => v + 1);
                              notify('计划任务已删除');
                            } catch (err) {
                              notify((err as Error).message);
                            }
                          },
                        })
                      }
                    >
                      <Trash2 size={13} />
                    </IconButton>
                  </div>
                </div>

                <div className="mt-3 rounded-xl border border-line/60 bg-canvas/40 px-3 py-2">
                  <div className="text-[10px] tracking-wide text-ink-mute uppercase">
                    Cron 表达式
                  </div>
                  <div className="mt-0.5 font-mono text-[13px] text-accent-ink">{sc.cron}</div>
                </div>

                <div className="mt-3 grid grid-cols-2 gap-3 text-[11px]">
                  <div>
                    <div className="text-ink-mute">下次运行</div>
                    <div className="mt-0.5 text-ink-soft">{shortTime(sc.next_run)}</div>
                  </div>
                  <div>
                    <div className="text-ink-mute">上次运行</div>
                    <div className="mt-0.5 text-ink-soft">{shortTime(sc.last_run)}</div>
                  </div>
                </div>

                <div className="mt-3 flex items-center gap-2 border-t border-line/60 pt-3">
                  <span
                    className="min-w-0 flex-1 truncate font-mono text-[10.5px] text-ink-mute"
                    title={JSON.stringify(sc.payload ?? {})}
                  >
                    {JSON.stringify(sc.payload ?? {})}
                  </span>
                  <Button
                    size="sm"
                    variant="primary"
                    onClick={async () => {
                      try {
                        const res = await api<{ task_id: number }>(
                          `/api/schedules/${sc.id}/trigger`,
                          { method: 'POST' },
                        );
                        notify(`任务 #${res.task_id} 已入队`);
                      } catch (err) {
                        notify((err as Error).message);
                      }
                    }}
                  >
                    <Play size={12} /> 立即运行
                  </Button>
                </div>
              </div>
            ))}
          </div>
        )}
      </div>

      {editing && (
        <Modal
          title={editing === 'new' ? '新建计划任务' : `编辑计划 · ${editing.name}`}
          onClose={() => setEditing(null)}
          footer={
            <>
              <Button onClick={() => setEditing(null)}>取消</Button>
              <Button variant="primary" onClick={() => void save()}>
                保存
              </Button>
            </>
          }
        >
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <Field label="名称">
              <input
                value={draft.name}
                onChange={(e) => setDraft({ ...draft, name: e.target.value })}
                className="w-full"
                placeholder="例如：每日全库扫描"
              />
            </Field>
            <Field label="任务类型">
              <select
                value={draft.task_type}
                onChange={(e) => setDraft({ ...draft, task_type: e.target.value })}
                className="w-full"
              >
                <option value="scan_library">扫描媒体库</option>
                <option value="feed_fetch">拉取全部订阅</option>
                <option value="cleanup">清理未引用资源</option>
              </select>
            </Field>
            <div className="sm:col-span-2">
              <Field label="Cron 表达式" hint="分 时 日 月 周">
                <input
                  value={draft.cron}
                  onChange={(e) => setDraft({ ...draft, cron: e.target.value })}
                  className="w-full font-mono"
                  placeholder="0 3 * * *"
                />
              </Field>
              <div className="mt-2 flex flex-wrap gap-1.5">
                {cronPresets.map((preset) => (
                  <button
                    key={preset.cron}
                    onClick={() => setDraft({ ...draft, cron: preset.cron })}
                    className={`rounded-lg border px-2 py-1 text-[11px] transition-colors ${
                      draft.cron === preset.cron
                        ? 'border-indigo-400/40 bg-indigo-500/10 text-accent-ink'
                        : 'border-line text-ink-mute hover:border-line-strong hover:text-ink'
                    }`}
                  >
                    {preset.label}
                  </button>
                ))}
              </div>
            </div>
            <div className="sm:col-span-2">
              <Field
                label="任务参数"
                hint={
                  draft.task_type === 'scan_library'
                    ? 'JSON 对象；{"library_id":1} 只扫该库，{} 扫全部'
                    : draft.task_type === 'feed_fetch'
                      ? 'JSON 对象；{"feed_id":1} 只拉该源，{} 拉全部启用的源'
                      : 'JSON 对象；cleanup 无需参数，留 {}'
                }
              >
                <textarea
                  rows={4}
                  value={draft.payload}
                  onChange={(e) => setDraft({ ...draft, payload: e.target.value })}
                  className="w-full resize-none font-mono text-[11px] leading-5"
                />
              </Field>
            </div>
            <label className="flex items-center gap-1.5 text-[12px] text-ink-soft">
              <input
                type="checkbox"
                checked={draft.enabled}
                onChange={(e) => setDraft({ ...draft, enabled: e.target.checked })}
              />
              启用该计划
            </label>
          </div>
          <div className="mt-4">
            <SectionTitle>提示</SectionTitle>
            <p className="text-[11px] leading-5 text-ink-mute">
              Cron 采用标准五段式。触发后任务进入持久化队列，由 Worker
              按优先级执行；计划本身不会阻塞服务。
            </p>
          </div>
        </Modal>
      )}

      {confirm.element}
    </div>
  );
}
