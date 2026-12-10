import { useEffect, useState } from 'react';
import {
  Activity,
  CirclePause,
  CirclePlay,
  RefreshCw,
  RotateCcw,
  Trash2,
  XCircle,
} from 'lucide-react';
import { api, query, shortTime, type TaskItem, type TaskLog, type TaskPage } from '../api';
import {
  Badge,
  Button,
  Drawer,
  Empty,
  Field,
  IconButton,
  PageToolbar,
  type Tone,
  Loading,
  ErrorState,
} from '../components/ui';
import { useConfirm } from '../confirm';
import { useUrlParams } from '../urlState';
import { shouldSkipPoll, usePollingPaused } from '../polling';

const statusTone: Record<string, Tone> = {
  pending: 'slate',
  running: 'blue',
  success: 'green',
  partial: 'amber',
  failed: 'rose',
  canceled: 'amber',
};

const statusLabel: Record<string, string> = {
  pending: '排队中',
  running: '运行中',
  success: '成功',
  partial: '不完整',
  failed: '失败',
  canceled: '已取消',
};

const typeLabel: Record<string, string> = {
  scan_library: '扫描媒体库',
  scrape: '刮削',
  rescrape: '重新刮削',
  organize: '整理落盘',
  feed_fetch: '订阅拉取',
  cleanup: '资源清理',
};

const taskTone = (status: string): Tone => statusTone[status] ?? 'slate';

const summaryItems = [
  { key: 'running', label: '运行中', color: 'var(--tone-blue-ink)' },
  { key: 'pending', label: '排队中', color: 'var(--tone-slate-ink)' },
  { key: 'success', label: '成功', color: 'var(--tone-green-ink)' },
  { key: 'partial', label: '不完整', color: 'var(--tone-amber-ink)' },
  { key: 'failed', label: '失败', color: 'var(--tone-rose-ink)' },
  { key: 'canceled', label: '已取消', color: 'var(--tone-amber-ink)' },
];

// 任务参数里最有辨识度的一两个字段，代替整段 JSON 挤在表格里。
const taskSummary = (task: TaskItem): string => {
  const payload = task.payload ?? {};
  const number = payload.number;
  if (typeof number === 'string' && number) return number;
  if (payload.media_file_id) return `文件 #${String(payload.media_file_id)}`;
  if (payload.library_id) return `媒体库 #${String(payload.library_id)}`;
  if (payload.feed_id) return `订阅 #${String(payload.feed_id)}`;
  return '—';
};

