import { useEffect, useState } from 'react';
import { Clock, Pencil, Play, Plus, Trash2 } from 'lucide-react';
import { api, shortTime, type Schedule } from '../api';
import { Badge, Button, Empty, Field, Modal } from '../components/ui';

type Draft = {
  name: string;
  cron: string;
  task_type: string;
  payload: string;
  enabled: boolean;
};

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
    <div className="flex h-full min-h-0 flex-col gap-2">
      <div className="panel flex items-center gap-2 px-2 py-2">
        <span className="flex items-center gap-1.5 text-xs text-slate-300">
          <Clock size={14} className="text-violet-400" /> 定时计划：{items.length} 条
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
          <Plus size={13} /> 新建计划
        </Button>
      </div>
      <div className="panel min-h-0 flex-1 overflow-auto">
        {items.length === 0 ? (
          <Empty text="还没有计划任务" />
        ) : (
          <table className="w-full border-collapse text-xs">
            <thead className="sticky top-0 bg-[#141b2a] text-left text-[11px] text-slate-400">
              <tr>
                <th className="px-2 py-1.5 font-medium">名称</th>
                <th className="px-2 py-1.5 font-medium">Cron</th>
                <th className="px-2 py-1.5 font-medium">任务类型</th>
                <th className="px-2 py-1.5 font-medium">参数</th>
                <th className="px-2 py-1.5 font-medium">下次运行</th>
                <th className="px-2 py-1.5 font-medium">上次运行</th>
                <th className="px-2 py-1.5" />
              </tr>
            </thead>
            <tbody>
              {items.map((sc) => (
                <tr key={sc.id} className="border-t border-slate-800/70 hover:bg-slate-800/40">
                  <td className="px-2 py-1.5">
                    <div className="flex items-center gap-1.5">
                      {sc.name}
                      <Badge tone={sc.enabled ? 'green' : 'slate'}>
                        {sc.enabled ? '启用' : '停用'}
                      </Badge>
                    </div>
                  </td>
                  <td className="px-2 py-1.5 font-mono text-blue-300">{sc.cron}</td>
                  <td className="px-2 py-1.5">{sc.task_type}</td>
                  <td className="max-w-xs truncate px-2 py-1.5 font-mono text-[11px] text-slate-500">
                    {JSON.stringify(sc.payload ?? {})}
                  </td>
                  <td className="px-2 py-1.5 text-slate-400">{shortTime(sc.next_run)}</td>
                  <td className="px-2 py-1.5 text-slate-500">{shortTime(sc.last_run)}</td>
                  <td className="px-2 py-1.5">
                    <div className="flex justify-end gap-1">
                      <Button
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
                      <Button
                        variant="subtle"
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
                      </Button>
                      <Button
                        variant="subtle"
                        title="删除"
                        onClick={async () => {
                          try {
                            await api(`/api/schedules/${sc.id}`, { method: 'DELETE' });
                            setRefresh((v) => v + 1);
                          } catch (err) {
                            notify((err as Error).message);
                          }
                        }}
                      >
                        <Trash2 size={13} />
                      </Button>
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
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
          <div className="grid grid-cols-2 gap-3">
            <Field label="名称">
              <input
                value={draft.name}
                onChange={(e) => setDraft({ ...draft, name: e.target.value })}
                className="w-full"
              />
            </Field>
            <Field label="Cron" hint="分 时 日 月 周">
              <input
                value={draft.cron}
                onChange={(e) => setDraft({ ...draft, cron: e.target.value })}
                className="w-full font-mono"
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
            <div className="flex items-end pb-1">
              <label className="flex items-center gap-1.5 text-xs text-slate-300">
                <input
                  type="checkbox"
                  checked={draft.enabled}
                  onChange={(e) => setDraft({ ...draft, enabled: e.target.checked })}
                  className="accent-blue-600"
                />
                启用该计划
              </label>
            </div>
            <div className="col-span-2">
              <Field label="任务参数" hint="JSON 对象">
                <textarea
                  rows={3}
                  value={draft.payload}
                  onChange={(e) => setDraft({ ...draft, payload: e.target.value })}
                  className="w-full resize-none font-mono text-[11px]"
                />
              </Field>
            </div>
          </div>
        </Modal>
      )}
    </div>
  );
}
