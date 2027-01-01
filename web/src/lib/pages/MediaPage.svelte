<script lang="ts">
  import { SvelteSet } from 'svelte/reactivity';
  import { ExternalLink, FileVideo, RefreshCw, Scissors, Trash2, Unlink } from '@lucide/svelte';
  import { api, query, shortTime, sizeText, type Library, type MediaFile, type Page } from '../api';
  import Badge from '../components/ui/Badge.svelte';
  import Button from '../components/ui/Button.svelte';
  import Empty from '../components/ui/Empty.svelte';
  import IconButton from '../components/ui/IconButton.svelte';
  import PageToolbar from '../components/ui/PageToolbar.svelte';
  import SearchField from '../components/ui/SearchField.svelte';
  import Loading from '../components/ui/Loading.svelte';
  import ErrorState from '../components/ui/ErrorState.svelte';
  import { askConfirm } from '../confirm.svelte.ts';
  import { setParams, urlParams } from '../urlState.svelte.ts';
  import { navigate } from '../shell.svelte.ts';

  let { notify }: { notify: (text: string) => void } = $props();

  const contentTypeOptions = [
    { value: '', label: '全部类型' },
    { value: 'censored', label: '有码' },
    { value: 'uncensored', label: '无码' },
  ];

  const regionOptions = [
    { value: '', label: '全部产地' },
    { value: 'jp', label: '日本' },
    { value: 'cn', label: '国产' },
    { value: 'western', label: '欧美' },
  ];

  const params = $derived(urlParams());
  const search = $derived(params.get('q') ?? '');
  const definition = $derived(params.get('definition') ?? '');
  const libraryId = $derived(params.get('library_id') ?? '');
  const contentType = $derived(params.get('type') ?? '');
  const region = $derived(params.get('region') ?? '');
  const uncensored = $derived(params.get('uncensored') ?? '');
  const offset = $derived(Math.max(0, Number(params.get('offset')) || 0));
  const setParam = (patch: Record<string, string | number | undefined>) =>
    setParams({ ...patch, offset: undefined });
  const setOffset = (value: number) => setParams({ offset: value || undefined });

  let data = $state<MediaFile[]>([]);
  let libraries = $state<Library[]>([]);
  let total = $state(0);
  let refresh = $state(0);
  let selected = $state<Set<number>>(new Set());
  const limit = 50;
  let loading = $state(true);
  let loadError = $state('');

  const listUrl = $derived(
    `/api/media${query({
      search,
      definition,
      library_id: libraryId,
      region,
      content_type: contentType,
      uncensored: uncensored === '' ? undefined : uncensored === 'true',
      offset,
      limit,
      sort_by: 'updated_at',
    })}`,
  );

  const allSelected = $derived(data.length > 0 && data.every((file) => selected.has(file.id)));
  const page = $derived(Math.floor(offset / limit) + 1);
  const pages = $derived(Math.max(1, Math.ceil(total / limit)));

  $effect(() => {
    // refresh 是手动重载的扳机（与原 React 依赖数组语义一致）。
    void refresh;
    api<{ items: Library[] }>('/api/libraries')
      .then((res) => (libraries = res.items))
      .catch(() => undefined);
  });

  $effect(() => {
    // 同步读 listUrl / refresh 以订阅筛选变化；真正请求防抖 160ms。
    const url = listUrl;
    void refresh;
    let cancelled = false;
    const timer = setTimeout(() => {
      api<Page<MediaFile>>(url)
        .then((res) => {
          if (cancelled) return;
          data = res.items;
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

  async function act(path: string, body: unknown, message: string): Promise<void> {
    try {
      await api(path, { method: 'POST', body: JSON.stringify(body) });
      notify(message);
      selected = new Set();
      refresh += 1;
    } catch (err) {
      notify((err as Error).message);
    }
  }

  function openMetadata(id: number): void {
    void navigate('metadata', `id=${id}`);
  }

  function removeSelected(): void {
    if (selected.size === 0) return;
    askConfirm({
      title: `删除 ${selected.size} 条文件索引？`,
      description: '只从索引里移除登记记录，磁盘上的视频文件不会被删除；再次扫描该目录会重新登记。',
      confirmLabel: '删除索引',
      action: () =>
        act(
          '/api/media/batch/delete',
          { ids: [...selected] },
          `已删除 ${selected.size} 条索引（磁盘文件未动）`,
        ),
    });
  }

  function toggle(id: number): void {
    const next = new SvelteSet(selected);
    if (next.has(id)) next.delete(id);
    else next.add(id);
    selected = next;
  }

  function detach(file: MediaFile): void {
    askConfirm({
      title: `解除 ${file.number || '该文件'} 的绑定？`,
      description: '文件本身保留在磁盘，只是不再挂在任何条目下；重新扫描或手动刮削可再次绑定。',
      confirmLabel: '解除绑定',
      action: () => act(`/api/media/${file.id}/detach`, {}, '已解除文件与条目的绑定'),
    });
  }
</script>

{#snippet emptyIcon()}
  <FileVideo size={20} />
{/snippet}

<div class="flex h-full min-h-0 flex-col gap-4">
  <PageToolbar>
    <SearchField
      value={search}
      onchange={(value) => setParam({ q: value })}
      placeholder="搜索文件路径"
      class="min-w-[180px] flex-1 md:max-w-xs"
    />
    <select
      value={libraryId}
      aria-label="媒体库"
      onchange={(e) => setParam({ library_id: e.currentTarget.value })}
      class="w-full sm:w-36"
    >
      <option value="">全部媒体库</option>
      {#each libraries as library (library.id)}
        <option value={library.id}>{library.name}</option>
      {/each}
    </select>
    <select
      value={region}
      aria-label="产地"
      onchange={(e) => setParam({ region: e.currentTarget.value })}
      class="w-full sm:w-28"
    >
      {#each regionOptions as option (option.value)}
        <option value={option.value}>{option.label}</option>
      {/each}
    </select>
    <select
      value={contentType}
      aria-label="内容类型"
      onchange={(e) => setParam({ type: e.currentTarget.value })}
      class="w-full sm:w-28"
    >
      {#each contentTypeOptions as option (option.value)}
        <option value={option.value}>{option.label}</option>
      {/each}
    </select>
    <select
      value={uncensored}
      aria-label="马赛克状态"
      onchange={(e) => setParam({ uncensored: e.currentTarget.value })}
      class="w-full sm:w-24"
    >
      <option value="">全部马赛克</option>
      <option value="true">无码</option>
      <option value="false">有码</option>
    </select>
    <select
      value={definition}
      aria-label="清晰度"
      onchange={(e) => setParam({ definition: e.currentTarget.value })}
      class="w-full sm:w-32"
    >
      <option value="">全部分辨率</option>
      <option value="2160p">4K</option>
      <option value="1080p">1080p</option>
      <option value="720p">720p</option>
      <option value="480p">480p</option>
    </select>
    <span class="text-[12px] text-ink-mute">
      共 <span class="text-ink-soft">{total}</span> 个文件
    </span>
    <div class="ml-auto flex items-center gap-1.5">
      {#if selected.size > 0}
        <Badge tone="blue" dot>
          已选 {selected.size}
        </Badge>
      {/if}
      <Button variant="danger" disabled={selected.size === 0} onclick={removeSelected}>
        <Trash2 size={13} /> 删除索引
      </Button>
      <IconButton title="刷新" onclick={() => (refresh += 1)}>
        <RefreshCw size={14} />
      </IconButton>
    </div>
  </PageToolbar>

  <div class="panel max-h-full min-h-0 overflow-auto">
    {#if loading && data.length === 0}
      <Loading />
    {:else if loadError}
      <ErrorState
        text={loadError}
        onRetry={() => {
          loading = true;
          refresh += 1;
        }}
      />
    {:else if data.length === 0}
      <Empty text="没有匹配的文件" icon={emptyIcon} />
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
                  else selected = new Set(data.map((file) => file.id));
                }}
                aria-label="全选"
              />
            </th>
            <th class="w-28">番号</th>
            <th>文件路径</th>
            <th class="w-20">清晰度</th>
            <th class="w-40">性质</th>
            <th class="w-20">大小</th>
            <th class="w-28">更新</th>
            <th class="w-28"></th>
          </tr>
        </thead>
        <tbody>
          {#each data as file (file.id)}
            <tr class={selected.has(file.id) ? 'is-selected' : ''}>
              <td>
                <input
                  type="checkbox"
                  checked={selected.has(file.id)}
                  onchange={() => toggle(file.id)}
                  aria-label={`选择 ${file.path}`}
                />
              </td>
              <td>
                {#if file.number || file.title}
                  <button
                    class="block max-w-[8rem] truncate text-left text-[12px] text-accent-ink transition-colors hover:underline"
                    title={file.title || '查看条目'}
                    onclick={() => file.metadata_id && openMetadata(file.metadata_id)}
                  >
                    {file.number || file.title}
                  </button>
                {:else}
                  <span class="text-[11px] text-amber-ink" title="文件名里没有识别出番号或标题">
                    未识别
                  </span>
                {/if}
              </td>
              <td
                class="max-w-2xl truncate font-mono text-[11.5px] text-ink-soft"
                title={file.path}
              >
                {file.path}
              </td>
              <td>
                <Badge tone={file.definition === '2160p' ? 'blue' : 'slate'}>
                  {file.definition || '-'}
                </Badge>
              </td>
              <td>
                <div class="flex flex-wrap gap-1">
                  {#if file.region === 'cn'}<Badge tone="green">国产</Badge>{/if}
                  {#if file.region === 'western'}<Badge tone="amber">欧美</Badge>{/if}
                  {#if file.uncensored}<Badge tone="rose">无码</Badge>{/if}
                  {#if file.censored}<Badge tone="blue">有码</Badge>{/if}
                  {#if file.has_subtitle}<Badge tone="green">中字</Badge>{/if}
                  {#if file.mosaic}<Badge tone="amber">{file.mosaic}</Badge>{/if}
                  {#if !file.uncensored && !file.censored && !file.has_subtitle && !file.mosaic && file.region !== 'cn' && file.region !== 'western'}
                    <span class="text-[11px] text-ink-mute">—</span>
                  {/if}
                </div>
              </td>
              <td class="text-[12px] text-ink-mute tabular-nums">{sizeText(file.size)}</td>
              <td class="text-[12px] text-ink-mute">{shortTime(file.updated_at)}</td>
              <td>
                <div class="flex items-center gap-1">
                  {#if file.metadata_id}
                    <IconButton
                      title="查看条目"
                      onclick={() => openMetadata(file.metadata_id as number)}
                    >
                      <ExternalLink size={13} />
                    </IconButton>
                  {/if}
                  <IconButton
                    title={file.number || file.title_key
                      ? '重新刮削此文件'
                      : '缺少番号与标题，无法刮削'}
                    disabled={!file.number && !file.title_key}
                    onclick={() =>
                      void act(
                        '/api/scrape',
                        { media_file_id: file.id, number: file.number },
                        '刮削任务已入队',
                      )}
                  >
                    <RefreshCw size={13} />
                  </IconButton>
                  <IconButton
                    title="整理落盘"
                    onclick={() =>
                      void act('/api/organize', { media_file_id: file.id }, '整理任务已入队')}
                  >
                    <Scissors size={13} />
                  </IconButton>
                  <IconButton
                    title="解除与条目的绑定"
                    disabled={!file.metadata_id}
                    onclick={() => detach(file)}
                  >
                    <Unlink size={13} />
                  </IconButton>
                </div>
              </td>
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
</div>
