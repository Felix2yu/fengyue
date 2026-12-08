import { useEffect, useState } from 'react';
import {
  ArrowDownUp,
  Film,
  Heart,
  LayoutGrid,
  List,
  RefreshCw,
  Save,
  Scissors,
  Search,
  Star,
  Trash2,
} from 'lucide-react';
import {
  api,
  imageUrl,
  query,
  shortTime,
  sizeText,
  type MediaFile,
  type Metadata,
  type Page,
} from '../api';
import { Badge, Button, Drawer, Empty, Field, SectionTitle } from '../components/ui';

interface Detail {
  item: Metadata;
  comments: { id: number; body: string; created_at: string; updated_at: string }[];
  user_tags: { id: number; name: string }[];
  files: MediaFile[];
  favorite_name: string;
}

const editableFields = [
  'title',
  'release_date',
  'studio',
  'publisher',
  'series',
  'director',
  'actors',
  'tags',
  'plot',
  'poster_url',
  'thumb_url',
  'fanart',
  'score',
] as const;

type EditableField = (typeof editableFields)[number];

function fieldValue(item: Metadata, field: EditableField): string {
  switch (field) {
    case 'actors':
    case 'tags':
    case 'fanart':
      return item[field].join(', ');
    case 'score':
      return String(Object.values(item.scores ?? {})[0] ?? '');
    default:
      return item[field];
  }
}

function contentTypeTone(type: string): 'blue' | 'green' | 'rose' | 'slate' {
  if (type === 'uncensored') return 'rose';
  if (type === 'censored') return 'blue';
  if (type === 'chinese') return 'green';
  return 'slate';
}

