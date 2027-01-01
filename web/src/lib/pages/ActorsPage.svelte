<script lang="ts">
  import { SvelteSet } from 'svelte/reactivity';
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
  } from '@lucide/svelte';
  import { api, imageUrl, query, type Actor, type Metadata, type Page } from '../api';
  import Badge from '../components/ui/Badge.svelte';
  import Button from '../components/ui/Button.svelte';
  import Drawer from '../components/ui/Drawer.svelte';
  import Empty from '../components/ui/Empty.svelte';
  import Field from '../components/ui/Field.svelte';
  import IconButton from '../components/ui/IconButton.svelte';
  import Modal from '../components/ui/Modal.svelte';
  import PageToolbar from '../components/ui/PageToolbar.svelte';
  import SearchField from '../components/ui/SearchField.svelte';
  import SectionTitle from '../components/ui/SectionTitle.svelte';
  import Loading from '../components/ui/Loading.svelte';
  import ErrorState from '../components/ui/ErrorState.svelte';
  import { askConfirm } from '../confirm.svelte.ts';
  import { setParams, urlParams } from '../urlState.svelte.ts';

  let { notify }: { notify: (text: string) => void } = $props();

  interface ActorDetail {
    item: Actor;
    works: Metadata[];
    work_total: number;
  }

  const editableFields = ['name', 'poster_url', 'birth_date', 'gender', 'bio'];

  const params = $derived(urlParams());
  const search = $derived(params.get('q') ?? '');
  const tag = $derived(params.get('tag') ?? '');
  const sort = $derived(params.get('sort') || 'name');
  const order = $derived(params.get('order') || 'asc');
  const offset = $derived(Math.max(0, Number(params.get('offset')) || 0));
  const selectedId = $derived(params.get('id'));
  const selected = $derived(selectedId ? Number(selectedId) || null : null);
  const setParam = (patch: Record<string, string | number | undefined>) =>
    setParams({ ...patch, offset: undefined });
  const setOffset = (value: number) => setParams({ offset: value || undefined });

  let items = $state<Actor[]>([]);
  let total = $state(0);
  let detail = $state<ActorDetail | null>(null);
  let draft = $state<Record<string, string>>({});
  let newTag = $state('');
  let newAlias = $state('');
  let grid = $state(true);
  let picked = $state<Set<number>>(new Set());
  let selectMode = $state(false);
  let creating = $state(false);
  let merging = $state(false);
  let mergeTarget = $state<number | null>(null);
  let newName = $state('');
  let refresh = $state(0);
  const limit = 24;
  let loading = $state(true);
  let loadError = $state('');

  const pages = $derived(Math.max(1, Math.ceil(total / limit)));
  const page = $derived(Math.floor(offset / limit) + 1);

  const listUrl = $derived(
    `/api/actors${query({ search, tag, sort_by: sort, order, offset, limit })}`,
  );

  const mergeCandidates = $derived(
    [...picked]
      .map((id) => ({ id, actor: items.find((entry) => entry.id === id) }))
      .filter((entry): entry is { id: number; actor: Actor } => entry.actor !== undefined),
  );

  const reload = () => {
    loading = true;
    refresh += 1;
  };

  $effect(() => {
    // 同步读 listUrl / refresh 以订阅筛选变化；真正请求防抖 160ms。
    const url = listUrl;
    void refresh;
    let cancelled = false;
    const timer = setTimeout(() => {
      api<Page<Actor>>(url)
        .then((res) => {
          if (cancelled) return;
          items = res.items;
          total = res.total;
          loadError = '';
          loading = false;
        })
        .catch((err: Error) => {
          if (cancelled) return;
          loadError = err.message;
          loading = false;
        });
    }, 160);
    return () => {
      cancelled = true;
      clearTimeout(timer);
    };
  });

  $effect(() => {
    if (selected === null) return;
    void refresh;
    const id = selected;
    api<ActorDetail>(`/api/actors/${id}?work_limit=12`)
      .then((res) => {
        detail = res;
        draft = {
          name: res.item.name,
          poster_url: res.item.poster_url,
          birth_date: res.item.birth_date,
          gender: res.item.gender,
          bio: res.item.bio,
        };
      })
      .catch((err: Error) => notify(err.message));
  });

  function togglePick(id: number): void {
    const next = new SvelteSet(picked);
    if (next.has(id)) next.delete(id);
    else next.add(id);
    picked = next;
  }

  async function scrape(ids: number[]): Promise<void> {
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
      picked = new Set();
      reload();
    } catch (err) {
      notify((err as Error).message);
    }
  }

  async function mergeActors(): Promise<void> {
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
      merging = false;
      mergeTarget = null;
      picked = new Set();
      selectMode = false;
      reload();
    } catch (err) {
      notify((err as Error).message);
    }
  }

  async function saveDetail(): Promise<void> {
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
  }

  async function setAliasAction(alias: string, action: 'attach' | 'detach'): Promise<void> {
    if (!detail) return;
    try {
      await api(`/api/actors/${detail.item.id}/aliases`, {
        method: 'POST',
        body: JSON.stringify({ alias, action }),
      });
      newAlias = '';
      reload();
    } catch (err) {
      notify((err as Error).message);
    }
  }

  async function setTagAction(name: string, action: 'attach' | 'detach'): Promise<void> {
    if (!detail) return;
    try {
      await api(`/api/actors/${detail.item.id}/tags`, {
        method: 'POST',
        body: JSON.stringify({ tag: name, action }),
      });
      newTag = '';
      reload();
    } catch (err) {
      notify((err as Error).message);
    }
  }

  function deleteActor(): void {
    if (!detail) return;
    askConfirm({
      title: `删除演员「${detail.item.name}」？`,
      description: '只移除演员条目与作品关联；影片元数据里的演员名字段不受影响，重新刮削会重建。',
      confirmLabel: '删除演员',
      action: async () => {
        try {
          await api(`/api/actors/${detail?.item.id}`, { method: 'DELETE' });
          detail = null;
          setParams({ id: undefined });
          reload();
          notify('已删除演员');
        } catch (err) {
          notify((err as Error).message);
        }
      },
    });
  }

  async function createActor(): Promise<void> {
    if (!newName.trim()) return;
    try {
      await api('/api/actors', {
        method: 'POST',
        body: JSON.stringify({ name: newName.trim() }),
      });
      creating = false;
      newName = '';
      reload();
      notify('演员已建档');
    } catch (err) {
      notify((err as Error).message);
    }
  }
