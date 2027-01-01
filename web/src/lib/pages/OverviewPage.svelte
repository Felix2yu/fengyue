<script lang="ts">
  import {
    Activity,
    ArrowRight,
    CalendarClock,
    Clapperboard,
    Database,
    FolderTree,
    Heart,
    Library,
    ListChecks,
    Monitor,
    Play,
    RefreshCw,
    Rss,
    Search,
    ShieldCheck,
    TriangleAlert,
  } from '@lucide/svelte';
  import { api, imageUrl, shortTime, type Metadata, type Page, type TaskItem } from '../api';
  import type { Tab } from '../nav';
  import { isPollingPaused, shouldSkipPoll } from '../polling.svelte.ts';
  import Badge, { type Tone } from '../components/ui/Badge.svelte';
  import Button from '../components/ui/Button.svelte';
  import Empty from '../components/ui/Empty.svelte';
  import SectionTitle from '../components/ui/SectionTitle.svelte';
  import Spinner from '../components/ui/Spinner.svelte';

  let {
    notify,
    onNavigate,
  }: {
    notify: (text: string) => void;
    onNavigate: (tab: Tab) => void;
  } = $props();

  interface SystemInfo {
    version: string;
    data_dir: string;
    database: string;
    auth_enabled: boolean;
    cdp_enabled: boolean;
  }

  interface Stats {
    metadata: number;
    favorites: number;
    media: number;
    libraries: number;
    feeds: number;
    schedules: number;
    pending: number;
    running: number;
    partial: number;
    failed: number;
  }

  const emptyStats: Stats = {
    metadata: 0,
    favorites: 0,
    media: 0,
    libraries: 0,
    feeds: 0,
    schedules: 0,
    pending: 0,
    running: 0,
    partial: 0,
    failed: 0,
  };

  const taskLabels: Record<string, string> = {
    scan_library: '扫描媒体库',
    scrape: '刮削',
    rescrape: '重新刮削',
    organize: '整理落盘',
    feed_fetch: '订阅拉取',
    cleanup: '资源清理',
  };

  let stats = $state<Stats>(emptyStats);
  let recent = $state<Metadata[]>([]);
  let tasks = $state<TaskItem[]>([]);
  let system = $state<SystemInfo | null>(null);
  let loading = $state(true);
  let scrapeNumber = $state('');
  let scraping = $state(false);
  let syncedAt = $state<Date | null>(null);
  let loadError = $state('');
  const pollingPaused = $derived(isPollingPaused());

  async function load(): Promise<void> {
    const results = await Promise.allSettled([
      api<Stats>('/api/stats'),
      api<Page<Metadata>>('/api/metadata?limit=12&sort_by=updated_at&order=desc'),
      api<Page<TaskItem>>('/api/tasks?limit=6'),
      api<SystemInfo>('/api/system'),
    ]);
    const value = <T,>(index: number): T | null =>
      results[index].status === 'fulfilled' ? (results[index].value as T) : null;
    const stat = value<Stats>(0);
    const meta = value<Page<Metadata>>(1);
    const taskPage = value<Page<TaskItem>>(2);
    const sys = value<SystemInfo>(3);

    if (stat) {
      stats = {
        metadata: stat.metadata,
        favorites: stat.favorites,
        media: stat.media,
        libraries: stat.libraries,
        feeds: stat.feeds,
        schedules: stat.schedules,
        pending: stat.pending,
        running: stat.running,
        partial: stat.partial,
        failed: stat.failed,
      };
    }
    if (meta) recent = meta.items;
    if (taskPage) tasks = taskPage.items;
    if (sys) system = sys;
    // 部分请求失败时如实提示（数据保持部分展示），不再静默吞掉 rejection。
    loadError = results.some((r) => r.status === 'rejected') ? '部分数据加载失败，请稍后重试' : '';
    loading = false;
    syncedAt = new Date();
  }

  // 首屏立刻取一次，之后每 10 秒轮询；不读任何响应式状态，挂载后只跑这一轮定时器。
  $effect(() => {
    const initial = setTimeout(() => void load(), 0);
    // 页面不可见或用户正在选中文本时不轮询：既省请求，也不会清掉复制选区。
    const timer = setInterval(() => {
      if (!shouldSkipPoll()) void load();
    }, 10000);
    return () => {
      clearTimeout(initial);
      clearInterval(timer);
    };
  });

  const taskSummary = (task: TaskItem): string => {
    const payload = task.payload ?? {};
    const number = payload.number;
    if (typeof number === 'string' && number) return number;
    if (payload.media_file_id) return `文件 #${String(payload.media_file_id)}`;
    if (payload.library_id) return `媒体库 #${String(payload.library_id)}`;
    if (payload.feed_id) return `订阅 #${String(payload.feed_id)}`;
    return '—';
  };

  async function scrape(): Promise<void> {
    const number = scrapeNumber.trim();
    if (!number) {
      document.getElementById('scrape-input')?.focus();
      return;
    }
    scraping = true;
    try {
      const res = await api<{ task_id: number }>('/api/scrape', {
        method: 'POST',
        body: JSON.stringify({ number }),
      });
      scrapeNumber = '';
      notify(`刮削任务 #${res.task_id} 已入队`);
      void load();
    } catch (err) {
      notify((err as Error).message);
    } finally {
      scraping = false;
    }
  }

  const cards = $derived.by(() => [
    {
      key: 'metadata',
      label: '片库条目',
      value: stats.metadata,
      hint: `${stats.favorites} 条已收藏`,
      icon: Clapperboard,
      tab: 'metadata' as Tab,
    },
    {
      key: 'media',
      label: '媒体文件',
      value: stats.media,
      hint: '已登记的视频索引',
      icon: FolderTree,
      tab: 'media' as Tab,
    },
    {
      key: 'libraries',
      label: '媒体库',
      value: stats.libraries,
      hint: '受监控的目录',
      icon: Library,
      tab: 'libraries' as Tab,
    },
    {
      key: 'queued',
      label: '待执行任务',
      value: stats.pending,
      hint: `${stats.running} 个正在运行`,
      icon: ListChecks,
      tab: 'tasks' as Tab,
    },
    {
      key: 'failed',
      label: '失败任务',
      value: stats.failed,
      hint:
        stats.partial > 0
          ? `另有 ${stats.partial} 个结果不完整`
          : stats.failed > 0
            ? '需要人工处理'
            : '暂无异常',
      icon: TriangleAlert,
      tab: 'tasks' as Tab,
    },
    {
      key: 'feeds',
      label: '订阅源',
      value: stats.feeds,
      hint: `${stats.schedules} 条定时计划`,
      icon: Rss,
      tab: 'feeds' as Tab,
    },
  ]);

  const quickActions: { label: string; hint: string; icon: typeof Search; onClick: () => void }[] =
    [
      {
        label: '快速刮削',
        hint: '输入番号立即入队',
        icon: Search,
        onClick: () => document.getElementById('scrape-input')?.focus(),
      },
      {
        label: '扫描媒体库',
        hint: '发现并登记新文件',
        icon: RefreshCw,
        onClick: () => onNavigate('libraries'),
      },
      {
        label: '拉取订阅',
        hint: '检查 RSS / Atom 更新',
        icon: Rss,
        onClick: () => onNavigate('feeds'),
      },
      {
        label: '查看任务队列',
        hint: '日志、重试与取消',
        icon: Activity,
        onClick: () => onNavigate('tasks'),
      },
    ];

  const statusTone = (status: string): Tone => {
    if (status === 'success') return 'green';
    if (status === 'running') return 'blue';
    if (status === 'partial') return 'amber';
    if (status === 'failed') return 'rose';
    if (status === 'canceled') return 'amber';
    return 'slate';
  };

  const statusLabel: Record<string, string> = {
    pending: '排队中',
    running: '运行中',
    success: '成功',
    partial: '不完整',
    failed: '失败',
    canceled: '已取消',
  };
