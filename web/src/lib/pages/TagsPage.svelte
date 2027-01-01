<script lang="ts">
  import { tick } from 'svelte';
  import {
    Building2,
    Check,
    EyeOff,
    Merge,
    Pencil,
    Plus,
    Scissors,
    Tag as TagIcon,
    X,
  } from '@lucide/svelte';
  import { api, query, type Page, type Studio, type Tag } from '../api';
  import Badge, { type Tone } from '../components/ui/Badge.svelte';
  import Button from '../components/ui/Button.svelte';
  import Empty from '../components/ui/Empty.svelte';
  import ErrorState from '../components/ui/ErrorState.svelte';
  import Field from '../components/ui/Field.svelte';
  import IconButton from '../components/ui/IconButton.svelte';
  import Loading from '../components/ui/Loading.svelte';
  import Modal from '../components/ui/Modal.svelte';
  import PageToolbar from '../components/ui/PageToolbar.svelte';
  import SearchField from '../components/ui/SearchField.svelte';
  import { askConfirm } from '../confirm.svelte.ts';

  let { notify }: { notify: (text: string) => void } = $props();

  const scopes = [
    { value: 'global', label: '全局' },
    { value: 'jp', label: '日系' },
    { value: 'cn', label: '国产' },
    { value: 'western', label: '欧美' },
  ];

  const statusMeta: Record<string, { label: string; tone: Tone }> = {
    pending: { label: '待审核', tone: 'amber' },
    active: { label: '已启用', tone: 'green' },
    hidden: { label: '已隐藏', tone: 'slate' },
  };

  const statusFilters = [
    { value: 'pending', label: '待审核' },
    { value: 'active', label: '已启用' },
    { value: 'hidden', label: '已隐藏' },
    { value: '', label: '全部' },
  ];

  const scopeLabel = (scope: string) => scopes.find((item) => item.value === scope)?.label ?? scope;

  const splitAliases = (text: string) =>
    text
      .split(/[,，、\n]/)
      .map((value) => value.trim())
      .filter(Boolean);

  const emptyForm = {
    label_zh: '',
    label_en: '',
    scope: 'global',
    status: 'active',
    aliases: '',
    alias: '',
  };

  // 标签管理：审核自动建档的 pending 标签、合并同义写法、维护多语言别名。
  let items = $state<Tag[]>([]);
  let status = $state('pending');
  let search = $state('');
  let applied = $state('');
  let loading = $state(true);
  let error = $state('');
  let refresh = $state(0);
  let busy = $state(false);
  let creating = $state(false);
  let editing = $state<Tag | null>(null);
  let merging = $state<Tag | null>(null);
  let targets = $state<Tag[]>([]);
  let targetID = $state(0);
  let form = $state(emptyForm);
  let kind = $state<'tags' | 'studios'>('tags');
  let splitting = $state<Tag | null>(null);
  let splitForm = $state({
    label_zh: '',
    label_en: '',
    scope: 'global',
    aliases: '',
    metadata_ids: '',
  });
  let studios = $state<Studio[]>([]);
  let studioEditing = $state<Studio | null>(null);
  let studioMerging = $state<Studio | null>(null);
  let studioTargetID = $state(0);
  let studioAlias = $state('');
  let labelZhInput = $state<HTMLInputElement | null>(null);
  let splitZhInput = $state<HTMLInputElement | null>(null);

  // 程序式聚焦替代 autofocus（svelte a11y_autofocus）：等 Overlay 的初始焦点
  // 落定后，再把焦点交给弹窗首个输入框。
  $effect(() => {
    const el = labelZhInput;
    if (el) void tick().then(() => el.focus());
  });
  $effect(() => {
    const el = splitZhInput;
    if (el) void tick().then(() => el.focus());
  });

  const rows = $derived(
    items.map((tag) => ({
      tag,
      meta: statusMeta[tag.status] ?? { label: tag.status, tone: 'slate' as Tone },
    })),
  );

  // 输入停顿后再查，避免每敲一个字打一次接口。
  $effect(() => {
    const q = search;
    const timer = setTimeout(() => (applied = q.trim()), 280);
    return () => clearTimeout(timer);
  });

  $effect(() => {
    void refresh;
    let cancelled = false;
    api<Page<Tag>>(`/api/tags${query({ status, q: applied, limit: 300 })}`)
      .then((res) => {
        if (cancelled) return;
        items = res.items ?? [];
        error = '';
      })
      .catch((err: Error) => {
        if (cancelled) return;
        error = err.message;
      })
      .finally(() => {
        if (!cancelled) loading = false;
      });
    return () => {
      cancelled = true;
    };
  });

  $effect(() => {
    if (kind !== 'studios') return;
    void refresh;
    let cancelled = false;
    api<Page<Studio>>(`/api/studios${query({ q: applied, limit: 300 })}`)
      .then((res) => {
        if (cancelled) return;
        studios = res.items ?? [];
        error = '';
      })
      .catch((err: Error) => {
        if (cancelled) return;
        error = err.message;
      })
      .finally(() => {
        if (!cancelled) loading = false;
      });
    return () => {
      cancelled = true;
    };
  });

  function switchKind(next: 'tags' | 'studios'): void {
    kind = next;
    loading = true;
    error = '';
  }

  async function patch(tag: Tag, body: Record<string, unknown>, hint: string): Promise<void> {
    try {
      await api<Tag>(`/api/tags/${tag.id}`, { method: 'PATCH', body: JSON.stringify(body) });
      notify(hint);
      refresh += 1;
    } catch (err) {
      notify((err as Error).message);
    }
  }

  function hide(tag: Tag): void {
    askConfirm({
      title: `隐藏标签「${tag.label_zh}」？`,
      description: '隐藏后不再出现在分类导航，条目上已有的关联会保留。',
      confirmLabel: '隐藏',
      danger: false,
      action: () => patch(tag, { status: 'hidden' }, '标签已隐藏'),
    });
  }

  function openEdit(tag: Tag): void {
    editing = tag;
    form = {
      ...emptyForm,
      label_zh: tag.label_zh,
      label_en: tag.label_en,
      scope: tag.scope,
      status: tag.status,
    };
  }

  async function saveEdit(): Promise<void> {
    if (!editing) return;
    busy = true;
    try {
      const updated = await api<Tag>(`/api/tags/${editing.id}`, {
        method: 'PATCH',
        body: JSON.stringify({
          label_zh: form.label_zh.trim(),
          label_en: form.label_en.trim(),
          scope: form.scope,
          status: form.status,
        }),
      });
      editing = updated;
      form = {
        ...form,
        label_zh: updated.label_zh,
        label_en: updated.label_en,
        scope: updated.scope,
        status: updated.status,
      };
      notify('标签已保存，旧写法已保留为别名');
      refresh += 1;
    } catch (err) {
      notify((err as Error).message);
    } finally {
      busy = false;
    }
  }

  async function addAlias(): Promise<void> {
    if (!editing || !form.alias.trim()) return;
    try {
      const updated = await api<Tag>(`/api/tags/${editing.id}/aliases`, {
        method: 'POST',
        body: JSON.stringify({ alias: form.alias.trim(), action: 'attach' }),
      });
      editing = updated;
      form = { ...form, alias: '' };
      refresh += 1;
    } catch (err) {
      notify((err as Error).message);
    }
  }

  async function removeAlias(alias: string): Promise<void> {
    if (!editing) return;
    try {
      const updated = await api<Tag>(`/api/tags/${editing.id}/aliases`, {
        method: 'POST',
        body: JSON.stringify({ alias, action: 'detach' }),
      });
      editing = updated;
      refresh += 1;
    } catch (err) {
      notify((err as Error).message);
    }
  }

  function openMerge(tag: Tag): void {
    merging = tag;
    targetID = 0;
    targets = [];
    api<Page<Tag>>(`/api/tags${query({ status: 'active', limit: 300 })}`)
      .then((res) => (targets = (res.items ?? []).filter((item) => item.id !== tag.id)))
      .catch((err: Error) => notify(err.message));
  }

  function submitMerge(): void {
    if (!merging || !targetID) return;
    const source = merging;
    const target = targets.find((item) => item.id === targetID);
    askConfirm({
      title: `把「${source.label_zh}」合并进「${target?.label_zh ?? targetID}」？`,
      description: '条目关联与别名都会转移到目标标签，源标签随即删除，合并后无法撤销。',
      confirmLabel: '合并',
      danger: false,
      action: async () => {
        await api(`/api/tags/${source.id}/merge`, {
          method: 'POST',
          body: JSON.stringify({ target_id: targetID }),
        });
        merging = null;
        refresh += 1;
        notify('标签已合并');
      },
    });
  }

  async function create(): Promise<void> {
    if (!form.label_zh.trim()) {
      notify('中文名不能为空');
      return;
    }
    busy = true;
    try {
      await api<Tag>('/api/tags', {
        method: 'POST',
        body: JSON.stringify({
          label_zh: form.label_zh.trim(),
          label_en: form.label_en.trim(),
          scope: form.scope,
          aliases: splitAliases(form.aliases),
        }),
      });
      creating = false;
      form = emptyForm;
      refresh += 1;
      notify('标签已创建');
    } catch (err) {
      notify((err as Error).message);
    } finally {
      busy = false;
    }
  }

  function openSplit(tag: Tag): void {
    splitting = tag;
    splitForm = { label_zh: '', label_en: '', scope: tag.scope, aliases: '', metadata_ids: '' };
  }

  async function submitSplit(): Promise<void> {
    if (!splitting) return;
    if (!splitForm.label_zh.trim()) {
      notify('新标签的中文名不能为空');
      return;
    }
    const source = splitting;
    // 条目 ID 允许用逗号/空格混写，非法片段直接忽略。
    const metadataIDs = splitForm.metadata_ids
      .split(/[\s,，]+/)
      .map((value) => Number(value))
      .filter((value) => Number.isInteger(value) && value > 0);
    busy = true;
    try {
      await api<Tag>(`/api/tags/${source.id}/split`, {
        method: 'POST',
        body: JSON.stringify({
          label_zh: splitForm.label_zh.trim(),
          label_en: splitForm.label_en.trim(),
          scope: splitForm.scope,
          aliases: splitAliases(splitForm.aliases),
          metadata_ids: metadataIDs,
        }),
      });
      splitting = null;
      refresh += 1;
      notify(`已从「${source.label_zh}」拆出新标签`);
    } catch (err) {
      notify((err as Error).message);
    } finally {
      busy = false;
    }
  }

  async function studioAliasAction(
    studio: Studio,
    alias: string,
    action: 'attach' | 'detach',
  ): Promise<void> {
    try {
      const updated = await api<Studio>(`/api/studios/${studio.id}/aliases`, {
        method: 'POST',
        body: JSON.stringify({ alias, action }),
      });
      studioEditing = updated;
      studioAlias = '';
      refresh += 1;
    } catch (err) {
      notify((err as Error).message);
    }
  }

  function submitStudioMerge(): void {
    if (!studioMerging || !studioTargetID) return;
    const source = studioMerging;
    const target = studios.find((item) => item.id === studioTargetID);
    askConfirm({
      title: `把「${source.name}」合并进「${target?.name ?? studioTargetID}」？`,
      description: '条目上的厂牌会改写成目标规范名，别名一并迁移，合并后无法撤销。',
      confirmLabel: '合并',
      danger: false,
      action: async () => {
        await api('/api/studios/merge', {
          method: 'POST',
          body: JSON.stringify({ target_id: studioTargetID, source_id: source.id }),
        });
        studioMerging = null;
        refresh += 1;
        notify('厂牌已合并');
      },
    });
  }
