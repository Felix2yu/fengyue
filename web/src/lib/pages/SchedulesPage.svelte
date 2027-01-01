<script lang="ts">
  import { CalendarClock, Pencil, Play, Plus, Trash2 } from '@lucide/svelte';
  import { api, shortTime, type Schedule } from '../api';
  import Badge from '../components/ui/Badge.svelte';
  import Button from '../components/ui/Button.svelte';
  import Empty from '../components/ui/Empty.svelte';
  import Field from '../components/ui/Field.svelte';
  import IconButton from '../components/ui/IconButton.svelte';
  import Modal from '../components/ui/Modal.svelte';
  import PageToolbar from '../components/ui/PageToolbar.svelte';
  import SectionTitle from '../components/ui/SectionTitle.svelte';
  import Loading from '../components/ui/Loading.svelte';
  import ErrorState from '../components/ui/ErrorState.svelte';
  import { askConfirm } from '../confirm.svelte.ts';

  let { notify }: { notify: (text: string) => void } = $props();

  type Draft = {
    name: string;
    cron: string;
    task_type: string;
    payload: string;
    enabled: boolean;
  };

  const taskTypeLabel: Record<string, string> = {
    scan_library: '扫描媒体库',
    feed_fetch: '拉取全部订阅',
    cleanup: '清理未引用资源',
  };

  const cronPresets = [
    { label: '每天 03:00', cron: '0 3 * * *' },
    { label: '每 6 小时', cron: '0 */6 * * *' },
    { label: '每周一 04:00', cron: '0 4 * * 1' },
  ];

  let items = $state<Schedule[]>([]);
  let editing = $state<Schedule | 'new' | null>(null);
  let draft = $state<Draft>({
    name: '',
    cron: '0 3 * * *',
    task_type: 'scan_library',
    payload: '{}',
    enabled: true,
  });
  let refresh = $state(0);
  let loading = $state(true);
  let loadError = $state('');

  $effect(() => {
    // refresh 是手动重载的扳机（与原 React 依赖数组语义一致）。
    void refresh;
    let cancelled = false;
    api<{ items: Schedule[] }>('/api/schedules')
      .then((res) => {
        if (cancelled) return;
        items = res.items;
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
    let payload: Record<string, unknown>;
    try {
      payload = JSON.parse(draft.payload) as Record<string, unknown>;
    } catch {
      notify('任务参数不是合法 JSON');
      return;
    }
    try {
      const body = { ...draft, payload };
      if (editing === 'new') {
        await api('/api/schedules', { method: 'POST', body: JSON.stringify(body) });
      } else if (editing) {
        await api(`/api/schedules/${editing.id}`, { method: 'PATCH', body: JSON.stringify(body) });
      }
      editing = null;
      refresh += 1;
      notify('计划任务已保存');
    } catch (err) {
      notify((err as Error).message);
    }
  }

  function startCreate(): void {
    draft = {
      name: '',
      cron: '0 3 * * *',
      task_type: 'scan_library',
      payload: '{}',
      enabled: true,
    };
    editing = 'new';
  }

  function startEdit(sc: Schedule): void {
    draft = {
      name: sc.name,
      cron: sc.cron,
      task_type: sc.task_type,
      payload: JSON.stringify(sc.payload ?? {}, null, 2),
      enabled: sc.enabled,
    };
    editing = sc;
  }

  function remove(sc: Schedule): void {
    askConfirm({
      title: `删除计划「${sc.name}」？`,
      description: '删除后不再按此 cron 投递任务；已入队的任务不受影响。',
      confirmLabel: '删除计划',
      action: async () => {
        try {
          await api(`/api/schedules/${sc.id}`, { method: 'DELETE' });
          refresh += 1;
          notify('计划任务已删除');
        } catch (err) {
          notify((err as Error).message);
        }
      },
    });
  }

  async function trigger(sc: Schedule): Promise<void> {
    try {
      const res = await api<{ task_id: number }>(`/api/schedules/${sc.id}/trigger`, {
        method: 'POST',
      });
      notify(`任务 #${res.task_id} 已入队`);
    } catch (err) {
      notify((err as Error).message);
    }
  }
</script>

{#snippet emptyIcon()}
  <CalendarClock size={20} />
{/snippet}

{#snippet modalFooter()}
  <Button onclick={() => (editing = null)}>取消</Button>
  <Button variant="primary" onclick={() => void save()}>保存</Button>
{/snippet}

<div class="flex h-full min-h-0 flex-col gap-4">
  <PageToolbar>
    <span class="flex items-center gap-2 text-[12.5px] text-ink-soft">
      <CalendarClock size={15} class="text-accent-ink" />
      <span class="font-semibold text-ink">{items.length}</span> 条定时计划
    </span>
    <span class="hidden text-[11px] text-ink-mute sm:inline">
      定时扫描仅在库有活动且目录变化时才入队，避免唤醒休眠硬盘
    </span>
    <Button variant="primary" class="ml-auto" onclick={startCreate}>
      <Plus size={14} /> 新建计划
    </Button>
  </PageToolbar>

  <div class="panel-flat px-4 py-3 text-[11.5px] leading-5 text-ink-mute">
    定时扫描不会主动读休眠的媒体库硬盘：只有应用先浏览过该库目录、或对其中文件执行过扫描 / 整理 /
    刮削，并且目录指纹变化时才入队。外部改动后请手动扫描一次，或调用<code
      class="mx-1 font-mono text-ink-soft"
    >
      POST /api/libraries/&#123;id&#125;/activity
    </code>标记活动。
  </div>

  <div class="min-h-0 flex-1 overflow-y-auto">
    {#if loading && items.length === 0}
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
    {:else if items.length === 0}
      <div class="panel">
        <Empty text="还没有计划任务，可以定时扫描媒体库或拉取订阅" icon={emptyIcon} />
      </div>
    {:else}
      <div class="entity-list">
        {#each items as sc (sc.id)}
          <div class="entity-row">
            <div class="entity-row__head">
              <span class="entity-icon">
                <CalendarClock size={17} />
              </span>
              <div class="entity-main">
                <div class="entity-title">
                  <span>{sc.name}</span>
                  <Badge dot tone={sc.enabled ? 'green' : 'slate'}>
                    {sc.enabled ? '启用' : '停用'}
                  </Badge>
                </div>
                <div class="entity-sub">{taskTypeLabel[sc.task_type] ?? sc.task_type}</div>
              </div>
              <div class="entity-actions">
                <IconButton title="编辑" onclick={() => startEdit(sc)}>
                  <Pencil size={13} />
                </IconButton>
                <IconButton title="删除" onclick={() => remove(sc)}>
                  <Trash2 size={13} />
                </IconButton>
              </div>
            </div>

            <div class="cron-box">
              <div class="cron-box__label">Cron 表达式</div>
              <div class="cron-box__value">{sc.cron}</div>
            </div>

            <div class="grid grid-cols-2 gap-3 text-[11px]">
              <div>
                <div class="text-ink-mute">下次运行</div>
                <div class="mt-0.5 text-ink-soft">{shortTime(sc.next_run)}</div>
              </div>
              <div>
                <div class="text-ink-mute">上次运行</div>
                <div class="mt-0.5 text-ink-soft">{shortTime(sc.last_run)}</div>
              </div>
            </div>

            <div class="entity-foot">
              <span
                class="min-w-0 flex-1 truncate font-mono text-[10.5px] text-ink-mute"
                title={JSON.stringify(sc.payload ?? {})}
              >
                {JSON.stringify(sc.payload ?? {})}
              </span>
              <div class="entity-foot__actions">
                <Button size="sm" variant="primary" onclick={() => void trigger(sc)}>
                  <Play size={12} /> 立即运行
                </Button>
              </div>
            </div>
          </div>
        {/each}
      </div>
    {/if}
  </div>

  {#if editing}
    <Modal
      title={editing === 'new' ? '新建计划任务' : `编辑计划 · ${editing.name}`}
      onClose={() => (editing = null)}
      footer={modalFooter}
    >
      <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <Field label="名称">
          <input
            value={draft.name}
            oninput={(e) => (draft = { ...draft, name: e.currentTarget.value })}
            class="w-full"
            placeholder="例如：每日全库扫描"
          />
        </Field>
        <Field label="任务类型">
          <select
            value={draft.task_type}
            onchange={(e) => (draft = { ...draft, task_type: e.currentTarget.value })}
            class="w-full"
          >
            <option value="scan_library">扫描媒体库</option>
            <option value="feed_fetch">拉取全部订阅</option>
            <option value="cleanup">清理未引用资源</option>
          </select>
        </Field>
        <div class="sm:col-span-2">
          <Field label="Cron 表达式" hint="分 时 日 月 周">
            <input
              value={draft.cron}
              oninput={(e) => (draft = { ...draft, cron: e.currentTarget.value })}
              class="w-full font-mono"
              placeholder="0 3 * * *"
            />
          </Field>
          <div class="mt-2 flex flex-wrap gap-1.5">
            {#each cronPresets as preset (preset.cron)}
              <button
                class="chip {draft.cron === preset.cron ? 'chip--active' : ''}"
                onclick={() => (draft = { ...draft, cron: preset.cron })}
              >
                {preset.label}
              </button>
            {/each}
          </div>
        </div>
        <div class="sm:col-span-2">
          <Field
            label="任务参数"
            hint={draft.task_type === 'scan_library'
              ? 'JSON 对象；{"library_id":1} 只扫该库，{} 扫全部'
              : draft.task_type === 'feed_fetch'
                ? 'JSON 对象；{"feed_id":1} 只拉该源，{} 拉全部启用的源'
                : 'JSON 对象；cleanup 无需参数，留 {}'}
          >
            <textarea
              rows={4}
              value={draft.payload}
              oninput={(e) => (draft = { ...draft, payload: e.currentTarget.value })}
              class="w-full resize-none font-mono text-[11px] leading-5"></textarea>
          </Field>
        </div>
        <label class="flex items-center gap-1.5 text-[12px] text-ink-soft">
          <input
            type="checkbox"
            checked={draft.enabled}
            onchange={(e) => (draft = { ...draft, enabled: e.currentTarget.checked })}
          />
          启用该计划
        </label>
      </div>
      <div class="mt-4">
        <SectionTitle>提示</SectionTitle>
        <p class="text-[11px] leading-5 text-ink-mute">
          Cron 采用标准五段式。触发后任务进入持久化队列，由 Worker
          按优先级执行；计划本身不会阻塞服务。
        </p>
      </div>
    </Modal>
  {/if}
</div>