</script>

{#snippet emptyIcon()}
  <UserRound size={20} />
{/snippet}

{#snippet worksBadge()}
  <Badge>{detail?.work_total ?? 0} 部</Badge>
{/snippet}

{#snippet createFooter()}
  <Button onclick={() => (creating = false)}>取消</Button>
  <Button variant="primary" onclick={() => void createActor()} disabled={!newName.trim()}>
    <Pencil size={13} /> 建档
  </Button>
{/snippet}

{#snippet mergeFooter()}
  <Button onclick={() => (merging = false)}>取消</Button>
  <Button variant="primary" onclick={() => void mergeActors()}>确认合并</Button>
{/snippet}

<div class="flex h-full min-h-0 flex-col gap-4">
  <PageToolbar>
    <SearchField
      value={search}
      onchange={(value) => setParam({ q: value })}
      placeholder="搜索演员或别名"
      class="min-w-[180px] flex-1 md:max-w-xs"
    />
    <input
      value={tag}
      aria-label="用户标签"
      oninput={(e) => setParam({ tag: e.currentTarget.value })}
      placeholder="用户标签"
      class="w-full sm:w-28"
    />
    <select
      value={`${sort}:${order}`}
      aria-label="排序方式"
      onchange={(e) => {
        const [nextSort, nextOrder] = e.currentTarget.value.split(':');
        setParams({ sort: nextSort, order: nextOrder });
      }}
      class="w-full sm:w-32"
    >
      <option value="name:asc">姓名 A-Z</option>
      <option value="work_count:desc">作品最多</option>
      <option value="updated_at:desc">最近更新</option>
      <option value="created_at:desc">最近建档</option>
    </select>
    <span class="text-[12px] text-ink-mute">
      共 <span class="text-ink-soft">{total}</span> 位
    </span>
    <div class="ml-auto flex flex-wrap items-center gap-1.5">
      <Button size="sm" onclick={() => (creating = true)}>
        <Plus size={12} /> 建档
      </Button>
      <Button size="sm" disabled={picked.size === 0} onclick={() => void scrape([...picked])}>
        <RefreshCw size={12} /> 批量刮削
      </Button>
      <Button
        size="sm"
        disabled={picked.size !== 2}
        title="选中两位艺人后合并为同一人"
        onclick={() => {
          mergeTarget = [...picked][0] ?? null;
          merging = true;
        }}
      >
        <GitMerge size={12} /> 合并
      </Button>
      <IconButton title={grid ? '列表视图' : '头像墙'} onclick={() => (grid = !grid)}>
        {#if grid}<List size={14} />{:else}<LayoutGrid size={14} />{/if}
      </IconButton>
    </div>
  </PageToolbar>

  <div class="panel min-h-0 flex-1 overflow-y-auto p-4">
    {#if loading && items.length === 0}
      <Loading />
    {:else if loadError}
      <ErrorState text={loadError} onRetry={reload} />
    {:else if items.length === 0}
      <Empty text="还没有演员；扫描影片后会自动登记" icon={emptyIcon} />
    {:else if grid}
      <div class="grid grid-cols-2 gap-3 sm:grid-cols-4 md:grid-cols-6 lg:grid-cols-8">
        {#each items as actor (actor.id)}
          <button
            onclick={() => (selectMode ? togglePick(actor.id) : setParams({ id: actor.id }))}
            class="group text-left"
          >
            <div class="poster-fallback relative aspect-square w-full overflow-hidden rounded-xl">
              <div class="flex h-full items-center justify-center text-ink-mute/60">
                <UserRound size={28} />
              </div>
              {#if actor.poster_url}
                <img
                  src={imageUrl(actor.poster_url)}
                  alt=""
                  loading="lazy"
                  class="absolute inset-0 h-full w-full object-cover transition-transform duration-300 group-hover:scale-[1.04]"
                />
              {/if}
              {#if selectMode}
                <span
                  class="poster-check absolute top-2 right-2 {picked.has(actor.id)
                    ? 'poster-check--on'
                    : ''}"
                >
                  <Check size={12} />
                </span>
              {/if}
              <span
                class="absolute right-1.5 bottom-1.5 rounded-md bg-black/55 px-1.5 py-0.5 text-[10px] text-white/85"
              >
                {actor.work_count}
              </span>
            </div>
            <div class="mt-1.5 truncate text-[12px] text-ink" title={actor.name}>
              {actor.name}
            </div>
          </button>
        {/each}
      </div>
    {:else}
      <div class="overflow-hidden rounded-xl border border-line">
        <table class="table-base">
          <thead>
            <tr>
              <th>演员</th>
              <th>别名</th>
              <th>作品</th>
              <th>标签</th>
              <th>更新</th>
              <th></th>
            </tr>
          </thead>
          <tbody>
            {#each items as actor (actor.id)}
              <tr
                tabindex={0}
                aria-label={`查看演员 ${actor.name} 详情`}
                class="cursor-pointer"
                onclick={() => setParams({ id: actor.id })}
                onkeydown={(e) => {
                  if (e.key !== 'Enter' && e.key !== ' ') return;
                  e.preventDefault();
                  setParams({ id: actor.id });
                }}
              >
                <td class="text-[12px] text-ink">{actor.name}</td>
                <td class="max-w-xs truncate text-[11px] text-ink-mute">
                  {actor.aliases.join(' / ') || '—'}
                </td>
                <td class="text-[12px] text-ink-soft tabular-nums">{actor.work_count}</td>
                <td>
                  <div class="flex flex-wrap gap-1">
                    {#each actor.user_tags as t (t.id)}
                      <Badge>{t.name}</Badge>
                    {/each}
                  </div>
                </td>
                <td class="text-[11px] text-ink-mute">{actor.updated_at.slice(0, 10)}</td>
                <td onclick={(e) => e.stopPropagation()}>
                  <IconButton title="刮削" onclick={() => void scrape([actor.id])}>
                    <Scissors size={13} />
                  </IconButton>
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/if}
  </div>

  <div class="flex shrink-0 items-center gap-3 text-[12px] text-ink-mute">
    <span>
      第 {page} / {pages} 页
    </span>
    <Button
      size="sm"
      class="ml-4"
      onclick={() => {
        selectMode = !selectMode;
        picked = new Set();
      }}
    >
      {selectMode ? '退出多选' : '多选'}
    </Button>
    <div class="ml-auto flex gap-1.5">
      <Button size="sm" disabled={offset === 0} onclick={() => setOffset(offset - limit)}>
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

  {#if detail && selected === detail.item.id}
    <Drawer
      title={`演员 · ${detail.item.name}`}
      onClose={() => {
        detail = null;
        setParams({ id: undefined });
      }}
    >
      <div class="mb-4 flex gap-4">
        <div class="poster-fallback h-32 w-32 shrink-0 overflow-hidden rounded-xl">
          <div class="flex h-full items-center justify-center text-ink-mute/60">
            <UserRound size={30} />
          </div>
          {#if detail.item.poster_url}
            <img
              src={imageUrl(detail.item.poster_url)}
              alt=""
              class="absolute inset-0 h-full w-full object-cover"
            />
          {/if}
        </div>
        <div class="min-w-0 flex-1">
          <div class="text-[17px] font-semibold text-ink">{detail.item.name}</div>
          <div class="mt-1 text-[11px] text-ink-mute">
            {detail.item.work_count} 部作品 · {detail.item.gender || '性别未知'} · {detail.item
              .birth_date || '生日未知'}
          </div>
          <div class="mt-2 flex flex-wrap items-center gap-1.5">
            <span class="text-[10.5px] text-ink-mute">别名</span>
            {#each detail.item.aliases as alias (alias)}
              <button onclick={() => void setAliasAction(alias, 'detach')} title="点击移除别名">
                <Badge tone="amber">{alias} ×</Badge>
              </button>
            {/each}
            <input
              bind:value={newAlias}
              onkeydown={(e) => {
                if (e.key === 'Enter' && newAlias.trim())
                  void setAliasAction(newAlias.trim(), 'attach');
              }}
              placeholder="+ 别名"
              aria-label="新别名"
              class="w-20"
            />
          </div>
          <div class="mt-3 flex flex-wrap gap-1.5">
            {#each detail.item.user_tags as t (t.id)}
              <button onclick={() => void setTagAction(t.name, 'detach')} title="点击移除">
                <Badge tone="blue">{t.name} ×</Badge>
              </button>
            {/each}
            <input
              bind:value={newTag}
              onkeydown={(e) => {
                if (e.key === 'Enter' && newTag.trim()) void setTagAction(newTag.trim(), 'attach');
              }}
              placeholder="+ 新标签"
              aria-label="新标签"
              class="w-24"
            />
          </div>
        </div>
      </div>

      <div class="mb-4 flex gap-2">
        <Button onclick={() => void saveDetail()}>
          <Save size={13} /> 保存资料
        </Button>
        <Button
          onclick={() => {
            const current = detail;
            if (current) void scrape([current.item.id]);
          }}
        >
          <Scissors size={13} /> 刮削
        </Button>
        <Button variant="danger" onclick={deleteActor}>
          <Trash2 size={13} /> 删除
        </Button>
      </div>

      <div class="mb-4 grid grid-cols-1 gap-3 sm:grid-cols-2">
        {#each editableFields as field (field)}
          <Field
            label={field === 'poster_url'
              ? '海报地址'
              : field === 'bio'
                ? '简介'
                : field === 'birth_date'
                  ? '生日'
                  : field === 'gender'
                    ? '性别'
                    : '姓名'}
          >
            {#if field === 'bio'}
              <textarea
                rows={4}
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
        {/each}
      </div>

      <SectionTitle right={worksBadge}>出演作品</SectionTitle>
      <div class="mt-2 grid grid-cols-3 gap-2 sm:grid-cols-5">
        {#each detail.works as work (work.id)}
          <button
            onclick={() => window.open(`/metadata?id=${work.id}`, '_blank')}
            class="group text-left"
          >
            <div class="poster-fallback relative aspect-[3/4] overflow-hidden rounded-lg">
              <div class="flex h-full items-center justify-center text-[10px] text-ink-mute">
                {work.number}
              </div>
              {#if work.thumb_url || work.poster_url}
                <img
                  src={imageUrl(work.thumb_url || work.poster_url)}
                  alt=""
                  loading="lazy"
                  class="absolute inset-0 h-full w-full object-cover"
                />
              {/if}
            </div>
            <div class="mt-1 truncate text-[10.5px] text-ink-soft" title={work.title}>
              {work.number}
            </div>
          </button>
        {/each}
      </div>
    </Drawer>
  {/if}

  {#if creating}
    <Modal title="演员建档" onClose={() => (creating = false)} footer={createFooter}>
      <Field label="姓名" hint="扫描影片时同名演员会自动关联">
        <input bind:value={newName} placeholder="演员姓名" class="w-full" />
      </Field>
    </Modal>
  {/if}
  {#if merging}
    <Modal title="合并演员" onClose={() => (merging = false)} footer={mergeFooter}>
      <p class="mb-3 text-[11.5px] leading-5 text-ink-mute">
        选择保留的主名；来源的作品关联、用户标签与资料会迁到目标，来源艺名会并入别名。
        以后刮削遇到来源艺名会自动归到目标演员。此操作不可撤销。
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
              name="actor-merge-target"
              checked={mergeTarget === entry.id}
              onchange={() => (mergeTarget = entry.id)}
            />
            <span class="min-w-0 flex-1">
              <span class="block truncate text-[12px] text-ink">
                {entry.actor.name} · {entry.actor.work_count} 部作品
              </span>
              <span class="block truncate text-[10.5px] text-ink-mute">
                {entry.actor.aliases.join(' / ') || '无别名'}
              </span>
            </span>
          </label>
        {/each}
      </div>
    </Modal>
  {/if}
</div>
