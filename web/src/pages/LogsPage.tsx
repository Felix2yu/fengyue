import { useEffect, useState } from 'react';
import { Ban, ScrollText } from 'lucide-react';
import { api, query, shortTime } from '../api';
import {
  Badge,
  Button,
  Empty,
  PageToolbar,
  SearchField,
  type Tone,
  Loading,
  ErrorState,
} from '../components/ui';
import { useConfirm } from '../confirm';
import { useUrlParams } from '../urlState';
import { setPollingPaused, shouldSkipPoll, usePollingPaused } from '../polling';

interface AppLog {
  id: number;
  level: string;
  source: string;
  message: string;
  task_id?: number;
  at: string;
}

const levelTone: Record<string, Tone> = {
  error: 'rose',
  warn: 'amber',
  info: 'blue',
  debug: 'slate',
};

const levelLabel: Record<string, string> = {
  error: '错误',
  warn: '警告',
  info: '信息',
  debug: '调试',
};

export default function LogsPage({ notify }: { notify: (text: string) => void }) {
  const [params, setParams] = useUrlParams();
  const level = params.get('level') ?? '';
  const search = params.get('q') ?? '';
  const offset = Math.max(0, Number(params.get('offset')) || 0);
  const setParam = (patch: Record<string, string | number | undefined>) =>
    setParams({ ...patch, offset: undefined });
  const setOffset = (value: number) => setParams({ offset: value || undefined });

  const [items, setItems] = useState<AppLog[]>([]);
  const [total, setTotal] = useState(0);
  const [refresh, setRefresh] = useState(0);
  const paused = usePollingPaused();
  const confirm = useConfirm();
  const limit = 100;
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState('');

  useEffect(() => {
    let cancelled = false;
    const load = () => {
      api<{ items: AppLog[]; total: number }>(
        `/api/logs${query({ level, q: search, offset, limit })}`,
      )
        .then((res) => {
          if (cancelled) return;
          setItems(res.items);
          setTotal(res.total);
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
    if (paused) return;
    // 页面不可见、翻页后或用户正在选中文本时跳过，避免打断复制。
    const timer = setInterval(() => {
      if (offset === 0 && !shouldSkipPoll()) load();
    }, 3000);
    return () => {
      cancelled = true;
      clearInterval(timer);
    };
  }, [level, search, offset, paused, refresh, notify]);

  const clear = () =>
    confirm.ask({
      title: '清空应用日志？',
      description: '只删除页面上展示的全局日志流水，不影响任务详情里的任务日志。',
      confirmLabel: '清空日志',
      action: async () => {
        try {
          await api('/api/logs', { method: 'DELETE' });
          setRefresh((v) => v + 1);
          notify('应用日志已清空');
        } catch (err) {
          notify((err as Error).message);
        }
      },
    });

  const pages = Math.max(1, Math.ceil(total / limit));
  const page = Math.floor(offset / limit) + 1;

  return (
    <div className="flex h-full min-h-0 flex-col gap-4">
      <PageToolbar>
        <span className="flex items-center gap-2 text-[12.5px] text-ink-soft">
          <ScrollText size={15} className="text-accent-ink" />
          应用日志 · 最新在前，保留最近 5000 条
        </span>
        <SearchField
          value={search}
          onChange={(value) => setParam({ q: value })}
          placeholder="搜索消息或来源"
          className="w-full md:max-w-xs"
        />
        <select
          value={level}
          onChange={(e) => setParam({ level: e.target.value })}
          className="w-full sm:w-28"
        >
          <option value="">全部级别</option>
          <option value="error">错误</option>
          <option value="warn">警告</option>
          <option value="info">信息</option>
        </select>
        <div className="ml-auto flex flex-wrap items-center gap-1.5">
          <Button size="sm" onClick={() => setPollingPaused(!paused)}>
            {paused ? '继续刷新' : '暂停刷新'}
          </Button>
          <Button size="sm" onClick={() => setRefresh((v) => v + 1)}>
            刷新
          </Button>
          <Button size="sm" variant="danger" onClick={clear}>
            <Ban size={12} /> 清空
          </Button>
        </div>
      </PageToolbar>

      <div className="panel min-h-0 flex-1 overflow-auto">
        {loading && items.length === 0 ? (
          <Loading />
        ) : loadError ? (
          <ErrorState
            text={loadError}
            onRetry={() => {
              setLoading(true);
              setRefresh((v) => v + 1);
            }}
          />
        ) : items.length === 0 ? (
          <Empty text="暂无日志记录" icon={<ScrollText size={20} />} />
        ) : (
          <table className="table-base">
            <thead>
              <tr>
                <th className="w-36">时间</th>
                <th className="w-20">级别</th>
                <th className="w-24">来源</th>
                <th>消息</th>
              </tr>
            </thead>
            <tbody>
              {items.map((item) => (
                <tr key={item.id}>
                  <td className="whitespace-nowrap text-[11px] text-ink-mute tabular-nums">
                    {shortTime(item.at)}
                  </td>
                  <td>
                    <Badge tone={levelTone[item.level] ?? 'slate'}>
                      {levelLabel[item.level] ?? item.level}
                    </Badge>
                  </td>
                  <td className="font-mono text-[11px] text-ink-mute">{item.source}</td>
                  <td className="break-all font-mono text-[11.5px] text-ink-soft">
                    {item.task_id ? (
                      <span className="text-accent-ink">#{item.task_id} </span>
                    ) : null}
                    {item.message}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>

      <div className="flex shrink-0 items-center gap-3 text-[12px] text-ink-mute">
        <span>
          第 {page} / {pages} 页 · 共 {total} 条
        </span>
        <div className="ml-auto flex gap-1.5">
          <Button size="sm" disabled={offset === 0} onClick={() => setOffset(offset - limit)}>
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

      {confirm.element}
    </div>
  );
}
