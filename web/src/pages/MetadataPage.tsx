import { useCallback, useEffect, useState } from 'react';
import {
  ArrowDown,
  ArrowUp,
  Check,
  Clapperboard,
  GitMerge,
  Heart,
  LayoutGrid,
  List,
  ListPlus,
  Lock,
  LockOpen,
  RefreshCw,
  Save,
  Scissors,
  Star,
  Trash2,
} from 'lucide-react';
import {
  ApiError,
  api,
  coverUrl,
  query,
  scoreValue,
  shortTime,
  sizeText,
  type MediaFile,
  type Metadata,
  type Page,
  type Tag,
} from '../api';
import { BatchImportModal } from '../components/BatchImport';
import {
  Badge,
  Button,
  Drawer,
  Empty,
  Field,
  Modal,
  IconButton,
  PageToolbar,
  SearchField,
  SectionTitle,
  type Tone,
  Loading,
  ErrorState,
} from '../components/ui';
import { useConfirm } from '../confirm';
import { useUrlParams } from '../urlState';

interface Detail {
  item: Metadata;
  comments: { id: number; body: string; created_at: string; updated_at: string }[];
  files: MediaFile[];
  favorite: boolean;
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

const fieldLabels: Record<string, string> = {
  title: '标题',
  release_date: '发行日期',
  studio: '制作商',
  publisher: '发行商',
  series: '系列',
  director: '导演',
  actors: '演员',
  tags: '标签',
  plot: '简介',
  poster_url: '海报地址',
  thumb_url: '缩略图地址',
  fanart: '剧照地址',
  score: '评分',
};

type EditableField = (typeof editableFields)[number];

function fieldValue(item: Metadata, field: EditableField): string {
  switch (field) {
    case 'actors':
    case 'tags':
    case 'fanart':
      return item[field].join(', ');
    case 'score':
      return scoreValue(item.scores);
    default:
      return item[field];
  }
}

function contentTypeTone(type: string): Tone {
  if (type === 'uncensored') return 'rose';
  if (type === 'censored') return 'blue';
  return 'slate';
}

const contentTypeLabel: Record<string, string> = {
  censored: '有码',
  uncensored: '无码',
  unknown: '未知',
};

function regionTone(region: string): Tone {
  if (region === 'cn') return 'green';
  if (region === 'western') return 'amber';
  return 'slate';
}

const regionLabel: Record<string, string> = {
  jp: '日本',
  cn: '国产',
  western: '欧美',
};

export default function MetadataPage({ notify }: { notify: (text: string) => void }) {
  const [params, setParams] = useUrlParams();
  const search = params.get('q') ?? '';
  const number = params.get('number') ?? '';
  const contentType = params.get('type') ?? '';
  const region = params.get('region') ?? '';
  const actor = params.get('actor') ?? '';
  const tag = params.get('tag') ?? '';
  const tagId = params.get('tag_id') ?? '';
  const studio = params.get('studio') ?? '';
  const publisher = params.get('publisher') ?? '';
  const series = params.get('series') ?? '';
  const director = params.get('director') ?? '';
  const favorite = params.get('favorite') ?? '';
  const sort = params.get('sort') || 'updated_at';
  const order = params.get('order') || 'desc';
  const offset = Math.max(0, Number(params.get('offset')) || 0);
  const grid = params.get('view') !== 'list';
  const selectedId = params.get('id');
  const selected = selectedId ? Number(selectedId) || null : null;
  const setSearch = (value: string) => setParams({ q: value, offset: undefined });
  const setNumber = (value: string) => setParams({ number: value, offset: undefined });
  const setContentType = (value: string) => setParams({ type: value, offset: undefined });
  const setRegion = (value: string) => setParams({ region: value, offset: undefined });
  const setActor = (value: string) => setParams({ actor: value, offset: undefined });
  const setTag = (value: string) => setParams({ tag: value, tag_id: undefined, offset: undefined });
  const setFavorite = (value: string) => setParams({ favorite: value, offset: undefined });
  const setSort = (value: string) => setParams({ sort: value });
  const setOrder = (value: string) => setParams({ order: value });
  const setOffset = (value: number) => setParams({ offset: value || undefined });
  const setGrid = (value: boolean) => setParams({ view: value ? undefined : 'list' });
  const setSelected = (value: number | null) => setParams({ id: value ?? undefined });
  const [items, setItems] = useState<Metadata[]>([]);
  const [total, setTotal] = useState(0);
  const [refresh, setRefresh] = useState(0);
  const [detail, setDetail] = useState<Detail | null>(null);
  const [draft, setDraft] = useState<Record<string, string>>({});
  const [locks, setLocks] = useState<string[]>([]);
  const [comment, setComment] = useState('');
  const [newTag, setNewTag] = useState('');
  const [tagCandidates, setTagCandidates] = useState<Tag[]>([]);
  const [selectMode, setSelectMode] = useState(false);
  const [picked, setPicked] = useState<Set<number>>(new Set());
  const [importing, setImporting] = useState(false);
  const [merging, setMerging] = useState(false);
  const [mergeTarget, setMergeTarget] = useState<number | null>(null);
  const [mergeRescrape, setMergeRescrape] = useState(false);
  const confirm = useConfirm();
  const limit = 24;
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState('');

  const closeDetail = useCallback(() => {
    setSelected(null);
    setDetail(null);
    // setSelected 由 useUrlParams 提供，引用稳定，无需进依赖数组。
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    let cancelled = false;
    const timer = setTimeout(() => {
      api<Page<Metadata>>(
        `/api/metadata${query({
          search,
          number,
          region,
          content_type: contentType,
          actor,
          tag,
          tag_id: tagId || undefined,
          studio,
          publisher,
          series,
          director,
          favorite: favorite === '' ? undefined : favorite === 'true',
          sort_by: sort,
          order,
          offset,
          limit,
        })}`,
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
          // 错误进常驻错误态（带重试），不再只弹几秒就消失的 toast。
          setLoadError(err.message);
          setLoading(false);
        });
    }, 160);
    return () => {
      // 依赖变化/卸载时废弃在途响应，慢请求不会覆盖新数据（竞态防护）。
      cancelled = true;
      clearTimeout(timer);
    };
  }, [
    search,
    number,
    region,
    contentType,
    actor,
    tag,
    tagId,
    studio,
    publisher,
    series,
    director,
    favorite,
    sort,
    order,
    offset,
    refresh,
    notify,
  ]);

