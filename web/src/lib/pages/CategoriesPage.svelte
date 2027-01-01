<script lang="ts">
  import { ArrowRight, Boxes, Search } from '@lucide/svelte';
  import { api } from '../api';
  import Badge from '../components/ui/Badge.svelte';
  import Button from '../components/ui/Button.svelte';
  import Empty from '../components/ui/Empty.svelte';
  import PageToolbar from '../components/ui/PageToolbar.svelte';
  import SectionTitle from '../components/ui/SectionTitle.svelte';
  import Loading from '../components/ui/Loading.svelte';
  import ErrorState from '../components/ui/ErrorState.svelte';
  import type { Tab } from '../nav';

  let {
    onNavigate,
  }: {
    notify: (text: string) => void;
    onNavigate: (tab: Tab, query?: string) => void;
  } = $props();

  interface CategoryCount {
    id?: number;
    value: string;
    count: number;
  }

  type Groups = Record<string, CategoryCount[]>;

  const tabs = [
    { key: 'actor', label: '演员', param: 'actor' },
    { key: 'tag', label: '标签', param: 'tag' },
    { key: 'studio', label: '制作商', param: 'studio' },
    { key: 'publisher', label: '发行商', param: 'publisher' },
    { key: 'series', label: '系列', param: 'series' },
    { key: 'director', label: '导演', param: 'director' },
  ];

  let groups = $state<Groups>({});
  let pendingTags = $state(0);
  let active = $state('studio');
  let search = $state('');
  let refresh = $state(0);
  let loading = $state(true);
  let loadError = $state('');

  const current = $derived(tabs.find((tab) => tab.key === active) ?? tabs[0]);
  const items = $derived(
    (groups[active] ?? []).filter((item) =>
      item.value.toLowerCase().includes(search.trim().toLowerCase()),
    ),
  );

  $effect(() => {
    // refresh 是手动重载的扳机（与原 React 依赖数组语义一致）。
    void refresh;
    let cancelled = false;
    api<{ groups: Groups; pending_tags?: number }>('/api/categories')
      .then((res) => {
        if (cancelled) return;
        groups = res.groups ?? {};
        pendingTags = res.pending_tags ?? 0;
        loadError = '';
        loading = false;
      })
      .catch((err: Error) => {
        if (cancelled) return;
        loadError = err.message;
        loading = false;
      });
    return () => {
      cancelled = true;
    };
  });
</script>

{#snippet emptyIcon()}
  <Boxes size={20} />
{/snippet}

{#snippet countBadge()}
  <Badge>{items.length} 项</Badge>
{/snippet}

<div class="flex h-full min-h-0 flex-col gap-4">
  <PageToolbar>
    <span class="flex items-center gap-2 text-[12.5px] text-ink-soft">
      <Boxes size={15} class="text-accent-ink" />
      按演员、标签与制作信息浏览片库
    </span>
    <div class="ml-auto flex w-full items-center gap-2 sm:w-64">
      <Search size={13} class="shrink-0 text-ink-mute" />
      <input
        value={search}
        aria-label="筛选当前分类"
        oninput={(e) => (search = e.currentTarget.value)}
        placeholder="筛选当前分类…"
        class="w-full"
      />
    </div>
  </PageToolbar>

  {#if pendingTags > 0}
    <div
      class="flex flex-wrap items-center gap-2 rounded-xl border border-amber-500/30 bg-amber-500/10 px-3 py-2 text-[12px] text-ink-soft"
    >
      <span>有 {pendingTags} 个自动建档的标签等待审核，审核通过后才会进入标签导航</span>
      <Button size="sm" class="ml-auto" onclick={() => onNavigate('tags')}>去审核</Button>
    </div>
  {/if}

  <div class="flex shrink-0 flex-wrap gap-1.5">
    {#each tabs as tab (tab.key)}
      <Button
        size="sm"
        variant={tab.key === active ? 'primary' : undefined}
        onclick={() => {
          active = tab.key;
          search = '';
        }}
      >
        {tab.label}
        <Badge tone={tab.key === active ? 'slate' : 'slate'}>
          {(groups[tab.key] ?? []).length}
        </Badge>
      </Button>
    {/each}
  </div>

  <div class="panel min-h-0 flex-1 overflow-y-auto p-4">
    {#if loading && items.length === 0}
      <Loading />
    {:else if loadError}
      <ErrorState
        text={loadError}
        onRetry={() => {
          loading = true;
          refresh += 1;
        }}
      />
    {:else if items.length === 0}
      <Empty text="这一分类还没有条目" icon={emptyIcon} />
    {:else}
      <SectionTitle right={countBadge}>{current.label}</SectionTitle>
      <div class="mt-3 grid grid-cols-1 gap-2 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
        {#each items as item (item.value)}
          <button
            onclick={() =>
              onNavigate(
                'metadata',
                current.key === 'tag' && item.id
                  ? `tag_id=${item.id}&tag=${encodeURIComponent(item.value)}`
                  : `${current.param}=${encodeURIComponent(item.value)}`,
              )}
            class="flex items-center gap-2 rounded-xl border border-line bg-tint px-3 py-2.5 text-left transition-colors hover:border-line-strong hover:bg-tint-strong"
          >
            <span class="min-w-0 flex-1 truncate text-[12.5px] text-ink" title={item.value}>
              {item.value}
            </span>
            <Badge tone="blue">{item.count}</Badge>
            <ArrowRight size={12} class="shrink-0 text-ink-mute" />
          </button>
        {/each}
      </div>
    {/if}
  </div>
</div>