</script>

{#snippet recentIcon()}
  <Clapperboard size={18} />
{/snippet}

{#snippet tasksIcon()}
  <ListChecks size={18} />
{/snippet}

{#snippet browseAll()}
  <Button variant="ghost" size="sm" onclick={() => onNavigate('metadata')}>
    浏览全部 <ArrowRight size={12} />
  </Button>
{/snippet}

{#snippet refreshStatus()}
  <button
    onclick={() => void load()}
    class="text-ink-mute hover:text-ink"
    title="刷新"
    aria-label="刷新运行状态"
  >
    <RefreshCw size={13} />
  </button>
{/snippet}

{#snippet allTasks()}
  <Button variant="ghost" size="sm" onclick={() => onNavigate('tasks')}>
    全部任务 <ArrowRight size={12} />
  </Button>
{/snippet}

<div class="flex h-full flex-col gap-4 overflow-y-auto pr-0.5 pb-2">
  {#if loadError}
    <div role="alert" class="panel px-4 py-2.5 text-[12px] text-rose-ink">
      {loadError}
    </div>
  {/if}
  <section class="hero-panel">
    <div>
      <div class="hero-panel__eyebrow">影片元数据中心</div>
      <h2 class="hero-title">影片档案集中管理</h2>
      <p class="hero-copy">
        多来源抓取、字段择优、媒体库扫描与整理落盘，全部在本地 Docker 中完成。
        输入番号即可开始一次刮削。
      </p>
    </div>
    <div class="hero-form">
      <div class="scrape-field">
        <Search size={16} class="scrape-field__icon" />
        <input
          id="scrape-input"
          aria-label="要刮削的番号"
          value={scrapeNumber}
          oninput={(e) => (scrapeNumber = e.currentTarget.value)}
          onkeydown={(e) => {
            if (e.key === 'Enter') void scrape();
          }}
          placeholder="输入番号，例如 ABC-123"
        />
        <Button variant="primary" onclick={() => void scrape()} disabled={scraping}>
          {#if scraping}<Spinner />{:else}<Play size={13} />{/if} 刮削
        </Button>
      </div>
      <p class="hero-meta">
        {pollingPaused
          ? '自动刷新已暂停，点击顶栏「恢复刷新」继续'
          : syncedAt
            ? `数据同步于 ${syncedAt.toLocaleTimeString('zh-CN')}`
            : '正在同步…'}
      </p>
    </div>
  </section>

  <section class="metric-grid">
    {#each cards as card (card.key)}
      <button onclick={() => onNavigate(card.tab)} class="metric" title={card.hint}>
        <span class="metric__head">
          <span class="metric__label">{card.label}</span>
          <card.icon size={14} />
        </span>
        <span class="metric__value">{loading ? '—' : card.value}</span>
        <span class="metric__hint">{card.hint}</span>
      </button>
    {/each}
  </section>

  <div class="grid shrink-0 grid-cols-1 gap-4 xl:grid-cols-[minmax(0,1fr)_320px]">
    <section class="panel section-block">
      <SectionTitle right={browseAll}>最近入库</SectionTitle>
      {#if recent.length === 0}
        <Empty
          text={loading ? '正在读取片库…' : '片库还是空的，先扫描一个媒体库'}
          icon={recentIcon}
        />
      {:else}
        <div class="poster-grid">
          {#each recent as item (item.id)}
            <button onclick={() => onNavigate('metadata')} class="poster-card">
              <div class="poster-fallback relative aspect-[3/4] w-full overflow-hidden">
                <Clapperboard size={22} />
                {#if item.thumb_url || item.poster_url}
                  <img
                    src={imageUrl(item.thumb_url || item.poster_url)}
                    alt=""
                    loading="lazy"
                    onerror={(e) => {
                      e.currentTarget.style.display = 'none';
                    }}
                    class="absolute inset-0 h-full w-full object-cover"
                  />
                {/if}
                <div class="poster-shade absolute inset-x-0 bottom-0 h-14"></div>
                <span class="poster-number absolute bottom-1.5 left-2">{item.number}</span>
              </div>
              <div class="px-2 py-1.5">
                <div class="truncate text-[12px] text-ink-soft" title={item.title}>
                  {item.title || '未刮削'}
                </div>
                <div class="truncate text-[10px] text-ink-mute">
                  {item.release_date || '—'}
                </div>
              </div>
            </button>
          {/each}
        </div>
      {/if}
    </section>

    <div class="flex flex-col gap-4">
      <section class="panel section-block">
        <SectionTitle>快捷操作</SectionTitle>
        <div class="action-list">
          {#each quickActions as action (action.label)}
            <button onclick={action.onClick} class="action-row">
              <span class="action-row__icon">
                <action.icon size={15} />
              </span>
              <span class="min-w-0 flex-1">
                <span class="action-row__label">{action.label}</span>
                <span class="action-row__hint">{action.hint}</span>
              </span>
              <ArrowRight size={13} class="text-ink-mute" />
            </button>
          {/each}
        </div>
      </section>

      <section class="panel section-block">
        <SectionTitle right={refreshStatus}>运行状态</SectionTitle>
        <div class="detail-list">
          <div class="detail-list__row">
            <span class="detail-list__label">
              <Database size={13} /> 版本
            </span>
            <span class="font-mono text-ink-soft">v{system?.version ?? '—'}</span>
          </div>
          <div class="detail-list__row">
            <span class="detail-list__label">
              <ShieldCheck size={13} /> API 鉴权
            </span>
            <Badge dot tone={system?.auth_enabled ? 'green' : 'rose'}>
              {system?.auth_enabled ? '已启用' : '已关闭'}
            </Badge>
          </div>
          <div class="detail-list__row">
            <span class="detail-list__label">
              <Monitor size={13} /> 外部渲染
            </span>
            <Badge dot tone={system?.cdp_enabled ? 'green' : 'slate'}>
              {system?.cdp_enabled ? '已配置' : '未配置'}
            </Badge>
          </div>
          <div class="detail-list__rule">
            <div class="detail-list__key">数据目录</div>
            <div class="detail-list__value" title={system?.data_dir}>
              {system?.data_dir ?? '—'}
            </div>
          </div>
          <div>
            <div class="detail-list__key">数据库</div>
            <div class="detail-list__value" title={system?.database}>
              {system?.database ?? '—'}
            </div>
          </div>
        </div>
      </section>
    </div>
  </div>

  <section class="panel section-block shrink-0">
    <SectionTitle right={allTasks}>最近任务</SectionTitle>
    {#if tasks.length === 0}
      <Empty text={loading ? '正在读取队列…' : '队列中还没有任务'} icon={tasksIcon} />
    {:else}
      <div class="task-list">
        {#each tasks as task (task.id)}
          <button onclick={() => onNavigate('tasks')} class="task-row">
            <span class="w-12 shrink-0 font-mono text-[11px] text-ink-mute">#{task.id}</span>
            <span class="w-24 shrink-0 text-[12px] text-ink-soft">
              {taskLabels[task.type] ?? task.type}
            </span>
            <span class="min-w-0 flex-1 truncate font-mono text-[11px] text-ink-mute">
              {taskSummary(task)}
            </span>
            <span class="hidden shrink-0 text-[11px] text-ink-mute sm:block">
              {shortTime(task.created_at)}
            </span>
            <Badge tone={statusTone(task.status)} dot>
              {statusLabel[task.status] ?? task.status}
            </Badge>
          </button>
        {/each}
      </div>
    {/if}
  </section>

  <div class="inline-note flex shrink-0 flex-wrap items-center gap-x-5 gap-y-2 px-1">
    <span class="flex items-center gap-1.5">
      <Heart size={12} class="text-rose-ink" />
      {stats.favorites} 条收藏
    </span>
    <span class="flex items-center gap-1.5">
      <CalendarClock size={12} />
      {stats.schedules} 条计划
    </span>
    <span class="flex items-center gap-1.5">
      <Play size={12} />
      {stats.running} 个任务运行中
    </span>
    <span class="ml-auto">风月 · Docker-only 影片元数据服务</span>
  </div>
</div>
