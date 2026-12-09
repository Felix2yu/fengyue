import { useEffect, useState } from 'react';
import {
  Check,
  GitMerge,
  LayoutGrid,
  List,
  Pencil,
  Plus,
  RefreshCw,
  Save,
  Scissors,
  Trash2,
  UserRound,
} from 'lucide-react';
import { api, imageUrl, query, type Actor, type Metadata, type Page } from '../api';
import {
  Badge,
  Button,
  Drawer,
  Empty,
  Field,
  IconButton,
  Modal,
  PageToolbar,
  SearchField,
  SectionTitle,
  Loading,
  ErrorState,
} from '../components/ui';
import { useConfirm } from '../confirm';
import { useUrlParams } from '../urlState';

interface ActorDetail {
  item: Actor;
  works: Metadata[];
  work_total: number;
}

const editableFields = ['name', 'poster_url', 'birth_date', 'gender', 'bio'];

export default function ActorsPage({ notify }: { notify: (text: string) => void }) {
  const [params, setParams] = useUrlParams();
  const search = params.get('q') ?? '';
  const tag = params.get('tag') ?? '';
  const sort = params.get('sort') || 'name';
  const order = params.get('order') || 'asc';
  const offset = Math.max(0, Number(params.get('offset')) || 0);
  const selectedId = params.get('id');
  const selected = selectedId ? Number(selectedId) || null : null;
  const setParam = (patch: Record<string, string | number | undefined>) =>
    setParams({ ...patch, offset: undefined });
  const setOffset = (value: number) => setParams({ offset: value || undefined });

  const [items, setItems] = useState<Actor[]>([]);
  const [total, setTotal] = useState(0);
  const [detail, setDetail] = useState<ActorDetail | null>(null);
  const [draft, setDraft] = useState<Record<string, string>>({});
  const [newTag, setNewTag] = useState('');
  const [newAlias, setNewAlias] = useState('');
  const [grid, setGrid] = useState(true);
  const [picked, setPicked] = useState<Set<number>>(new Set());
  const [selectMode, setSelectMode] = useState(false);
  const [creating, setCreating] = useState(false);
  const [merging, setMerging] = useState(false);
  const [mergeTarget, setMergeTarget] = useState<number | null>(null);
  const [newName, setNewName] = useState('');
  const [refresh, setRefresh] = useState(0);
  const confirm = useConfirm();
  const limit = 24;
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState('');

  const reload = () => {
    setLoading(true);
    setRefresh((v) => v + 1);
  };

  useEffect(() => {
    let cancelled = false;
    const timer = setTimeout(() => {
      api<Page<Actor>>(`/api/actors${query({ search, tag, sort_by: sort, order, offset, limit })}`)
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
    }, 160);
    return () => {
      cancelled = true;
      clearTimeout(timer);
    };
  }, [search, tag, sort, order, offset, refresh, notify]);

  useEffect(() => {
    if (selected === null) return;
    api<ActorDetail>(`/api/actors/${selected}?work_limit=12`)
      .then((res) => {
        setDetail(res);
        setDraft({
          name: res.item.name,
          poster_url: res.item.poster_url,
          birth_date: res.item.birth_date,
          gender: res.item.gender,
          bio: res.item.bio,
        });
      })
      .catch((err: Error) => notify(err.message));
  }, [selected, refresh, notify]);

  const togglePick = (id: number) =>
    setPicked((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });

  const scrape = async (ids: number[]) => {
    if (ids.length === 0) return;
    try {
      if (ids.length === 1) {
        await api(`/api/actors/${ids[0]}/scrape`, { method: 'POST', body: '{}' });
      } else {
        await api('/api/actors/batch/scrape', {
          method: 'POST',
          body: JSON.stringify({ ids }),
        });
      }
      notify(`已入队 ${ids.length} 个演员刮削任务`);
      setPicked(new Set());
      reload();
    } catch (err) {
      notify((err as Error).message);
    }
  };

  const mergeActors = async () => {
    const chosen = [...picked];
    if (chosen.length !== 2 || mergeTarget === null) return;
    const source = chosen.find((id) => id !== mergeTarget);
    if (source === undefined) return;
    try {
      await api('/api/actors/merge', {
        method: 'POST',
        body: JSON.stringify({ target_id: mergeTarget, source_id: source }),
      });
      notify('演员已合并，来源艺名已并入别名');
      setMerging(false);
      setMergeTarget(null);
      setPicked(new Set());
      setSelectMode(false);
      reload();
    } catch (err) {
      notify((err as Error).message);
    }
  };

  const saveDetail = async () => {
    if (!detail) return;
    try {
      await api(`/api/actors/${detail.item.id}`, {
        method: 'PATCH',
        body: JSON.stringify(draft),
      });
      notify('演员资料已保存');
      reload();
    } catch (err) {
      notify((err as Error).message);
    }
  };

  const setAliasAction = async (alias: string, action: 'attach' | 'detach') => {
    if (!detail) return;
    try {
      await api(`/api/actors/${detail.item.id}/aliases`, {
        method: 'POST',
        body: JSON.stringify({ alias, action }),
      });
      setNewAlias('');
      reload();
    } catch (err) {
      notify((err as Error).message);
    }
  };

  const setTagAction = async (name: string, action: 'attach' | 'detach') => {
    if (!detail) return;
    try {
      await api(`/api/actors/${detail.item.id}/tags`, {
        method: 'POST',
        body: JSON.stringify({ tag: name, action }),
      });
      setNewTag('');
      reload();
    } catch (err) {
      notify((err as Error).message);
    }
  };

  const deleteActor = () => {
    if (!detail) return;
    confirm.ask({
      title: `删除演员「${detail.item.name}」？`,
      description: '只移除演员条目与作品关联；影片元数据里的演员名字段不受影响，重新刮削会重建。',
      confirmLabel: '删除演员',
      action: async () => {
        try {
          await api(`/api/actors/${detail.item.id}`, { method: 'DELETE' });
          setDetail(null);
          setParams({ id: undefined });
          reload();
          notify('已删除演员');
        } catch (err) {
          notify((err as Error).message);
        }
      },
    });
  };

  const createActor = async () => {
    if (!newName.trim()) return;
    try {
      await api('/api/actors', {
        method: 'POST',
        body: JSON.stringify({ name: newName.trim() }),
      });
      setCreating(false);
      setNewName('');
      reload();
      notify('演员已建档');
    } catch (err) {
      notify((err as Error).message);
    }
  };

  const pages = Math.max(1, Math.ceil(total / limit));
  const page = Math.floor(offset / limit) + 1;

  return (
    <div className="flex h-full min-h-0 flex-col gap-4">
      <PageToolbar>
        <SearchField
          value={search}
          onChange={(value) => setParam({ q: value })}
          placeholder="搜索演员或别名"
          className="min-w-[180px] flex-1 md:max-w-xs"
        />
        <input
          value={tag}
          aria-label="用户标签"
          onChange={(e) => setParam({ tag: e.target.value })}
          placeholder="用户标签"
          className="w-full sm:w-28"
        />
        <select
          value={`${sort}:${order}`}
          aria-label="排序方式"
          onChange={(e) => {
            const [nextSort, nextOrder] = e.target.value.split(':');
            setParams({ sort: nextSort, order: nextOrder });
          }}
          className="w-full sm:w-32"
        >
          <option value="name:asc">姓名 A-Z</option>
          <option value="work_count:desc">作品最多</option>
          <option value="updated_at:desc">最近更新</option>
          <option value="created_at:desc">最近建档</option>
        </select>
        <span className="text-[12px] text-ink-mute">
          共 <span className="text-ink-soft">{total}</span> 位
        </span>
        <div className="ml-auto flex flex-wrap items-center gap-1.5">
          <Button size="sm" onClick={() => setCreating(true)}>
            <Plus size={12} /> 建档
          </Button>
          <Button size="sm" disabled={picked.size === 0} onClick={() => void scrape([...picked])}>
            <RefreshCw size={12} /> 批量刮削
          </Button>
          <Button
            size="sm"
            disabled={picked.size !== 2}
            title="选中两位艺人后合并为同一人"
            onClick={() => {
              setMergeTarget([...picked][0] ?? null);
              setMerging(true);
            }}
          >
            <GitMerge size={12} /> 合并
          </Button>
          <IconButton title={grid ? '列表视图' : '头像墙'} onClick={() => setGrid(!grid)}>
            {grid ? <List size={14} /> : <LayoutGrid size={14} />}
          </IconButton>
        </div>
      </PageToolbar>

      <div className="panel min-h-0 flex-1 overflow-y-auto p-4">
        {loading && items.length === 0 ? (
          <Loading />
        ) : loadError ? (
          <ErrorState text={loadError} onRetry={reload} />
        ) : items.length === 0 ? (
          <Empty text="还没有演员；扫描影片后会自动登记" icon={<UserRound size={20} />} />
        ) : grid ? (
          <div className="grid grid-cols-2 gap-3 sm:grid-cols-4 md:grid-cols-6 lg:grid-cols-8">
            {items.map((actor) => (
              <button
                key={actor.id}
                onClick={() => (selectMode ? togglePick(actor.id) : setParams({ id: actor.id }))}
                className="group text-left"
              >
                <div className="poster-fallback relative aspect-square w-full overflow-hidden rounded-xl">
                  <div className="flex h-full items-center justify-center text-ink-mute/60">
                    <UserRound size={28} />
                  </div>
                  {actor.poster_url && (
                    <img
                      src={imageUrl(actor.poster_url)}
                      alt=""
                      loading="lazy"
                      className="absolute inset-0 h-full w-full object-cover transition-transform duration-300 group-hover:scale-[1.04]"
                    />
                  )}
                  {selectMode && (
                    <span
                      className={`poster-check absolute top-2 right-2 ${
                        picked.has(actor.id) ? 'poster-check--on' : ''
                      }`}
                    >
                      <Check size={12} />
                    </span>
                  )}
                  <span className="absolute right-1.5 bottom-1.5 rounded-md bg-black/55 px-1.5 py-0.5 text-[10px] text-white/85">
                    {actor.work_count}
                  </span>
                </div>
                <div className="mt-1.5 truncate text-[12px] text-ink" title={actor.name}>
                  {actor.name}
                </div>
              </button>
            ))}
          </div>
        ) : (
          <div className="overflow-hidden rounded-xl border border-line">
            <table className="table-base">
              <thead>
                <tr>
                  <th>演员</th>
                  <th>别名</th>
                  <th>作品</th>
                  <th>标签</th>
                  <th>更新</th>
                  <th />
                </tr>
              </thead>
              <tbody>
                {items.map((actor) => (
                  <tr
                    key={actor.id}
                    tabIndex={0}
                    aria-label={`查看演员 ${actor.name} 详情`}
                    className="cursor-pointer"
                    onClick={() => setParams({ id: actor.id })}
                    onKeyDown={(e) => {
                      if (e.key !== 'Enter' && e.key !== ' ') return;
                      e.preventDefault();
                      setParams({ id: actor.id });
                    }}
                  >
                    <td className="text-[12px] text-ink">{actor.name}</td>
                    <td className="max-w-xs truncate text-[11px] text-ink-mute">
                      {actor.aliases.join(' / ') || '—'}
                    </td>
                    <td className="text-[12px] text-ink-soft tabular-nums">{actor.work_count}</td>
                    <td>
                      <div className="flex flex-wrap gap-1">
                        {actor.user_tags.map((t) => (
                          <Badge key={t.id}>{t.name}</Badge>
                        ))}
                      </div>
                    </td>
                    <td className="text-[11px] text-ink-mute">{actor.updated_at.slice(0, 10)}</td>
                    <td onClick={(e) => e.stopPropagation()}>
                      <IconButton title="刮削" onClick={() => void scrape([actor.id])}>
                        <Scissors size={13} />
                      </IconButton>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>

      <div className="flex shrink-0 items-center gap-3 text-[12px] text-ink-mute">
        <span>
          第 {page} / {pages} 页
        </span>
        <Button
          size="sm"
          className="ml-4"
          onClick={() => {
            setSelectMode(!selectMode);
            setPicked(new Set());
          }}
        >
          {selectMode ? '退出多选' : '多选'}
        </Button>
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

      {detail && selected === detail.item.id && (
        <Drawer
          title={`演员 · ${detail.item.name}`}
          onClose={() => {
            setDetail(null);
            setParams({ id: undefined });
          }}
        >
          <div className="mb-4 flex gap-4">
            <div className="poster-fallback h-32 w-32 shrink-0 overflow-hidden rounded-xl">
              <div className="flex h-full items-center justify-center text-ink-mute/60">
                <UserRound size={30} />
              </div>
              {detail.item.poster_url && (
                <img
                  src={imageUrl(detail.item.poster_url)}
                  alt=""
                  className="absolute inset-0 h-full w-full object-cover"
                />
              )}
            </div>
            <div className="min-w-0 flex-1">
              <div className="text-[17px] font-semibold text-ink">{detail.item.name}</div>
              <div className="mt-1 text-[11px] text-ink-mute">
                {detail.item.work_count} 部作品 · {detail.item.gender || '性别未知'} ·{' '}
                {detail.item.birth_date || '生日未知'}
              </div>
              <div className="mt-2 flex flex-wrap items-center gap-1.5">
                <span className="text-[10.5px] text-ink-mute">别名</span>
                {detail.item.aliases.map((alias) => (
                  <button
                    key={alias}
                    onClick={() => void setAliasAction(alias, 'detach')}
                    title="点击移除别名"
                  >
                    <Badge tone="amber">{alias} ×</Badge>
                  </button>
                ))}
                <input
                  value={newAlias}
                  onChange={(e) => setNewAlias(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter' && newAlias.trim())
                      void setAliasAction(newAlias.trim(), 'attach');
                  }}
                  placeholder="+ 别名"
                  aria-label="新别名"
                  className="w-20"
                />
              </div>
              <div className="mt-3 flex flex-wrap gap-1.5">
                {detail.item.user_tags.map((t) => (
                  <button
                    key={t.id}
                    onClick={() => void setTagAction(t.name, 'detach')}
                    title="点击移除"
                  >
                    <Badge tone="blue">{t.name} ×</Badge>
                  </button>
                ))}
                <input
                  value={newTag}
                  onChange={(e) => setNewTag(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter' && newTag.trim())
                      void setTagAction(newTag.trim(), 'attach');
                  }}
                  placeholder="+ 新标签"
                  aria-label="新标签"
                  className="w-24"
                />
              </div>
            </div>
          </div>

          <div className="mb-4 flex gap-2">
            <Button onClick={() => void saveDetail()}>
              <Save size={13} /> 保存资料
            </Button>
            <Button onClick={() => void scrape([detail.item.id])}>
              <Scissors size={13} /> 刮削
            </Button>
            <Button variant="danger" onClick={deleteActor}>
              <Trash2 size={13} /> 删除
            </Button>
          </div>

          <div className="mb-4 grid grid-cols-1 gap-3 sm:grid-cols-2">
            {editableFields.map((field) => (
              <Field
                key={field}
                label={
                  field === 'poster_url'
                    ? '海报地址'
                    : field === 'bio'
                      ? '简介'
                      : field === 'birth_date'
                        ? '生日'
                        : field === 'gender'
                          ? '性别'
                          : '姓名'
                }
              >
                {field === 'bio' ? (
                  <textarea
                    rows={4}
                    value={draft[field] ?? ''}
                    onChange={(e) => setDraft({ ...draft, [field]: e.target.value })}
                    className="w-full resize-none"
                  />
                ) : (
                  <input
                    value={draft[field] ?? ''}
                    onChange={(e) => setDraft({ ...draft, [field]: e.target.value })}
                    className="w-full"
                  />
                )}
              </Field>
            ))}
          </div>

          <SectionTitle right={<Badge>{detail.work_total} 部</Badge>}>出演作品</SectionTitle>
          <div className="mt-2 grid grid-cols-3 gap-2 sm:grid-cols-5">
            {detail.works.map((work) => (
              <button
                key={work.id}
                onClick={() => window.open(`/metadata?id=${work.id}`, '_blank')}
                className="group text-left"
              >
                <div className="poster-fallback relative aspect-[3/4] overflow-hidden rounded-lg">
                  <div className="flex h-full items-center justify-center text-[10px] text-ink-mute">
                    {work.number}
                  </div>
                  {(work.thumb_url || work.poster_url) && (
                    <img
                      src={imageUrl(work.thumb_url || work.poster_url)}
                      alt=""
                      loading="lazy"
                      className="absolute inset-0 h-full w-full object-cover"
                    />
                  )}
                </div>
                <div className="mt-1 truncate text-[10.5px] text-ink-soft" title={work.title}>
                  {work.number}
                </div>
              </button>
            ))}
          </div>
        </Drawer>
      )}

      {creating && (
        <Modal
          title="演员建档"
          onClose={() => setCreating(false)}
          footer={
            <>
              <Button onClick={() => setCreating(false)}>取消</Button>
              <Button
                variant="primary"
                onClick={() => void createActor()}
                disabled={!newName.trim()}
              >
                <Pencil size={13} /> 建档
              </Button>
            </>
          }
        >
          <Field label="姓名" hint="扫描影片时同名演员会自动关联">
            <input
              value={newName}
              onChange={(e) => setNewName(e.target.value)}
              placeholder="演员姓名"
              className="w-full"
            />
          </Field>
        </Modal>
      )}
      {merging && (
        <Modal
          title="合并演员"
          onClose={() => setMerging(false)}
          footer={
            <>
              <Button onClick={() => setMerging(false)}>取消</Button>
              <Button variant="primary" onClick={() => void mergeActors()}>
                确认合并
              </Button>
            </>
          }
        >
          <p className="mb-3 text-[11.5px] leading-5 text-ink-mute">
            选择保留的主名；来源的作品关联、用户标签与资料会迁到目标，来源艺名会并入别名。
            以后刮削遇到来源艺名会自动归到目标演员。此操作不可撤销。
          </p>
          <div className="flex flex-col gap-2">
            {[...picked].map((id) => {
              const actor = items.find((entry) => entry.id === id);
              if (!actor) return null;
              return (
                <label
                  key={id}
                  className={`choice flex items-center gap-2 ${
                    mergeTarget === id ? 'choice--active' : ''
                  }`}
                >
                  <input
                    type="radio"
                    name="actor-merge-target"
                    checked={mergeTarget === id}
                    onChange={() => setMergeTarget(id)}
                  />
                  <span className="min-w-0 flex-1">
                    <span className="block truncate text-[12px] text-ink">
                      {actor.name} · {actor.work_count} 部作品
                    </span>
                    <span className="block truncate text-[10.5px] text-ink-mute">
                      {actor.aliases.join(' / ') || '无别名'}
                    </span>
                  </span>
                </label>
              );
            })}
          </div>
        </Modal>
      )}
      {confirm.element}
    </div>
  );
}
