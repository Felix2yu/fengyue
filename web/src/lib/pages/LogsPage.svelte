<script lang="ts">
  import { Ban, ScrollText } from '@lucide/svelte';
  import { api, query, shortTime } from '../api';
  import Badge, { type Tone } from '../components/ui/Badge.svelte';
  import Button from '../components/ui/Button.svelte';
  import Empty from '../components/ui/Empty.svelte';
  import PageToolbar from '../components/ui/PageToolbar.svelte';
  import SearchField from '../components/ui/SearchField.svelte';
  import Loading from '../components/ui/Loading.svelte';
  import ErrorState from '../components/ui/ErrorState.svelte';
  import { askConfirm } from '../confirm.svelte.ts';
  import { setParams, urlParams } from '../urlState.svelte.ts';
  import { isPollingPaused, setPollingPaused, shouldSkipPoll } from '../polling.svelte.ts';

  let { notify }: { notify: (text: string) => void } = $props();

  interface AppLog {
    id: number;
    level: string;
    source: string;
    message: string;
    task_id?: number;
    at: string;
  }

  const levelTone: Record<string, Tone> = {
    error: 'rose',
    warn: 'amber',
    info: 'blue',
    debug: 'slate',
  };

  const levelLabel: Record<string, string> = {
    error: '错误',
    warn: '警告',
    info: '信息',
    debug: '调试',
  };

  const params = $derived(urlParams());
  const level = $derived(params.get('level') ?? '');
  const search = $derived(params.get('q') ?? '');
  const offset = $derived(Math.max(0, Number(params.get('offset')) || 0));
  const setParam = (patch: Record<string, string | number | undefined>) =>
    setParams({ ...patch, offset: undefined });
  const setOffset = (value: number) => setParams({ offset: value || undefined });

  let items = $state<AppLog[]>([]);
  let total = $state(0);
  let refresh = $state(0);
  const paused = $derived(isPollingPaused());
  const limit = 100;
  let loading = $state(true);
  let loadError = $state('');

  const pages = $derived(Math.max(1, Math.ceil(total / limit)));
  const page = $derived(Math.floor(offset / limit) + 1);

  $effect(() => {
    // level/search/offset 由 load() 的同步调用读取；refresh 是手动刷新的扳机。
    void refresh;
    let cancelled = false;
    const load = () => {
      api<{ items: AppLog[]; total: number }>(
        `/api/logs${query({ level, q: search, offset, limit })}`,
      )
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
    };
    load();
    if (paused) return;
    // 页面不可见、翻页后或用户正在选中文本时跳过，避免打断复制。
    const timer = setInterval(() => {
      if (offset === 0 && !shouldSkipPoll()) load();
    }, 3000);
    return () => {
      cancelled = true;
      clearInterval(timer);
    };
  });

  function clear(): void {
    askConfirm({
      title: '清空应用日志？',
      description: '只删除页面上展示的全局日志流水，不影响任务详情里的任务日志。',
      confirmLabel: '清空日志',
      action: async () => {
        try {
          await api('/api/logs', { method: 'DELETE' });
          refresh += 1;
          notify('应用日志已清空');
        } catch (err) {
          notify((err as Error).message);
        }
      },
    });
  }
</script>

{#snippet emptyIcon()}
  <ScrollText size={20} />
{/snippet}

<div class="flex h-full min-h-0 flex-col gap-4">
  <PageToolbar>
    <span class="flex items-center gap-2 text-[12.5px] text-ink-soft">
      <ScrollText size={15} class="text-accent-ink" />
      应用日志 · 最新在前，保留最近 5000 条
    </span>
    <SearchField
      value={search}
      onchange={(value) => setParam({ q: value })}
      placeholder="搜索消息或来源"
      class="w-full md:max-w-xs"
    />
    <select
      value={level}
      onchange={(e) => setParam({ level: e.currentTarget.value })}
      class="w-full sm:w-28"
    >
      <option value="">全部级别</option>
      <option value="error">错误</option>
      <option value="warn">警告</option>
      <option value="info">信息</option>
    </select>
    <div class="ml-auto flex flex-wrap items-center gap-1.5">
      <Button size="sm" onclick={() => setPollingPaused(!paused)}>
        {paused ? '继续刷新' : '暂停刷新'}
      </Button>
      <Button size="sm" onclick={() => (refresh += 1)}>刷新</Button>
      <Button size="sm" variant="danger" onclick={clear}>
        <Ban size={12} /> 清空
      </Button>
    </div>
  </PageToolbar>

  <div class="panel min-h-0 flex-1 overflow-auto">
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
      <Empty text="暂无日志记录" icon={emptyIcon} />
    {:else}
      <table class="table-base">
        <thead>
          <tr>
            <th class="w-36">时间</th>
            <th class="w-20">级别</th>
            <th class="w-24">来源</th>
            <th>消息</th>
          </tr>
        </thead>
        <tbody>
          {#each items as item (item.id)}
            <tr>
              <td class="text-[11px] whitespace-nowrap text-ink-mute tabular-nums">
                {shortTime(item.at)}
              </td>
              <td>
                <Badge tone={levelTone[item.level] ?? 'slate'}>
                  {levelLabel[item.level] ?? item.level}
                </Badge>
              </td>
              <td class="font-mono text-[11px] text-ink-mute">{item.source}</td>
              <td class="font-mono text-[11.5px] break-all text-ink-soft">
                {#if item.task_id}<span class="text-accent-ink">
                    #{item.task_id}
                  </span>{/if}{item.message}
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    {/if}
  </div>

  <div class="flex shrink-0 items-center gap-3 text-[12px] text-ink-mute">
    <span>
      第 {page} / {pages} 页 · 共 {total} 条
    </span>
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
</div>
