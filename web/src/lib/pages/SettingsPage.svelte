<script lang="ts">
  import {
    ChevronDown,
    ChevronRight,
    Database,
    KeyRound,
    RefreshCw,
    Save,
    Server,
    SlidersHorizontal,
    Trash2,
  } from '@lucide/svelte';
  import { api, type Settings, type Source } from '../api';
  import CNKeywords from '../components/CNKeywords.svelte';
  import PathTemplates from '../components/PathTemplates.svelte';
  import ThemePicker from '../components/ThemePicker.svelte';
  import SourceEditor from '../components/SourceEditor.svelte';
  import Badge from '../components/ui/Badge.svelte';
  import Button from '../components/ui/Button.svelte';
  import Field from '../components/ui/Field.svelte';
  import IconButton from '../components/ui/IconButton.svelte';
  import PageToolbar from '../components/ui/PageToolbar.svelte';
  import SectionTitle from '../components/ui/SectionTitle.svelte';
  import Toggle from '../components/ui/Toggle.svelte';
  import Loading from '../components/ui/Loading.svelte';
  import ErrorState from '../components/ui/ErrorState.svelte';
  import { askConfirm } from '../confirm.svelte.ts';
  import type { ThemeMode } from '../theme.svelte.ts';

  let {
    notify,
    themeMode,
    onThemeChange,
  }: {
    notify: (text: string) => void;
    themeMode: ThemeMode;
    onThemeChange: (mode: ThemeMode) => void;
  } = $props();

  interface SystemInfo {
    version: string;
    data_dir: string;
    database: string;
    auth_enabled: boolean;
    cdp_enabled: boolean;
  }

  // 与 internal/config.DefaultSettings 保持一致，供「恢复默认」与空值预览使用。
  const builtinTemplates: Record<string, string> = {
    video: '{studio}/{number}/{number}{cd?}{ext}',
    nfo: '{studio}/{number}/{number}.nfo',
    poster: '{studio}/{number}/poster.jpg',
    fanart: '{studio}/{number}/fanart.jpg',
    thumb: '{studio}/{number}/thumb.jpg',
  };

  const listToText = (list: string[] | undefined) => (list ?? []).join(', ');
  const textToList = (text: string) =>
    text
      .split(/[,，\s]+/)
      .map((item) => item.trim())
      .filter(Boolean);

  let system = $state<SystemInfo | null>(null);
  let auth = $state<{ auth_enabled: boolean; image_token_enabled: boolean } | null>(null);
  let saved = $state<Settings | null>(null);
  let draft = $state<Settings | null>(null);
  let refresh = $state(0);
  let saving = $state(false);
  let advanced = $state(false);
  let advancedText = $state('');
  let editingSource = $state<Source | null>(null);
  let loading = $state(true);
  let loadError = $state('');

  const dirty = $derived(
    Boolean(draft && saved && JSON.stringify(draft) !== JSON.stringify(saved)),
  );

  function reload(): void {
    loading = true;
    refresh += 1;
  }

  $effect(() => {
    // refresh 是手动重载的扳机（与原 React 依赖数组语义一致）。
    void refresh;
    let cancelled = false;
    api<SystemInfo>('/api/system')
      .then((res) => (system = res))
      .catch((err: Error) => notify(err.message));
    api<{ auth_enabled: boolean; image_token_enabled: boolean }>('/api/auth/status')
      .then((res) => (auth = res))
      .catch((err: Error) => notify(err.message));
    api<Settings>('/api/config')
      .then((res) => {
        if (cancelled) return;
        saved = res;
        draft = res;
        advancedText = JSON.stringify(res, null, 2);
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

  const patch = (changes: Partial<Settings>) => {
    if (draft) draft = { ...draft, ...changes };
  };
  const patchScraping = (changes: Partial<Settings['scraping']>) => {
    if (draft) draft = { ...draft, scraping: { ...draft.scraping, ...changes } };
  };
  const patchWorker = (changes: Partial<Settings['worker']>) => {
    if (draft) draft = { ...draft, worker: { ...draft.worker, ...changes } };
  };
  const patchSource = (next: Source) => {
    if (draft) {
      draft = {
        ...draft,
        sources: draft.sources.map((item) => (item.id === next.id ? next : item)),
      };
    }
  };

  async function save(payload?: Settings): Promise<void> {
    if (!draft) return;
    const body = payload ?? draft;
    saving = true;
    try {
      const res = await api<Settings>('/api/config', {
        method: 'PATCH',
        body: JSON.stringify(body),
      });
      saved = res;
      draft = res;
      advancedText = JSON.stringify(res, null, 2);
      notify('热配置已保存，下一次任务执行即生效');
    } catch (err) {
      notify((err as Error).message);
    } finally {
      saving = false;
    }
  }

  function applyAdvanced(): void {
    try {
      const parsed = JSON.parse(advancedText) as Settings;
      draft = parsed;
      notify('JSON 已解析，请点「保存热配置」写入');
    } catch {
      notify('配置不是合法 JSON');
    }
  }

  function cleanupResources(): void {
    askConfirm({
      title: '回收未引用的图片资源？',
      description:
        '将扫描 resources 表，删除没有任何条目引用的海报、缩略图与剧照文件。删除后需要重新刮削或按需回源才能恢复。',
      confirmLabel: '开始清理',
      action: async () => {
        try {
          const res = await api<{ task_id: number }>('/api/cleanup', {
            method: 'POST',
          });
          notify(`清理任务 #${res.task_id} 已入队`);
        } catch (err) {
          notify((err as Error).message);
        }
      },
    });
  }
</script>

{#snippet sourcesBadge()}
  <Badge tone="blue">{draft?.sources.length ?? 0} 个</Badge>
{/snippet}

{#snippet maintenanceBadge()}
  <Badge tone="rose">不可撤销</Badge>
{/snippet}

{#if loadError && !draft}
  <ErrorState text={loadError} onRetry={reload} />
{:else if !draft || loading}
  <Loading text="正在读取热配置…" />
{:else}
  <div class="h-full overflow-y-auto">
    <div class="mx-auto flex max-w-6xl flex-col gap-4 pb-4">
      <section class="panel flex flex-wrap items-center gap-4 p-5">
        <div>
          <div class="text-[13px] font-semibold text-ink">外观</div>
          <p class="mt-1 text-[11px] leading-5 text-ink-mute">
            选择浅色、暗色，或跟随操作系统自动切换；偏好保存在当前浏览器。
          </p>
        </div>
        <div class="sm:ml-auto">
          <ThemePicker mode={themeMode} onchange={onThemeChange} />
        </div>
      </section>

      <div class="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <section class="panel p-5">
          <SectionTitle>运行状态</SectionTitle>
          <div class="flex flex-col gap-3">
            <div class="flex items-center gap-3">
              <span class="entity-icon">
                <Database size={16} />
              </span>
              <div class="min-w-0 flex-1">
                <div class="text-[11px] text-ink-mute">版本</div>
                <div class="font-mono text-[13px] text-ink-soft">v{system?.version ?? '—'}</div>
              </div>
            </div>
            <div class="flex items-center gap-3">
              <span class="entity-icon">
                <KeyRound size={16} />
              </span>
              <div class="min-w-0 flex-1">
                <div class="text-[11px] text-ink-mute">API 鉴权</div>
                <div class="mt-0.5">
                  <Badge dot tone={auth?.auth_enabled ? 'green' : 'rose'}>
                    {auth?.auth_enabled ? '已启用' : '已关闭'}
                  </Badge>
                  {#if auth?.image_token_enabled}<Badge>图片令牌</Badge>{/if}
                </div>
              </div>
            </div>
            <div class="flex items-center gap-3">
              <span class="entity-icon">
                <Server size={16} />
              </span>
              <div class="min-w-0 flex-1">
                <div class="text-[11px] text-ink-mute">外部浏览器渲染（FENGYUE_CDP_URL）</div>
                <div class="mt-0.5">
                  <Badge dot tone={system?.cdp_enabled ? 'green' : 'slate'}>
                    {system?.cdp_enabled ? '已配置' : '未配置'}
                  </Badge>
                </div>
              </div>
            </div>
            <div class="mt-1 flex flex-col gap-2 rounded-xl border border-line/60 bg-canvas/30 p-3">
              <div>
                <div class="text-[10px] tracking-wide text-ink-mute uppercase">数据目录</div>
                <div
                  class="mt-0.5 truncate font-mono text-[11px] text-ink-soft"
                  title={system?.data_dir}
                >
                  {system?.data_dir ?? '—'}
                </div>
              </div>
              <div>
                <div class="text-[10px] tracking-wide text-ink-mute uppercase">数据库</div>
                <div
                  class="mt-0.5 truncate font-mono text-[11px] text-ink-soft"
                  title={system?.database}
                >
                  {system?.database ?? '—'}
                </div>
              </div>
            </div>
          </div>
        </section>

        <section class="panel flex flex-col p-5">
          <SectionTitle right={sourcesBadge}>来源与凭据</SectionTitle>
          <p class="mb-2 text-[11px] leading-5 text-ink-mute">
            内置站点（builtin）只需开关与 Cookie；file / http 来源用字段映射把 JSON
            路径映射到元数据字段，路径支持点分与数组下标，如 data.actress.0.name。
          </p>
          <div class="flex max-h-[380px] min-h-0 flex-1 flex-col gap-1.5 overflow-y-auto pr-1">
            {#each draft.sources as source (source.id)}
              <div
                class="flex items-center gap-2 rounded-xl border border-line/60 bg-tint px-2.5 py-1.5"
              >
                <input
                  type="checkbox"
                  checked={source.enabled}
                  onchange={(event) =>
                    patchSource({ ...source, enabled: event.currentTarget.checked })}
                  aria-label={`启用 ${source.name}`}
                />
                <div class="min-w-0 flex-1">
                  <div class="flex items-baseline gap-1.5">
                    <span
                      class="truncate text-[12px] {source.enabled ? 'text-ink' : 'text-ink-mute'}"
                    >
                      {source.name}
                    </span>
                    <span class="font-mono text-[10px] text-ink-mute">{source.type}</span>
                  </div>
                  <div class="truncate text-[10px] text-ink-mute">
                    {source.content_types?.length
                      ? source.content_types.join(' / ')
                      : '全部内容类型'}{source.type === 'builtin'
                      ? ` · ${Object.keys(source.cookies ?? {}).length} Cookie`
                      : ` · ${Object.keys(source.fields ?? {}).length} 字段`}
                  </div>
                </div>
                <IconButton title="编辑来源" onclick={() => (editingSource = source)}>
                  <SlidersHorizontal size={13} />
                </IconButton>
              </div>
            {/each}
            {#if draft.sources.length === 0}
              <div class="flex flex-1 items-center justify-center py-8 text-[12px] text-ink-mute">
                未配置来源
              </div>
            {/if}
          </div>
        </section>
      </div>

      <CNKeywords {notify} />

      <section class="panel p-5">
        <SectionTitle>刮削与队列</SectionTitle>
        <div class="grid grid-cols-1 gap-2 sm:grid-cols-2 lg:grid-cols-3">
          <Toggle
            checked={draft.scraping.download_poster}
            onchange={(next) => patchScraping({ download_poster: next })}
            label="下载海报与缩略图"
            hint="关闭后片库网格会退化为按需回源"
          />
          <Toggle
            checked={draft.scraping.download_fanart}
            onchange={(next) => patchScraping({ download_fanart: next })}
            label="下载剧照"
            hint="每部影片可能有多张"
          />
          <Toggle
            checked={draft.scraping.use_cache}
            onchange={(next) => patchScraping({ use_cache: next })}
            label="复用上次抓取结果"
            hint="关闭则每次都重新请求全部来源"
          />
          <Toggle
            checked={draft.scraping.auto_organize}
            onchange={(next) => patchScraping({ auto_organize: next })}
            label="刮削后自动整理"
            hint="仍需媒体库开启自动整理"
          />
          <Field label="并发来源数" hint="同时请求几个站点">
            <input
              type="number"
              min={1}
              max={16}
              value={draft.scraping.concurrency}
              oninput={(event) =>
                patchScraping({ concurrency: Number(event.currentTarget.value) || 1 })}
              class="w-full"
            />
          </Field>
          <Field label="单来源超时" hint="秒">
            <input
              type="number"
              min={1}
              max={120}
              value={draft.scraping.timeout_sec}
              oninput={(event) =>
                patchScraping({ timeout_sec: Number(event.currentTarget.value) || 1 })}
              class="w-full"
            />
          </Field>
          <Field label="请求 UA" hint="留空自动跟随 CDP 浏览器真实 UA；填写则固定使用">
            <input
              type="text"
              value={draft.scraping.user_agent ?? ''}
              oninput={(event) => patchScraping({ user_agent: event.currentTarget.value })}
              placeholder="留空 = 自动跟随 CDP"
              spellcheck="false"
              class="w-full font-mono text-[11px]"
            />
          </Field>
          <Field label="worker 数" hint="同时执行几个任务">
            <input
              type="number"
              min={1}
              max={8}
              value={draft.worker.concurrency}
              oninput={(event) =>
                patchWorker({ concurrency: Number(event.currentTarget.value) || 1 })}
              class="w-full"
            />
          </Field>
          <Field label="空闲轮询间隔" hint="毫秒，越小响应越快、CPU 越高">
            <input
              type="number"
              min={50}
              max={5000}
              step={50}
              value={draft.worker.poll_ms}
              oninput={(event) => patchWorker({ poll_ms: Number(event.currentTarget.value) || 50 })}
              class="w-full"
            />
          </Field>
          <Field label="收藏标签名" hint="改名前已收藏的条目不会自动迁移">
            <input
              value={draft.feature_tags.favorite}
              oninput={(event) =>
                patch({
                  feature_tags: { favorite: event.currentTarget.value.trim() || 'favorite' },
                })}
              class="w-full"
            />
          </Field>
        </div>
        <div class="mt-3 grid grid-cols-1 gap-3 sm:grid-cols-2">
          <Field label="视频扩展名" hint="逗号分隔，扫描只认这些后缀">
            <input
              value={listToText(draft.media_extensions)}
              oninput={(event) =>
                patch({ media_extensions: textToList(event.currentTarget.value) })}
              class="w-full font-mono text-[11.5px]"
            />
          </Field>
          <Field label="字幕扩展名" hint="逗号分隔，用于判断是否中字">
            <input
              value={listToText(draft.subtitle_extensions)}
              oninput={(event) =>
                patch({ subtitle_extensions: textToList(event.currentTarget.value) })}
              class="w-full font-mono text-[11.5px]"
            />
          </Field>
        </div>
      </section>

      <section class="panel p-5">
        <PageToolbar>
          <div>
            <h3 class="text-[13px] font-semibold text-ink">默认路径模板</h3>
            <p class="mt-0.5 text-[11px] text-ink-mute">
              媒体库留空模板时使用这里的值；改完全局对新整理立即生效，已落盘的文件不会自动改名。
            </p>
          </div>
          <div class="ml-auto flex items-center gap-1.5">
            {#if dirty}
              <Badge tone="amber" dot>未保存</Badge>
            {/if}
            <IconButton title="重新加载" onclick={() => (refresh += 1)}>
              <RefreshCw size={14} />
            </IconButton>
            <Button variant="primary" disabled={!dirty || saving} onclick={() => void save()}>
              <Save size={13} /> 保存热配置
            </Button>
          </div>
        </PageToolbar>
        <div class="mt-3">
          <PathTemplates
            value={draft.default_templates}
            defaults={builtinTemplates}
            onchange={(templates) => patch({ default_templates: templates })}
          />
        </div>
      </section>

      <section class="panel overflow-hidden">
        <button
          class="flex w-full items-center gap-2 px-5 py-3 text-left transition-colors hover:bg-tint"
          onclick={() => (advanced = !advanced)}
        >
          {#if advanced}<ChevronDown size={14} />{:else}<ChevronRight size={14} />{/if}
          <span class="text-[13px] font-semibold text-ink">高级：完整热配置 JSON</span>
          <span class="ml-2 text-[11px] text-ink-mute">
            字段优先级、内容路由与未在表单中暴露的键仍可在此编辑
          </span>
        </button>
        {#if advanced}
          <div class="border-t border-line/60 px-4 pb-4">
            <textarea
              aria-label="完整热配置 JSON"
              bind:value={advancedText}
              spellcheck="false"
              class="mt-3 h-[42vh] w-full resize-none font-mono text-[11.5px] leading-5"></textarea>
            <div class="mt-2 flex items-center gap-2">
              <Button onclick={applyAdvanced}>解析到表单</Button>
              <span class="text-[11px] text-ink-mute">
                只解析不写库；确认无误后再点右上角保存。
              </span>
            </div>
          </div>
        {/if}
      </section>

      <section class="panel p-5">
        <SectionTitle right={maintenanceBadge}>维护</SectionTitle>
        <div class="flex flex-wrap items-center gap-3">
          <span class="entity-icon">
            <Trash2 size={17} />
          </span>
          <div class="min-w-0 flex-1">
            <div class="text-[13px] text-ink">回收未引用资源</div>
            <div class="text-[11px] leading-5 text-ink-mute">
              按引用关系判定并删除不再被任何条目使用的图片与剧照，不是 LRU 清理。
            </div>
          </div>
          <Button variant="danger" onclick={cleanupResources}>
            <Trash2 size={13} /> 清理资源
          </Button>
        </div>
        <div
          class="mt-4 flex items-center gap-2 border-t border-line/60 pt-3 text-[11px] text-ink-mute"
        >
          <Database size={13} />
          SQLite 是唯一数据源；NFO 与图片是派生副产物，禁止从 NFO 反推元数据。
        </div>
      </section>
    </div>

    {#if editingSource}
      <SourceEditor
        source={editingSource}
        onClose={() => (editingSource = null)}
        onSave={(next) => {
          patchSource(next);
          editingSource = null;
          notify('来源已修改，保存热配置后生效');
        }}
      />
    {/if}
  </div>
{/if}
