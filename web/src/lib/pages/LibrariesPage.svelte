<script lang="ts">
  import {
    AlertTriangle,
    ArrowUp,
    FolderOpen,
    Info,
    Library as LibraryIcon,
    Pencil,
    Plus,
    RefreshCw,
    Scissors,
    Trash2,
  } from '@lucide/svelte';
  import { api, automationLabel, type Library, type Settings } from '../api';
  import PathTemplates from '../components/PathTemplates.svelte';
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
  import { templateSlots } from '../templates';
  import type { Snippet } from 'svelte';

  let { notify }: { notify: (text: string) => void } = $props();

  type Draft = {
    name: string;
    root_path: string;
    target_root: string;
    region: string;
    automation: string;
    move_mode: string;
    auto_organize: boolean;
    write_nfo: boolean;
    copy_resources: boolean;
    skip_patterns: string;
    trailer_pattern: string;
    min_file_size: number;
    templates: Record<string, string>;
  };

  function toDraft(lib: Library | null, defaults: Record<string, string> = {}): Draft {
    return {
      name: lib?.name ?? '',
      root_path: lib?.root_path ?? '',
      target_root: lib?.target_root ?? '',
      region: lib?.region ?? 'jp',
      automation: lib?.automation ?? 'register',
      move_mode: lib?.move_mode ?? 'move',
      auto_organize: lib?.auto_organize ?? false,
      write_nfo: lib?.write_nfo ?? true,
      copy_resources: lib?.copy_resources ?? true,
      skip_patterns: (lib?.skip_patterns ?? []).join('\n'),
      trailer_pattern: lib?.trailer_pattern ?? '',
      min_file_size: lib?.min_file_size ?? 0,
      // 新库直接带入全局默认，输入框里就是可编辑的真实模板，不必手打或靠灰色占位猜。
      templates: { ...(lib?.templates ?? defaults) },
    };
  }

  const moveModeLabels: Record<string, string> = {
    move: '移动',
    copy: '复制',
    hardlink: '硬链接',
    symlink: '软链接',
  };

  const regionOptions = [
    { value: 'jp', label: '日本', hint: '按番号识别，走日本站点刮削' },
    { value: 'cn', label: '国产', hint: '文件名【演员】提取，关键词切词，不外部刮削' },
    { value: 'western', label: '欧美', hint: '站点.日期.片名解析，走 ThePornDB' },
  ];

  const automationOptions = [
    { value: 'none', label: '不监控', hint: '只保留手动扫描' },
    { value: 'register', label: '仅登记', hint: '发现文件写入索引' },
    { value: 'scrape', label: '登记后刮削', hint: '自动抓取元数据' },
  ];

  const sideEffectFields = [
    ['auto_organize', '刮削后自动整理', '需全局也开启'],
    ['write_nfo', '写 NFO', '生成 Kodi 兼容元数据'],
    ['copy_resources', '复制海报 / 剧照', '随视频一同归档'],
  ] as const;

  let libs = $state<Library[]>([]);
  let settings = $state<Settings | null>(null);
  let editing = $state<Library | 'new' | null>(null);
  let draft = $state<Draft>(toDraft(null));
  let browsing = $state(false);
  let browsePath = $state('');
  let browseTarget = $state<'root_path' | 'target_root'>('root_path');
  let roots = $state<string[]>([]);
  let entries = $state<{ name: string; path: string; is_dir: boolean }[]>([]);
  let refresh = $state(0);
  let loading = $state(true);
  let loadError = $state('');

  const defaults = $derived(settings?.default_templates ?? {});

  $effect(() => {
    // refresh 是手动重载的扳机（与原 React 依赖数组语义一致）。
    void refresh;
    let cancelled = false;
    api<{ items: Library[] }>('/api/libraries')
      .then((res) => {
        if (cancelled) return;
        libs = res.items;
        loadError = '';
        loading = false;
      })
      .catch((err: Error) => {
        if (cancelled) return;
        loadError = err.message;
        loading = false;
      });
    api<Settings>('/api/config')
      .then((res) => {
        if (!cancelled) settings = res;
      })
      .catch((err: Error) => {
        if (!cancelled) notify(err.message);
      });
    return () => {
      cancelled = true;
    };
  });

  function openEditor(lib: Library | 'new'): void {
    editing = lib;
    draft = toDraft(lib === 'new' ? null : lib, settings?.default_templates ?? {});
  }

  async function save(): Promise<void> {
    if (draft.move_mode === 'move' && !draft.target_root.trim()) {
      notify('选择“移动”时必须指定整理目标位置');
      return;
    }
    const templates = Object.fromEntries(
      templateSlots
        .map((slot) => [slot.key, (draft.templates[slot.key] ?? '').trim()])
        .filter(([, value]) => value !== ''),
    );
    const payload = {
      name: draft.name,
      root_path: draft.root_path,
      target_root: draft.target_root.trim(),
      region: draft.region,
      automation: draft.automation,
      move_mode: draft.move_mode,
      auto_organize: draft.auto_organize,
      write_nfo: draft.write_nfo,
      copy_resources: draft.copy_resources,
      skip_patterns: draft.skip_patterns
        .split('\n')
        .map((v) => v.trim())
        .filter(Boolean),
      trailer_pattern: draft.trailer_pattern,
      min_file_size: draft.min_file_size,
      templates,
    };
    try {
      const res =
        editing === 'new'
          ? await api<{ warnings?: string[] }>('/api/libraries', {
              method: 'POST',
              body: JSON.stringify(payload),
            })
          : editing
            ? await api<{ warnings?: string[] }>(`/api/libraries/${editing.id}`, {
                method: 'PATCH',
                body: JSON.stringify(payload),
              })
            : null;
      editing = null;
      refresh += 1;
      notify(res?.warnings?.length ? `媒体库已保存；${res.warnings.join('；')}` : '媒体库已保存');
    } catch (err) {
      notify((err as Error).message);
    }
  }

  async function browse(path?: string): Promise<void> {
    try {
      const res = await api<{
        path: string;
        roots?: string[];
        entries: { name: string; path: string; is_dir: boolean }[];
      }>(`/api/files${path ? `?path=${encodeURIComponent(path)}` : ''}`);
      browsePath = res.path;
      roots = res.roots ?? [];
      entries = res.entries.filter((e) => e.is_dir);
    } catch (err) {
      notify((err as Error).message);
    }
  }

  const parentPath = (path: string) => {
    const trimmed = path.replace(/\/+$/, '');
    const index = trimmed.lastIndexOf('/');
    return index <= 0 ? '/' : trimmed.slice(0, index);
  };

  function openBrowser(field: 'root_path' | 'target_root'): void {
    browseTarget = field;
    browsing = true;
    void browse(draft[field].trim() || undefined);
  }

  function removeLib(lib: Library, description: Snippet): void {
    askConfirm({
      title: `删除媒体库「${lib.name}」？`,
      description,
      confirmLabel: '删除媒体库',
      action: async () => {
        try {
          const res = await api<{ deleted_media_files: number; orphan_metadata: number }>(
            `/api/libraries/${lib.id}`,
            { method: 'DELETE' },
          );
          refresh += 1;
          notify(
            `已删除媒体库，移除 ${res.deleted_media_files} 条文件索引${
              res.orphan_metadata > 0 ? `；现有 ${res.orphan_metadata} 个条目没有挂载文件` : ''
            }`,
          );
        } catch (err) {
          notify((err as Error).message);
        }
      },
    });
  }

  async function scanLib(lib: Library): Promise<void> {
    try {
      const res = await api<{ task_id: number }>(`/api/libraries/${lib.id}/scan`, {
        method: 'POST',
      });
      notify(`扫描任务 #${res.task_id} 已入队`);
    } catch (err) {
      notify((err as Error).message);
    }
  }

  function organizeLib(lib: Library, description: Snippet): void {
    askConfirm({
      title: `整理媒体库「${lib.name}」的全部文件？`,
      description,
      confirmLabel: '开始整理',
      action: async () => {
        try {
          const res = await api<{ queued: number; skipped: number }>(
            `/api/libraries/${lib.id}/organize`,
            { method: 'POST' },
          );
          notify(
            `已入队 ${res.queued} 个整理任务${res.skipped > 0 ? `；跳过 ${res.skipped} 个` : ''}`,
          );
        } catch (err) {
          notify((err as Error).message);
        }
      },
    });
  }
