import { useState } from 'react';
import { CircleCheck, CircleX, Network, RefreshCw, Timer } from 'lucide-react';
import { api, shortTime } from '../api';
import {
  Badge,
  Button,
  Empty,
  PageToolbar,
  SectionTitle,
  Loading,
  ErrorState,
} from '../components/ui';

interface NetworkCheck {
  name: string;
  type: string;
  target: string;
  ok: boolean;
  status?: number;
  latency_ms?: number;
  error?: string;
}

export default function NetworkPage({ notify }: { notify: (text: string) => void }) {
  const [items, setItems] = useState<NetworkCheck[]>([]);
  const [checkedAt, setCheckedAt] = useState('');
  const [running, setRunning] = useState(false);
  const [error, setError] = useState('');

  const run = async () => {
    setRunning(true);
    setError('');
    try {
      const res = await api<{ items: NetworkCheck[]; checked_at: string }>('/api/network/check', {
        method: 'POST',
        body: '{}',
      });
      setItems(res.items ?? []);
      setCheckedAt(res.checked_at ?? '');
      const failed = (res.items ?? []).filter((item) => !item.ok).length;
      notify(
        failed > 0
          ? `检测完成，${failed} 项未通过`
          : `检测完成，${res.items?.length ?? 0} 项全部通过`,
      );
    } catch (err) {
      setError((err as Error).message);
    } finally {
      setRunning(false);
    }
  };

  const passed = items.filter((item) => item.ok).length;

  return (
    <div className="flex h-full min-h-0 flex-col gap-4">
      <PageToolbar>
        <span className="flex items-center gap-2 text-[12.5px] text-ink-soft">
          <Network size={15} className="text-accent-ink" />
          检测已启用来源与外部浏览器的连通性
        </span>
        <div className="ml-auto flex items-center gap-2">
          {checkedAt && (
            <span className="text-[11px] text-ink-mute">上次检测 {shortTime(checkedAt)}</span>
          )}
          <Button variant="primary" onClick={() => void run()} disabled={running}>
            <RefreshCw size={13} className={running ? 'animate-spin' : ''} />
            {running ? '检测中…' : '开始检测'}
          </Button>
        </div>
      </PageToolbar>

      {running && items.length === 0 ? (
        <div className="panel">
          <Loading text="正在检测各来源连通性…" />
        </div>
      ) : error ? (
        <div className="panel">
          <ErrorState text={error} onRetry={() => void run()} />
        </div>
      ) : items.length === 0 ? (
        <div className="panel">
          <Empty text="点击「开始检测」检查各来源的连通性" icon={<Network size={20} />} />
        </div>
      ) : (
        <>
          <div className="panel flex flex-wrap items-center gap-4 px-4 py-3 text-[12px]">
            <Badge tone="green" dot>
              {passed} 项正常
            </Badge>
            <Badge tone={items.length - passed > 0 ? 'rose' : 'slate'} dot>
              {items.length - passed} 项异常
            </Badge>
            <span className="ml-auto flex items-center gap-1.5 text-ink-mute">
              <Timer size={12} /> 每项超时 8 秒
            </span>
          </div>
          <div className="panel min-h-0 flex-1 overflow-auto">
            <table className="table-base">
              <thead>
                <tr>
                  <th>来源</th>
                  <th>类型</th>
                  <th>目标</th>
                  <th>结果</th>
                  <th>耗时</th>
                  <th>说明</th>
                </tr>
              </thead>
              <tbody>
                {items.map((item, index) => (
                  <tr key={`${item.name}-${index}`}>
                    <td className="text-[12px] text-ink">{item.name}</td>
                    <td className="font-mono text-[11px] text-ink-mute">{item.type}</td>
                    <td
                      className="max-w-xs truncate font-mono text-[11px] text-ink-mute"
                      title={item.target}
                    >
                      {item.target || '—'}
                    </td>
                    <td>
                      {item.ok ? (
                        <Badge tone="green">
                          <CircleCheck size={10} /> {item.status || 'OK'}
                        </Badge>
                      ) : (
                        <Badge tone="rose">
                          <CircleX size={10} /> 未通过
                        </Badge>
                      )}
                    </td>
                    <td className="text-[11px] text-ink-mute tabular-nums">
                      {item.latency_ms !== undefined ? `${item.latency_ms} ms` : '—'}
                    </td>
                    <td className="max-w-sm truncate text-[11px] text-rose-ink" title={item.error}>
                      {item.error || '—'}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </>
      )}

      <div className="shrink-0 rounded-xl border border-line/60 bg-canvas/40 px-3 py-2 text-[11px] leading-5 text-ink-mute">
        <SectionTitle>说明</SectionTitle>
        内置来源检测站点首页；HTTP 来源用示例番号渲染模板后只探测主机根路径，不会抓取影片数据； 本地
        JSON 来源检查目录是否存在；外部浏览器检测 CDP 的 /json/version。站点可能拒绝 HEAD
        请求，检测会自动回退到 GET。
      </div>
    </div>
  );
}
