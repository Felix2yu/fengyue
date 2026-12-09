import { useEffect, useState } from 'react';
import {
  Download,
  Pencil,
  Plus,
  RefreshCw,
  Rss,
  Trash2,
  Clock3,
  ExternalLink,
  Search,
} from 'lucide-react';
import { api, shortTime, type Feed, type FeedItem } from '../api';
import {
  Badge,
  Button,
  Empty,
  Field,
  IconButton,
  Modal,
  PageToolbar,
  type Tone,
  Loading,
  ErrorState,
} from '../components/ui';
import { useConfirm } from '../confirm';

type Draft = {
  name: string;
  url: string;
  interval_min: number;
  auto_scrape: boolean;
  content_type: string;
  enabled: boolean;
};

const contentTypeLabel: Record<string, string> = {
  censored: '有码',
  uncensored: '无码',
  chinese: '国产',
  unknown: '未知',
};

const contentTypeTone = (type: string): Tone => {
  if (type === 'uncensored') return 'rose';
  if (type === 'censored') return 'blue';
  if (type === 'chinese') return 'green';
  return 'slate';
};

export default function FeedsPage({ notify }: { notify: (text: string) => void }) {
  const [feeds, setFeeds] = useState<Feed[]>([]);
  const [editing, setEditing] = useState<Feed | 'new' | null>(null);
  const [draft, setDraft] = useState<Draft>({
    name: '',
    url: '',
    interval_min: 360,
    auto_scrape: true,
    content_type: 'unknown',
    enabled: true,
  });
  const [items, setItems] = useState<{ feed: Feed; entries: FeedItem[] } | null>(null);
  const [refresh, setRefresh] = useState(0);
  const [fetching, setFetching] = useState<number | null>(null);
  const confirm = useConfirm();
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState('');

  useEffect(() => {
    let cancelled = false;
    api<{ items: Feed[] }>('/api/feeds')
      .then((res) => {
        if (cancelled) return;
        setFeeds(res.items);
        setLoadError('');
        setLoading(false);
      })
      .catch((err: Error) => {
        if (cancelled) return;
        setLoadError(err.message);
        setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [refresh, notify]);

  const save = async () => {
    try {
      if (editing === 'new') {
        await api('/api/feeds', { method: 'POST', body: JSON.stringify(draft) });
      } else if (editing) {
        await api(`/api/feeds/${editing.id}`, { method: 'PATCH', body: JSON.stringify(draft) });
      }
      setEditing(null);
      setRefresh((v) => v + 1);
      notify('订阅源已保存');
    } catch (err) {
      notify((err as Error).message);
    }
  };

  const showItems = async (feed: Feed) => {
    try {
      const res = await api<{ items: FeedItem[] }>(`/api/feeds/${feed.id}/items`);
      setItems({ feed, entries: res.items });
    } catch (err) {
      notify((err as Error).message);
    }
  };

  const fetchFeed = async (feed: Feed) => {
    setFetching(feed.id);
    try {
      const res = await api<{ task_id: number }>(`/api/feeds/${feed.id}/fetch`, {
        method: 'POST',
      });
      notify(`拉取任务 #${res.task_id} 已入队`);
      setRefresh((v) => v + 1);
    } catch (err) {
      notify((err as Error).message);
    } finally {
      setFetching(null);
    }
  };

  return (
    <div className="flex h-full min-h-0 flex-col gap-4">
      <PageToolbar>
        <span className="flex items-center gap-2 text-[12.5px] text-ink-soft">
          <Rss size={15} className="text-amber-ink" />
          <span className="font-semibold text-ink">{feeds.length}</span> 个发现源
        </span>
        <span className="hidden text-[11px] text-ink-mute sm:inline">
          定时抓取 RSS / Atom，新条目可按规则自动刮削
        </span>
        <Button
          variant="primary"
          className="ml-auto"
          onClick={() => {
            setDraft({
              name: '',
              url: '',
              interval_min: 360,
              auto_scrape: true,
              content_type: 'unknown',
              enabled: true,
            });
            setEditing('new');
          }}
        >
          <Plus size={14} /> 新建订阅
        </Button>
      </PageToolbar>

      <div className="min-h-0 flex-1 overflow-y-auto">
        {loading && feeds.length === 0 ? (
          <div className="panel">
            <Loading />
          </div>
        ) : loadError ? (
          <div className="panel">
            <ErrorState
              text={loadError}
              onRetry={() => {
                setLoading(true);
                setRefresh((v) => v + 1);
              }}
            />
          </div>
        ) : feeds.length === 0 ? (
          <div className="panel">
            <Empty text="还没有订阅源，添加一个 RSS / Atom 地址开始发现" icon={<Rss size={20} />} />
          </div>
        ) : (
          <div className="entity-list">
            {feeds.map((feed) => (
              <div key={feed.id} className="entity-row">
                <div className="entity-row__head">
                  <span className="entity-icon">
                    <Rss size={17} />
                  </span>
                  <div className="entity-main">
                    <div className="entity-title">
                      <span>{feed.name}</span>
                      <Badge dot tone={feed.enabled ? 'green' : 'slate'}>
                        {feed.enabled ? '启用' : '停用'}
                      </Badge>
                    </div>
                    <a
                      href={feed.url}
                      target="_blank"
                      rel="noreferrer"
                      className="entity-meta mt-1 flex items-center gap-1 hover:text-accent-ink"
                      title={feed.url}
                    >
                      <span className="min-w-0 truncate font-mono">{feed.url}</span>
                      <ExternalLink size={10} className="shrink-0" />
                    </a>
                  </div>
                </div>

                <div className="entity-tags">
                  <Badge tone={contentTypeTone(feed.content_type)}>
                    {contentTypeLabel[feed.content_type] ?? feed.content_type}
                  </Badge>
                  {feed.auto_scrape && <Badge tone="blue">自动刮削</Badge>}
                  <Badge>
                    <Clock3 size={9} /> {feed.interval_min} 分钟
                  </Badge>
                </div>

                <div className="entity-foot">
                  最近拉取
                  <span className="text-ink-soft">{shortTime(feed.last_fetch)}</span>
                  <div className="entity-foot__actions">
                    <Button
                      size="sm"
                      variant="primary"
                      disabled={fetching === feed.id}
                      onClick={() => void fetchFeed(feed)}
                    >
                      {fetching === feed.id ? (
                        <RefreshCw size={12} className="animate-spin" />
                      ) : (
                        <RefreshCw size={12} />
                      )}
                      拉取
                    </Button>
                    <IconButton title="查看条目" onClick={() => void showItems(feed)}>
                      <Download size={13} />
                    </IconButton>
                    <IconButton
                      title="编辑"
                      onClick={() => {
                        setDraft({
                          name: feed.name,
                          url: feed.url,
                          interval_min: feed.interval_min,
                          auto_scrape: feed.auto_scrape,
                          content_type: feed.content_type,
                          enabled: feed.enabled,
                        });
                        setEditing(feed);
                      }}
                    >
                      <Pencil size={13} />
                    </IconButton>
                    <IconButton
                      title="删除"
                      onClick={() =>
                        confirm.ask({
                          title: `删除订阅源「${feed.name}」？`,
                          description:
                            '会同时删除该源已发现的条目历史记录，之后重新添加该地址会当作全新源处理。',
                          confirmLabel: '删除订阅',
                          action: async () => {
                            try {
                              await api(`/api/feeds/${feed.id}`, { method: 'DELETE' });
                              setRefresh((v) => v + 1);
                              notify('订阅源已删除');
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
              </div>
            ))}
          </div>
        )}
      </div>

      {editing && (
        <Modal
          title={editing === 'new' ? '新建订阅源' : `编辑订阅源 · ${editing.name}`}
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
                placeholder="例如：某站点最新"
              />
            </Field>
            <Field label="内容类型">
              <select
                value={draft.content_type}
                onChange={(e) => setDraft({ ...draft, content_type: e.target.value })}
                className="w-full"
              >
                <option value="unknown">自动识别</option>
                <option value="censored">有码</option>
                <option value="uncensored">无码</option>
                <option value="chinese">国产</option>
              </select>
            </Field>
            <div className="sm:col-span-2">
              <Field label="RSS / Atom URL">
                <input
                  value={draft.url}
                  onChange={(e) => setDraft({ ...draft, url: e.target.value })}
                  className="w-full font-mono text-[12px]"
                  placeholder="https://example.com/feed.xml"
                />
              </Field>
            </div>
            <Field label="检查间隔" hint="分钟，到点由内置调度器自动拉取">
              <input
                type="number"
                min={1}
                value={draft.interval_min}
                onChange={(e) => setDraft({ ...draft, interval_min: Number(e.target.value) })}
                className="w-full"
              />
            </Field>
            <div className="flex items-end gap-4 pb-1">
              <label className="flex items-center gap-1.5 text-[12px] text-ink-soft">
                <input
                  type="checkbox"
                  checked={draft.auto_scrape}
                  onChange={(e) => setDraft({ ...draft, auto_scrape: e.target.checked })}
                />
                新条目自动刮削
              </label>
              <label className="flex items-center gap-1.5 text-[12px] text-ink-soft">
                <input
                  type="checkbox"
                  checked={draft.enabled}
                  onChange={(e) => setDraft({ ...draft, enabled: e.target.checked })}
                />
                启用
              </label>
            </div>
          </div>
        </Modal>
      )}

      {items && (
        <Modal
          title={`订阅条目 · ${items.feed.name}`}
          onClose={() => setItems(null)}
          wide
          footer={<Button onClick={() => setItems(null)}>关闭</Button>}
        >
          <div className="max-h-[60vh] overflow-y-auto rounded-xl border border-line">
            <table className="table-base">
              <thead>
                <tr>
                  <th>番号</th>
                  <th>标题</th>
                  <th>时间</th>
                  <th>状态</th>
                  <th className="w-20" />
                </tr>
              </thead>
              <tbody>
                {items.entries.map((entry) => (
                  <tr key={entry.id}>
                    <td className="font-mono text-[12px] text-accent-ink">{entry.number || '-'}</td>
                    <td className="max-w-sm truncate text-ink-soft">{entry.title}</td>
                    <td className="text-[12px] text-ink-mute">{shortTime(entry.published)}</td>
                    <td>
                      <Badge tone={entry.scraped ? 'green' : 'slate'} dot>
                        {entry.scraped ? '已入队' : '新发现'}
                      </Badge>
                    </td>
                    <td>
                      {entry.number ? (
                        <Button
                          size="sm"
                          title={`刮削 ${entry.number}`}
                          onClick={async () => {
                            try {
                              await api('/api/scrape', {
                                method: 'POST',
                                body: JSON.stringify({ number: entry.number }),
                              });
                              notify(`${entry.number} 已入队刮削`);
                            } catch (err) {
                              notify((err as Error).message);
                            }
                          }}
                        >
                          <Search size={12} /> 刮削
                        </Button>
                      ) : (
                        <span className="text-[11px] text-ink-mute">无番号</span>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
            {items.entries.length === 0 && (
              <div className="py-10 text-center text-[12px] text-ink-mute">暂无条目</div>
            )}
          </div>
          <div className="mt-3 text-[11px] text-ink-mute">共 {items.entries.length} 条</div>
        </Modal>
      )}

      {confirm.element}
    </div>
  );
}