</script>

{#snippet emptyIcon()}
  <LibraryIcon size={20} />
{/snippet}

{#snippet editFooter()}
  <Button onclick={() => (editing = null)}>取消</Button>
  <Button variant="primary" onclick={() => void save()}>保存</Button>
{/snippet}

{#snippet browseFooter()}
  <Button onclick={() => (browsing = false)}>取消</Button>
  <Button
    variant="primary"
    onclick={() => {
      draft = { ...draft, [browseTarget]: browsePath };
      browsing = false;
    }}
  >
    选择当前目录
  </Button>
{/snippet}

{#snippet templatesBadge()}
  <Badge tone="slate">留空继承全局默认</Badge>
{/snippet}

<div class="flex h-full min-h-0 flex-col gap-4">
  <PageToolbar>
    <span class="flex items-center gap-2 text-[12.5px] text-ink-soft">
      <LibraryIcon size={15} class="text-accent-ink" />
      已登记 <span class="font-semibold text-ink">{libs.length}</span> 个媒体库
    </span>
    <span class="hidden text-[11px] text-ink-mute sm:inline">
      扫描目录、识别番号，并写入片库索引
    </span>
    <Button variant="primary" class="ml-auto" onclick={() => openEditor('new')}>
      <Plus size={14} /> 新建媒体库
    </Button>
  </PageToolbar>

  <div class="min-h-0 flex-1 overflow-y-auto">
    {#if loading && libs.length === 0}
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
    {:else if libs.length === 0}
      <div class="panel">
        <Empty text="还没有媒体库。新建一个库并扫描，即可把视频登记进片库。" icon={emptyIcon} />
      </div>
    {:else}
      <div class="entity-list">
        {#each libs as lib (lib.id)}
          {#snippet deleteLibDesc()}
            将移除该库的 <b>{lib.file_count ?? 0}</b> 条文件索引 （<b>{lib.metadata_count ?? 0}</b> 个关联条目仍保留在片库），
            磁盘文件与已落盘的 NFO、图片都不受影响。再次扫描该目录可重新登记。
          {/snippet}
          {#snippet organizeLibDesc()}
            将为该库已登记的 <b>{lib.file_count ?? 0}</b>
            个文件入队整理任务。{#if lib.move_mode === 'move'}当前为「移动」，文件会搬到 <b>
                {lib.target_root}
              </b>，原位置不再保留。{/if} 已在排队或运行中的相同整理任务会自动跳过。
          {/snippet}
          <div class="entity-row">
            <div class="entity-row__head">
              <span class="entity-icon">
                <FolderOpen size={18} />
              </span>
              <div class="entity-main">
                <div class="entity-title">
                  <span>{lib.name}</span>
                </div>
                <div class="entity-meta" title={lib.root_path}>
                  {lib.root_path}
                </div>
                {#if lib.target_root}
                  <div class="entity-sub" title={lib.target_root}>
                    整理至 {lib.target_root}
                  </div>
                {/if}
              </div>
              <div class="entity-actions">
                <IconButton title="编辑" onclick={() => openEditor(lib)}>
                  <Pencil size={13} />
                </IconButton>
                <IconButton title="删除" onclick={() => removeLib(lib, deleteLibDesc)}>
                  <Trash2 size={13} />
                </IconButton>
              </div>
            </div>

            <div class="entity-tags">
              <Badge
                tone={lib.region === 'western' ? 'amber' : lib.region === 'cn' ? 'green' : 'slate'}
              >
                {regionOptions.find((option) => option.value === lib.region)?.label ?? '日本'}
              </Badge>
              <Badge tone="blue" dot>
                {automationLabel(lib.automation)}
              </Badge>
              <Badge>{moveModeLabels[lib.move_mode] ?? lib.move_mode}</Badge>
              {#if lib.auto_organize}<Badge tone="green">自动整理</Badge>{/if}
              {#if lib.write_nfo}<Badge>写 NFO</Badge>{/if}
              {#if lib.copy_resources}<Badge>复制图片</Badge>{/if}
            </div>

            {#if lib.warnings?.length}
              <div class="warning-note">
                <AlertTriangle size={12} class="mt-0.5 shrink-0" />
                <span class="min-w-0">
                  {#each lib.warnings as warning (warning)}
                    <span class="block truncate" title={warning}>{warning}</span>
                  {/each}
                </span>
              </div>
            {/if}

            <div class="entity-stats">
              <div class="entity-stat">
                <div class="entity-stat__value">{lib.file_count ?? 0}</div>
                <div class="entity-stat__label">已登记文件</div>
              </div>
              <div class="entity-stat">
                <div class="entity-stat__value">{lib.metadata_count ?? 0}</div>
                <div class="entity-stat__label">关联条目</div>
              </div>
              <div class="entity-stat">
                <div class="entity-stat__value">
                  {lib.min_file_size > 0 ? `${Math.round(lib.min_file_size / 1048576)}M` : '关'}
                </div>
                <div class="entity-stat__label">最小体积</div>
              </div>
            </div>

            <div class="entity-foot">
              <span>{lib.trailer_pattern ? '已配置预告片过滤' : '未配置预告片过滤'}</span>
              <div class="entity-foot__actions">
                <Button onclick={() => organizeLib(lib, organizeLibDesc)}>
                  <Scissors size={13} /> 整理全库
                </Button>
                <Button onclick={() => void scanLib(lib)}>
                  <RefreshCw size={13} /> 扫描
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
      title={editing === 'new' ? '新建媒体库' : `编辑媒体库 · ${editing.name}`}
      onClose={() => (editing = null)}
      wide
      footer={editFooter}
    >
      <div class="mb-5">
        <SectionTitle>基础信息</SectionTitle>
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <Field label="名称">
            <input
              value={draft.name}
              oninput={(e) => (draft = { ...draft, name: e.currentTarget.value })}
              class="w-full"
              placeholder="例如：主片库"
            />
          </Field>
          <Field label="整理方式">
            <select
              value={draft.move_mode}
              onchange={(e) => (draft = { ...draft, move_mode: e.currentTarget.value })}
              class="w-full"
            >
              <option value="move">move · 移动</option>
              <option value="copy">copy · 复制</option>
              <option value="hardlink">hardlink · 硬链接</option>
              <option value="symlink">symlink · 软链接</option>
            </select>
          </Field>
          <Field label="片区" hint="决定扫描解析与刮削链路，建库后仍可修改">
            <select
              value={draft.region}
              onchange={(e) => (draft = { ...draft, region: e.currentTarget.value })}
              class="w-full"
            >
              {#each regionOptions as option (option.value)}
                <option value={option.value}>{option.label} · {option.hint}</option>
              {/each}
            </select>
          </Field>
          <div class="sm:col-span-2">
            <Field label="扫描根目录" hint="绝对路径，且必须位于安全目录内">
              <div class="flex gap-1.5">
                <input
                  value={draft.root_path}
                  oninput={(e) => (draft = { ...draft, root_path: e.currentTarget.value })}
                  class="min-w-0 flex-1 font-mono text-[12px]"
                  placeholder="/media/library"
                />
                <Button onclick={() => openBrowser('root_path')}>浏览</Button>
              </div>
            </Field>
          </div>
          <div class="sm:col-span-2">
            <Field
              label="整理目标位置"
              hint={draft.move_mode === 'move' ? '“移动”必填' : '可选，留空沿用根目录'}
            >
              <div class="flex gap-1.5">
                <input
                  value={draft.target_root}
                  oninput={(e) => (draft = { ...draft, target_root: e.currentTarget.value })}
                  class="min-w-0 flex-1 font-mono text-[12px]"
                  placeholder="/media/organized"
                />
                <Button onclick={() => openBrowser('target_root')}>浏览</Button>
              </div>
            </Field>
          </div>
          <div
            class="rounded-lg border border-line/60 bg-canvas/40 px-3 py-2 text-[10.5px] leading-5 text-ink-mute sm:col-span-2"
          >
            整理方式只决定落盘动作，扫描本身不会搬动文件。要让文件进入整理目标位置，可在库卡片点
            「整理全库」，或同时开启全局与本库的「刮削后自动整理」。
          </div>
          <div class="sm:col-span-2">
            <Field label="自动化级别">
              <div class="grid grid-cols-1 gap-2 sm:grid-cols-3">
                {#each automationOptions as option (option.value)}
                  <button
                    class="choice {draft.automation === option.value ? 'choice--active' : ''}"
                    onclick={() => (draft = { ...draft, automation: option.value })}
                  >
                    <div class="text-[12px] font-medium text-ink">{option.label}</div>
                    <div class="mt-0.5 text-[10.5px] text-ink-mute">{option.hint}</div>
                  </button>
                {/each}
              </div>
            </Field>
          </div>
        </div>
      </div>

      <div class="mb-5">
        <SectionTitle>副作用</SectionTitle>
        <div class="grid grid-cols-1 gap-2 sm:grid-cols-3">
          {#each sideEffectFields as [key, label, hint] (key)}
            <label
              class="choice flex cursor-pointer items-start gap-2.5 {draft[key]
                ? 'choice--active'
                : ''}"
            >
              <input
                type="checkbox"
                checked={draft[key]}
                onchange={(e) => (draft = { ...draft, [key]: e.currentTarget.checked })}
                class="mt-0.5"
              />
              <span>
                <span class="block text-[12px] font-medium text-ink">{label}</span>
                <span class="block text-[10.5px] text-ink-mute">{hint}</span>
              </span>
            </label>
          {/each}
        </div>
      </div>

      <div class="mb-5">
        <SectionTitle>识别规则</SectionTitle>
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <Field label="跳过正则" hint="每行一条，命中文件名即跳过">
            <textarea
              rows={3}
              value={draft.skip_patterns}
              oninput={(e) => (draft = { ...draft, skip_patterns: e.currentTarget.value })}
              class="w-full resize-none font-mono text-[11px]"></textarea>
          </Field>
          <Field label="预告片正则" hint="命中文件名不入库">
            <input
              value={draft.trailer_pattern}
              oninput={(e) => (draft = { ...draft, trailer_pattern: e.currentTarget.value })}
              class="w-full font-mono text-[11px]"
            />
          </Field>
          <Field label="最小文件体积" hint="字节，0 表示不限制">
            <input
              type="number"
              value={draft.min_file_size}
              oninput={(e) => (draft = { ...draft, min_file_size: Number(e.currentTarget.value) })}
              class="w-full"
            />
          </Field>
        </div>
      </div>

      <div>
        <SectionTitle right={templatesBadge}>路径模板</SectionTitle>
        <PathTemplates
          value={draft.templates}
          {defaults}
          onchange={(templates) => (draft = { ...draft, templates })}
          allowEmpty
          emptyHint="留空则使用设置页的全局默认模板"
        />
      </div>
    </Modal>
  {/if}

  {#if browsing}
    <Modal title="选择目录" onClose={() => (browsing = false)} footer={browseFooter}>
      <div class="mb-2 flex flex-wrap items-center gap-1.5">
        <span class="text-[11px] text-ink-mute">安全目录根</span>
        {#if roots.length > 0}
          {#each roots as root (root)}
            <Button size="sm" class="font-mono" onclick={() => void browse(root)}>
              {root}
            </Button>
          {/each}
        {:else}
          <span class="text-[11px] text-ink-mute">未限制（ALLOW_ALL）</span>
        {/if}
      </div>
      <div class="mb-2 flex items-center gap-2">
        <Button
          size="sm"
          onclick={() => void browse(parentPath(browsePath))}
          disabled={!browsePath || browsePath === '/'}
        >
          <ArrowUp size={12} /> 上一级
        </Button>
        <span
          class="min-w-0 flex-1 truncate rounded-lg border border-line bg-canvas/40 px-2.5 py-1 font-mono text-[11px] text-ink-soft"
        >
          {browsePath || '安全目录根'}
        </span>
      </div>
      <div class="max-h-72 overflow-y-auto rounded-xl border border-line">
        {#each entries as entry (entry.path)}
          <button
            class="flex w-full items-center gap-2 border-b border-line/60 px-3 py-2 text-left font-mono text-[12px] text-ink-soft transition-colors last:border-0 hover:bg-tint-strong hover:text-ink"
            onclick={() => void browse(entry.path)}
          >
            <FolderOpen size={13} class="text-accent-ink/80" />
            <span class="truncate">{entry.name}/</span>
          </button>
        {/each}
        {#if entries.length === 0}
          <div class="px-3 py-8 text-center text-[12px] text-ink-mute">没有子目录</div>
        {/if}
      </div>
      <div class="mt-2 flex items-center gap-2 text-[11px] text-ink-mute">
        <Info size={12} /> 仅显示目录，当前目录可被直接选择。
      </div>
    </Modal>
  {/if}
</div>