</script>

{#snippet studiosEmptyIcon()}
  <Building2 size={20} />
{/snippet}

{#snippet tagsEmptyIcon()}
  <TagIcon size={20} />
{/snippet}

{#snippet createFooter()}
  <Button onclick={() => (creating = false)}>取消</Button>
  <Button variant="primary" onclick={() => void create()} disabled={busy}>创建</Button>
{/snippet}

{#snippet editFooter()}
  <Button onclick={() => (editing = null)}>关闭</Button>
  <Button variant="primary" onclick={() => void saveEdit()} disabled={busy}>保存</Button>
{/snippet}

{#snippet mergeFooter()}
  <Button onclick={() => (merging = null)}>取消</Button>
  <Button variant="primary" onclick={submitMerge} disabled={!targetID}>下一步</Button>
{/snippet}

{#snippet splitFooter()}
  <Button onclick={() => (splitting = null)}>取消</Button>
  <Button variant="primary" onclick={() => void submitSplit()} disabled={busy}>拆分</Button>
{/snippet}

{#snippet studioEditFooter()}
  <Button onclick={() => (studioEditing = null)}>关闭</Button>
{/snippet}

{#snippet studioMergeFooter()}
  <Button onclick={() => (studioMerging = null)}>取消</Button>
  <Button variant="primary" onclick={submitStudioMerge} disabled={!studioTargetID}>下一步</Button>
{/snippet}

<div class="flex h-full min-h-0 flex-col gap-4">
  <PageToolbar>
    <span class="flex items-center gap-2 text-[12.5px] text-ink-soft">
      {#if kind === 'tags'}
        <TagIcon size={15} class="text-accent-ink" />
      {:else}
        <Building2 size={15} class="text-accent-ink" />
      {/if}
      {kind === 'tags'
        ? '审核自动建档的标签，合并同义写法并维护别名'
        : '厂牌规范名与别名：合并同义写法，条目上统一存规范名'}
    </span>
    <div class="flex shrink-0 items-center gap-1">
      <Button
        size="sm"
        variant={kind === 'tags' ? 'primary' : undefined}
        onclick={() => switchKind('tags')}
      >
        标签
      </Button>
      <Button
        size="sm"
        variant={kind === 'studios' ? 'primary' : undefined}
        onclick={() => switchKind('studios')}
      >
        厂牌
      </Button>
    </div>
    <div class="ml-auto flex w-full items-center gap-2 sm:w-auto">
      <SearchField
        value={search}
        onchange={(value) => (search = value)}
        placeholder={kind === 'tags' ? '搜索标签或别名…' : '搜索厂牌或别名…'}
        class="w-full sm:w-56"
      />
      {#if kind === 'tags'}
        <Button variant="primary" onclick={() => (creating = true)}>
          <Plus size={13} /> 新建标签
        </Button>
      {/if}
    </div>
  </PageToolbar>

  {#if kind === 'tags'}
    <div class="flex shrink-0 flex-wrap gap-1.5">
      {#each statusFilters as item (item.value || 'all')}
        <Button
          size="sm"
          variant={item.value === status ? 'primary' : undefined}
          onclick={() => (status = item.value)}
        >
          {item.label}
        </Button>
      {/each}
    </div>
  {/if}

  <div class="panel min-h-0 flex-1 overflow-y-auto p-4">
    {#if kind === 'studios'}
      {#if loading && studios.length === 0}
        <Loading />
      {:else if error}
        <ErrorState text={error} onRetry={() => (refresh += 1)} />
      {:else if studios.length === 0}
        <Empty
          text="还没有登记厂牌，刮削或关键词命中厂牌后会自动出现在这里"
          icon={studiosEmptyIcon}
        />
      {:else}
        <div class="flex flex-col gap-2">
          {#each studios as studio (studio.id)}
            <div
              class="flex flex-col gap-2 rounded-xl border border-line bg-tint px-3 py-2.5 sm:flex-row sm:items-center"
            >
              <div class="min-w-0 flex-1">
                <div class="flex flex-wrap items-center gap-1.5">
                  <span class="truncate text-[12.5px] text-ink" title={studio.name}>
                    {studio.name}
                  </span>
                  <Badge>{studio.count} 部</Badge>
                </div>
                <div
                  class="mt-1 truncate text-[10.5px] text-ink-mute"
                  title={studio.aliases.join(' / ')}
                >
                  {studio.aliases.length ? `别名：${studio.aliases.join(' / ')}` : '无别名'}
                </div>
              </div>
              <div class="flex shrink-0 items-center gap-1">
                <IconButton
                  title="编辑别名"
                  onclick={() => {
                    studioAlias = '';
                    studioEditing = studio;
                  }}
                >
                  <Pencil size={13} />
                </IconButton>
                <IconButton
                  title="合并到其他厂牌"
                  onclick={() => {
                    studioTargetID = 0;
                    studioMerging = studio;
                  }}
                >
                  <Merge size={13} />
                </IconButton>
              </div>
            </div>
          {/each}
        </div>
      {/if}
    {:else if loading && items.length === 0}
      <Loading />
    {:else if error}
      <ErrorState text={error} onRetry={() => (refresh += 1)} />
    {:else if items.length === 0}
      <Empty
        text={status === 'pending' ? '没有待审核的标签' : '这一筛选下没有标签'}
        icon={tagsEmptyIcon}
      />
    {:else}
      <div class="flex flex-col gap-2">
        {#each rows as { tag, meta } (tag.id)}
          <div
            class="flex flex-col gap-2 rounded-xl border border-line bg-tint px-3 py-2.5 sm:flex-row sm:items-center"
          >
            <div class="min-w-0 flex-1">
              <div class="flex flex-wrap items-center gap-1.5">
                <span class="truncate text-[12.5px] text-ink" title={tag.label_zh}>
                  {tag.label_zh}
                </span>
                {#if tag.label_en}
                  <span class="truncate text-[11px] text-ink-mute">{tag.label_en}</span>
                {/if}
                <Badge tone={meta.tone}>{meta.label}</Badge>
                <Badge tone="blue">{scopeLabel(tag.scope)}</Badge>
                <Badge>{tag.count} 部</Badge>
              </div>
              <div
                class="mt-1 truncate text-[10.5px] text-ink-mute"
                title={tag.aliases.join(' / ')}
              >
                {tag.aliases.length ? `别名：${tag.aliases.join(' / ')}` : '无别名'}
              </div>
            </div>
            <div class="flex shrink-0 items-center gap-1">
              {#if tag.status !== 'active'}
                <IconButton
                  title="审核通过"
                  onclick={() => void patch(tag, { status: 'active' }, '标签已通过审核')}
                >
                  <Check size={13} />
                </IconButton>
              {/if}
              {#if tag.status === 'active'}
                <IconButton title="隐藏" onclick={() => hide(tag)}>
                  <EyeOff size={13} />
                </IconButton>
              {/if}
              <IconButton title="重命名与别名" onclick={() => openEdit(tag)}>
                <Pencil size={13} />
              </IconButton>
              <IconButton title="合并到其他标签" onclick={() => openMerge(tag)}>
                <Merge size={13} />
              </IconButton>
              <IconButton title="拆分为新标签" onclick={() => openSplit(tag)}>
                <Scissors size={13} />
              </IconButton>
            </div>
          </div>
        {/each}
      </div>
    {/if}
  </div>

  {#if creating}
    <Modal title="新建标签" onClose={() => (creating = false)} footer={createFooter}>
      <div class="flex flex-col gap-3">
        <Field label="中文名" hint="必填，展示与导航都用它">
          <input
            bind:this={labelZhInput}
            value={form.label_zh}
            oninput={(event) => (form = { ...form, label_zh: event.currentTarget.value })}
            class="w-full"
          />
        </Field>
        <Field label="英文名" hint="选填">
          <input
            value={form.label_en}
            oninput={(event) => (form = { ...form, label_en: event.currentTarget.value })}
            class="w-full"
          />
        </Field>
        <Field label="作用域">
          <select
            value={form.scope}
            onchange={(event) => (form = { ...form, scope: event.currentTarget.value })}
            class="w-full"
          >
            {#each scopes as item (item.value)}
              <option value={item.value}>{item.label}</option>
            {/each}
          </select>
        </Field>
        <Field label="别名" hint="逗号或换行分隔，命中即归一到这条标签">
          <textarea
            value={form.aliases}
            oninput={(event) => (form = { ...form, aliases: event.currentTarget.value })}
            rows={3}
            class="w-full"></textarea>
        </Field>
      </div>
    </Modal>
  {/if}

  {#if editing}
    <Modal
      title={`编辑标签「${editing.label_zh}」`}
      onClose={() => (editing = null)}
      footer={editFooter}
    >
      <div class="flex flex-col gap-3">
        <Field label="中文名" hint={`当前关联 ${editing.count} 部`}>
          <input
            value={form.label_zh}
            oninput={(event) => (form = { ...form, label_zh: event.currentTarget.value })}
            class="w-full"
          />
        </Field>
        <Field label="英文名" hint="选填">
          <input
            value={form.label_en}
            oninput={(event) => (form = { ...form, label_en: event.currentTarget.value })}
            class="w-full"
          />
        </Field>
        <div class="grid grid-cols-2 gap-2">
          <Field label="作用域">
            <select
              value={form.scope}
              onchange={(event) => (form = { ...form, scope: event.currentTarget.value })}
              class="w-full"
            >
              {#each scopes as item (item.value)}
                <option value={item.value}>{item.label}</option>
              {/each}
            </select>
          </Field>
          <Field label="状态">
            <select
              value={form.status}
              onchange={(event) => (form = { ...form, status: event.currentTarget.value })}
              class="w-full"
            >
              <option value="pending">待审核</option>
              <option value="active">已启用</option>
              <option value="hidden">已隐藏</option>
            </select>
          </Field>
        </div>
        <Field label="别名" hint="命中别名时归一到这条标签">
          <div class="flex flex-wrap gap-1.5">
            {#each editing.aliases as alias (alias)}
              <span
                class="flex items-center gap-1 rounded-lg border border-line bg-canvas/60 px-2 py-1 text-[11px] text-ink-soft"
              >
                {alias}
                <button
                  type="button"
                  class="text-ink-mute transition-colors hover:text-rose-ink"
                  onclick={() => void removeAlias(alias)}
                  aria-label={`删除别名 ${alias}`}
                >
                  <X size={11} />
                </button>
              </span>
            {/each}
            {#if editing.aliases.length === 0}
              <span class="text-[11px] text-ink-mute">暂无别名</span>
            {/if}
          </div>
          <div class="mt-1.5 flex items-center gap-1.5">
            <input
              bind:value={form.alias}
              onkeydown={(event) => {
                if (event.key === 'Enter') {
                  event.preventDefault();
                  void addAlias();
                }
              }}
              placeholder="新增别名后回车"
              aria-label="新增别名"
              class="min-w-0 flex-1"
            />
            <Button size="sm" onclick={() => void addAlias()} disabled={!form.alias.trim()}>
              <Plus size={12} /> 添加
            </Button>
          </div>
        </Field>
      </div>
    </Modal>
  {/if}

  {#if merging}
    <Modal
      title={`合并标签「${merging.label_zh}」`}
      onClose={() => (merging = null)}
      footer={mergeFooter}
    >
      <Field label="合并到" hint="只列出已启用的标签">
        <select
          value={targetID}
          onchange={(event) => (targetID = Number(event.currentTarget.value))}
          class="w-full"
        >
          <option value={0}>选择目标标签…</option>
          {#each targets as item (item.id)}
            <option value={item.id}>
              {item.label_zh}{item.label_en ? `（${item.label_en}）` : ''} · {item.count} 部
            </option>
          {/each}
        </select>
      </Field>
      <p class="mt-2 text-[11px] leading-5 text-ink-mute">
        合并会改写全部条目关联、吸收源标签的别名，然后删除源标签，无法撤销。
      </p>
    </Modal>
  {/if}

  {#if splitting}
    <Modal
      title={`拆分标签「${splitting.label_zh}」`}
      onClose={() => (splitting = null)}
      footer={splitFooter}
    >
      <div class="flex flex-col gap-3">
        <p class="text-[11px] leading-5 text-ink-mute">
          会新建一条启用状态的规范词，并把填写的别名与条目关联从源标签迁过去；源标签其余部分保持不变。
        </p>
        <Field label="新标签中文名" hint="必填">
          <input
            bind:this={splitZhInput}
            value={splitForm.label_zh}
            oninput={(event) => (splitForm = { ...splitForm, label_zh: event.currentTarget.value })}
            class="w-full"
          />
        </Field>
        <Field label="英文名" hint="选填">
          <input
            value={splitForm.label_en}
            oninput={(event) => (splitForm = { ...splitForm, label_en: event.currentTarget.value })}
            class="w-full"
          />
        </Field>
        <div class="grid grid-cols-2 gap-2">
          <Field label="作用域">
            <select
              value={splitForm.scope}
              onchange={(event) => (splitForm = { ...splitForm, scope: event.currentTarget.value })}
              class="w-full"
            >
              {#each scopes as item (item.value)}
                <option value={item.value}>{item.label}</option>
              {/each}
            </select>
          </Field>
          <Field label="迁移条目 ID" hint="逗号分隔，可留空">
            <input
              value={splitForm.metadata_ids}
              oninput={(event) =>
                (splitForm = { ...splitForm, metadata_ids: event.currentTarget.value })}
              class="w-full"
              placeholder="如 12,15"
            />
          </Field>
        </div>
        <Field label="迁移的别名" hint="逗号或换行分隔，命中即归一到新标签">
          <textarea
            value={splitForm.aliases}
            oninput={(event) => (splitForm = { ...splitForm, aliases: event.currentTarget.value })}
            rows={2}
            class="w-full"></textarea>
        </Field>
      </div>
    </Modal>
  {/if}

  {#if studioEditing}
    <Modal
      title={`编辑厂牌「${studioEditing.name}」`}
      onClose={() => (studioEditing = null)}
      footer={studioEditFooter}
    >
      <Field label="别名" hint={`当前关联 ${studioEditing.count} 部；命中别名时归一到这条厂牌`}>
        <div class="flex flex-wrap gap-1.5">
          {#each studioEditing.aliases as alias (alias)}
            <span
              class="flex items-center gap-1 rounded-lg border border-line bg-canvas/60 px-2 py-1 text-[11px] text-ink-soft"
            >
              {alias}
              <button
                type="button"
                class="text-ink-mute transition-colors hover:text-rose-ink"
                onclick={() => {
                  const studio = studioEditing;
                  if (studio) void studioAliasAction(studio, alias, 'detach');
                }}
                aria-label={`删除别名 ${alias}`}
              >
                <X size={11} />
              </button>
            </span>
          {/each}
          {#if studioEditing.aliases.length === 0}
            <span class="text-[11px] text-ink-mute">暂无别名</span>
          {/if}
        </div>
        <div class="mt-1.5 flex items-center gap-1.5">
          <input
            bind:value={studioAlias}
            onkeydown={(event) => {
              if (event.key === 'Enter') {
                event.preventDefault();
                const studio = studioEditing;
                if (studioAlias.trim() && studio) {
                  void studioAliasAction(studio, studioAlias.trim(), 'attach');
                }
              }
            }}
            placeholder="新增别名后回车"
            aria-label="新增厂牌别名"
            class="min-w-0 flex-1"
          />
          <Button
            size="sm"
            onclick={() => {
              const studio = studioEditing;
              if (studioAlias.trim() && studio)
                void studioAliasAction(studio, studioAlias.trim(), 'attach');
            }}
            disabled={!studioAlias.trim()}
          >
            <Plus size={12} /> 添加
          </Button>
        </div>
      </Field>
    </Modal>
  {/if}

  {#if studioMerging}
    <Modal
      title={`合并厂牌「${studioMerging.name}」`}
      onClose={() => (studioMerging = null)}
      footer={studioMergeFooter}
    >
      <Field label="合并到" hint="只列出当前筛选结果里的其他厂牌">
        <select
          value={studioTargetID}
          onchange={(event) => (studioTargetID = Number(event.currentTarget.value))}
          class="w-full"
        >
          <option value={0}>选择目标厂牌…</option>
          {#each studios.filter((item) => item.id !== studioMerging?.id) as item (item.id)}
            <option value={item.id}>
              {item.name} · {item.count} 部
            </option>
          {/each}
        </select>
      </Field>
      <p class="mt-2 text-[11px] leading-5 text-ink-mute">
        合并会把条目上的厂牌改写成目标规范名、吸收来源别名，然后删除来源厂牌，无法撤销。
      </p>
    </Modal>
  {/if}
</div>