export default function MetadataPage({ notify }: { notify: (text: string) => void }) {
  const [items, setItems] = useState<Metadata[]>([]);
  const [total, setTotal] = useState(0);
  const [search, setSearch] = useState('');
  const [number, setNumber] = useState('');
  const [contentType, setContentType] = useState('');
  const [actor, setActor] = useState('');
  const [favorite, setFavorite] = useState('');
  const [sort, setSort] = useState('updated_at');
  const [order, setOrder] = useState('desc');
  const [offset, setOffset] = useState(0);
  const [grid, setGrid] = useState(true);
  const [refresh, setRefresh] = useState(0);
  const [selected, setSelected] = useState<number | null>(null);
  const [detail, setDetail] = useState<Detail | null>(null);
  const [draft, setDraft] = useState<Record<string, string>>({});
  const [locks, setLocks] = useState<string[]>([]);
  const [comment, setComment] = useState('');
  const [newTag, setNewTag] = useState('');
  const limit = 24;

  useEffect(() => {
    const timer = setTimeout(() => {
      api<Page<Metadata>>(
        `/api/metadata${query({
          search,
          number,
          content_type: contentType,
          actor,
          favorite: favorite === '' ? undefined : favorite === 'true',
          sort_by: sort,
          order,
          offset,
          limit,
        })}`,
      )
        .then((res) => {
          setItems(res.items);
          setTotal(res.total);
        })
        .catch((err: Error) => notify(err.message));
    }, 160);
    return () => clearTimeout(timer);
  }, [search, number, contentType, actor, favorite, sort, order, offset, refresh, notify]);

  useEffect(() => {
    if (selected === null) {
      return;
    }
    api<Detail>(`/api/metadata/${selected}`)
      .then((res) => {
        setDetail(res);
        setDraft(Object.fromEntries(editableFields.map((f) => [f, fieldValue(res.item, f)])));
        setLocks([...res.item.locked_fields]);
      })
      .catch((err: Error) => notify(err.message));
  }, [selected, refresh, notify]);

  const reload = () => setRefresh((v) => v + 1);

  const enqueue = async (path: string, body: unknown, message: string) => {
    try {
      await api(path, { method: 'POST', body: JSON.stringify(body) });
      notify(message);
      reload();
    } catch (err) {
      notify((err as Error).message);
    }
  };

  const save = async () => {
    if (!detail) return;
    const changed: Record<string, unknown> = {};
    for (const field of editableFields) {
      if (draft[field] === undefined) continue;
      const original = fieldValue(detail.item, field);
      if (draft[field] === original) continue;
      if (field === 'score') {
        changed[field] = Number(draft[field]) || 0;
      } else if (field === 'actors' || field === 'tags' || field === 'fanart') {
        changed[field] = draft[field]
          .split(',')
          .map((v) => v.trim())
          .filter(Boolean);
      } else {
        changed[field] = draft[field];
      }
    }
    if (Object.keys(changed).length === 0) {
      notify('没有需要保存的修改');
      return;
    }
    try {
      await api(`/api/metadata/${detail.item.id}`, {
        method: 'PATCH',
        body: JSON.stringify(changed),
      });
      notify('已保存并锁定本次写入的字段');
      reload();
    } catch (err) {
      notify((err as Error).message);
    }
  };

  const toggleLock = async (field: string) => {
    if (!detail) return;
    const next = locks.includes(field) ? locks.filter((v) => v !== field) : [...locks, field];
    setLocks(next);
    try {
      await api(`/api/metadata/${detail.item.id}/locks`, {
        method: 'PUT',
        body: JSON.stringify({ fields: next }),
      });
      notify('锁定集合已更新');
      reload();
    } catch (err) {
      notify((err as Error).message);
    }
  };

  return (
    <div className="flex h-full min-h-0 flex-col gap-2">
      <div className="panel flex flex-wrap items-center gap-2 px-2 py-2">
        <div className="relative">
          <Search size={13} className="absolute top-2 left-2 text-slate-500" />
          <input
            value={search}
            onChange={(e) => {
              setSearch(e.target.value);
              setOffset(0);
            }}
            placeholder="搜索番号 / 标题 / 演员"
            className="w-56 pl-7"
          />
        </div>
        <input
          value={number}
          onChange={(e) => {
            setNumber(e.target.value);
            setOffset(0);
          }}
          placeholder="精确番号"
          className="w-28"
        />
        <input
          value={actor}
          onChange={(e) => {
            setActor(e.target.value);
            setOffset(0);
          }}
          placeholder="演员"
          className="w-24"
        />
        <select
          value={contentType}
          onChange={(e) => {
            setContentType(e.target.value);
            setOffset(0);
          }}
          className="w-28"
        >
          <option value="">全部类型</option>
          <option value="censored">有码</option>
          <option value="uncensored">无码</option>
          <option value="chinese">国产</option>
          <option value="unknown">未知</option>
        </select>
        <select
          value={favorite}
          onChange={(e) => {
            setFavorite(e.target.value);
            setOffset(0);
          }}
          className="w-24"
        >
          <option value="">全部收藏</option>
          <option value="true">已收藏</option>
          <option value="false">未收藏</option>
        </select>
        <div className="ml-auto flex items-center gap-1">
          <ArrowDownUp size={13} className="text-slate-500" />
          <select value={sort} onChange={(e) => setSort(e.target.value)} className="w-28">
            <option value="updated_at">更新时间</option>
            <option value="release_date">发行日期</option>
            <option value="number">番号</option>
            <option value="title">标题</option>
          </select>
          <button
            className="rounded border border-slate-700 px-1.5 py-1 text-xs text-slate-400 hover:text-slate-100"
            onClick={() => setOrder(order === 'desc' ? 'asc' : 'desc')}
            title="切换排序方向"
          >
            {order === 'desc' ? '↓' : '↑'}
          </button>
          <button
            className="rounded border border-slate-700 p-1.5 text-slate-400 hover:text-slate-100"
            onClick={() => setGrid(!grid)}
            title={grid ? '列表视图' : '海报视图'}
          >
            {grid ? <List size={14} /> : <LayoutGrid size={14} />}
          </button>
          <button
            className="rounded border border-slate-700 p-1.5 text-slate-400 hover:text-slate-100"
            onClick={reload}
            title="刷新"
          >
            <RefreshCw size={14} />
          </button>
        </div>
      </div>

      <div className="min-h-0 flex-1 overflow-y-auto">
        {items.length === 0 ? (
          <Empty text="没有匹配的条目" />
        ) : grid ? (
          <div className="grid grid-cols-[repeat(auto-fill,minmax(148px,1fr))] gap-2">
            {items.map((item) => (
              <button
                key={item.id}
                onClick={() => setSelected(item.id)}
                className="panel group overflow-hidden text-left transition-colors hover:border-blue-700/70"
              >
                <div className="poster-fallback relative aspect-[3/4] w-full overflow-hidden">
                  {item.thumb_url || item.poster_url ? (
                    <img
                      src={imageUrl(item.thumb_url || item.poster_url)}
                      alt=""
                      loading="lazy"
                      className="h-full w-full object-cover"
                    />
                  ) : (
                    <div className="flex h-full items-center justify-center text-slate-700">
                      <Film size={28} />
                    </div>
                  )}
                  <div className="absolute top-1 left-1 flex gap-1">
                    <Badge tone={contentTypeTone(item.content_type)}>{item.content_type}</Badge>
                    {item.locked_fields.length > 0 && <Badge tone="amber">锁</Badge>}
                  </div>
                </div>
                <div className="px-2 py-1.5">
                  <div className="truncate font-mono text-[11px] text-blue-300">{item.number}</div>
                  <div className="truncate text-xs text-slate-300" title={item.title}>
                    {item.title || '未刮削'}
                  </div>
                  <div className="mt-0.5 truncate text-[10px] text-slate-500">
                    {item.release_date || '-'} · {item.studio || '-'}
                  </div>
                </div>
              </button>
            ))}
          </div>
        ) : (
          <div className="panel overflow-hidden">
            <table className="w-full border-collapse text-xs">
              <thead className="sticky top-0 bg-[#141b2a] text-left text-[11px] text-slate-400">
                <tr>
                  <th className="px-2 py-1.5 font-medium">番号</th>
                  <th className="px-2 py-1.5 font-medium">标题</th>
                  <th className="px-2 py-1.5 font-medium">类型</th>
                  <th className="px-2 py-1.5 font-medium">发行</th>
                  <th className="px-2 py-1.5 font-medium">制作商</th>
                  <th className="px-2 py-1.5 font-medium">更新</th>
                </tr>
              </thead>
              <tbody>
                {items.map((item) => (
                  <tr
                    key={item.id}
                    onClick={() => setSelected(item.id)}
                    className="cursor-pointer border-t border-slate-800/70 hover:bg-slate-800/40"
                  >
                    <td className="px-2 py-1.5 font-mono text-blue-300">{item.number}</td>
                    <td className="max-w-md truncate px-2 py-1.5">{item.title || '-'}</td>
                    <td className="px-2 py-1.5">{item.content_type}</td>
                    <td className="px-2 py-1.5 text-slate-400">{item.release_date || '-'}</td>
                    <td className="px-2 py-1.5 text-slate-400">{item.studio || '-'}</td>
                    <td className="px-2 py-1.5 text-slate-500">{shortTime(item.updated_at)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>

      <div className="flex items-center gap-2 text-[11px] text-slate-500">
        <span>共 {total} 条</span>
        <div className="ml-auto flex items-center gap-1">
          <Button disabled={offset === 0} onClick={() => setOffset(Math.max(0, offset - limit))}>
            上一页
          </Button>
          <span className="px-1">
            {Math.floor(offset / limit) + 1} / {Math.max(1, Math.ceil(total / limit))}
          </span>
          <Button disabled={offset + limit >= total} onClick={() => setOffset(offset + limit)}>
            下一页
          </Button>
        </div>
      </div>

      {detail && (
        <Drawer
          title={`${detail.item.number} · ${detail.item.title || '未刮削'}`}
          onClose={() => {
            setSelected(null);
            setDetail(null);
          }}
          footer={
            <>
              <Button
                variant="danger"
                onClick={() =>
                  enqueue(
                    '/api/metadata/batch',
                    { ids: [detail.item.id], action: 'delete' },
                    '已删除条目',
                  )
                }
              >
                <Trash2 size={13} /> 删除
              </Button>
              <Button
                onClick={() =>
                  enqueue(
                    '/api/scrape',
                    { number: detail.item.number, use_cache: false },
                    '已入队重新刮削',
                  )
                }
              >
                <RefreshCw size={13} /> 重新刮削
              </Button>
              <Button variant="primary" onClick={save}>
                <Save size={13} /> 保存修改
              </Button>
            </>
          }
        >
          <div className="flex flex-wrap items-center gap-1.5 pb-3">
            <Badge tone={contentTypeTone(detail.item.content_type)}>
              {detail.item.content_type}
            </Badge>
            {detail.item.locked_fields.length > 0 && (
              <Badge tone="amber">锁定 {detail.item.locked_fields.length} 项</Badge>
            )}
            {Object.entries(detail.item.scores ?? {}).map(([site, score]) => (
              <Badge key={site} tone="violet">
                {site} {String(score)}
              </Badge>
            ))}
            <div className="ml-auto flex gap-1">
              {detail.user_tags.map((tag) => (
                <button
                  key={tag.id}
                  className="flex items-center gap-1 rounded border border-slate-700 px-1.5 py-0.5 text-[10px] text-slate-300 hover:border-rose-700"
                  onClick={() =>
                    enqueue(
                      `/api/metadata/${detail.item.id}/tags`,
                      { tag: tag.name, action: 'detach' },
                      '已移除标签',
                    )
                  }
                >
                  {tag.name} ×
                </button>
              ))}
              <input
                value={newTag}
                onChange={(e) => setNewTag(e.target.value)}
                placeholder="新标签"
                className="w-20 py-0.5 text-[10px]"
              />
              <Button
                onClick={() => {
                  if (!newTag.trim()) return;
                  enqueue(
                    `/api/metadata/${detail.item.id}/tags`,
                    { tag: newTag.trim(), action: 'attach' },
                    '已添加标签',
                  );
                  setNewTag('');
                }}
              >
                添加
              </Button>
              <Button
                onClick={() =>
                  enqueue(
                    '/api/metadata/batch',
                    {
                      ids: [detail.item.id],
                      action: detail.user_tags.some((t) => t.name === detail.favorite_name)
                        ? 'unfavorite'
                        : 'favorite',
                    },
                    '收藏状态已更新',
                  )
                }
              >
                <Heart
                  size={13}
                  className={
                    detail.user_tags.some((t) => t.name === detail.favorite_name)
                      ? 'fill-rose-400 text-rose-400'
                      : ''
                  }
                />
              </Button>
            </div>
          </div>

          <SectionTitle>字段与锁定</SectionTitle>
          <div className="grid grid-cols-2 gap-x-3 gap-y-2 pb-4">
            {editableFields.map((field) => (
              <div key={field} className="flex min-w-0 items-end gap-1">
                <div className="min-w-0 flex-1">
                  <Field label={field}>
                    {field === 'plot' ? (
                      <textarea
                        rows={2}
                        value={draft[field] ?? ''}
                        onChange={(e) => setDraft((prev) => ({ ...prev, [field]: e.target.value }))}
                        className="w-full resize-none"
                      />
                    ) : (
                      <input
                        value={draft[field] ?? ''}
                        onChange={(e) => setDraft((prev) => ({ ...prev, [field]: e.target.value }))}
                        className="w-full"
                      />
                    )}
                  </Field>
                </div>
                <button
                  onClick={() => toggleLock(field)}
                  title={locks.includes(field) ? '解除锁定' : '锁定字段'}
                  className={`mb-1 rounded border p-1.5 ${
                    locks.includes(field)
                      ? 'border-amber-700 bg-amber-950/50 text-amber-300'
                      : 'border-slate-700 text-slate-600 hover:text-slate-300'
                  }`}
                >
                  <Star size={12} className={locks.includes(field) ? 'fill-current' : ''} />
                </button>
              </div>
            ))}
          </div>

          <SectionTitle>来源对比</SectionTitle>
          <div className="mb-4 overflow-hidden rounded border border-slate-800">
            <table className="w-full text-[11px]">
              <thead className="bg-slate-800/50 text-slate-400">
                <tr>
                  <th className="px-2 py-1 text-left font-medium">字段</th>
                  <th className="px-2 py-1 text-left font-medium">采用来源</th>
                  {Object.keys(detail.item.raw ?? {}).map((site) => (
                    <th key={site} className="px-2 py-1 text-left font-medium">
                      {site}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {editableFields
                  .filter((field) =>
                    Object.values(detail.item.raw ?? {}).some((row) => row[field] !== undefined),
                  )
                  .map((field) => (
                    <tr key={field} className="border-t border-slate-800/70">
                      <td className="px-2 py-1 text-slate-300">{field}</td>
                      <td className="px-2 py-1 text-blue-300">
                        {detail.item.field_sources?.[field] ?? '-'}
                      </td>
                      {Object.keys(detail.item.raw ?? {}).map((site) => {
                        const value = detail.item.raw?.[site]?.[field];
                        return (
                          <td key={site} className="max-w-40 truncate px-2 py-1 text-slate-400">
                            {value === undefined || value === null
                              ? '-'
                              : Array.isArray(value)
                                ? value.join(', ')
                                : String(value)}
                          </td>
                        );
                      })}
                    </tr>
                  ))}
              </tbody>
            </table>
            {Object.keys(detail.item.raw ?? {}).length === 0 && (
              <div className="px-2 py-3 text-center text-slate-600">暂无来源快照</div>
            )}
          </div>

          <SectionTitle>关联文件</SectionTitle>
          <div className="mb-4 overflow-hidden rounded border border-slate-800">
            {detail.files.length === 0 ? (
              <div className="px-2 py-3 text-center text-slate-600">没有挂载文件</div>
            ) : (
              detail.files.map((file) => (
                <div
                  key={file.id}
                  className="flex items-center gap-2 border-b border-slate-800/70 px-2 py-1.5 text-[11px] last:border-0"
                >
                  <span
                    className="min-w-0 flex-1 truncate font-mono text-slate-400"
                    title={file.path}
                  >
                    {file.path}
                  </span>
                  <span className="text-slate-500">{file.definition || '-'}</span>
                  <span className="text-slate-500">{sizeText(file.size)}</span>
                  <Button
                    variant="subtle"
                    onClick={() =>
                      enqueue('/api/organize', { media_file_id: file.id }, '整理任务已入队')
                    }
                    title="整理落盘"
                  >
                    <Scissors size={12} />
                  </Button>
                </div>
              ))
            )}
          </div>

          <SectionTitle>评论</SectionTitle>
          <div className="space-y-1.5 pb-2">
            {detail.comments.map((item) => (
              <div
                key={item.id}
                className="rounded border border-slate-800 px-2 py-1.5 text-xs text-slate-300"
              >
                <div className="whitespace-pre-wrap">{item.body}</div>
                <div className="mt-0.5 flex items-center gap-2 text-[10px] text-slate-600">
                  <span>{shortTime(item.created_at)}</span>
                  {item.updated_at !== item.created_at && <span>已编辑</span>}
                  <button
                    className="ml-auto hover:text-rose-400"
                    onClick={async () => {
                      try {
                        await api(`/api/comments/${item.id}`, { method: 'DELETE' });
                        reload();
                      } catch (err) {
                        notify((err as Error).message);
                      }
                    }}
                  >
                    删除
                  </button>
                </div>
              </div>
            ))}
          </div>
          <div className="flex gap-1.5">
            <input
              value={comment}
              onChange={(e) => setComment(e.target.value)}
              placeholder="添加评论（Markdown）"
              className="flex-1"
            />
            <Button
              onClick={async () => {
                if (!comment.trim()) return;
                try {
                  await api(`/api/metadata/${detail.item.id}/comments`, {
                    method: 'POST',
                    body: JSON.stringify({ body: comment }),
                  });
                  setComment('');
                  reload();
                } catch (err) {
                  notify((err as Error).message);
                }
              }}
            >
              发送
            </Button>
          </div>
        </Drawer>
      )}
    </div>
  );
}
