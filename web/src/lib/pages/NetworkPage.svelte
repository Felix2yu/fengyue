<script lang="ts">
  import { CircleCheck, CircleX, Network, RefreshCw, Timer } from '@lucide/svelte';
  import { api, shortTime } from '../api';
  import Badge from '../components/ui/Badge.svelte';
  import Button from '../components/ui/Button.svelte';
  import Empty from '../components/ui/Empty.svelte';
  import PageToolbar from '../components/ui/PageToolbar.svelte';
  import SectionTitle from '../components/ui/SectionTitle.svelte';
  import Loading from '../components/ui/Loading.svelte';
  import ErrorState from '../components/ui/ErrorState.svelte';

  let { notify }: { notify: (text: string) => void } = $props();

  interface NetworkCheck {
    name: string;
    type: string;
    target: string;
    ok: boolean;
    status?: number;
    latency_ms?: number;
    error?: string;
  }

  let items = $state<NetworkCheck[]>([]);
  let checkedAt = $state('');
  let running = $state(false);
  let error = $state('');

  const passed = $derived(items.filter((item) => item.ok).length);

  async function run(): Promise<void> {
    running = true;
    error = '';
    try {
      const res = await api<{ items: NetworkCheck[]; checked_at: string }>('/api/network/check', {
        method: 'POST',
        body: '{}',
      });
      items = res.items ?? [];
      checkedAt = res.checked_at ?? '';
      const failed = (res.items ?? []).filter((item) => !item.ok).length;
      notify(
        failed > 0
          ? `检测完成，${failed} 项未通过`
          : `检测完成，${res.items?.length ?? 0} 项全部通过`,
      );
    } catch (err) {
      error = (err as Error).message;
    } finally {
      running = false;
    }
  }
</script>

{#snippet emptyIcon()}
  <Network size={20} />
{/snippet}

<div class="flex h-full min-h-0 flex-col gap-4">
  <PageToolbar>
    <span class="flex items-center gap-2 text-[12.5px] text-ink-soft">
      <Network size={15} class="text-accent-ink" />
      检测已启用来源与外部浏览器的连通性
    </span>
    <div class="ml-auto flex items-center gap-2">
      {#if checkedAt}
        <span class="text-[11px] text-ink-mute">上次检测 {shortTime(checkedAt)}</span>
      {/if}
      <Button variant="primary" onclick={() => void run()} disabled={running}>
        <RefreshCw size={13} class={running ? 'animate-spin' : ''} />
        {running ? '检测中…' : '开始检测'}
      </Button>
    </div>
  </PageToolbar>

  {#if running && items.length === 0}
    <div class="panel">
      <Loading text="正在检测各来源连通性…" />
    </div>
  {:else if error}
    <div class="panel">
      <ErrorState text={error} onRetry={() => void run()} />
    </div>
  {:else if items.length === 0}
    <div class="panel">
      <Empty text="点击「开始检测」检查各来源的连通性" icon={emptyIcon} />
    </div>
  {:else}
    <div class="panel flex flex-wrap items-center gap-4 px-4 py-3 text-[12px]">
      <Badge tone="green" dot>
        {passed} 项正常
      </Badge>
      <Badge tone={items.length - passed > 0 ? 'rose' : 'slate'} dot>
        {items.length - passed} 项异常
      </Badge>
      <span class="ml-auto flex items-center gap-1.5 text-ink-mute">
        <Timer size={12} /> 每项超时 8 秒
      </span>
    </div>
    <div class="panel min-h-0 flex-1 overflow-auto">
      <table class="table-base">
        <thead>
          <tr>
            <th>来源</th>
            <th>类型</th>
            <th>目标</th>
            <th>结果</th>
            <th>耗时</th>
            <th>说明</th>
          </tr>
        </thead>
        <tbody>
          {#each items as item, index (`${item.name}-${index}`)}
            <tr>
              <td class="text-[12px] text-ink">{item.name}</td>
              <td class="font-mono text-[11px] text-ink-mute">{item.type}</td>
              <td class="max-w-xs truncate font-mono text-[11px] text-ink-mute" title={item.target}>
                {item.target || '—'}
              </td>
              <td>
                {#if item.ok}
                  <Badge tone="green">
                    <CircleCheck size={10} />
                    {item.status || 'OK'}
                  </Badge>
                {:else}
                  <Badge tone="rose">
                    <CircleX size={10} /> 未通过
                  </Badge>
                {/if}
              </td>
              <td class="text-[11px] text-ink-mute tabular-nums">
                {item.latency_ms !== undefined ? `${item.latency_ms} ms` : '—'}
              </td>
              <td class="max-w-sm truncate text-[11px] text-rose-ink" title={item.error}>
                {item.error || '—'}
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}

  <div
    class="shrink-0 rounded-xl border border-line/60 bg-canvas/40 px-3 py-2 text-[11px] leading-5 text-ink-mute"
  >
    <SectionTitle>说明</SectionTitle>
    内置来源检测站点首页；HTTP 来源用示例番号渲染模板后只探测主机根路径，不会抓取影片数据； 本地 JSON
    来源检查目录是否存在；外部浏览器检测 CDP 的 /json/version。站点可能拒绝 HEAD 请求，检测会自动回退到
    GET。
  </div>
</div>
