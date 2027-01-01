<script lang="ts">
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
  } from '@lucide/svelte';
  import { api, shortTime, type Feed, type FeedItem } from '../api';
  import Badge, { type Tone } from '../components/ui/Badge.svelte';
  import Button from '../components/ui/Button.svelte';
  import Empty from '../components/ui/Empty.svelte';
  import Field from '../components/ui/Field.svelte';
  import IconButton from '../components/ui/IconButton.svelte';
  import Modal from '../components/ui/Modal.svelte';
  import PageToolbar from '../components/ui/PageToolbar.svelte';
  import Loading from '../components/ui/Loading.svelte';
  import ErrorState from '../components/ui/ErrorState.svelte';
  import { askConfirm } from '../confirm.svelte.ts';

  let { notify }: { notify: (text: string) => void } = $props();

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

  let feeds = $state<Feed[]>([]);
  let editing = $state<Feed | 'new' | null>(null);
  let draft = $state<Draft>({
    name: '',
    url: '',
    interval_min: 360,
    auto_scrape: true,
    content_type: 'unknown',
    enabled: true,
  });
  let items = $state<{ feed: Feed; entries: FeedItem[] } | null>(null);
  let refresh = $state(0);
  let fetching = $state<number | null>(null);
  let loading = $state(true);
  let loadError = $state('');

  $effect(() => {
    // refresh 是手动重载的扳机（与原 React 依赖数组语义一致）。
    void refresh;
    let cancelled = false;
    api<{ items: Feed[] }>('/api/feeds')
      .then((res) => {
        if (cancelled) return;
        feeds = res.items;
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

  async function save(): Promise<void> {
    try {
      if (editing === 'new') {
        await api('/api/feeds', { method: 'POST', body: JSON.stringify(draft) });
      } else if (editing) {
        await api(`/api/feeds/${editing.id}`, { method: 'PATCH', body: JSON.stringify(draft) });
      }
      editing = null;
      refresh += 1;
      notify('订阅源已保存');
    } catch (err) {
      notify((err as Error).message);
    }
  }

  async function showItems(feed: Feed): Promise<void> {
    try {
      const res = await api<{ items: FeedItem[] }>(`/api/feeds/${feed.id}/items`);
      items = { feed, entries: res.items };
    } catch (err) {
      notify((err as Error).message);
    }
  }

  async function fetchFeed(feed: Feed): Promise<void> {
    fetching = feed.id;
    try {
      const res = await api<{ task_id: number }>(`/api/feeds/${feed.id}/fetch`, {
        method: 'POST',
      });
      notify(`拉取任务 #${res.task_id} 已入队`);
      refresh += 1;
    } catch (err) {
      notify((err as Error).message);
    } finally {
      fetching = null;
    }
  }

  function startCreate(): void {
    draft = {
      name: '',
      url: '',
      interval_min: 360,
      auto_scrape: true,
      content_type: 'unknown',
      enabled: true,
    };
    editing = 'new';
  }

  function startEdit(feed: Feed): void {
    draft = {
      name: feed.name,
      url: feed.url,
      interval_min: feed.interval_min,
      auto_scrape: feed.auto_scrape,
      content_type: feed.content_type,
      enabled: feed.enabled,
    };
    editing = feed;
  }

  function remove(feed: Feed): void {
    askConfirm({
      title: `删除订阅源「${feed.name}」？`,
      description: '会同时删除该源已发现的条目历史记录，之后重新添加该地址会当作全新源处理。',
      confirmLabel: '删除订阅',
      action: async () => {
        try {
          await api(`/api/feeds/${feed.id}`, { method: 'DELETE' });
          refresh += 1;
          notify('订阅源已删除');
        } catch (err) {
          notify((err as Error).message);
        }
      },
    });
  }

  async function scrapeEntry(entry: FeedItem): Promise<void> {
    try {
      await api('/api/scrape', {
        method: 'POST',
        body: JSON.stringify({ number: entry.number }),
      });
      notify(`${entry.number} 已入队刮削`);
    } catch (err) {
      notify((err as Error).message);
    }
  }
</script>

{#snippet emptyIcon()}
  <Rss size={20} />
{/snippet}

{#snippet editFooter()}
  <Button onclick={() => (editing = null)}>取消</Button>
  <Button variant="primary" onclick={() => void save()}>保存</Button>
{/snippet}

{#snippet itemsFooter()}
  <Button onclick={() => (items = null)}>关闭</Button>
{/snippet}

<div class="flex h-full min-h-0 flex-col gap-4">
  <PageToolbar>
    <span class="flex items-center gap-2 text-[12.5px] text-ink-soft">
      <Rss size={15} class="text-amber-ink" />
      <span class="font-semibold text-ink">{feeds.length}</span> 个发现源
    </span>
    <span class="hidden text-[11px] text-ink-mute sm:inline">
      定时抓取 RSS / Atom，新条目可按规则自动刮削
    </span>
    <Button variant="primary" class="ml-auto" onclick={startCreate}>
      <Plus size={14} /> 新建订阅
    </Button>
  </PageToolbar>

  <div class="min-h-0 flex-1 overflow-y-auto">
    {#if loading && feeds.length === 0}
      <div class="panel">
        <Loading />
      </div>
    {:else if loadError}
      <div class="panel">
        <ErrorState
          text={loadError}
          onRetry={() => {
            loading = true;
            refresh += 1;
          }}
        />
      </div>
    {:else if feeds.length === 0}
      <div class="panel">
        <Empty text="还没有订阅源，添加一个 RSS / Atom 地址开始发现" icon={emptyIcon} />
      </div>
    {:else}
      <div class="entity-list">
        {#each feeds as feed (feed.id)}
          <div class="entity-row">
            <div class="entity-row__head">
              <span class="entity-icon">
                <Rss size={17} />
              </span>
              <div class="entity-main">
                <div class="entity-title">
                  <span>{feed.name}</span>
                  <Badge dot tone={feed.enabled ? 'green' : 'slate'}>
                    {feed.enabled ? '启用' : '停用'}
                  </Badge>
                </div>
                <!-- 外部 RSS 地址，不属于应用内路由 -->
                <!-- eslint-disable svelte/no-navigation-without-resolve -->
                <a
                  href={feed.url}
                  target="_blank"
                  rel="noreferrer"
                  class="entity-meta mt-1 flex items-center gap-1 hover:text-accent-ink"
                  title={feed.url}
                >
                  <span class="min-w-0 truncate font-mono">{feed.url}</span>
                  <ExternalLink size={10} class="shrink-0" />
                </a>
                <!-- eslint-enable svelte/no-navigation-without-resolve -->
              </div>
            </div>

            <div class="entity-tags">
              <Badge tone={contentTypeTone(feed.content_type)}>
                {contentTypeLabel[feed.content_type] ?? feed.content_type}
              </Badge>
              {#if feed.auto_scrape}<Badge tone="blue">自动刮削</Badge>{/if}
              <Badge>
                <Clock3 size={9} />
                {feed.interval_min} 分钟
              </Badge>
            </div>

            <div class="entity-foot">
              最近拉取<span class="text-ink-soft">{shortTime(feed.last_fetch)}</span>
              <div class="entity-foot__actions">
                <Button
                  size="sm"
                  variant="primary"
                  disabled={fetching === feed.id}
                  onclick={() => void fetchFeed(feed)}
                >
                  {#if fetching === feed.id}
                    <RefreshCw size={12} class="animate-spin" />
                  {:else}
                    <RefreshCw size={12} />
                  {/if}
                  拉取
                </Button>
                <IconButton title="查看条目" onclick={() => void showItems(feed)}>
                  <Download size={13} />
                </IconButton>
                <IconButton title="编辑" onclick={() => startEdit(feed)}>
                  <Pencil size={13} />
                </IconButton>
                <IconButton title="删除" onclick={() => remove(feed)}>
                  <Trash2 size={13} />
                </IconButton>
              </div>
            </div>
          </div>
        {/each}
      </div>
    {/if}
  </div>

  {#if editing}
    <Modal
      title={editing === 'new' ? '新建订阅源' : `编辑订阅源 · ${editing.name}`}
      onClose={() => (editing = null)}
      footer={editFooter}
    >
      <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <Field label="名称">
          <input
            value={draft.name}
            oninput={(e) => (draft = { ...draft, name: e.currentTarget.value })}
            class="w-full"
            placeholder="例如：某站点最新"
          />
        </Field>
        <Field label="内容类型">
          <select
            value={draft.content_type}
            onchange={(e) => (draft = { ...draft, content_type: e.currentTarget.value })}
            class="w-full"
          >
            <option value="unknown">自动识别</option>
            <option value="censored">有码</option>
            <option value="uncensored">无码</option>
            <option value="chinese">国产</option>
          </select>
        </Field>
        <div class="sm:col-span-2">
          <Field label="RSS / Atom URL">
            <input
              value={draft.url}
              oninput={(e) => (draft = { ...draft, url: e.currentTarget.value })}
              class="w-full font-mono text-[12px]"
              placeholder="https://example.com/feed.xml"
            />
          </Field>
        </div>
        <Field label="检查间隔" hint="分钟，到点由内置调度器自动拉取">
          <input
            type="number"
            min={1}
            value={draft.interval_min}
            oninput={(e) => (draft = { ...draft, interval_min: Number(e.currentTarget.value) })}
            class="w-full"
          />
        </Field>
        <div class="flex items-end gap-4 pb-1">
          <label class="flex items-center gap-1.5 text-[12px] text-ink-soft">
            <input
              type="checkbox"
              checked={draft.auto_scrape}
              onchange={(e) => (draft = { ...draft, auto_scrape: e.currentTarget.checked })}
            />
            新条目自动刮削
          </label>
          <label class="flex items-center gap-1.5 text-[12px] text-ink-soft">
            <input
              type="checkbox"
              checked={draft.enabled}
              onchange={(e) => (draft = { ...draft, enabled: e.currentTarget.checked })}
            />
            启用
          </label>
        </div>
      </div>
    </Modal>
  {/if}

  {#if items}
    <Modal
      title={`订阅条目 · ${items.feed.name}`}
      onClose={() => (items = null)}
      wide
      footer={itemsFooter}
    >
      <div class="max-h-[60vh] overflow-y-auto rounded-xl border border-line">
        <table class="table-base">
          <thead>
            <tr>
              <th>番号</th>
              <th>标题</th>
              <th>时间</th>
              <th>状态</th>
              <th class="w-20"></th>
            </tr>
          </thead>
          <tbody>
            {#each items.entries as entry (entry.id)}
              <tr>
                <td class="font-mono text-[12px] text-accent-ink">{entry.number || '-'}</td>
                <td class="max-w-sm truncate text-ink-soft">{entry.title}</td>
                <td class="text-[12px] text-ink-mute">{shortTime(entry.published)}</td>
                <td>
                  <Badge tone={entry.scraped ? 'green' : 'slate'} dot>
                    {entry.scraped ? '已入队' : '新发现'}
                  </Badge>
                </td>
                <td>
                  {#if entry.number}
                    <Button
                      size="sm"
                      title={`刮削 ${entry.number}`}
                      onclick={() => void scrapeEntry(entry)}
                    >
                      <Search size={12} /> 刮削
                    </Button>
                  {:else}
                    <span class="text-[11px] text-ink-mute">无番号</span>
                  {/if}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
        {#if items.entries.length === 0}
          <div class="py-10 text-center text-[12px] text-ink-mute">暂无条目</div>
        {/if}
      </div>
      <div class="mt-3 text-[11px] text-ink-mute">共 {items.entries.length} 条</div>
    </Modal>
  {/if}
</div>
