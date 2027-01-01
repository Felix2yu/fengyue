<script lang="ts">
  import { SvelteSet } from 'svelte/reactivity';
  import {
    Activity,
    CirclePause,
    CirclePlay,
    RefreshCw,
    RotateCcw,
    Trash2,
    XCircle,
  } from '@lucide/svelte';
  import { api, query, shortTime, type TaskItem, type TaskLog, type TaskPage } from '../api';
  import Badge, { type Tone } from '../components/ui/Badge.svelte';
  import Button from '../components/ui/Button.svelte';
  import Drawer from '../components/ui/Drawer.svelte';
  import Empty from '../components/ui/Empty.svelte';
  import Field from '../components/ui/Field.svelte';
  import IconButton from '../components/ui/IconButton.svelte';
  import PageToolbar from '../components/ui/PageToolbar.svelte';
  import Loading from '../components/ui/Loading.svelte';
  import ErrorState from '../components/ui/ErrorState.svelte';
  import { askConfirm } from '../confirm.svelte.ts';
  import { setParams, urlParams } from '../urlState.svelte.ts';
  import { isPollingPaused, shouldSkipPoll } from '../polling.svelte.ts';

  let { notify }: { notify: (text: string) => void } = $props();

  const statusTone: Record<string, Tone> = {
    pending: 'slate',
    running: 'blue',
    success: 'green',
    partial: 'amber',
    failed: 'rose',
    canceled: 'amber',
  };

  const statusLabel: Record<string, string> = {
    pending: '排队中',
    running: '运行中',
    success: '成功',
    partial: '不完整',
    failed: '失败',
    canceled: '已取消',
  };

  const typeLabel: Record<string, string> = {
    scan_library: '扫描媒体库',
    scrape: '刮削',
    rescrape: '重新刮削',
    organize: '整理落盘',
    feed_fetch: '订阅拉取',
    cleanup: '资源清理',
  };

  const taskTone = (status: string): Tone => statusTone[status] ?? 'slate';

  const summaryItems = [
    { key: 'running', label: '运行中', color: 'var(--tone-blue-ink)' },
    { key: 'pending', label: '排队中', color: 'var(--tone-slate-ink)' },
    { key: 'success', label: '成功', color: 'var(--tone-green-ink)' },
    { key: 'partial', label: '不完整', color: 'var(--tone-amber-ink)' },
    { key: 'failed', label: '失败', color: 'var(--tone-rose-ink)' },
    { key: 'canceled', label: '已取消', color: 'var(--tone-amber-ink)' },
  ];

  // 任务参数里最有辨识度的一两个字段，代替整段 JSON 挤在表格里。
  const taskSummary = (task: TaskItem): string => {
    const payload = task.payload ?? {};
    const number = payload.number;
    if (typeof number === 'string' && number) return number;
    if (payload.media_file_id) return `文件 #${String(payload.media_file_id)}`;
    if (payload.library_id) return `媒体库 #${String(payload.library_id)}`;
    if (payload.feed_id) return `订阅 #${String(payload.feed_id)}`;
    return '—';
  };

  const params = $derived(urlParams());
  const status = $derived(params.get('status') ?? '');
  const type = $derived(params.get('type') ?? '');
  const offset = $derived(Math.max(0, Number(params.get('offset')) || 0));
  const setStatus = (value: string) => setParams({ status: value, offset: undefined });
  const setType = (value: string) => setParams({ type: value, offset: undefined });
  const setOffset = (value: number) => setParams({ offset: value || undefined });

  let tasks = $state<TaskItem[]>([]);
  let total = $state(0);
  let counts = $state<Record<string, number>>({});
  let nowTick = $state(Date.now());
  let paused = $state(false);
  let selected = $state<Set<number>>(new Set());
  let detail = $state<TaskItem | null>(null);
  let logs = $state<TaskLog[]>([]);
  let refresh = $state(0);
  const pollingPaused = $derived(isPollingPaused());
  const limit = 50;
  let loading = $state(true);
  let loadError = $state('');

  const detailId = $derived(detail?.id ?? null);
  const allSelected = $derived(tasks.length > 0 && tasks.every((task) => selected.has(task.id)));
  const queueTotal = $derived(summaryItems.reduce((sum, item) => sum + (counts[item.key] ?? 0), 0));
  const succeeded = $derived(counts.success ?? 0);
  const donePct = $derived(queueTotal > 0 ? Math.round((succeeded / queueTotal) * 100) : 0);
  const page = $derived(Math.floor(offset / limit) + 1);
  const pages = $derived(Math.max(1, Math.ceil(total / limit)));

  $effect(() => {
    // status/type/offset 由 load() 的同步调用读取；refresh 是手动刷新的扳机。
    void refresh;
    let cancelled = false;
    const load = () => {
      api<TaskPage>(`/api/tasks${query({ status, type, offset, limit })}`)
        .then((res) => {
          if (cancelled) return;
          tasks = res.items;
          total = res.total;
          counts = res.counts ?? {};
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
    // 页面在后台或用户正在选中文本时不轮询，避免清掉复制选区。
    const timer = setInterval(() => {
      if (!shouldSkipPoll()) load();
    }, 3000);
    return () => {
      cancelled = true;
      clearInterval(timer);
    };
  });

  $effect(() => {
    void refresh;
    api<{ paused: boolean }>('/api/tasks/worker')
      .then((res) => (paused = res.paused))
      .catch(() => undefined);
  });

  $effect(() => {
    // 暂停自动刷新时不再每秒更新计时文本，避免选中内容被重渲染打断。
    if (pollingPaused) return;
    const timer = setInterval(() => (nowTick = Date.now()), 1000);
    return () => clearInterval(timer);
  });

  $effect(() => {
    if (!detailId) {
      return;
    }
    const id = detailId;
    api<{ items: TaskLog[] }>(`/api/tasks/${id}/logs?limit=300`)
      .then((res) => (logs = res.items))
      .catch((err: Error) => notify(err.message));
    const timer = setInterval(() => {
      // 详情里的日志也常被选中复制，同样跳过。
      if (shouldSkipPoll()) return;
      api<TaskItem>(`/api/tasks/${id}`)
        .then((task) => (detail = task))
        .catch(() => undefined);
      api<{ items: TaskLog[] }>(`/api/tasks/${id}/logs?limit=300`)
        .then((res) => (logs = res.items))
        .catch(() => undefined);
    }, 2000);
    return () => clearInterval(timer);
  });

  const elapsed = (task: TaskItem) => {
    if (!task.started_at) return null;
    const ms = nowTick - new Date(task.started_at).getTime();
    if (!Number.isFinite(ms) || ms < 0) return null;
    const sec = Math.floor(ms / 1000);
    return sec < 60 ? `${sec}s` : `${Math.floor(sec / 60)}m${sec % 60}s`;
  };

  async function batch(action: string, message: string): Promise<void> {
    try {
      const res = await api<{ affected: number; skipped: number }>('/api/tasks/batch', {
        method: 'POST',
        body: JSON.stringify({ task_ids: [...selected], action }),
      });
      selected = new Set();
      refresh += 1;
      // 只有排队中的任务能取消、只有已结束的任务能删除，被跳过的要说清原因。
      notify(
        res.skipped > 0
          ? `${message} ${res.affected} 条；${res.skipped} 条状态不满足（${
              action === 'cancel' ? '仅排队中的任务可取消' : '仅已结束的任务可删除'
            }）`
          : `${message}：${res.affected} 条`,
      );
    } catch (err) {
      notify((err as Error).message);
    }
  }

  function toggle(id: number): void {
    const next = new SvelteSet(selected);
    if (next.has(id)) next.delete(id);
    else next.add(id);
    selected = next;
  }

  function removeSelected(): void {
    askConfirm({
      title: `删除 ${selected.size} 条任务记录？`,
      description:
        '只删除已结束（成功 / 失败 / 已取消）的任务与其日志，排队中或运行中的任务不会被删除。',
      confirmLabel: '删除记录',
      action: () => batch('delete', '已删除'),
    });
  }

  async function toggleWorker(): Promise<void> {
    try {
      const res = await api<{ paused: boolean }>('/api/tasks/worker', {
        method: 'POST',
        body: JSON.stringify({ paused: !paused }),
      });
      paused = res.paused;
      notify(res.paused ? 'Worker 已暂停' : 'Worker 已恢复');
    } catch (err) {
      notify((err as Error).message);
    }
  }
</script>

{#snippet emptyIcon()}
  <Activity size={20} />
{/snippet}

<div class="flex h-full min-h-0 flex-col gap-4">
  <PageToolbar>
    <span class="status-pill">
      <span class="status-dot {paused || pollingPaused ? 'status-dot--paused' : ''}"></span>
      {paused ? 'Worker 已暂停' : pollingPaused ? '自动刷新已暂停' : '实时刷新中'}
    </span>
    <select
      value={status}
      aria-label="任务状态"
      onchange={(e) => {
        setStatus(e.currentTarget.value);
        setOffset(0);
      }}
      class="w-full sm:w-32"
    >
      <option value="">全部状态</option>
      <option value="pending">排队中</option>
      <option value="running">运行中</option>
      <option value="success">成功</option>
      <option value="partial">不完整</option>
      <option value="failed">失败</option>
      <option value="canceled">已取消</option>
    </select>
    <select
      value={type}
      aria-label="任务类型"
      onchange={(e) => {
        setType(e.currentTarget.value);
        setOffset(0);
      }}
      class="w-full sm:w-40"
    >
      <option value="">全部类型</option>
      <option value="scan_library">扫描媒体库</option>
      <option value="scrape">刮削</option>
      <option value="rescrape">重新刮削</option>
      <option value="organize">整理落盘</option>
      <option value="feed_fetch">订阅拉取</option>
      <option value="cleanup">资源清理</option>
    </select>
    <span class="text-[12px] text-ink-mute">
      共 <span class="text-ink-soft">{total}</span> 条
    </span>
    <div class="ml-auto flex flex-wrap items-center gap-1.5">
      {#if selected.size > 0}
        <Badge tone="blue" dot>
          已选 {selected.size}
        </Badge>
      {/if}
      <Button disabled={selected.size === 0} onclick={() => void batch('cancel', '已取消')}>
        <XCircle size={13} /> 取消
      </Button>
      <Button disabled={selected.size === 0} onclick={() => void batch('retry', '已重试')}>
        <RotateCcw size={13} /> 重试
      </Button>
      <Button variant="danger" disabled={selected.size === 0} onclick={removeSelected}>
        <Trash2 size={13} /> 删除
      </Button>
      <Button onclick={() => void toggleWorker()}>
        {#if paused}<CirclePlay size={13} />{:else}<CirclePause size={13} />{/if}
        {paused ? '恢复' : '暂停'}
      </Button>
      <IconButton title="刷新" onclick={() => (refresh += 1)}>
        <RefreshCw size={14} />
      </IconButton>
    </div>
  </PageToolbar>

  <div
    class="panel flex shrink-0 flex-wrap items-center gap-x-3 gap-y-2 px-4 py-2.5 text-[11.5px] text-ink-mute"
  >
    <span class="text-ink-soft">队列进度</span>
    <div class="h-1.5 w-24 overflow-hidden rounded-full bg-tint-strong">
      <div
        class="h-full rounded-full bg-emerald-ink transition-[width]"
        style="width: {donePct}%"
      ></div>
    </div>
    <span class="tabular-nums">
      成功 <span class="text-ink-soft">{succeeded}</span> / {queueTotal}
    </span>
    <div class="ml-auto flex flex-wrap items-center gap-x-3 gap-y-1">
      {#each summaryItems as item (item.key)}
        <span class="inline-flex items-center gap-1.5">
          <span class="status-dot" style="background: {item.color}"></span>
          {item.label}
          <span class="text-ink-soft tabular-nums">{counts[item.key] ?? 0}</span>
        </span>
      {/each}
    </div>
  </div>

  <div class="panel max-h-full min-h-0 overflow-auto">
    {#if loading && tasks.length === 0}
      <Loading />
    {:else if loadError}
      <ErrorState
        text={loadError}
        onRetry={() => {
          loading = true;
          refresh += 1;
        }}
      />
    {:else if tasks.length === 0}
      <Empty text="没有匹配的任务" icon={emptyIcon} />
    {:else}
      <table class="table-base">
        <thead>
          <tr>
            <th class="w-10">
              <input
                type="checkbox"
                checked={allSelected}
                onchange={() => {
                  if (allSelected) selected = new Set();
                  else selected = new Set(tasks.map((task) => task.id));
                }}
                aria-label="全选"
              />
            </th>
            <th>ID</th>
            <th>类型</th>
            <th>状态</th>
            <th>参数</th>
            <th>尝试</th>
            <th>创建</th>
            <th>完成</th>
          </tr>
        </thead>
        <tbody>
          {#each tasks as task (task.id)}
            <tr
              tabindex={0}
              aria-label={`查看任务 ${task.id} 详情`}
              class="cursor-pointer {selected.has(task.id) ? 'is-selected' : ''}"
              onclick={() => (detail = task)}
              onkeydown={(e) => {
                if (e.key !== 'Enter' && e.key !== ' ') return;
                e.preventDefault();
                detail = task;
              }}
            >
              <td onclick={(e) => e.stopPropagation()}>
                <input
                  type="checkbox"
                  checked={selected.has(task.id)}
                  onchange={() => toggle(task.id)}
                  aria-label={`选择任务 ${task.id}`}
                />
              </td>
              <td class="font-mono text-[12px] text-ink-mute">#{task.id}</td>
              <td>
                <span class="text-[12.5px] text-ink-soft">
                  {typeLabel[task.type] ?? task.type}
                </span>
                <span class="ml-1.5 font-mono text-[10px] text-ink-mute">{task.type}</span>
              </td>
              <td>
                <Badge tone={taskTone(task.status)} dot>
                  {statusLabel[task.status] ?? task.status}
                </Badge>
                {#if task.status === 'running' && elapsed(task)}
                  <span class="mt-0.5 block font-mono text-[10px] text-ink-mute">
                    已运行 {elapsed(task)}
                  </span>
                {/if}
              </td>
              <td class="max-w-xs truncate font-mono text-[11px] text-ink-mute">
                {taskSummary(task)}
              </td>
              <td class="text-[12px] text-ink-mute tabular-nums">{task.attempts}</td>
              <td class="text-[12px] text-ink-mute">{shortTime(task.created_at)}</td>
              <td class="text-[12px] text-ink-mute">{shortTime(task.finished_at)}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    {/if}
  </div>

  <div class="flex shrink-0 items-center gap-3 text-[12px] text-ink-mute">
    <span>
      第 {page} / {pages} 页 · 每页 {limit} 条
    </span>
    <div class="ml-auto flex gap-1.5">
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
      title={`任务 #${detail.id} · ${typeLabel[detail.type] ?? detail.type}`}
      onClose={() => {
        detail = null;
        logs = [];
      }}
    >
      <div
        class="mb-4 grid grid-cols-2 gap-3 rounded-xl border border-line bg-tint p-4 text-[12px] sm:grid-cols-4"
      >
        <div>
          <div class="text-[10px] tracking-wide text-ink-mute uppercase">状态</div>
          <div class="mt-1.5">
            <Badge tone={taskTone(detail.status)} dot>
              {statusLabel[detail.status] ?? detail.status}
            </Badge>
          </div>
        </div>
        <div>
          <div class="text-[10px] tracking-wide text-ink-mute uppercase">尝试次数</div>
          <div class="mt-1.5 text-ink-soft tabular-nums">{detail.attempts}</div>
        </div>
        <div>
          <div class="text-[10px] tracking-wide text-ink-mute uppercase">创建时间</div>
          <div class="mt-1.5 text-ink-soft">{shortTime(detail.created_at)}</div>
        </div>
        <div>
          <div class="text-[10px] tracking-wide text-ink-mute uppercase">完成时间</div>
          <div class="mt-1.5 text-ink-soft">{shortTime(detail.finished_at)}</div>
        </div>
      </div>

      {#if detail.error}
        <div
          class="mb-4 rounded-xl border border-rose-500/30 bg-rose-500/[0.07] px-4 py-3 text-[12px] leading-5 text-rose-ink"
        >
          {detail.error}
        </div>
      {/if}

      <div class="mb-4 grid grid-cols-1 gap-3 lg:grid-cols-2">
        <Field label="参数">
          <pre class="code-block max-h-56 overflow-auto">{JSON.stringify(
              detail.payload ?? {},
              null,
              2,
            )}</pre>
        </Field>
        <Field label="结果">
          <pre class="code-block max-h-56 overflow-auto">{JSON.stringify(
              detail.result ?? {},
              null,
              2,
            )}</pre>
        </Field>
      </div>

      <Field label="任务日志" hint="最新在前">
        <div class="code-block max-h-[46vh] min-h-40 overflow-auto">
          {#if logs.length === 0}
            <span class="text-ink-mute">暂无日志</span>
          {:else}
            {#each logs as log (log.id)}
              <div class="flex gap-2.5 py-0.5">
                <span class="shrink-0 text-ink-mute/70">{shortTime(log.at)}</span>
                <span
                  class={log.level === 'error'
                    ? 'text-rose-ink'
                    : log.level === 'warn'
                      ? 'text-amber-ink'
                      : 'text-ink-soft'}
                >
                  {log.text}
                </span>
              </div>
            {/each}
          {/if}
        </div>
      </Field>
    </Drawer>
  {/if}
</div>
