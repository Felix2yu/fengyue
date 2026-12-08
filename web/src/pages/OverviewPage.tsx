import { useCallback, useEffect, useState } from 'react';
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
  Play,
  RefreshCw,
  Rss,
  Search,
  ShieldCheck,
  Sparkles,
  TriangleAlert,
} from 'lucide-react';
import {
  api,
  imageUrl,
  shortTime,
  type Feed,
  type Library as MediaLibrary,
  type Metadata,
  type Page,
  type Schedule,
  type TaskItem,
} from '../api';
import type { Tab } from '../nav';
import { Badge, Button, Empty, SectionTitle, Spinner, type Tone } from '../components/ui';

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

export default function OverviewPage({
  notify,
  onNavigate,
}: {
  notify: (text: string) => void;
  onNavigate: (tab: Tab) => void;
}) {
  const [stats, setStats] = useState<Stats>(emptyStats);
  const [recent, setRecent] = useState<Metadata[]>([]);
  const [tasks, setTasks] = useState<TaskItem[]>([]);
  const [system, setSystem] = useState<SystemInfo | null>(null);
  const [loading, setLoading] = useState(true);
  const [scrapeNumber, setScrapeNumber] = useState('');
  const [scraping, setScraping] = useState(false);
  const [syncedAt, setSyncedAt] = useState<Date | null>(null);

  const load = useCallback(async () => {
    const results = await Promise.allSettled([
      api<Page<Metadata>>('/api/metadata?limit=12&sort_by=updated_at&order=desc'),
      api<Page<Metadata>>('/api/metadata?limit=1&favorite=true'),
      api<Page<unknown>>('/api/media?limit=1'),
      api<{ items: MediaLibrary[] }>('/api/libraries'),
      api<{ items: Feed[] }>('/api/feeds'),
      api<{ items: Schedule[] }>('/api/schedules'),
      api<Page<TaskItem>>('/api/tasks?status=pending&limit=1'),
      api<Page<TaskItem>>('/api/tasks?status=running&limit=1'),
      api<Page<TaskItem>>('/api/tasks?status=failed&limit=1'),
      api<Page<TaskItem>>('/api/tasks?limit=6'),
      api<SystemInfo>('/api/system'),
    ]);
    const value = <T,>(index: number): T | null =>
      results[index].status === 'fulfilled' ? (results[index].value as T) : null;
    const meta = value<Page<Metadata>>(0);
    const favorites = value<Page<Metadata>>(1);
    const media = value<Page<unknown>>(2);
    const libraries = value<{ items: MediaLibrary[] }>(3);
    const feeds = value<{ items: Feed[] }>(4);
    const schedules = value<{ items: Schedule[] }>(5);
    const pending = value<Page<TaskItem>>(6);
    const running = value<Page<TaskItem>>(7);
    const failed = value<Page<TaskItem>>(8);
    const taskPage = value<Page<TaskItem>>(9);
    const sys = value<SystemInfo>(10);

    setStats({
      metadata: meta?.total ?? 0,
      favorites: favorites?.total ?? 0,
      media: media?.total ?? 0,
      libraries: libraries?.items.length ?? 0,
      feeds: feeds?.items.length ?? 0,
      schedules: schedules?.items.length ?? 0,
      pending: pending?.total ?? 0,
      running: running?.total ?? 0,
      failed: failed?.total ?? 0,
    });
    if (meta) setRecent(meta.items);
    if (taskPage) setTasks(taskPage.items);
    if (sys) setSystem(sys);
    setLoading(false);
    setSyncedAt(new Date());
  }, []);

  useEffect(() => {
    const initial = setTimeout(() => void load(), 0);
    const timer = setInterval(() => void load(), 10000);
    return () => {
      clearTimeout(initial);
      clearInterval(timer);
    };
  }, [load]);

  const scrape = async () => {
    const number = scrapeNumber.trim();
    if (!number) {
      document.getElementById('scrape-input')?.focus();
      return;
    }
    setScraping(true);
    try {
      const res = await api<{ task_id: number }>('/api/scrape', {
        method: 'POST',
        body: JSON.stringify({ number }),
      });
      setScrapeNumber('');
      notify(`刮削任务 #${res.task_id} 已入队`);
      void load();
    } catch (err) {
      notify((err as Error).message);
    } finally {
      setScraping(false);
    }
  };

  const cards: {
    key: string;
    label: string;
    value: number;
    hint: string;
    icon: typeof Clapperboard;
    tone: string;
    tab: Tab;
  }[] = [
    {
      key: 'metadata',
      label: '片库条目',
      value: stats.metadata,
      hint: `${stats.favorites} 条已收藏`,
      icon: Clapperboard,
      tone: 'from-indigo-500/20 to-indigo-500/5 text-accent-ink',
      tab: 'metadata',
    },
    {
      key: 'media',
      label: '媒体文件',
      value: stats.media,
      hint: '已登记的视频索引',
      icon: FolderTree,
      tone: 'from-cyan-500/20 to-cyan-500/5 text-cyan-ink',
      tab: 'media',
    },
    {
      key: 'libraries',
      label: '媒体库',
      value: stats.libraries,
      hint: '受监控的目录',
      icon: Library,
      tone: 'from-emerald-500/20 to-emerald-500/5 text-emerald-ink',
      tab: 'libraries',
    },
    {
      key: 'queued',
      label: '待执行任务',
      value: stats.pending,
      hint: `${stats.running} 个正在运行`,
      icon: ListChecks,
      tone: 'from-amber-500/20 to-amber-500/5 text-amber-ink',
      tab: 'tasks',
    },
    {
      key: 'failed',
      label: '失败任务',
      value: stats.failed,
      hint: stats.failed > 0 ? '需要人工处理' : '暂无异常',
      icon: TriangleAlert,
      tone: 'from-rose-500/20 to-rose-500/5 text-rose-ink',
      tab: 'tasks',
    },
    {
      key: 'feeds',
      label: '订阅源',
      value: stats.feeds,
      hint: `${stats.schedules} 条定时计划`,
      icon: Rss,
      tone: 'from-violet-500/20 to-violet-500/5 text-violet-ink',
      tab: 'feeds',
    },
  ];

  const quickActions: { label: string; hint: string; icon: typeof Search; onClick: () => void }[] =
    [
      {
        label: '快速刮削',
        hint: '输入番号立即入队',
        icon: Sparkles,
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
    if (status === 'failed') return 'rose';
    if (status === 'canceled') return 'amber';
    return 'slate';
  };

  return (
    <div className="flex h-full flex-col gap-4 overflow-y-auto pr-0.5 pb-2">
      <section className="panel relative shrink-0 overflow-hidden p-6 lg:p-8">
        <div className="pointer-events-none absolute -top-32 right-[-6rem] h-72 w-72 rounded-full bg-indigo-500/20 blur-3xl" />
        <div className="pointer-events-none absolute -bottom-24 left-1/3 h-56 w-56 rounded-full bg-violet-500/10 blur-3xl" />
        <div className="relative flex flex-col gap-6 lg:flex-row lg:items-end lg:justify-between">
          <div>
            <div className="mb-3 inline-flex items-center gap-2 rounded-full border border-indigo-400/25 bg-indigo-500/10 px-3 py-1 text-[11px] font-medium text-accent-ink">
              <Sparkles size={12} /> 风月 · 影片元数据中心
            </div>
            <h2 className="text-[22px] font-semibold tracking-tight text-ink sm:text-2xl lg:text-[28px]">
              让每一部影片都有完整档案
            </h2>
            <p className="mt-2 max-w-xl text-[13px] leading-6 text-ink-soft">
              多来源抓取、字段择优、媒体库扫描与整理落盘，全部在本地 Docker
              中完成。输入番号即可开始一次刮削。
            </p>
          </div>
          <div className="w-full max-w-md">
            <div className="flex items-center gap-2 rounded-xl border border-line bg-canvas/60 p-1.5 focus-within:border-indigo-400/60 focus-within:ring-3 focus-within:ring-indigo-500/15">
              <Search size={16} className="ml-2 shrink-0 text-ink-mute" />
              <input
                id="scrape-input"
                value={scrapeNumber}
                onChange={(e) => setScrapeNumber(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === 'Enter') void scrape();
                }}
                placeholder="输入番号，例如 ABC-123"
                className="min-w-0 flex-1 border-0 bg-transparent px-0 font-mono text-[13px] shadow-none focus:bg-transparent focus:shadow-none"
              />
              <Button variant="primary" onClick={() => void scrape()} disabled={scraping}>
                {scraping ? <Spinner /> : <Sparkles size={14} />} 刮削
              </Button>
            </div>
            <p className="mt-2 text-right text-[11px] text-ink-mute">
              {syncedAt ? `数据同步于 ${syncedAt.toLocaleTimeString('zh-CN')}` : '正在同步…'}
            </p>
          </div>
        </div>
      </section>

      <section className="grid shrink-0 grid-cols-2 gap-3 md:grid-cols-3 xl:grid-cols-6">
        {cards.map((card) => {
          const Icon = card.icon;
          return (
            <button
              key={card.key}
              onClick={() => onNavigate(card.tab)}
              className="panel group flex flex-col gap-3 p-4 text-left transition-colors hover:border-line-strong"
            >
              <div className="flex items-center justify-between">
                <span
                  className={`flex h-9 w-9 items-center justify-center rounded-xl bg-gradient-to-br ${card.tone}`}
                >
                  <Icon size={17} />
                </span>
                <ArrowRight
                  size={14}
                  className="text-ink-mute/60 transition-all group-hover:translate-x-0.5 group-hover:text-ink-mute"
                />
              </div>
              <div>
                <div className="text-[22px] leading-none font-semibold tracking-tight text-ink tabular-nums">
                  {loading ? '—' : card.value}
                </div>
                <div className="mt-1.5 text-[12px] font-medium text-ink-soft">{card.label}</div>
                <div className="mt-0.5 text-[11px] text-ink-mute">{card.hint}</div>
              </div>
            </button>
          );
        })}
      </section>

      <div className="grid shrink-0 grid-cols-1 gap-4 xl:grid-cols-[minmax(0,1fr)_320px]">
        <section className="panel p-4">
          <SectionTitle
            right={
              <Button variant="ghost" size="sm" onClick={() => onNavigate('metadata')}>
                浏览全部 <ArrowRight size={12} />
              </Button>
            }
          >
            最近入库
          </SectionTitle>
          {recent.length === 0 ? (
            <Empty
              text={loading ? '正在读取片库…' : '片库还是空的，先扫描一个媒体库'}
              icon={<Clapperboard size={18} />}
            />
          ) : (
            <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-4 2xl:grid-cols-6">
              {recent.map((item) => (
                <button
                  key={item.id}
                  onClick={() => onNavigate('metadata')}
                  className="group overflow-hidden rounded-xl border border-line/70 bg-tint text-left transition-colors hover:border-indigo-400/40"
                >
                  <div className="poster-fallback relative aspect-[3/4] w-full overflow-hidden">
                    <div className="flex h-full items-center justify-center text-ink-mute/65">
                      <Clapperboard size={22} />
                    </div>
                    {(item.thumb_url || item.poster_url) && (
                      <img
                        src={imageUrl(item.thumb_url || item.poster_url)}
                        alt=""
                        loading="lazy"
                        onError={(e) => {
                          e.currentTarget.style.display = 'none';
                        }}
                        className="absolute inset-0 h-full w-full object-cover transition-transform duration-300 group-hover:scale-105"
                      />
                    )}
                    <div className="absolute inset-x-0 bottom-0 h-14 poster-shade" />
                    <span className="absolute bottom-1.5 left-2 font-mono text-[11px] text-indigo-200">
                      {item.number}
                    </span>
                  </div>
                  <div className="px-2 py-1.5">
                    <div className="truncate text-[12px] text-ink-soft" title={item.title}>
                      {item.title || '未刮削'}
                    </div>
                    <div className="truncate text-[10px] text-ink-mute">
                      {item.release_date || '—'}
                    </div>
                  </div>
                </button>
              ))}
            </div>
          )}
        </section>

        <div className="flex flex-col gap-4">
          <section className="panel p-4">
            <SectionTitle>快捷操作</SectionTitle>
            <div className="flex flex-col gap-1">
              {quickActions.map((action) => {
                const Icon = action.icon;
                return (
                  <button
                    key={action.label}
                    onClick={action.onClick}
                    className="group flex items-center gap-3 rounded-xl px-2 py-2 text-left transition-colors hover:bg-tint-strong"
                  >
                    <span className="flex h-8 w-8 items-center justify-center rounded-lg border border-line bg-tint text-ink-soft group-hover:text-accent-ink">
                      <Icon size={15} />
                    </span>
                    <span className="min-w-0 flex-1">
                      <span className="block text-[13px] font-medium text-ink">{action.label}</span>
                      <span className="block text-[11px] text-ink-mute">{action.hint}</span>
                    </span>
                    <ArrowRight
                      size={13}
                      className="text-ink-mute/60 transition-transform group-hover:translate-x-0.5 group-hover:text-ink-mute"
                    />
                  </button>
                );
              })}
            </div>
          </section>

          <section className="panel p-4">
            <SectionTitle
              right={
                <button
                  onClick={() => void load()}
                  className="rounded p-1 text-ink-mute hover:text-ink"
                  title="刷新"
                >
                  <RefreshCw size={12} />
                </button>
              }
            >
              运行状态
            </SectionTitle>
            <div className="flex flex-col gap-2.5 text-[12px]">
              <div className="flex items-center justify-between">
                <span className="flex items-center gap-2 text-ink-mute">
                  <Database size={13} /> 版本
                </span>
                <span className="font-mono text-ink-soft">v{system?.version ?? '—'}</span>
              </div>
              <div className="flex items-center justify-between">
                <span className="flex items-center gap-2 text-ink-mute">
                  <ShieldCheck size={13} /> API 鉴权
                </span>
                <Badge dot tone={system?.auth_enabled ? 'green' : 'rose'}>
                  {system?.auth_enabled ? '已启用' : '已关闭'}
                </Badge>
              </div>
              <div className="flex items-center justify-between">
                <span className="flex items-center gap-2 text-ink-mute">
                  <Sparkles size={13} /> 外部渲染
                </span>
                <Badge dot tone={system?.cdp_enabled ? 'green' : 'slate'}>
                  {system?.cdp_enabled ? '已配置' : '未配置'}
                </Badge>
              </div>
              <div className="mt-1 border-t border-line/70 pt-2.5">
                <div className="text-[10px] tracking-wide text-ink-mute uppercase">数据目录</div>
                <div
                  className="mt-1 truncate font-mono text-[11px] text-ink-soft"
                  title={system?.data_dir}
                >
                  {system?.data_dir ?? '—'}
                </div>
              </div>
              <div>
                <div className="text-[10px] tracking-wide text-ink-mute uppercase">数据库</div>
                <div
                  className="mt-1 truncate font-mono text-[11px] text-ink-soft"
                  title={system?.database}
                >
                  {system?.database ?? '—'}
                </div>
              </div>
            </div>
          </section>
        </div>
      </div>

      <section className="panel shrink-0 p-4">
        <SectionTitle
          right={
            <Button variant="ghost" size="sm" onClick={() => onNavigate('tasks')}>
              全部任务 <ArrowRight size={12} />
            </Button>
          }
        >
          最近任务
        </SectionTitle>
        {tasks.length === 0 ? (
          <Empty
            text={loading ? '正在读取队列…' : '队列中还没有任务'}
            icon={<ListChecks size={18} />}
          />
        ) : (
          <div className="flex flex-col">
            {tasks.map((task) => (
              <button
                key={task.id}
                onClick={() => onNavigate('tasks')}
                className="flex items-center gap-3 border-b border-line/50 py-2 text-left transition-colors last:border-0 hover:bg-tint"
              >
                <span className="w-12 shrink-0 font-mono text-[11px] text-ink-mute">
                  #{task.id}
                </span>
                <span className="w-24 shrink-0 text-[12px] text-ink-soft">
                  {taskLabels[task.type] ?? task.type}
                </span>
                <span className="min-w-0 flex-1 truncate font-mono text-[11px] text-ink-mute">
                  {JSON.stringify(task.payload ?? {})}
                </span>
                <span className="hidden shrink-0 text-[11px] text-ink-mute sm:block">
                  {shortTime(task.created_at)}
                </span>
                <Badge tone={statusTone(task.status)} dot>
                  {task.status}
                </Badge>
              </button>
            ))}
          </div>
        )}
      </section>

      <div className="flex shrink-0 flex-wrap items-center gap-x-5 gap-y-2 px-1 text-[11px] text-ink-mute">
        <span className="flex items-center gap-1.5">
          <Heart size={12} className="text-rose-ink" /> {stats.favorites} 条收藏
        </span>
        <span className="flex items-center gap-1.5">
          <CalendarClock size={12} /> {stats.schedules} 条计划
        </span>
        <span className="flex items-center gap-1.5">
          <Play size={12} /> {stats.running} 个任务运行中
        </span>
        <span className="ml-auto">风月 · Docker-only 影片元数据服务</span>
      </div>
    </div>
  );
}
