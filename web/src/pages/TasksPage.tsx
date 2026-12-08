import { useEffect, useState } from 'react';
import { CirclePause, CirclePlay, RefreshCw, RotateCcw, Trash2, XCircle } from 'lucide-react';
import { api, query, shortTime, type Page, type TaskItem, type TaskLog } from '../api';
import { Badge, Button, Drawer, Empty, Field } from '../components/ui';

const statusTone = {
  pending: 'slate',
  running: 'blue',
  success: 'green',
  failed: 'rose',
  canceled: 'amber',
} as const;

function taskTone(status: string): 'slate' | 'blue' | 'green' | 'rose' | 'amber' {
  return status in statusTone ? statusTone[status as keyof typeof statusTone] : 'slate';
}

export default function TasksPage({ notify }: { notify: (text: string) => void }) {
  const [tasks, setTasks] = useState<TaskItem[]>([]);
  const [total, setTotal] = useState(0);
  const [status, setStatus] = useState('');
  const [type, setType] = useState('');
  const [offset, setOffset] = useState(0);
  const [paused, setPaused] = useState(false);
  const [selected, setSelected] = useState<Set<number>>(new Set());
  const [detail, setDetail] = useState<TaskItem | null>(null);
  const [logs, setLogs] = useState<TaskLog[]>([]);
  const [refresh, setRefresh] = useState(0);
  const limit = 50;

  useEffect(() => {
    const load = () => {
      api<Page<TaskItem>>(`/api/tasks${query({ status, type, offset, limit })}`)
        .then((res) => {
          setTasks(res.items);
          setTotal(res.total);
        })
        .catch((err: Error) => notify(err.message));
      api<{ paused: boolean }>('/api/tasks/worker', {
        method: 'POST',
        body: JSON.stringify({}),
      })
        .then((res) => setPaused(res.paused))
        .catch(() => undefined);
    };
    load();
    const timer = setInterval(load, 3000);
    return () => clearInterval(timer);
  }, [status, type, offset, refresh, notify]);

  const detailId = detail?.id ?? null;
  useEffect(() => {
    if (!detailId) {
      return;
    }
    api<{ items: TaskLog[] }>(`/api/tasks/${detailId}/logs?limit=300`)
      .then((res) => setLogs(res.items))
      .catch((err: Error) => notify(err.message));
    const timer = setInterval(() => {
      api<TaskItem>(`/api/tasks/${detailId}`)
        .then(setDetail)
        .catch(() => undefined);
      api<{ items: TaskLog[] }>(`/api/tasks/${detailId}/logs?limit=300`)
        .then((res) => setLogs(res.items))
        .catch(() => undefined);
    }, 2000);
    return () => clearInterval(timer);
  }, [detailId, notify]);

  const batch = async (action: string, message: string) => {
    try {
      const res = await api<{ affected: number }>('/api/tasks/batch', {
        method: 'POST',
        body: JSON.stringify({ task_ids: [...selected], action }),
      });
      setSelected(new Set());
      setRefresh((v) => v + 1);
      notify(`${message}：${res.affected} 条`);
    } catch (err) {
      notify((err as Error).message);
    }
  };

  const toggle = (id: number) => {
    const next = new Set(selected);
    if (next.has(id)) next.delete(id);
    else next.add(id);
    setSelected(next);
  };

  return (
    <div className="flex h-full min-h-0 flex-col gap-2">
      <div className="panel flex items-center gap-2 px-2 py-2">
        <select
          value={status}
          onChange={(e) => {
            setStatus(e.target.value);
            setOffset(0);
          }}
          className="w-28"
        >
          <option value="">全部状态</option>
          <option value="pending">排队中</option>
          <option value="running">运行中</option>
          <option value="success">成功</option>
          <option value="failed">失败</option>
          <option value="canceled">已取消</option>
        </select>
        <select
          value={type}
          onChange={(e) => {
            setType(e.target.value);
            setOffset(0);
          }}
          className="w-36"
        >
          <option value="">全部类型</option>
          <option value="scan_library">扫描媒体库</option>
          <option value="scrape">刮削</option>
          <option value="rescrape">重新刮削</option>
          <option value="organize">整理落盘</option>
          <option value="feed_fetch">订阅拉取</option>
          <option value="cleanup">资源清理</option>
        </select>
        <span className="text-[11px] text-slate-500">共 {total} 条 · 每 3 秒刷新</span>
        <div className="ml-auto flex gap-1">
          <Button disabled={selected.size === 0} onClick={() => void batch('cancel', '已取消')}>
            <XCircle size={13} /> 取消
          </Button>
          <Button disabled={selected.size === 0} onClick={() => void batch('retry', '已重试')}>
            <RotateCcw size={13} /> 重试
          </Button>
          <Button
            variant="danger"
            disabled={selected.size === 0}
            onClick={() => void batch('delete', '已删除')}
          >
            <Trash2 size={13} /> 删除
          </Button>
          <Button
            onClick={async () => {
              try {
                const res = await api<{ paused: boolean }>('/api/tasks/worker', {
                  method: 'POST',
                  body: JSON.stringify({ paused: !paused }),
                });
                setPaused(res.paused);
                notify(res.paused ? 'Worker 已暂停' : 'Worker 已恢复');
              } catch (err) {
                notify((err as Error).message);
              }
            }}
          >
            {paused ? <CirclePlay size={13} /> : <CirclePause size={13} />}
            {paused ? '恢复' : '暂停'}
          </Button>
          <Button onClick={() => setRefresh((v) => v + 1)}>
            <RefreshCw size={13} />
          </Button>
        </div>
      </div>
      <div className="panel min-h-0 flex-1 overflow-auto">
        {tasks.length === 0 ? (
          <Empty text="没有匹配的任务" />
        ) : (
          <table className="w-full border-collapse text-xs">
            <thead className="sticky top-0 bg-[#141b2a] text-left text-[11px] text-slate-400">
              <tr>
                <th className="w-8 px-2 py-1.5" />
                <th className="px-2 py-1.5 font-medium">ID</th>
                <th className="px-2 py-1.5 font-medium">类型</th>
                <th className="px-2 py-1.5 font-medium">状态</th>
                <th className="px-2 py-1.5 font-medium">参数</th>
                <th className="px-2 py-1.5 font-medium">尝试</th>
                <th className="px-2 py-1.5 font-medium">创建</th>
                <th className="px-2 py-1.5 font-medium">完成</th>
              </tr>
            </thead>
            <tbody>
              {tasks.map((task) => (
                <tr
                  key={task.id}
                  className="cursor-pointer border-t border-slate-800/70 hover:bg-slate-800/40"
                  onClick={() => setDetail(task)}
                >
                  <td className="px-2 py-1.5" onClick={(e) => e.stopPropagation()}>
                    <input
                      type="checkbox"
                      checked={selected.has(task.id)}
                      onChange={() => toggle(task.id)}
                      className="accent-blue-600"
                    />
                  </td>
                  <td className="px-2 py-1.5 font-mono text-slate-400">#{task.id}</td>
                  <td className="px-2 py-1.5">{task.type}</td>
                  <td className="px-2 py-1.5">
                    <Badge tone={taskTone(task.status)}>{task.status}</Badge>
                  </td>
                  <td className="max-w-xs truncate px-2 py-1.5 font-mono text-[11px] text-slate-500">
                    {JSON.stringify(task.payload ?? {})}
                  </td>
                  <td className="px-2 py-1.5 text-slate-500">{task.attempts}</td>
                  <td className="px-2 py-1.5 text-slate-500">{shortTime(task.created_at)}</td>
                  <td className="px-2 py-1.5 text-slate-500">{shortTime(task.finished_at)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>
      <div className="flex items-center gap-2 text-[11px] text-slate-500">
        <Button disabled={offset === 0} onClick={() => setOffset(Math.max(0, offset - limit))}>
          上一页
        </Button>
        <Button disabled={offset + limit >= total} onClick={() => setOffset(offset + limit)}>
          下一页
        </Button>
      </div>

      {detail && (
        <Drawer
          title={`任务 #${detail.id} · ${detail.type}`}
          onClose={() => {
            setDetail(null);
            setLogs([]);
          }}
        >
          <div className="mb-3 grid grid-cols-2 gap-2 text-xs">
            <Field label="状态">
              <div>
                <Badge tone={taskTone(detail.status)}>{detail.status}</Badge>
              </div>
            </Field>
            <Field label="尝试次数">
              <div className="py-1">{detail.attempts}</div>
            </Field>
            <Field label="创建时间">
              <div className="py-1">{shortTime(detail.created_at)}</div>
            </Field>
            <Field label="完成时间">
              <div className="py-1">{shortTime(detail.finished_at)}</div>
            </Field>
          </div>
          <Field label="参数">
            <pre className="overflow-x-auto rounded bg-slate-950/70 p-2 text-[11px] text-slate-400">
              {JSON.stringify(detail.payload ?? {}, null, 2)}
            </pre>
          </Field>
          {detail.error && (
            <div className="mt-3 rounded border border-rose-900/60 bg-rose-950/30 p-2 text-xs text-rose-300">
              {detail.error}
            </div>
          )}
          <div className="mt-3">
            <Field label="结果">
              <pre className="overflow-x-auto rounded bg-slate-950/70 p-2 text-[11px] text-slate-400">
                {JSON.stringify(detail.result ?? {}, null, 2)}
              </pre>
            </Field>
          </div>
          <div className="mt-3">
            <div className="mb-1 text-[11px] text-slate-400">任务日志（倒序）</div>
            <div className="rounded border border-slate-800 bg-slate-950/60 p-2 font-mono text-[11px] leading-5">
              {logs.length === 0 ? (
                <span className="text-slate-600">暂无日志</span>
              ) : (
                logs.map((log) => (
                  <div key={log.id} className="flex gap-2">
                    <span className="text-slate-600">{shortTime(log.at)}</span>
                    <span className={log.level === 'error' ? 'text-rose-400' : 'text-slate-300'}>
                      {log.text}
                    </span>
                  </div>
                ))
              )}
            </div>
          </div>
        </Drawer>
      )}
    </div>
  );
}