  useEffect(() => {
    if (selected === null) {
      return;
    }
    let cancelled = false;
    api<Detail>(`/api/metadata/${selected}`)
      .then((res) => {
        if (cancelled) return;
        setDetail(res);
        setDraft(Object.fromEntries(editableFields.map((f) => [f, fieldValue(res.item, f)])));
        setLocks([...res.item.locked_fields]);
      })
      .catch((err: Error) => {
        if (cancelled) return;
        // 条目已被删除时直接收起抽屉，不再弹「条目不存在」让人以为删除失败。
        if (err instanceof ApiError && err.status === 404) {
          closeDetail();
          return;
        }
        notify(err.message);
      });
    return () => {
      cancelled = true;
    };
  }, [selected, refresh, notify, closeDetail]);

  const reload = () => {
    setLoading(true);
    setRefresh((v) => v + 1);
  };

  const enqueue = async (path: string, body: unknown, message: string) => {
    try {
      await api(path, { method: 'POST', body: JSON.stringify(body) });
      notify(message);
      reload();
    } catch (err) {
      notify((err as Error).message);
    }
  };

  // 标签候选：输入停顿后按已启用的规范词搜索；也允许自由文本，后端会自动建档为 pending。
  useEffect(() => {
    if (!selected) return;
    let cancelled = false;
    const keyword = newTag.trim();
    const timer = setTimeout(() => {
      api<Page<Tag>>(`/api/tags${query({ status: 'active', q: keyword, limit: 12 })}`)
        .then((res) => {
          if (!cancelled) setTagCandidates(res.items ?? []);
        })
        .catch(() => {
          if (!cancelled) setTagCandidates([]);
        });
    }, 220);
    return () => {
      cancelled = true;
      clearTimeout(timer);
    };
  }, [newTag, selected]);

  const saveTags = async (tags: string[]) => {
    if (!detail) return;
    try {
      await api(`/api/metadata/${detail.item.id}`, {
        method: 'PATCH',
        body: JSON.stringify({ tags }),
      });
      notify('标签已更新');
      reload();
    } catch (err) {
      notify((err as Error).message);
    }
  };

  const addTag = () => {
    if (!detail) return;
    const value = newTag.trim();
    if (!value) return;
    setNewTag('');
    if (detail.item.tags.some((tag) => tag.toLowerCase() === value.toLowerCase())) return;
    void saveTags([...detail.item.tags, value]);
  };