export default function TasksPage({ notify }: { notify: (text: string) => void }) {
  const [params, setParams] = useUrlParams();
  const status = params.get('status') ?? '';
  const type = params.get('type') ?? '';
  const offset = Math.max(0, Number(params.get('offset')) || 0);
  const setStatus = (value: string) => setParams({ status: value, offset: undefined });
  const setType = (value: string) => setParams({ type: value, offset: undefined });
  const setOffset = (value: number) => setParams({ offset: value || undefined });
  const [tasks, setTasks] = useState<TaskItem[]>([]);
  const [total, setTotal] = useState(0);
  const [counts, setCounts] = useState<Record<string, number>>({});
  const [nowTick, setNowTick] = useState(() => Date.now());
  const [paused, setPaused] = useState(false);
  const [selected, setSelected] = useState<Set<number>>(new Set());
  const [detail, setDetail] = useState<TaskItem | null>(null);
  const [logs, setLogs] = useState<TaskLog[]>([]);
  const [refresh, setRefresh] = useState(0);
  const confirm = useConfirm();
  const limit = 50;
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState('');
  const pollingPaused = usePollingPaused();

  useEffect(() => {
    let cancelled = false;
    const load = () => {
      api<TaskPage>(`/api/tasks${query({ status, type, offset, limit })}`)
        .then((res) => {
          if (cancelled) return;
          setTasks(res.items);
          setTotal(res.total);
          setCounts(res.counts ?? {});
          setLoadError('');
          setLoading(false);
        })
        .catch((err: Error) => {
          if (cancelled) return;
          setLoadError(err.message);
          setLoading(false);
        });
    };
    load();
    // 页面在后台或用户正在选中文本时不轮询，避免清掉复制选区。
    const timer = setInterval(() => {
      if (!shouldSkipPoll()) load();
    }, 3000);
    return () => {
      cancelled = true;
      clearInterval(timer);
    };
  }, [status, type, offset, refresh, notify]);

  useEffect(() => {
    api<{ paused: boolean }>('/api/tasks/worker')
      .then((res) => setPaused(res.paused))
      .catch(() => undefined);
  }, [refresh]);

  useEffect(() => {
    // 暂停自动刷新时不再每秒更新计时文本，避免选中内容被重渲染打断。
    if (pollingPaused) return;
    const timer = setInterval(() => setNowTick(Date.now()), 1000);
    return () => clearInterval(timer);
  }, [pollingPaused]);

  const elapsed = (task: TaskItem) => {
    if (!task.started_at) return null;
    const ms = nowTick - new Date(task.started_at).getTime();
    if (!Number.isFinite(ms) || ms < 0) return null;
    const sec = Math.floor(ms / 1000);
    return sec < 60 ? `${sec}s` : `${Math.floor(sec / 60)}m${sec % 60}s`;
  };

  const detailId = detail?.id ?? null;
  useEffect(() => {
    if (!detailId) {
      return;
    }
    api<{ items: TaskLog[] }>(`/api/tasks/${detailId}/logs?limit=300`)
      .then((res) => setLogs(res.items))
      .catch((err: Error) => notify(err.message));
    const timer = setInterval(() => {
      // 详情里的日志也常被选中复制，同样跳过。
      if (shouldSkipPoll()) return;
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
      const res = await api<{ affected: number; skipped: number }>('/api/tasks/batch', {
        method: 'POST',
        body: JSON.stringify({ task_ids: [...selected], action }),
      });
      setSelected(new Set());
      setRefresh((v) => v + 1);
      // 只有排队中的任务能取消、只有已结束的任务能删除，被跳过的要说清原因。
      notify(
        res.skipped > 0
          ? `${message} ${res.affected} 条；${res.skipped} 条状态不满足（${
              action === 'cancel' ? '仅排队中的任务可取消' : '仅已结束的任务可删除'
            }）`
          : `${message}：${res.affected} 条`,
      );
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

  const allSelected = tasks.length > 0 && tasks.every((task) => selected.has(task.id));
  const queueTotal = summaryItems.reduce((sum, item) => sum + (counts[item.key] ?? 0), 0);
  const succeeded = counts.success ?? 0;
  const donePct = queueTotal > 0 ? Math.round((succeeded / queueTotal) * 100) : 0;
  const page = Math.floor(offset / limit) + 1;
  const pages = Math.max(1, Math.ceil(total / limit));

  return (
    <div className="flex h-full min-h-0 flex-col gap-4">
      <PageToolbar>
        <span className="status-pill">
          <span className={`status-dot ${paused || pollingPaused ? 'status-dot--paused' : ''}`} />
          {paused ? 'Worker 已暂停' : pollingPaused ? '自动刷新已暂停' : '实时刷新中'}
        </span>
        <select
          value={status}
          aria-label="任务状态"
          onChange={(e) => {
            setStatus(e.target.value);
            setOffset(0);
          }}
          className="w-full sm:w-32"
        >
          <option value="">全部状态</option>
          <option value="pending">排队中</option>
          <option value="running">运行中</option>
          <option value="success">成功</option>
          <option value="partial">不完整</option>
          <option value="failed">失败</option>
          <option value="canceled">已取消</option>
        </select>
        <select
          value={type}
          aria-label="任务类型"
          onChange={(e) => {
            setType(e.target.value);
            setOffset(0);
          }}
          className="w-full sm:w-40"
        >
          <option value="">全部类型</option>
          <option value="scan_library">扫描媒体库</option>
          <option value="scrape">刮削</option>
          <option value="rescrape">重新刮削</option>
          <option value="organize">整理落盘</option>
          <option value="feed_fetch">订阅拉取</option>
          <option value="cleanup">资源清理</option>
        </select>
        <span className="text-[12px] text-ink-mute">
          共 <span className="text-ink-soft">{total}</span> 条
        </span>
        <div className="ml-auto flex flex-wrap items-center gap-1.5">
          {selected.size > 0 && (
            <Badge tone="blue" dot>
              已选 {selected.size}
            </Badge>
          )}
          <Button disabled={selected.size === 0} onClick={() => void batch('cancel', '已取消')}>
            <XCircle size={13} /> 取消
          </Button>
          <Button disabled={selected.size === 0} onClick={() => void batch('retry', '已重试')}>
            <RotateCcw size={13} /> 重试
          </Button>
          <Button
            variant="danger"
            disabled={selected.size === 0}
            onClick={() =>
              confirm.ask({
                title: `删除 ${selected.size} 条任务记录？`,
                description:
                  '只删除已结束（成功 / 失败 / 已取消）的任务与其日志，排队中或运行中的任务不会被删除。',
                confirmLabel: '删除记录',
                action: () => batch('delete', '已删除'),
              })
            }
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
          <IconButton title="刷新" onClick={() => setRefresh((v) => v + 1)}>
            <RefreshCw size={14} />
          </IconButton>
        </div>
      </PageToolbar>

      <div className="panel flex shrink-0 flex-wrap items-center gap-x-3 gap-y-2 px-4 py-2.5 text-[11.5px] text-ink-mute">
        <span className="text-ink-soft">队列进度</span>
        <div className="h-1.5 w-24 overflow-hidden rounded-full bg-tint-strong">
          <div
            className="h-full rounded-full bg-emerald-ink transition-[width]"
            style={{ width: `${donePct}%` }}
          />
        </div>
        <span className="tabular-nums">
          成功 <span className="text-ink-soft">{succeeded}</span> / {queueTotal}
        </span>
        <div className="ml-auto flex flex-wrap items-center gap-x-3 gap-y-1">
          {summaryItems.map((item) => (
            <span key={item.key} className="inline-flex items-center gap-1.5">
              <span className="status-dot" style={{ background: item.color }} />
              {item.label}
              <span className="tabular-nums text-ink-soft">{counts[item.key] ?? 0}</span>
            </span>
          ))}
        </div>
      </div>

      <div className="panel min-h-0 max-h-full overflow-auto">
        {loading && tasks.length === 0 ? (
          <Loading />
        ) : loadError ? (
          <ErrorState
            text={loadError}
            onRetry={() => {
              setLoading(true);
              setRefresh((v) => v + 1);
            }}
          />
        ) : tasks.length === 0 ? (
          <Empty text="没有匹配的任务" icon={<Activity size={20} />} />
        ) : (
          <table className="table-base">
            <thead>
              <tr>
                <th className="w-10">
                  <input
                    type="checkbox"
                    checked={allSelected}
                    onChange={() => {
                      if (allSelected) setSelected(new Set());
                      else setSelected(new Set(tasks.map((task) => task.id)));
                    }}
                    aria-label="全选"
                  />
                </th>
                <th>ID</th>
                <th>类型</th>
                <th>状态</th>
                <th>参数</th>
                <th>尝试</th>
                <th>创建</th>
                <th>完成</th>
              </tr>
            </thead>
            <tbody>
              {tasks.map((task) => (
                <tr
                  key={task.id}
                  tabIndex={0}
                  aria-label={`查看任务 ${task.id} 详情`}
                  className={`cursor-pointer ${selected.has(task.id) ? 'is-selected' : ''}`}
                  onClick={() => setDetail(task)}
                  onKeyDown={(e) => {
                    if (e.key !== 'Enter' && e.key !== ' ') return;
                    e.preventDefault();
                    setDetail(task);
                  }}
                >
                  <td onClick={(e) => e.stopPropagation()}>
                    <input
                      type="checkbox"
                      checked={selected.has(task.id)}
                      onChange={() => toggle(task.id)}
                      aria-label={`选择任务 ${task.id}`}
                    />
                  </td>
                  <td className="font-mono text-[12px] text-ink-mute">#{task.id}</td>
                  <td>
                    <span className="text-[12.5px] text-ink-soft">
                      {typeLabel[task.type] ?? task.type}
                    </span>
                    <span className="ml-1.5 font-mono text-[10px] text-ink-mute">{task.type}</span>
                  </td>
                  <td>
                    <Badge tone={taskTone(task.status)} dot>
                      {statusLabel[task.status] ?? task.status}
                    </Badge>
                    {task.status === 'running' && elapsed(task) && (
                      <span className="mt-0.5 block font-mono text-[10px] text-ink-mute">
                        已运行 {elapsed(task)}
                      </span>
                    )}
                  </td>
                  <td className="max-w-xs truncate font-mono text-[11px] text-ink-mute">
                    {taskSummary(task)}
                  </td>
                  <td className="text-[12px] text-ink-mute tabular-nums">{task.attempts}</td>
                  <td className="text-[12px] text-ink-mute">{shortTime(task.created_at)}</td>
                  <td className="text-[12px] text-ink-mute">{shortTime(task.finished_at)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>

      <div className="flex shrink-0 items-center gap-3 text-[12px] text-ink-mute">
        <span>
          第 {page} / {pages} 页 · 每页 {limit} 条
        </span>
        <div className="ml-auto flex gap-1.5">
          <Button
            size="sm"
            disabled={offset === 0}
            onClick={() => setOffset(Math.max(0, offset - limit))}
          >
            上一页
          </Button>
          <Button
            size="sm"
            disabled={offset + limit >= total}
            onClick={() => setOffset(offset + limit)}
          >
            下一页
          </Button>
        </div>
      </div>

      {detail && (
        <Drawer
          title={`任务 #${detail.id} · ${typeLabel[detail.type] ?? detail.type}`}
          onClose={() => {
            setDetail(null);
            setLogs([]);
          }}
        >
          <div className="mb-4 grid grid-cols-2 gap-3 rounded-xl border border-line bg-tint p-4 text-[12px] sm:grid-cols-4">
            <div>
              <div className="text-[10px] tracking-wide text-ink-mute uppercase">状态</div>
              <div className="mt-1.5">
                <Badge tone={taskTone(detail.status)} dot>
                  {statusLabel[detail.status] ?? detail.status}
                </Badge>
              </div>
            </div>
            <div>
              <div className="text-[10px] tracking-wide text-ink-mute uppercase">尝试次数</div>
              <div className="mt-1.5 text-ink-soft tabular-nums">{detail.attempts}</div>
            </div>
            <div>
              <div className="text-[10px] tracking-wide text-ink-mute uppercase">创建时间</div>
              <div className="mt-1.5 text-ink-soft">{shortTime(detail.created_at)}</div>
            </div>
            <div>
              <div className="text-[10px] tracking-wide text-ink-mute uppercase">完成时间</div>
              <div className="mt-1.5 text-ink-soft">{shortTime(detail.finished_at)}</div>
            </div>
          </div>

          {detail.error && (
            <div className="mb-4 rounded-xl border border-rose-500/30 bg-rose-500/[0.07] px-4 py-3 text-[12px] leading-5 text-rose-ink">
              {detail.error}
            </div>
          )}

          <div className="mb-4 grid grid-cols-1 gap-3 lg:grid-cols-2">
            <Field label="参数">
              <pre className="code-block max-h-56 overflow-auto">
                {JSON.stringify(detail.payload ?? {}, null, 2)}
              </pre>
            </Field>
            <Field label="结果">
              <pre className="code-block max-h-56 overflow-auto">
                {JSON.stringify(detail.result ?? {}, null, 2)}
              </pre>
            </Field>
          </div>

          <Field label="任务日志" hint="最新在前">
            <div className="code-block max-h-[46vh] min-h-40 overflow-auto">
              {logs.length === 0 ? (
                <span className="text-ink-mute">暂无日志</span>
              ) : (
                logs.map((log) => (
                  <div key={log.id} className="flex gap-2.5 py-0.5">
                    <span className="shrink-0 text-ink-mute/70">{shortTime(log.at)}</span>
                    <span
                      className={
                        log.level === 'error'
                          ? 'text-rose-ink'
                          : log.level === 'warn'
                            ? 'text-amber-ink'
                            : 'text-ink-soft'
                      }
                    >
                      {log.text}
                    </span>
                  </div>
                ))
              )}
            </div>
          </Field>
        </Drawer>
      )}

      {confirm.element}
    </div>
  );
}
