<script lang="ts">
  import { SvelteSet } from 'svelte/reactivity';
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
  } from '@lucide/svelte';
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
  import BatchImportModal from '../components/BatchImport.svelte';
  import Badge, { type Tone } from '../components/ui/Badge.svelte';
  import Button from '../components/ui/Button.svelte';
  import Drawer from '../components/ui/Drawer.svelte';
  import Empty from '../components/ui/Empty.svelte';
  import Field from '../components/ui/Field.svelte';
  import Modal from '../components/ui/Modal.svelte';
  import IconButton from '../components/ui/IconButton.svelte';
  import PageToolbar from '../components/ui/PageToolbar.svelte';
  import SearchField from '../components/ui/SearchField.svelte';
  import SectionTitle from '../components/ui/SectionTitle.svelte';
  import Loading from '../components/ui/Loading.svelte';
  import ErrorState from '../components/ui/ErrorState.svelte';
  import { askConfirm } from '../confirm.svelte.ts';
  import { setParams, urlParams } from '../urlState.svelte.ts';

  let { notify }: { notify: (text: string) => void } = $props();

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

  const params = $derived(urlParams());
  const search = $derived(params.get('q') ?? '');
  const number = $derived(params.get('number') ?? '');
  const contentType = $derived(params.get('type') ?? '');
  const region = $derived(params.get('region') ?? '');
  const actor = $derived(params.get('actor') ?? '');
  const tag = $derived(params.get('tag') ?? '');
  const tagId = $derived(params.get('tag_id') ?? '');
  const studio = $derived(params.get('studio') ?? '');
  const publisher = $derived(params.get('publisher') ?? '');
  const series = $derived(params.get('series') ?? '');
  const director = $derived(params.get('director') ?? '');
  const favorite = $derived(params.get('favorite') ?? '');
  const sort = $derived(params.get('sort') || 'updated_at');
  const order = $derived(params.get('order') || 'desc');
  const offset = $derived(Math.max(0, Number(params.get('offset')) || 0));
  const grid = $derived(params.get('view') !== 'list');
  const selectedId = $derived(params.get('id'));
  const selected = $derived(selectedId ? Number(selectedId) || null : null);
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

  let items = $state<Metadata[]>([]);
  let total = $state(0);
  let refresh = $state(0);
  let detail = $state<Detail | null>(null);
  let draft = $state<Record<string, string>>({});
  let locks = $state<string[]>([]);
  let comment = $state('');
  let newTag = $state('');
  let tagCandidates = $state<Tag[]>([]);
  let selectMode = $state(false);
  let picked = $state<Set<number>>(new Set());
  let importing = $state(false);
  let merging = $state(false);
  let mergeTarget = $state<number | null>(null);
  let mergeRescrape = $state(false);
  const limit = 24;
  let loading = $state(true);
  let loadError = $state('');

  const page = $derived(Math.floor(offset / limit) + 1);
  const pages = $derived(Math.max(1, Math.ceil(total / limit)));
  const isFavorite = $derived(detail?.favorite ?? false);
  const score = $derived(detail ? Object.entries(detail.item.scores ?? {}) : []);

  const listUrl = $derived(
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
  );

  const gridRows = $derived(
    items.map((item) => ({
      item,
      topScore: scoreValue(item.scores),
      isPicked: picked.has(item.id),
    })),
  );

  const mergeCandidates = $derived(
    [...picked]
      .map((id) => ({ id, item: items.find((entry) => entry.id === id) }))
      .filter((entry): entry is { id: number; item: Metadata } => entry.item !== undefined),
  );

  function closeDetail(): void {
    setSelected(null);
    detail = null;
  }

  $effect(() => {
    // 同步读 listUrl / refresh 以订阅筛选变化；真正请求防抖 160ms。
    const url = listUrl;
    void refresh;
    let cancelled = false;
    const timer = setTimeout(() => {
      api<Page<Metadata>>(url)
        .then((res) => {
          if (cancelled) return;
          items = res.items;
          total = res.total;
          loadError = '';
          loading = false;
        })
        .catch((err: Error) => {
          if (cancelled) return;
          // 错误进常驻错误态（带重试），不再只弹几秒就消失的 toast。
          loadError = err.message;
          loading = false;
        });
    }, 160);
    return () => {
      // 依赖变化/卸载时废弃在途响应，慢请求不会覆盖新数据（竞态防护）。
      cancelled = true;
      clearTimeout(timer);
    };
  });

  $effect(() => {
    if (selected === null) {
      return;
    }
    void refresh;
    const id = selected;
    let cancelled = false;
    api<Detail>(`/api/metadata/${id}`)
      .then((res) => {
        if (cancelled) return;
        detail = res;
        draft = Object.fromEntries(editableFields.map((f) => [f, fieldValue(res.item, f)]));
        locks = [...res.item.locked_fields];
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
  });

  const reload = () => {
    loading = true;
    refresh += 1;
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
  $effect(() => {
    if (!selected) return;
    const keyword = newTag.trim();
    let cancelled = false;
    const timer = setTimeout(() => {
      api<Page<Tag>>(`/api/tags${query({ status: 'active', q: keyword, limit: 12 })}`)
        .then((res) => {
          if (!cancelled) tagCandidates = res.items ?? [];
        })
        .catch(() => {
          if (!cancelled) tagCandidates = [];
        });
    }, 220);
    return () => {
      cancelled = true;
      clearTimeout(timer);
    };
  });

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
    newTag = '';
    if (detail.item.tags.some((t) => t.toLowerCase() === value.toLowerCase())) return;
    void saveTags([...detail.item.tags, value]);
  };

  const removeTag = (name: string) => {
    if (!detail) return;
    void saveTags(detail.item.tags.filter((t) => t !== name));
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

  // 来源对比单元格：值 / 是否已采用（等价原 JSX map 里的局部计算）。
  function sourceCell(field: string, site: string): { text: string; adopted: boolean } {
    const value = detail?.item.raw?.[site]?.[field];
    const adopted = detail?.item.field_sources?.[field] === site;
    const text =
      value === undefined || value === null
        ? '-'
        : Array.isArray(value)
          ? value.join(', ')
          : String(value);
    return { text, adopted };
  }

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
    locks = next;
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

  const togglePick = (id: number) => {
    const next = new SvelteSet(picked);
    if (next.has(id)) next.delete(id);
    else next.add(id);
    picked = next;
  };

  const exitSelect = () => {
    selectMode = false;
    picked = new Set();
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
        `${verb} ${res.changed} 条${res.missing.length > 0 ? `，${res.missing.length} 条已不存在` : ''}`,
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
      merging = false;
      mergeTarget = null;
      mergeRescrape = false;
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
        `已入队 ${res.task_ids.length} 个刮削任务${res.missing.length > 0 ? `，${res.missing.length} 条已不存在` : ''}`,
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
    askConfirm({
      title: `删除条目 ${target.number}？`,
      description: '只删除条目及其标签、评论；磁盘上的视频文件与已落盘的 NFO 不受影响。',
      confirmLabel: '删除条目',
      action: async () => {
        try {
          await api('/api/metadata/batch', {
            method: 'POST',
            body: JSON.stringify({ ids: [target.id], action: 'delete' }),
          });
          detail = null;
          setSelected(null);
          reload();
          notify('已删除条目');
        } catch (err) {
          notify((err as Error).message);
        }
      },
    });
  };

  const removeBatchDelete = () => {
    askConfirm({
      title: `删除 ${picked.size} 个条目？`,
      description: '只删除条目与它们的标签、评论；磁盘上的视频文件不受影响。',
      confirmLabel: '删除条目',
      action: () => batchMetadata('delete'),
    });
  };

  async function postComment(): Promise<void> {
    if (!detail) return;
    if (!comment.trim()) return;
    try {
      await api(`/api/metadata/${detail.item.id}/comments`, {
        method: 'POST',
        body: JSON.stringify({ body: comment }),
      });
      comment = '';
      reload();
    } catch (err) {
      notify((err as Error).message);
    }
  }

  async function deleteComment(id: number): Promise<void> {
    try {
      await api(`/api/comments/${id}`, { method: 'DELETE' });
      reload();
    } catch (err) {
      notify((err as Error).message);
    }
  }

  function rescrape(): void {
    const current = detail;
    if (!current) return;
    void enqueue(
      '/api/scrape',
      { number: current.item.number, use_cache: false },
      '已入队重新刮削',
    );
  }

  function refreshCover(): void {
    const current = detail;
    if (!current) return;
    void enqueue(`/api/metadata/${current.item.id}/cover/refresh`, {}, '封面缓存已清除');
  }

  function toggleFavorite(): void {
    const current = detail;
    if (!current) return;
    void enqueue(
      '/api/metadata/batch',
      { ids: [current.item.id], action: isFavorite ? 'unfavorite' : 'favorite' },
      '收藏状态已更新',
    );
  }
</script>

{#snippet emptyIcon()}
  <Clapperboard size={18} />
{/snippet}

{#snippet adoptBadge()}
  <Badge>点「采用」锁定字段</Badge>
{/snippet}

{#snippet mergeFooter()}
  <Button onclick={() => (merging = false)}>取消</Button>
  <Button variant="primary" onclick={() => void mergeItems()}>确认合并</Button>
{/snippet}

{#snippet drawerFooter()}
  <Button variant="danger" onclick={deleteDetail}>
    <Trash2 size={13} /> 删除
  </Button>
  <Button onclick={rescrape}>
    <RefreshCw size={13} /> 重新刮削
  </Button>
  <Button variant="primary" onclick={save}>
    <Save size={13} /> 保存修改
  </Button>
{/snippet}

<div class="flex h-full min-h-0 flex-col gap-4">
  <PageToolbar>
    <SearchField
      value={search}
      onchange={(value) => {
        setSearch(value);
        setOffset(0);
      }}
      placeholder="搜索番号 / 标题 / 演员"
      class="min-w-[180px] flex-1 md:max-w-xs"
    />
    <input
      value={number}
      oninput={(e) => {
        setNumber(e.currentTarget.value);
        setOffset(0);
      }}
      placeholder="精确番号"
      aria-label="精确番号"
      class="w-full sm:w-28"
    />
    <input
      value={actor}
      oninput={(e) => {
        setActor(e.currentTarget.value);
        setOffset(0);
      }}
      placeholder="演员"
      aria-label="演员"
      class="w-full sm:w-24"
    />
    <input
      value={tag}
      oninput={(e) => {
        setTag(e.currentTarget.value);
        setOffset(0);
      }}
      placeholder="标签"
      aria-label="标签"
      class="w-full sm:w-24"
    />
    <select
      value={region}
      aria-label="产地"
      onchange={(e) => {
        setRegion(e.currentTarget.value);
        setOffset(0);
      }}
      class="w-full sm:w-24"
    >
      <option value="">全部产地</option>
      <option value="jp">日本</option>
      <option value="cn">国产</option>
      <option value="western">欧美</option>
    </select>
    <select
      value={contentType}
      aria-label="内容类型"
      onchange={(e) => {
        setContentType(e.currentTarget.value);
        setOffset(0);
      }}
      class="w-full sm:w-28"
    >
      <option value="">全部类型</option>
      <option value="censored">有码</option>
      <option value="uncensored">无码</option>
      <option value="unknown">未知</option>
    </select>
    <select
      value={favorite}
      aria-label="收藏状态"
      onchange={(e) => {
        setFavorite(e.currentTarget.value);
        setOffset(0);
      }}
      class="w-full sm:w-28"
    >
      <option value="">全部收藏</option>
      <option value="true">已收藏</option>
      <option value="false">未收藏</option>
    </select>

    <div class="ml-auto flex items-center gap-1.5">
      <Button size="sm" onclick={() => (importing = true)} title="批量导入番号">
        <ListPlus size={12} /> 导入
      </Button>
      <Button
        size="sm"
        variant={selectMode ? 'primary' : 'secondary'}
        onclick={() => (selectMode ? exitSelect() : (selectMode = true))}
        title="多选后可批量收藏、重刮、删除"
      >
        <Check size={12} />
        {selectMode ? '退出多选' : '多选'}
      </Button>
      <select
        value={sort}
        aria-label="排序字段"
        onchange={(e) => setSort(e.currentTarget.value)}
        class="w-full sm:w-28"
      >
        <option value="updated_at">更新时间</option>
        <option value="release_date">发行日期</option>
        <option value="number">番号</option>
        <option value="title">标题</option>
        <option value="score">评分</option>
      </select>
      <IconButton title="切换排序方向" onclick={() => setOrder(order === 'desc' ? 'asc' : 'desc')}>
        {#if order === 'desc'}<ArrowDown size={14} />{:else}<ArrowUp size={14} />{/if}
      </IconButton>
      <div class="flex items-center rounded-[10px] border border-line bg-tint p-0.5">
        <button
          onclick={() => setGrid(true)}
          title="海报视图"
          class="rounded-lg p-1.5 transition-colors {grid
            ? 'bg-tint-active text-ink'
            : 'text-ink-mute hover:text-ink'}"
        >
          <LayoutGrid size={14} />
        </button>
        <button
          onclick={() => setGrid(false)}
          title="列表视图"
          class="rounded-lg p-1.5 transition-colors {!grid
            ? 'bg-tint-active text-ink'
            : 'text-ink-mute hover:text-ink'}"
        >
          <List size={14} />
        </button>
      </div>
      <IconButton title="刷新" onclick={reload}>
        <RefreshCw size={14} />
      </IconButton>
    </div>
  </PageToolbar>

  <div class="min-h-0 flex-1 overflow-y-auto">
    {#if loading && items.length === 0}
      <Loading />
    {:else if loadError}
      <ErrorState text={loadError} onRetry={reload} />
    {:else if items.length === 0}
      <Empty text="没有匹配的条目" icon={emptyIcon} />
    {:else if grid}
      <div
        class="grid grid-cols-2 gap-3 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 2xl:grid-cols-7"
      >
        {#each gridRows as { item, topScore, isPicked } (item.id)}
          <button
            onclick={() => (selectMode ? togglePick(item.id) : setSelected(item.id))}
            class="poster-card {isPicked ? 'poster-card--picked' : ''}"
          >
            <div class="poster-fallback relative aspect-[3/4] w-full overflow-hidden">
              <div class="flex h-full items-center justify-center text-ink-mute/65">
                <Clapperboard size={30} />
              </div>
              {#if item.thumb_url || item.poster_url || item.fanart.length > 0}
                <img
                  src={coverUrl(item.id)}
                  alt=""
                  loading="lazy"
                  onerror={(e) => {
                    e.currentTarget.style.display = 'none';
                  }}
                  class="absolute inset-0 h-full w-full object-cover transition-transform duration-300 group-hover:scale-[1.04]"
                />
              {/if}
              <div class="poster-shade absolute inset-x-0 bottom-0 h-20"></div>
              <div class="absolute top-2 left-2 flex flex-wrap gap-1">
                {#if item.region !== 'jp'}
                  <Badge tone={regionTone(item.region)}>
                    {regionLabel[item.region] ?? item.region}
                  </Badge>
                {/if}
                <Badge tone={contentTypeTone(item.content_type)}>
                  {contentTypeLabel[item.content_type] ?? item.content_type}
                </Badge>
                {#if item.locked_fields.length > 0}
                  <Badge tone="amber">
                    <Lock size={9} />
                    {item.locked_fields.length}
                  </Badge>
                {/if}
              </div>
              {#if topScore !== '' && !selectMode}
                <span
                  class="absolute top-2 right-2 inline-flex items-center gap-1 rounded-md bg-black/50 px-1.5 py-0.5 text-[10px] font-medium text-amber-300 backdrop-blur-sm"
                >
                  <Star size={9} class="fill-current" />
                  {topScore}
                </span>
              {/if}
              {#if selectMode}
                <span
                  class="poster-check absolute top-2 right-2 {isPicked ? 'poster-check--on' : ''}"
                >
                  <Check size={12} />
                </span>
              {/if}
              <div class="absolute bottom-2 left-2.5 flex items-center gap-2">
                <span class="poster-number text-[12px] font-medium">
                  {item.number || item.title}
                </span>
                {#if item.release_date}
                  <span class="text-[10px] text-white/75">{item.release_date}</span>
                {/if}
              </div>
            </div>
            <div class="p-2.5">
              <div
                class="line-clamp-2 min-h-[2.6em] text-[12px] leading-[1.3] text-ink-soft"
                title={item.title}
              >
                {item.title || '未刮削'}
              </div>
              <div class="mt-1.5 truncate text-[10.5px] text-ink-mute">
                {item.studio || '—'}
              </div>
            </div>
          </button>
        {/each}
      </div>
    {:else}
      <div class="panel overflow-hidden">
        <table class="table-base">
          <thead>
            <tr>
              {#if selectMode}<th class="w-10"></th>{/if}
              <th>番号</th>
              <th>标题</th>
              <th>类型</th>
              <th>发行</th>
              <th>制作商</th>
              <th>更新</th>
            </tr>
          </thead>
          <tbody>
            {#each items as item (item.id)}
              <tr
                tabindex={0}
                aria-label={`查看 ${item.number || item.title} 详情`}
                onclick={() => (selectMode ? togglePick(item.id) : setSelected(item.id))}
                onkeydown={(e) => {
                  if (e.key !== 'Enter' && e.key !== ' ') return;
                  e.preventDefault();
                  if (selectMode) togglePick(item.id);
                  else setSelected(item.id);
                }}
                class="cursor-pointer {picked.has(item.id) ? 'is-selected' : ''}"
              >
                {#if selectMode}
                  <td>
                    <input
                      type="checkbox"
                      checked={picked.has(item.id)}
                      onchange={() => togglePick(item.id)}
                      onclick={(e) => e.stopPropagation()}
                      aria-label={`选择 ${item.number}`}
                    />
                  </td>
                {/if}
                <td class="font-mono text-[12px] text-accent-ink">{item.number || '—'}</td>
                <td class="max-w-md truncate text-ink-soft">{item.title || '—'}</td>
                <td>
                  <div class="flex items-center gap-1">
                    {#if item.region !== 'jp'}
                      <Badge tone={regionTone(item.region)}>
                        {regionLabel[item.region] ?? item.region}
                      </Badge>
                    {/if}
                    <Badge tone={contentTypeTone(item.content_type)}>
                      {contentTypeLabel[item.content_type] ?? item.content_type}
                    </Badge>
                  </div>
                </td>
                <td class="text-ink-mute">{item.release_date || '—'}</td>
                <td class="text-ink-mute">{item.studio || '—'}</td>
                <td class="text-ink-mute">{shortTime(item.updated_at)}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/if}
  </div>

  {#if selectMode}
    <div class="panel flex shrink-0 flex-wrap items-center gap-2 px-3 py-2">
      <span class="text-[12px] text-ink-soft">
        已选 <span class="font-semibold text-ink tabular-nums">{picked.size}</span> 条
      </span>
      <Button size="sm" onclick={() => (picked = new Set(items.map((item) => item.id)))}>
        全选本页
      </Button>
      <Button size="sm" disabled={picked.size === 0} onclick={() => (picked = new Set())}>
        清空
      </Button>
      <div class="ml-auto flex flex-wrap items-center gap-1.5">
        <Button
          size="sm"
          disabled={picked.size === 0}
          onclick={() => void batchMetadata('favorite')}
        >
          <Heart size={12} /> 收藏
        </Button>
        <Button
          size="sm"
          disabled={picked.size === 0}
          onclick={() => void batchMetadata('unfavorite')}
        >
          取消收藏
        </Button>
        <Button size="sm" disabled={picked.size === 0} onclick={() => void batchScrape()}>
          <RefreshCw size={12} /> 重新刮削
        </Button>
        <Button
          size="sm"
          disabled={picked.size !== 2}
          title="选中恰好两条后合并"
          onclick={() => {
            mergeTarget = [...picked][0] ?? null;
            merging = true;
          }}
        >
          <GitMerge size={12} /> 合并
        </Button>
        <Button size="sm" variant="danger" disabled={picked.size === 0} onclick={removeBatchDelete}>
          <Trash2 size={12} /> 删除
        </Button>
      </div>
    </div>
  {/if}

  <div class="flex shrink-0 items-center gap-3 text-[12px] text-ink-mute">
    <span>
      共 {total} 条 · 第 {page} / {pages} 页
    </span>
    <div class="ml-auto flex items-center gap-1.5">
      <Button
        size="sm"
        disabled={offset === 0}
        onclick={() => setOffset(Math.max(0, offset - limit))}
      >
        上一页
      </Button>
      <Button
        size="sm"
        disabled={offset + limit >= total}
        onclick={() => setOffset(offset + limit)}
      >
        下一页
      </Button>
    </div>
  </div>

  {#if detail}
    <Drawer
      title={`${detail.item.number} · ${detail.item.title || '未刮削'}`}
      centered
      onClose={closeDetail}
      footer={drawerFooter}
    >
      <div class="flex gap-4 pb-5">
        <div
          class="poster-fallback relative aspect-[3/4] w-28 shrink-0 overflow-hidden rounded-xl border border-line/70 sm:w-36"
        >
          <div class="flex h-full items-center justify-center text-ink-mute/65">
            <Clapperboard size={26} />
          </div>
          {#if detail.item.poster_url || detail.item.thumb_url || detail.item.fanart.length > 0}
            <img
              src={coverUrl(detail.item.id)}
              alt=""
              onerror={(e) => {
                e.currentTarget.style.display = 'none';
              }}
              class="absolute inset-0 h-full w-full object-cover"
            />
          {/if}
        </div>
        <div class="flex min-w-0 flex-1 flex-col">
          <div class="flex flex-wrap items-center gap-1.5">
            <button
              type="button"
              title="清除本机 WebP 封面缓存，下次打开时重新从来源读取"
              onclick={refreshCover}
              class="rounded-md border border-line px-1.5 py-0.5 text-[10.5px] text-ink-mute transition-colors hover:border-accent-ink/40 hover:text-accent-ink"
            >
              刷新封面缓存
            </button>
            <Badge tone={regionTone(detail.item.region)}>
              {regionLabel[detail.item.region] ?? detail.item.region}
            </Badge>
            <Badge tone={contentTypeTone(detail.item.content_type)}>
              {contentTypeLabel[detail.item.content_type] ?? detail.item.content_type}
            </Badge>
            {#if detail.item.locked_fields.length > 0}
              <Badge tone="amber">
                <Lock size={9} /> 锁定 {detail.item.locked_fields.length} 项
              </Badge>
            {/if}
            {#each score as [site, value] (site)}
              <Badge tone="amber">
                {site}
                {String(value)}
              </Badge>
            {/each}
          </div>
          <h3 class="mt-3 text-[17px] leading-6 font-semibold text-ink">
            {detail.item.title || '未刮削'}
          </h3>
          <div class="mt-1 font-mono text-[12px] text-accent-ink">
            {detail.item.number || '无番号'}
          </div>
          <div class="mt-3 flex flex-wrap gap-x-4 gap-y-1 text-[12px] text-ink-mute">
            <span>发行 {detail.item.release_date || '—'}</span>
            <span>制作 {detail.item.studio || '—'}</span>
            <span>系列 {detail.item.series || '—'}</span>
          </div>
          <div class="mt-auto flex flex-wrap items-center gap-1.5 pt-4">
            {#each detail.item.tags as tagItem (tagItem)}
              <button
                class="group flex items-center gap-1 rounded-md border border-line px-2 py-0.5 text-[11px] text-ink-soft transition-colors hover:border-rose-500/40 hover:text-rose-ink"
                onclick={() => removeTag(tagItem)}
                title="点击移除标签"
              >
                {tagItem}
                <span class="text-ink-mute group-hover:text-rose-ink">×</span>
              </button>
            {/each}
            <input
              bind:value={newTag}
              onkeydown={(e) => {
                if (e.key !== 'Enter') return;
                e.preventDefault();
                addTag();
              }}
              list="metadata-tag-candidates"
              placeholder="+ 标签（可搜索或新写）"
              aria-label="新标签"
              class="w-40 px-2 py-1 text-[11px]"
            />
            <datalist id="metadata-tag-candidates">
              {#each tagCandidates as candidate (candidate.id)}
                <option value={candidate.label_zh}>
                  {candidate.count} 部
                </option>
              {/each}
            </datalist>
            <button
              onclick={toggleFavorite}
              title={isFavorite ? '取消收藏' : '收藏'}
              class="ml-auto flex h-8 w-8 items-center justify-center rounded-lg border transition-colors {isFavorite
                ? 'border-rose-500/40 bg-rose-500/10 text-rose-ink'
                : 'border-line text-ink-mute hover:border-rose-500/40 hover:text-rose-ink'}"
            >
              <Heart size={14} class={isFavorite ? 'fill-current' : ''} />
            </button>
          </div>
        </div>
      </div>

      <div class="panel-flat mb-4 p-4">
        <SectionTitle>字段与锁定</SectionTitle>
        <div class="grid grid-cols-1 gap-x-3 gap-y-3 sm:grid-cols-2">
          {#each editableFields as field (field)}
            <div class="flex min-w-0 items-end gap-1.5">
              <div class="min-w-0 flex-1">
                <Field label={fieldLabels[field]} hint={field}>
                  {#if field === 'plot'}
                    <textarea
                      rows={2}
                      value={draft[field] ?? ''}
                      oninput={(e) => (draft = { ...draft, [field]: e.currentTarget.value })}
                      class="w-full resize-none"></textarea>
                  {:else}
                    <input
                      value={draft[field] ?? ''}
                      oninput={(e) => (draft = { ...draft, [field]: e.currentTarget.value })}
                      class="w-full"
                    />
                  {/if}
                </Field>
              </div>
              <IconButton
                title={locks.includes(field) ? '解除锁定' : '锁定字段'}
                active={locks.includes(field)}
                onclick={() => void toggleLock(field)}
              >
                {#if locks.includes(field)}<Lock size={13} />{:else}<LockOpen size={13} />{/if}
              </IconButton>
            </div>
          {/each}
        </div>
      </div>

      <div class="panel-flat mb-4 overflow-hidden">
        <div class="border-b border-line px-4 py-3">
          <SectionTitle right={adoptBadge}>来源对比</SectionTitle>
          <p class="mt-1 text-[11px] text-ink-mute">
            采用后该字段会锁定，后续刮削不再覆盖；解锁后重新按全局字段优先级取值。
          </p>
        </div>
        <div class="overflow-x-auto">
          <table class="table-base text-[12px]">
            <thead>
              <tr>
                <th>字段</th>
                <th>采用来源</th>
                {#each Object.keys(detail.item.raw ?? {}) as site (site)}
                  <th>{site}</th>
                {/each}
              </tr>
            </thead>
            <tbody>
              {#each editableFields.filter( (field) => Object.values(detail?.item.raw ?? {}).some((row) => row[field] !== undefined) ) as field (field)}
                <tr>
                  <td class="text-ink-soft">{fieldLabels[field]}</td>
                  <td class="text-accent-ink">
                    {detail.item.field_sources?.[field] === 'manual'
                      ? '手工编辑'
                      : (detail.item.field_sources?.[field] ?? '-')}
                  </td>
                  {#each Object.keys(detail.item.raw ?? {}) as site (site)}
                    <td class="max-w-48">
                      <div class="flex items-center gap-2">
                        <span
                          class="min-w-0 flex-1 truncate {sourceCell(field, site).adopted
                            ? 'text-accent-ink'
                            : 'text-ink-mute'}"
                          title={sourceCell(field, site).text}
                        >
                          {sourceCell(field, site).text}
                        </span>
                        {#if sourceCell(field, site).text !== '-'}
                          <button
                            type="button"
                            onclick={() => void adoptSource(field, site)}
                            class="shrink-0 rounded-md border px-1.5 py-0.5 text-[10.5px] transition-colors {sourceCell(
                              field,
                              site,
                            ).adopted
                              ? 'border-accent-ink/40 bg-accent-ink/10 text-accent-ink'
                              : 'border-line text-ink-mute hover:border-accent-ink/40 hover:text-accent-ink'}"
                            title={`采用 ${site} 的${fieldLabels[field] ?? field}并锁定该字段`}
                          >
                            {sourceCell(field, site).adopted ? '已采用' : '采用'}
                          </button>
                        {/if}
                      </div>
                    </td>
                  {/each}
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
        {#if Object.keys(detail.item.raw ?? {}).length === 0}
          <div class="px-4 py-6 text-center text-[12px] text-ink-mute">暂无来源快照</div>
        {/if}
      </div>

      <div class="panel-flat mb-4">
        <div class="border-b border-line px-4 py-3">
          <SectionTitle>关联文件</SectionTitle>
        </div>
        {#if detail.files.length === 0}
          <div class="px-4 py-6 text-center text-[12px] text-ink-mute">没有挂载文件</div>
        {:else}
          {#each detail.files as file (file.id)}
            <div
              class="flex items-center gap-2.5 border-b border-line/60 px-4 py-2.5 text-[11.5px] last:border-0"
            >
              <span class="min-w-0 flex-1 truncate font-mono text-ink-mute" title={file.path}>
                {file.path}
              </span>
              <Badge>{file.definition || '-'}</Badge>
              <span class="w-16 text-right text-ink-mute">{sizeText(file.size)}</span>
              <IconButton
                title="整理落盘"
                onclick={() =>
                  void enqueue('/api/organize', { media_file_id: file.id }, '整理任务已入队')}
              >
                <Scissors size={13} />
              </IconButton>
            </div>
          {/each}
        {/if}
      </div>

      <div class="panel-flat p-4">
        <SectionTitle>评论</SectionTitle>
        <div class="mb-3 flex flex-col gap-2">
          {#each detail.comments as item (item.id)}
            <div
              class="rounded-xl border border-line/70 bg-tint px-3 py-2.5 text-[12px] text-ink-soft"
            >
              <div class="leading-5 whitespace-pre-wrap">{item.body}</div>
              <div class="mt-1.5 flex items-center gap-2 text-[10.5px] text-ink-mute">
                <span>{shortTime(item.created_at)}</span>
                {#if item.updated_at !== item.created_at}<span>已编辑</span>{/if}
                <button
                  class="ml-auto transition-colors hover:text-rose-ink"
                  onclick={() => void deleteComment(item.id)}
                >
                  删除
                </button>
              </div>
            </div>
          {/each}
          {#if detail.comments.length === 0}
            <div class="py-2 text-center text-[11px] text-ink-mute">还没有评论</div>
          {/if}
        </div>
        <div class="flex gap-1.5">
          <input
            bind:value={comment}
            aria-label="评论内容"
            onkeydown={(e) => {
              if (e.key === 'Enter' && !e.isComposing) {
                e.currentTarget.blur();
                void postComment();
              }
            }}
            placeholder="添加评论（Markdown）"
            class="min-w-0 flex-1"
          />
          <Button onclick={() => void postComment()}>发送</Button>
        </div>
      </div>
    </Drawer>
  {/if}

  {#if merging}
    <Modal title="合并两条目" onClose={() => (merging = false)} footer={mergeFooter}>
      <p class="mb-3 text-[11.5px] leading-5 text-ink-mute">
        选择保留的目标条目；来源的关系、标签与时间线会迁到目标，来源条目删除。此操作不可撤销。
      </p>
      <div class="flex flex-col gap-2">
        {#each mergeCandidates as entry (entry.id)}
          <label
            class="choice flex items-center gap-2 {mergeTarget === entry.id
              ? 'choice--active'
              : ''}"
          >
            <input
              type="radio"
              name="merge-target"
              checked={mergeTarget === entry.id}
              onchange={() => (mergeTarget = entry.id)}
            />
            <span class="min-w-0 flex-1">
              <span class="block truncate text-[12px] text-ink">
                {entry.item.number} · {entry.item.title || '未刮削'}
              </span>
              <span class="block text-[10.5px] text-ink-mute">#{entry.item.id}</span>
            </span>
          </label>
        {/each}
      </div>
      <label class="mt-3 flex items-center gap-2 text-[11.5px] text-ink-soft">
        <input type="checkbox" bind:checked={mergeRescrape} />
        合并后重新刮削目标（补齐来源缺失的站点）
      </label>
    </Modal>
  {/if}

  {#if importing}
    <BatchImportModal {notify} onClose={() => (importing = false)} onDone={reload} />
  {/if}
</div>