  const removeTag = (name: string) => {
    if (!detail) return;
    void saveTags(detail.item.tags.filter((tag) => tag !== name));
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

  const adoptSource = async (field: string, site: string) => {
    if (!detail) return;
    try {
      await api(`/api/metadata/${detail.item.id}/adopt-source`, {
        method: 'POST',
        body: JSON.stringify({ field, site }),
      });
      notify(`已采用 ${site} 的${fieldLabels[field] ?? field}，字段已锁定`);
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

  const page = Math.floor(offset / limit) + 1;
  const pages = Math.max(1, Math.ceil(total / limit));
  const isFavorite = detail?.favorite ?? false;
  const score = detail ? Object.entries(detail.item.scores ?? {}) : [];

  const togglePick = (id: number) => {
    setPicked((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  };

  const exitSelect = () => {
    setSelectMode(false);
    setPicked(new Set());
  };

  const batchMetadata = async (action: 'favorite' | 'unfavorite' | 'delete') => {
    if (picked.size === 0) return;
    try {
      const res = await api<{ changed: number; missing: number[] }>('/api/metadata/batch', {
        method: 'POST',
        body: JSON.stringify({ ids: [...picked], action }),
      });
      const verb = action === 'delete' ? '已删除' : action === 'favorite' ? '已收藏' : '已取消收藏';
      notify(
        `${verb} ${res.changed} 条${
          res.missing.length > 0 ? `，${res.missing.length} 条已不存在` : ''
        }`,
      );
      exitSelect();
      reload();
    } catch (err) {
      notify((err as Error).message);
    }
  };

  const mergeItems = async () => {
    const chosen = [...picked];
    if (chosen.length !== 2 || mergeTarget === null) return;
    const source = chosen.find((id) => id !== mergeTarget);
    if (source === undefined) return;
    try {
      const res = await api<{ changed: number }>('/api/metadata/merge', {
        method: 'POST',
        body: JSON.stringify({
          target_id: mergeTarget,
          source_id: source,
          rescrape: mergeRescrape,
        }),
      });
      notify(
        mergeRescrape ? '已合并条目并重新刮削目标' : `已合并条目，迁移 ${res.changed} 个字段关系`,
      );
      setMerging(false);
      setMergeTarget(null);
      setMergeRescrape(false);
      exitSelect();
      reload();
    } catch (err) {
      notify((err as Error).message);
    }
  };

  const batchScrape = async () => {
    if (picked.size === 0) return;
    try {
      const res = await api<{ task_ids: number[]; missing: number[] }>(
        '/api/metadata/batch/scrape',
        { method: 'POST', body: JSON.stringify({ ids: [...picked] }) },
      );
      notify(
        `已入队 ${res.task_ids.length} 个刮削任务${
          res.missing.length > 0 ? `，${res.missing.length} 条已不存在` : ''
        }`,
      );
      exitSelect();
      reload();
    } catch (err) {
      notify((err as Error).message);
    }
  };

  const deleteDetail = () => {
    if (!detail) return;
    const target = detail.item;
    confirm.ask({
      title: `删除条目 ${target.number}？`,
      description: '只删除条目及其标签、评论；磁盘上的视频文件与已落盘的 NFO 不受影响。',
      confirmLabel: '删除条目',
      action: async () => {
        try {
          await api('/api/metadata/batch', {
            method: 'POST',
            body: JSON.stringify({ ids: [target.id], action: 'delete' }),
          });
          setDetail(null);
          setSelected(null);
          reload();
          notify('已删除条目');
        } catch (err) {
          notify((err as Error).message);
        }
      },
    });
  };

  return (
    <div className="flex h-full min-h-0 flex-col gap-4">
      <PageToolbar>
        <SearchField
          value={search}
          onChange={(value) => {
            setSearch(value);
            setOffset(0);
          }}
          placeholder="搜索番号 / 标题 / 演员"
          className="min-w-[180px] flex-1 md:max-w-xs"
        />
        <input
          value={number}
          onChange={(e) => {
            setNumber(e.target.value);
            setOffset(0);
          }}
          placeholder="精确番号"
          aria-label="精确番号"
          className="w-full sm:w-28"
        />
        <input
          value={actor}
          onChange={(e) => {
            setActor(e.target.value);
            setOffset(0);
          }}
          placeholder="演员"
          aria-label="演员"
          className="w-full sm:w-24"
        />
        <input
          value={tag}
          onChange={(e) => {
            setTag(e.target.value);
            setOffset(0);
          }}
          placeholder="标签"
          aria-label="标签"
          className="w-full sm:w-24"
        />
        <select
          value={region}
          aria-label="产地"
          onChange={(e) => {
            setRegion(e.target.value);
            setOffset(0);
          }}
          className="w-full sm:w-24"
        >
          <option value="">全部产地</option>
          <option value="jp">日本</option>
          <option value="cn">国产</option>
          <option value="western">欧美</option>
        </select>
        <select
          value={contentType}
          aria-label="内容类型"
          onChange={(e) => {
            setContentType(e.target.value);
            setOffset(0);
          }}
          className="w-full sm:w-28"
        >
          <option value="">全部类型</option>
          <option value="censored">有码</option>
          <option value="uncensored">无码</option>
          <option value="unknown">未知</option>
        </select>
        <select
          value={favorite}
          aria-label="收藏状态"
          onChange={(e) => {
            setFavorite(e.target.value);
            setOffset(0);
          }}
          className="w-full sm:w-28"
        >
          <option value="">全部收藏</option>
          <option value="true">已收藏</option>
          <option value="false">未收藏</option>
        </select>

        <div className="ml-auto flex items-center gap-1.5">
          <Button size="sm" onClick={() => setImporting(true)} title="批量导入番号">
            <ListPlus size={12} /> 导入
          </Button>
          <Button
            size="sm"
            variant={selectMode ? 'primary' : 'secondary'}
            onClick={() => (selectMode ? exitSelect() : setSelectMode(true))}
            title="多选后可批量收藏、重刮、删除"
          >
            <Check size={12} /> {selectMode ? '退出多选' : '多选'}
          </Button>
          <select
            value={sort}
            aria-label="排序字段"
            onChange={(e) => setSort(e.target.value)}
            className="w-full sm:w-28"
          >
            <option value="updated_at">更新时间</option>
            <option value="release_date">发行日期</option>
            <option value="number">番号</option>
            <option value="title">标题</option>
            <option value="score">评分</option>
          </select>
          <IconButton
            title="切换排序方向"
            onClick={() => setOrder(order === 'desc' ? 'asc' : 'desc')}
          >
            {order === 'desc' ? <ArrowDown size={14} /> : <ArrowUp size={14} />}
          </IconButton>
          <div className="flex items-center rounded-[10px] border border-line bg-tint p-0.5">
            <button
              onClick={() => setGrid(true)}
              title="海报视图"
              className={`rounded-lg p-1.5 transition-colors ${
                grid ? 'bg-tint-active text-ink' : 'text-ink-mute hover:text-ink'
              }`}
            >
              <LayoutGrid size={14} />
            </button>
            <button
              onClick={() => setGrid(false)}
              title="列表视图"
              className={`rounded-lg p-1.5 transition-colors ${
                !grid ? 'bg-tint-active text-ink' : 'text-ink-mute hover:text-ink'
              }`}
            >
              <List size={14} />
            </button>
          </div>
          <IconButton title="刷新" onClick={reload}>
            <RefreshCw size={14} />
          </IconButton>
        </div>
      </PageToolbar>

      <div className="min-h-0 flex-1 overflow-y-auto">
        {loading && items.length === 0 ? (
          <Loading />
        ) : loadError ? (
          <ErrorState text={loadError} onRetry={reload} />
        ) : items.length === 0 ? (
          <Empty text="没有匹配的条目" icon={<Clapperboard size={18} />} />
        ) : grid ? (
          <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 2xl:grid-cols-7">
            {items.map((item) => {
              const topScore = scoreValue(item.scores);
              const isPicked = picked.has(item.id);
              return (
                <button
                  key={item.id}
                  onClick={() => (selectMode ? togglePick(item.id) : setSelected(item.id))}
                  className={`poster-card ${isPicked ? 'poster-card--picked' : ''}`}
                >
                  <div className="poster-fallback relative aspect-[3/4] w-full overflow-hidden">
                    <div className="flex h-full items-center justify-center text-ink-mute/65">
                      <Clapperboard size={30} />
                    </div>
                    {(item.thumb_url || item.poster_url || item.fanart.length > 0) && (
                      <img
                        src={coverUrl(item.id)}
                        alt=""
                        loading="lazy"
                        onError={(e) => {
                          e.currentTarget.style.display = 'none';
                        }}
                        className="absolute inset-0 h-full w-full object-cover transition-transform duration-300 group-hover:scale-[1.04]"
                      />
                    )}
                    <div className="absolute inset-x-0 bottom-0 h-20 poster-shade" />
                    <div className="absolute top-2 left-2 flex flex-wrap gap-1">
                      {item.region !== 'jp' && (
                        <Badge tone={regionTone(item.region)}>
                          {regionLabel[item.region] ?? item.region}
                        </Badge>
                      )}
                      <Badge tone={contentTypeTone(item.content_type)}>
                        {contentTypeLabel[item.content_type] ?? item.content_type}
                      </Badge>
                      {item.locked_fields.length > 0 && (
                        <Badge tone="amber">
                          <Lock size={9} /> {item.locked_fields.length}
                        </Badge>
                      )}
                    </div>
                    {topScore !== '' && !selectMode && (
                      <span className="absolute top-2 right-2 inline-flex items-center gap-1 rounded-md bg-black/50 px-1.5 py-0.5 text-[10px] font-medium text-amber-300 backdrop-blur-sm">
                        <Star size={9} className="fill-current" /> {topScore}
                      </span>
                    )}
                    {selectMode && (
                      <span
                        className={`poster-check absolute top-2 right-2 ${
                          isPicked ? 'poster-check--on' : ''
                        }`}
                      >
                        <Check size={12} />
                      </span>
                    )}
                    <div className="absolute bottom-2 left-2.5 flex items-center gap-2">
                      <span className="poster-number text-[12px] font-medium">
                        {item.number || item.title}
                      </span>
                      {item.release_date && (
                        <span className="text-[10px] text-white/75">{item.release_date}</span>
                      )}
                    </div>
                  </div>
                  <div className="p-2.5">
                    <div
                      className="line-clamp-2 min-h-[2.6em] text-[12px] leading-[1.3] text-ink-soft"
                      title={item.title}
                    >
                      {item.title || '未刮削'}
                    </div>
                    <div className="mt-1.5 truncate text-[10.5px] text-ink-mute">
                      {item.studio || '—'}
                    </div>
                  </div>
                </button>
              );
            })}
          </div>
        ) : (
          <div className="panel overflow-hidden">
            <table className="table-base">
              <thead>
                <tr>
                  {selectMode && <th className="w-10" />}
                  <th>番号</th>
                  <th>标题</th>
                  <th>类型</th>
                  <th>发行</th>
                  <th>制作商</th>
                  <th>更新</th>
                </tr>
              </thead>
              <tbody>
                {items.map((item) => (
                  <tr
                    key={item.id}
                    tabIndex={0}
                    aria-label={`查看 ${item.number || item.title} 详情`}
                    onClick={() => (selectMode ? togglePick(item.id) : setSelected(item.id))}
                    onKeyDown={(e) => {
                      if (e.key !== 'Enter' && e.key !== ' ') return;
                      e.preventDefault();
                      if (selectMode) togglePick(item.id);
                      else setSelected(item.id);
                    }}
                    className={`cursor-pointer ${picked.has(item.id) ? 'is-selected' : ''}`}
                  >
                    {selectMode && (
                      <td>
                        <input
                          type="checkbox"
                          checked={picked.has(item.id)}
                          onChange={() => togglePick(item.id)}
                          onClick={(e) => e.stopPropagation()}
                          aria-label={`选择 ${item.number}`}
                        />
                      </td>
                    )}
                    <td className="font-mono text-[12px] text-accent-ink">{item.number || '—'}</td>
                    <td className="max-w-md truncate text-ink-soft">{item.title || '—'}</td>
                    <td>
                      <div className="flex items-center gap-1">
                        {item.region !== 'jp' && (
                          <Badge tone={regionTone(item.region)}>
                            {regionLabel[item.region] ?? item.region}
                          </Badge>
                        )}
                        <Badge tone={contentTypeTone(item.content_type)}>
                          {contentTypeLabel[item.content_type] ?? item.content_type}
                        </Badge>
                      </div>
                    </td>
                    <td className="text-ink-mute">{item.release_date || '—'}</td>
                    <td className="text-ink-mute">{item.studio || '—'}</td>
                    <td className="text-ink-mute">{shortTime(item.updated_at)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>

      {selectMode && (
        <div className="panel flex shrink-0 flex-wrap items-center gap-2 px-3 py-2">
          <span className="text-[12px] text-ink-soft">
            已选 <span className="font-semibold text-ink tabular-nums">{picked.size}</span> 条
          </span>
          <Button size="sm" onClick={() => setPicked(new Set(items.map((item) => item.id)))}>
            全选本页
          </Button>
          <Button size="sm" disabled={picked.size === 0} onClick={() => setPicked(new Set())}>
            清空
          </Button>
          <div className="ml-auto flex flex-wrap items-center gap-1.5">
            <Button
              size="sm"
              disabled={picked.size === 0}
              onClick={() => void batchMetadata('favorite')}
            >
              <Heart size={12} /> 收藏
            </Button>
            <Button
              size="sm"
              disabled={picked.size === 0}
              onClick={() => void batchMetadata('unfavorite')}
            >
              取消收藏
            </Button>
            <Button size="sm" disabled={picked.size === 0} onClick={() => void batchScrape()}>
              <RefreshCw size={12} /> 重新刮削
            </Button>
            <Button
              size="sm"
              disabled={picked.size !== 2}
              title="选中恰好两条后合并"
              onClick={() => {
                setMergeTarget([...picked][0] ?? null);
                setMerging(true);
              }}
            >
              <GitMerge size={12} /> 合并
            </Button>
            <Button
              size="sm"
              variant="danger"
              disabled={picked.size === 0}
              onClick={() =>
                confirm.ask({
                  title: `删除 ${picked.size} 个条目？`,
                  description: '只删除条目与它们的标签、评论；磁盘上的视频文件不受影响。',
                  confirmLabel: '删除条目',
                  action: () => batchMetadata('delete'),
                })
              }
            >
              <Trash2 size={12} /> 删除
            </Button>
          </div>
        </div>
      )}

      <div className="flex shrink-0 items-center gap-3 text-[12px] text-ink-mute">
        <span>
          共 {total} 条 · 第 {page} / {pages} 页
        </span>
        <div className="ml-auto flex items-center gap-1.5">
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
          title={`${detail.item.number} · ${detail.item.title || '未刮削'}`}
          centered
          onClose={() => {
            setSelected(null);
            setDetail(null);
          }}
          footer={
            <>
              <Button variant="danger" onClick={deleteDetail}>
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
          <div className="flex gap-4 pb-5">
            <div className="poster-fallback relative aspect-[3/4] w-28 shrink-0 overflow-hidden rounded-xl border border-line/70 sm:w-36">
              <div className="flex h-full items-center justify-center text-ink-mute/65">
                <Clapperboard size={26} />
              </div>
              {(detail.item.poster_url ||
                detail.item.thumb_url ||
                detail.item.fanart.length > 0) && (
                <img
                  src={coverUrl(detail.item.id)}
                  alt=""
                  onError={(e) => {
                    e.currentTarget.style.display = 'none';
                  }}
                  className="absolute inset-0 h-full w-full object-cover"
                />
              )}
            </div>
            <div className="flex min-w-0 flex-1 flex-col">
              <div className="flex flex-wrap items-center gap-1.5">
                <button
                  type="button"
                  title="清除本机 WebP 封面缓存，下次打开时重新从来源读取"
                  onClick={() =>
                    void enqueue(
                      `/api/metadata/${detail.item.id}/cover/refresh`,
                      {},
                      '封面缓存已清除',
                    )
                  }
                  className="rounded-md border border-line px-1.5 py-0.5 text-[10.5px] text-ink-mute transition-colors hover:border-accent-ink/40 hover:text-accent-ink"
                >
                  刷新封面缓存
                </button>
                <Badge tone={regionTone(detail.item.region)}>
                  {regionLabel[detail.item.region] ?? detail.item.region}
                </Badge>
                <Badge tone={contentTypeTone(detail.item.content_type)}>
                  {contentTypeLabel[detail.item.content_type] ?? detail.item.content_type}
                </Badge>
                {detail.item.locked_fields.length > 0 && (
                  <Badge tone="amber">
                    <Lock size={9} /> 锁定 {detail.item.locked_fields.length} 项
                  </Badge>
                )}
                {score.map(([site, value]) => (
                  <Badge key={site} tone="amber">
                    {site} {String(value)}
                  </Badge>
                ))}
              </div>
              <h3 className="mt-3 text-[17px] leading-6 font-semibold text-ink">
                {detail.item.title || '未刮削'}
              </h3>
              <div className="mt-1 font-mono text-[12px] text-accent-ink">
                {detail.item.number || '无番号'}
              </div>
              <div className="mt-3 flex flex-wrap gap-x-4 gap-y-1 text-[12px] text-ink-mute">
                <span>发行 {detail.item.release_date || '—'}</span>
                <span>制作 {detail.item.studio || '—'}</span>
                <span>系列 {detail.item.series || '—'}</span>
              </div>
              <div className="mt-auto flex flex-wrap items-center gap-1.5 pt-4">
                {detail.item.tags.map((tag) => (
                  <button
                    key={tag}
                    className="group flex items-center gap-1 rounded-md border border-line px-2 py-0.5 text-[11px] text-ink-soft transition-colors hover:border-rose-500/40 hover:text-rose-ink"
                    onClick={() => removeTag(tag)}
                    title="点击移除标签"
                  >
                    {tag}
                    <span className="text-ink-mute group-hover:text-rose-ink">×</span>
                  </button>
                ))}
                <input
                  value={newTag}
                  onChange={(e) => setNewTag(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key !== 'Enter') return;
                    e.preventDefault();
                    addTag();
                  }}
                  list="metadata-tag-candidates"
                  placeholder="+ 标签（可搜索或新写）"
                  aria-label="新标签"
                  className="w-40 px-2 py-1 text-[11px]"
                />
                <datalist id="metadata-tag-candidates">
                  {tagCandidates.map((candidate) => (
                    <option key={candidate.id} value={candidate.label_zh}>
                      {candidate.count} 部
                    </option>
                  ))}
                </datalist>
                <button
                  onClick={() =>
                    enqueue(
                      '/api/metadata/batch',
                      { ids: [detail.item.id], action: isFavorite ? 'unfavorite' : 'favorite' },
                      '收藏状态已更新',
                    )
                  }
                  title={isFavorite ? '取消收藏' : '收藏'}
                  className={`ml-auto flex h-8 w-8 items-center justify-center rounded-lg border transition-colors ${
                    isFavorite
                      ? 'border-rose-500/40 bg-rose-500/10 text-rose-ink'
                      : 'border-line text-ink-mute hover:border-rose-500/40 hover:text-rose-ink'
                  }`}
                >
                  <Heart size={14} className={isFavorite ? 'fill-current' : ''} />
                </button>
              </div>
            </div>
          </div>

          <div className="panel-flat mb-4 p-4">
            <SectionTitle>字段与锁定</SectionTitle>
            <div className="grid grid-cols-1 gap-x-3 gap-y-3 sm:grid-cols-2">
              {editableFields.map((field) => (
                <div key={field} className="flex min-w-0 items-end gap-1.5">
                  <div className="min-w-0 flex-1">
                    <Field label={fieldLabels[field]} hint={field}>
                      {field === 'plot' ? (
                        <textarea
                          rows={2}
                          value={draft[field] ?? ''}
                          onChange={(e) =>
                            setDraft((prev) => ({ ...prev, [field]: e.target.value }))
                          }
                          className="w-full resize-none"
                        />
                      ) : (
                        <input
                          value={draft[field] ?? ''}
                          onChange={(e) =>
                            setDraft((prev) => ({ ...prev, [field]: e.target.value }))
                          }
                          className="w-full"
                        />
                      )}
                    </Field>
                  </div>
                  <IconButton
                    title={locks.includes(field) ? '解除锁定' : '锁定字段'}
                    active={locks.includes(field)}
                    onClick={() => void toggleLock(field)}
                  >
                    {locks.includes(field) ? <Lock size={13} /> : <LockOpen size={13} />}
                  </IconButton>
                </div>
              ))}
            </div>
          </div>

          <div className="panel-flat mb-4 overflow-hidden">
            <div className="border-b border-line px-4 py-3">
              <SectionTitle right={<Badge>点「采用」锁定字段</Badge>}>来源对比</SectionTitle>
              <p className="mt-1 text-[11px] text-ink-mute">
                采用后该字段会锁定，后续刮削不再覆盖；解锁后重新按全局字段优先级取值。
              </p>
            </div>
            <div className="overflow-x-auto">
              <table className="table-base text-[12px]">
                <thead>
                  <tr>
                    <th>字段</th>
                    <th>采用来源</th>
                    {Object.keys(detail.item.raw ?? {}).map((site) => (
                      <th key={site}>{site}</th>
                    ))}
                  </tr>
                </thead>
                <tbody>
                  {editableFields
                    .filter((field) =>
                      Object.values(detail.item.raw ?? {}).some((row) => row[field] !== undefined),
                    )
                    .map((field) => (
                      <tr key={field}>
                        <td className="text-ink-soft">{fieldLabels[field]}</td>
                        <td className="text-accent-ink">
                          {detail.item.field_sources?.[field] === 'manual'
                            ? '手工编辑'
                            : (detail.item.field_sources?.[field] ?? '-')}
                        </td>
                        {Object.keys(detail.item.raw ?? {}).map((site) => {
                          const value = detail.item.raw?.[site]?.[field];
                          const adopted = detail.item.field_sources?.[field] === site;
                          const text =
                            value === undefined || value === null
                              ? '-'
                              : Array.isArray(value)
                                ? value.join(', ')
                                : String(value);
                          return (
                            <td key={site} className="max-w-48">
                              <div className="flex items-center gap-2">
                                <span
                                  className={`min-w-0 flex-1 truncate ${
                                    adopted ? 'text-accent-ink' : 'text-ink-mute'
                                  }`}
                                  title={text}
                                >
                                  {text}
                                </span>
                                {text !== '-' && (
                                  <button
                                    type="button"
                                    onClick={() => void adoptSource(field, site)}
                                    className={`shrink-0 rounded-md border px-1.5 py-0.5 text-[10.5px] transition-colors ${
                                      adopted
                                        ? 'border-accent-ink/40 bg-accent-ink/10 text-accent-ink'
                                        : 'border-line text-ink-mute hover:border-accent-ink/40 hover:text-accent-ink'
                                    }`}
                                    title={`采用 ${site} 的${fieldLabels[field] ?? field}并锁定该字段`}
                                  >
                                    {adopted ? '已采用' : '采用'}
                                  </button>
                                )}
                              </div>
                            </td>
                          );
                        })}
                      </tr>
                    ))}
                </tbody>
              </table>
            </div>
            {Object.keys(detail.item.raw ?? {}).length === 0 && (
              <div className="px-4 py-6 text-center text-[12px] text-ink-mute">暂无来源快照</div>
            )}
          </div>

          <div className="panel-flat mb-4">
            <div className="border-b border-line px-4 py-3">
              <SectionTitle>关联文件</SectionTitle>
            </div>
            {detail.files.length === 0 ? (
              <div className="px-4 py-6 text-center text-[12px] text-ink-mute">没有挂载文件</div>
            ) : (
              detail.files.map((file) => (
                <div
                  key={file.id}
                  className="flex items-center gap-2.5 border-b border-line/60 px-4 py-2.5 text-[11.5px] last:border-0"
                >
                  <span
                    className="min-w-0 flex-1 truncate font-mono text-ink-mute"
                    title={file.path}
                  >
                    {file.path}
                  </span>
                  <Badge>{file.definition || '-'}</Badge>
                  <span className="w-16 text-right text-ink-mute">{sizeText(file.size)}</span>
                  <IconButton
                    title="整理落盘"
                    onClick={() =>
                      enqueue('/api/organize', { media_file_id: file.id }, '整理任务已入队')
                    }
                  >
                    <Scissors size={13} />
                  </IconButton>
                </div>
              ))
            )}
          </div>

          <div className="panel-flat p-4">
            <SectionTitle>评论</SectionTitle>
            <div className="mb-3 flex flex-col gap-2">
              {detail.comments.map((item) => (
                <div
                  key={item.id}
                  className="rounded-xl border border-line/70 bg-tint px-3 py-2.5 text-[12px] text-ink-soft"
                >
                  <div className="whitespace-pre-wrap leading-5">{item.body}</div>
                  <div className="mt-1.5 flex items-center gap-2 text-[10.5px] text-ink-mute">
                    <span>{shortTime(item.created_at)}</span>
                    {item.updated_at !== item.created_at && <span>已编辑</span>}
                    <button
                      className="ml-auto transition-colors hover:text-rose-ink"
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
              {detail.comments.length === 0 && (
                <div className="py-2 text-center text-[11px] text-ink-mute">还没有评论</div>
              )}
            </div>
            <div className="flex gap-1.5">
              <input
                value={comment}
                aria-label="评论内容"
                onChange={(e) => setComment(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === 'Enter' && !e.nativeEvent.isComposing) {
                    e.currentTarget.blur();
                    void (async () => {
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
                    })();
                  }
                }}
                placeholder="添加评论（Markdown）"
                className="min-w-0 flex-1"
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
          </div>
        </Drawer>
      )}

      {merging && (
        <Modal
          title="合并两条目"
          onClose={() => setMerging(false)}
          footer={
            <>
              <Button onClick={() => setMerging(false)}>取消</Button>
              <Button variant="primary" onClick={() => void mergeItems()}>
                确认合并
              </Button>
            </>
          }
        >
          <p className="mb-3 text-[11.5px] leading-5 text-ink-mute">
            选择保留的目标条目；来源的关系、标签与时间线会迁到目标，来源条目删除。此操作不可撤销。
          </p>
          <div className="flex flex-col gap-2">
            {[...picked].map((id) => {
              const item = items.find((entry) => entry.id === id);
              if (!item) return null;
              return (
                <label
                  key={id}
                  className={`choice flex items-center gap-2 ${mergeTarget === id ? 'choice--active' : ''}`}
                >
                  <input
                    type="radio"
                    name="merge-target"
                    checked={mergeTarget === id}
                    onChange={() => setMergeTarget(id)}
                  />
                  <span className="min-w-0 flex-1">
                    <span className="block truncate text-[12px] text-ink">
                      {item.number} · {item.title || '未刮削'}
                    </span>
                    <span className="block text-[10.5px] text-ink-mute">#{item.id}</span>
                  </span>
                </label>
              );
            })}
          </div>
          <label className="mt-3 flex items-center gap-2 text-[11.5px] text-ink-soft">
            <input
              type="checkbox"
              checked={mergeRescrape}
              onChange={(e) => setMergeRescrape(e.target.checked)}
            />
            合并后重新刮削目标（补齐来源缺失的站点）
          </label>
        </Modal>
      )}
      {confirm.element}
      {importing && (
        <BatchImportModal notify={notify} onClose={() => setImporting(false)} onDone={reload} />
      )}
    </div>
  );
}
