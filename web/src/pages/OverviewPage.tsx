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
  Monitor,
  Play,
  RefreshCw,
  Rss,
  Search,
  ShieldCheck,
  TriangleAlert,
} from 'lucide-react';
import { api, imageUrl, shortTime, type Metadata, type Page, type TaskItem } from '../api';
import type { Tab } from '../nav';
import { shouldSkipPoll, usePollingPaused } from '../polling';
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
  const [loadError, setLoadError] = useState('');
  const pollingPaused = usePollingPaused();

  const load = useCallback(async () => {
    const results = await Promise.allSettled([
      api<Stats>('/api/stats'),
      api<Page<Metadata>>('/api/metadata?limit=12&sort_by=updated_at&order=desc'),
      api<Page<TaskItem>>('/api/tasks?limit=6'),
      api<SystemInfo>('/api/system'),
    ]);
    const value = <T,>(index: number): T | null =>
      results[index].status === 'fulfilled' ? (results[index].value as T) : null;
    const stats = value<Stats>(0);
    const meta = value<Page<Metadata>>(1);
    const taskPage = value<Page<TaskItem>>(2);
    const sys = value<SystemInfo>(3);

    if (stats) {
      setStats({
        metadata: stats.metadata,
        favorites: stats.favorites,
        media: stats.media,
        libraries: stats.libraries,
        feeds: stats.feeds,
        schedules: stats.schedules,
        pending: stats.pending,
        running: stats.running,
        partial: stats.partial,
        failed: stats.failed,
      });
    }
    if (meta) setRecent(meta.items);
    if (taskPage) setTasks(taskPage.items);
    if (sys) setSystem(sys);
    // 部分请求失败时如实提示（数据保持部分展示），不再静默吞掉 rejection。
    setLoadError(
      results.some((r) => r.status === 'rejected') ? '部分数据加载失败，请稍后重试' : '',
    );
    setLoading(false);
    setSyncedAt(new Date());
  }, []);

  useEffect(() => {
    const initial = setTimeout(() => void load(), 0);
    // 页面不可见或用户正在选中文本时不轮询：既省请求，也不会清掉复制选区。
    const timer = setInterval(() => {
      if (!shouldSkipPoll()) void load();
    }, 10000);
    return () => {
      clearTimeout(initial);
      clearInterval(timer);
    };
  }, [load]);

  const taskSummary = (task: TaskItem): string => {
    const payload = task.payload ?? {};
    const number = payload.number;
    if (typeof number === 'string' && number) return number;
    if (payload.media_file_id) return `文件 #${String(payload.media_file_id)}`;
    if (payload.library_id) return `媒体库 #${String(payload.library_id)}`;
    if (payload.feed_id) return `订阅 #${String(payload.feed_id)}`;
    return '—';
  };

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
    tab: Tab;
  }[] = [
    {
      key: 'metadata',
      label: '片库条目',
      value: stats.metadata,
      hint: `${stats.favorites} 条已收藏`,
      icon: Clapperboard,
      tab: 'metadata',
    },
    {
      key: 'media',
      label: '媒体文件',
      value: stats.media,
      hint: '已登记的视频索引',
      icon: FolderTree,
      tab: 'media',
    },
    {
      key: 'libraries',
      label: '媒体库',
      value: stats.libraries,
      hint: '受监控的目录',
      icon: Library,
      tab: 'libraries',
    },
    {
      key: 'queued',
      label: '待执行任务',
      value: stats.pending,
      hint: `${stats.running} 个正在运行`,
      icon: ListChecks,
      tab: 'tasks',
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
      tab: 'tasks',
    },
    {
      key: 'feeds',
      label: '订阅源',
      value: stats.feeds,
      hint: `${stats.schedules} 条定时计划`,
      icon: Rss,
      tab: 'feeds',
    },
  ];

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

  return (
    <div className="flex h-full flex-col gap-4 overflow-y-auto pr-0.5 pb-2">
      {loadError && (
        <div role="alert" className="panel px-4 py-2.5 text-[12px] text-rose-ink">
          {loadError}
        </div>
      )}
      <section className="hero-panel">
        <div>
          <div className="hero-panel__eyebrow">影片元数据中心</div>
          <h2 className="hero-title">影片档案集中管理</h2>
          <p className="hero-copy">
            多来源抓取、字段择优、媒体库扫描与整理落盘，全部在本地 Docker 中完成。
            输入番号即可开始一次刮削。
          </p>
        </div>
        <div className="hero-form">
          <div className="scrape-field">
            <Search size={16} className="scrape-field__icon" />
            <input
              id="scrape-input"
              aria-label="要刮削的番号"
              value={scrapeNumber}
              onChange={(e) => setScrapeNumber(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === 'Enter') void scrape();
              }}
              placeholder="输入番号，例如 ABC-123"
            />
            <Button variant="primary" onClick={() => void scrape()} disabled={scraping}>
              {scraping ? <Spinner /> : <Play size={13} />} 刮削
            </Button>
          </div>
          <p className="hero-meta">
            {pollingPaused
              ? '自动刷新已暂停，点击顶栏「恢复刷新」继续'
              : syncedAt
                ? `数据同步于 ${syncedAt.toLocaleTimeString('zh-CN')}`
                : '正在同步…'}
          </p>
        </div>
      </section>

      <section className="metric-grid">
        {cards.map((card) => {
          const Icon = card.icon;
          return (
            <button
              key={card.key}
              onClick={() => onNavigate(card.tab)}
              className="metric"
              title={card.hint}
            >
              <span className="metric__head">
                <span className="metric__label">{card.label}</span>
                <Icon size={14} />
              </span>
              <span className="metric__value">{loading ? '—' : card.value}</span>
              <span className="metric__hint">{card.hint}</span>
            </button>
          );
        })}
      </section>

      <div className="grid shrink-0 grid-cols-1 gap-4 xl:grid-cols-[minmax(0,1fr)_320px]">
        <section className="panel section-block">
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
            <div className="poster-grid">
              {recent.map((item) => (
                <button
                  key={item.id}
                  onClick={() => onNavigate('metadata')}
                  className="poster-card"
                >
                  <div className="poster-fallback relative aspect-[3/4] w-full overflow-hidden">
                    <Clapperboard size={22} />
                    {(item.thumb_url || item.poster_url) && (
                      <img
                        src={imageUrl(item.thumb_url || item.poster_url)}
                        alt=""
                        loading="lazy"
                        onError={(e) => {
                          e.currentTarget.style.display = 'none';
                        }}
                        className="absolute inset-0 h-full w-full object-cover"
                      />
                    )}
                    <div className="absolute inset-x-0 bottom-0 h-14 poster-shade" />
                    <span className="poster-number absolute bottom-1.5 left-2">{item.number}</span>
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
          <section className="panel section-block">
            <SectionTitle>快捷操作</SectionTitle>
            <div className="action-list">
              {quickActions.map((action) => {
                const Icon = action.icon;
                return (
                  <button key={action.label} onClick={action.onClick} className="action-row">
                    <span className="action-row__icon">
                      <Icon size={15} />
                    </span>
                    <span className="min-w-0 flex-1">
                      <span className="action-row__label">{action.label}</span>
                      <span className="action-row__hint">{action.hint}</span>
                    </span>
                    <ArrowRight size={13} className="text-ink-mute" />
                  </button>
                );
              })}
            </div>
          </section>

          <section className="panel section-block">
            <SectionTitle
              right={
                <button
                  onClick={() => void load()}
                  className="text-ink-mute hover:text-ink"
                  title="刷新"
                  aria-label="刷新运行状态"
                >
                  <RefreshCw size={13} />
                </button>
              }
            >
              运行状态
            </SectionTitle>
            <div className="detail-list">
              <div className="detail-list__row">
                <span className="detail-list__label">
                  <Database size={13} /> 版本
                </span>
                <span className="font-mono text-ink-soft">v{system?.version ?? '—'}</span>
              </div>
              <div className="detail-list__row">
                <span className="detail-list__label">
                  <ShieldCheck size={13} /> API 鉴权
                </span>
                <Badge dot tone={system?.auth_enabled ? 'green' : 'rose'}>
                  {system?.auth_enabled ? '已启用' : '已关闭'}
                </Badge>
              </div>
              <div className="detail-list__row">
                <span className="detail-list__label">
                  <Monitor size={13} /> 外部渲染
                </span>
                <Badge dot tone={system?.cdp_enabled ? 'green' : 'slate'}>
                  {system?.cdp_enabled ? '已配置' : '未配置'}
                </Badge>
              </div>
              <div className="detail-list__rule">
                <div className="detail-list__key">数据目录</div>
                <div className="detail-list__value" title={system?.data_dir}>
                  {system?.data_dir ?? '—'}
                </div>
              </div>
              <div>
                <div className="detail-list__key">数据库</div>
                <div className="detail-list__value" title={system?.database}>
                  {system?.database ?? '—'}
                </div>
              </div>
            </div>
          </section>
        </div>
      </div>

      <section className="panel section-block shrink-0">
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
          <div className="task-list">
            {tasks.map((task) => (
              <button key={task.id} onClick={() => onNavigate('tasks')} className="task-row">
                <span className="w-12 shrink-0 font-mono text-[11px] text-ink-mute">
                  #{task.id}
                </span>
                <span className="w-24 shrink-0 text-[12px] text-ink-soft">
                  {taskLabels[task.type] ?? task.type}
                </span>
                <span className="min-w-0 flex-1 truncate font-mono text-[11px] text-ink-mute">
                  {taskSummary(task)}
                </span>
                <span className="hidden shrink-0 text-[11px] text-ink-mute sm:block">
                  {shortTime(task.created_at)}
                </span>
                <Badge tone={statusTone(task.status)} dot>
                  {statusLabel[task.status] ?? task.status}
                </Badge>
              </button>
            ))}
          </div>
        )}
      </section>

      <div className="inline-note flex shrink-0 flex-wrap items-center gap-x-5 gap-y-2 px-1">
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
