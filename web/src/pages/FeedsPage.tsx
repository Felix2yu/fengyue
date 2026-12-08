import { useEffect, useState } from 'react';
import { Download, Pencil, Plus, Rss, Trash2 } from 'lucide-react';
import { api, shortTime, type Feed, type FeedItem } from '../api';
import { Badge, Button, Empty, Field, Modal } from '../components/ui';

type Draft = {
  name: string;
  url: string;
  interval_min: number;
  auto_scrape: boolean;
  content_type: string;
  enabled: boolean;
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

  useEffect(() => {
    api<{ items: Feed[] }>('/api/feeds')
      .then((res) => setFeeds(res.items))
      .catch((err: Error) => notify(err.message));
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

  return (
    <div className="flex h-full min-h-0 flex-col gap-2">
      <div className="panel flex items-center gap-2 px-2 py-2">
        <span className="flex items-center gap-1.5 text-xs text-slate-300">
          <Rss size={14} className="text-amber-400" /> RSS/Atom 发现源：{feeds.length} 个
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
          <Plus size={13} /> 新建订阅
        </Button>
      </div>
      <div className="panel min-h-0 flex-1 overflow-auto">
        {feeds.length === 0 ? (
          <Empty text="还没有订阅源" />
        ) : (
          <table className="w-full border-collapse text-xs">
            <thead className="sticky top-0 bg-[#141b2a] text-left text-[11px] text-slate-400">
              <tr>
                <th className="px-2 py-1.5 font-medium">名称</th>
                <th className="px-2 py-1.5 font-medium">URL</th>
                <th className="px-2 py-1.5 font-medium">间隔</th>
                <th className="px-2 py-1.5 font-medium">类型</th>
                <th className="px-2 py-1.5 font-medium">最近拉取</th>
                <th className="px-2 py-1.5 font-medium" />
              </tr>
            </thead>
            <tbody>
              {feeds.map((feed) => (
                <tr key={feed.id} className="border-t border-slate-800/70 hover:bg-slate-800/40">
                  <td className="px-2 py-1.5">
                    <div className="flex items-center gap-1.5">
                      <span className="text-slate-200">{feed.name}</span>
                      <Badge tone={feed.enabled ? 'green' : 'slate'}>
                        {feed.enabled ? '启用' : '停用'}
                      </Badge>
                      {feed.auto_scrape && <Badge tone="blue">自动刮削</Badge>}
                    </div>
                  </td>
                  <td
                    className="max-w-md truncate px-2 py-1.5 font-mono text-[11px] text-slate-400"
                    title={feed.url}
                  >
                    {feed.url}
                  </td>
                  <td className="px-2 py-1.5 text-slate-400">{feed.interval_min} 分</td>
                  <td className="px-2 py-1.5">{feed.content_type}</td>
                  <td className="px-2 py-1.5 text-slate-500">{shortTime(feed.last_fetch)}</td>
                  <td className="px-2 py-1.5">
                    <div className="flex justify-end gap-1">
                      <Button
                        variant="subtle"
                        title="查看条目"
                        onClick={() => void showItems(feed)}
                      >
                        <Download size={13} />
                      </Button>
                      <Button
                        onClick={async () => {
                          try {
                            const res = await api<{ task_id: number }>(
                              `/api/feeds/${feed.id}/fetch`,
                              { method: 'POST' },
                            );
                            notify(`拉取任务 #${res.task_id} 已入队`);
                          } catch (err) {
                            notify((err as Error).message);
                          }
                        }}
                      >
                        拉取
                      </Button>
                      <Button
                        variant="subtle"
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
                      </Button>
                      <Button
                        variant="subtle"
                        title="删除"
                        onClick={async () => {
                          try {
                            await api(`/api/feeds/${feed.id}`, { method: 'DELETE' });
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
          <div className="grid grid-cols-2 gap-3">
            <Field label="名称">
              <input
                value={draft.name}
                onChange={(e) => setDraft({ ...draft, name: e.target.value })}
                className="w-full"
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
            <div className="col-span-2">
              <Field label="RSS/Atom URL">
                <input
                  value={draft.url}
                  onChange={(e) => setDraft({ ...draft, url: e.target.value })}
                  className="w-full"
                />
              </Field>
            </div>
            <Field label="检查间隔（分钟）">
              <input
                type="number"
                value={draft.interval_min}
                onChange={(e) => setDraft({ ...draft, interval_min: Number(e.target.value) })}
                className="w-full"
              />
            </Field>
            <div className="flex items-end gap-4 pb-1">
              <label className="flex items-center gap-1.5 text-xs text-slate-300">
                <input
                  type="checkbox"
                  checked={draft.auto_scrape}
                  onChange={(e) => setDraft({ ...draft, auto_scrape: e.target.checked })}
                  className="accent-blue-600"
                />
                新条目自动刮削
              </label>
              <label className="flex items-center gap-1.5 text-xs text-slate-300">
                <input
                  type="checkbox"
                  checked={draft.enabled}
                  onChange={(e) => setDraft({ ...draft, enabled: e.target.checked })}
                  className="accent-blue-600"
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
          footer={<Button onClick={() => setItems(null)}>关闭</Button>}
        >
          <div className="max-h-[60vh] overflow-y-auto">
            <table className="w-full text-xs">
              <thead className="text-left text-slate-400">
                <tr>
                  <th className="px-2 py-1 font-medium">番号</th>
                  <th className="px-2 py-1 font-medium">标题</th>
                  <th className="px-2 py-1 font-medium">时间</th>
                  <th className="px-2 py-1 font-medium">状态</th>
                </tr>
              </thead>
              <tbody>
                {items.entries.map((entry) => (
                  <tr key={entry.id} className="border-t border-slate-800/70">
                    <td className="px-2 py-1 font-mono text-blue-300">{entry.number || '-'}</td>
                    <td className="max-w-sm truncate px-2 py-1 text-slate-300">{entry.title}</td>
                    <td className="px-2 py-1 text-slate-500">{shortTime(entry.published)}</td>
                    <td className="px-2 py-1">
                      <Badge tone={entry.scraped ? 'green' : 'slate'}>
                        {entry.scraped ? '已入队' : '新发现'}
                      </Badge>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
            {items.entries.length === 0 && (
              <div className="py-8 text-center text-slate-600">暂无条目</div>
            )}
          </div>
        </Modal>
      )}
    </div>
  );
}
