import { useCallback, useEffect, useState } from 'react';
import { Menu, Search, Sparkles, X } from 'lucide-react';
import { ApiError, api } from './api';
import { ThemePicker } from './components/ThemePicker';
import { Badge, Button, Modal, Spinner } from './components/ui';
import { navGroups, navItems, settingsItem, type Tab } from './nav';
import FeedsPage from './pages/FeedsPage';
import LibrariesPage from './pages/LibrariesPage';
import MediaPage from './pages/MediaPage';
import MetadataPage from './pages/MetadataPage';
import OverviewPage from './pages/OverviewPage';
import { useThemeMode } from './theme';
import SchedulesPage from './pages/SchedulesPage';
import SettingsPage from './pages/SettingsPage';
import TasksPage from './pages/TasksPage';

function BrandMark({ size = 34 }: { size?: number }) {
  return (
    <img
      src="/brand/icon-small.svg"
      width={size}
      height={size}
      alt=""
      draggable={false}
      className="shrink-0 select-none drop-shadow-[0_8px_20px_rgb(0_0_0/0.45)]"
    />
  );
}

function Brand({ compact = false }: { compact?: boolean }) {
  return (
    <div className="flex items-center gap-2.5">
      <BrandMark size={compact ? 30 : 34} />
      <div className="min-w-0">
        <div className="text-[15px] leading-none font-semibold tracking-wide text-ink">风月</div>
        <div className="mt-1 text-[10px] leading-none tracking-[0.18em] text-ink-mute uppercase">
          Fengyue
        </div>
      </div>
    </div>
  );
}

function tabFromPath(): Tab {
  const segment = window.location.pathname.split('/').filter(Boolean)[0];
  return navItems.some((item) => item.id === segment) ? (segment as Tab) : 'overview';
}

export default function App() {
  const [tab, setTab] = useState<Tab>(tabFromPath);
  const [ready, setReady] = useState(false);
  const [needsLogin, setNeedsLogin] = useState(false);
  const [token, setToken] = useState('');
  const [loginError, setLoginError] = useState('');
  const [loggingIn, setLoggingIn] = useState(false);
  const [toast, setToast] = useState<{ text: string; id: number } | null>(null);
  const [pending, setPending] = useState(0);
  const [running, setRunning] = useState(0);
  const [quick, setQuick] = useState(false);
  const [quickNumber, setQuickNumber] = useState('');
  const [quickBusy, setQuickBusy] = useState(false);
  const [sidebarOpen, setSidebarOpen] = useState(false);
  const [themeMode, setThemeMode] = useThemeMode();

  const notify = useCallback((text: string) => {
    setToast({ text, id: Date.now() });
  }, []);

  const current = navItems.find((item) => item.id === tab) ?? navItems[0];

  useEffect(() => {
    if (tabFromPath() !== tab) {
      window.history.replaceState(window.history.state, '', `/${tab}`);
    }
    const onPop = () => setTab(tabFromPath());
    window.addEventListener('popstate', onPop);
    return () => window.removeEventListener('popstate', onPop);
  }, [tab]);

  useEffect(() => {
    if (!toast) return;
    const timer = setTimeout(() => setToast(null), 3200);
    return () => clearTimeout(timer);
  }, [toast]);

  useEffect(() => {
    api<{ auth_enabled: boolean }>('/api/auth/status')
      .then((res) => {
        if (!res.auth_enabled) {
          setReady(true);
          return;
        }
        api('/api/system')
          .then(() => setReady(true))
          .catch((err: Error) => {
            if (err instanceof ApiError && err.status === 401) setNeedsLogin(true);
            setReady(true);
          });
      })
      .catch(() => setReady(true));
  }, []);

  useEffect(() => {
    if (!ready || needsLogin) return;
    const load = () => {
      api<{ total: number }>('/api/tasks?status=pending&limit=1')
        .then((res) => setPending(res.total))
        .catch(() => undefined);
      api<{ total: number }>('/api/tasks?status=running&limit=1')
        .then((res) => setRunning(res.total))
        .catch(() => undefined);
    };
    load();
    const timer = setInterval(load, 5000);
    return () => clearInterval(timer);
  }, [ready, needsLogin]);

  const navigate = (next: Tab) => {
    if (next !== tab) window.history.pushState(null, '', `/${next}`);
    setTab(next);
    setSidebarOpen(false);
  };

  const quickScrape = async () => {
    const number = quickNumber.trim();
    if (!number) return;
    setQuickBusy(true);
    try {
      const res = await api<{ task_id: number }>('/api/scrape', {
        method: 'POST',
        body: JSON.stringify({ number }),
      });
      notify(`刮削任务 #${res.task_id} 已入队`);
      setQuick(false);
      setQuickNumber('');
    } catch (err) {
      notify((err as Error).message);
    } finally {
      setQuickBusy(false);
    }
  };

  if (!ready) {
    return (
      <div className="flex h-full flex-col items-center justify-center gap-4 bg-canvas">
        <BrandMark size={44} />
        <div className="flex items-center gap-2 text-[13px] text-ink-soft">
          <Spinner /> 正在连接风月…
        </div>
      </div>
    );
  }

  if (needsLogin) {
    return (
      <div className="relative flex h-full items-center justify-center overflow-hidden bg-canvas px-4">
        <div className="pointer-events-none absolute -top-40 left-1/2 h-96 w-96 -translate-x-1/2 rounded-full bg-indigo-500/20 blur-3xl" />
        <div className="pointer-events-none absolute -bottom-40 right-0 h-80 w-80 rounded-full bg-violet-500/10 blur-3xl" />
        <form
          className="panel animate-[fade-up_0.25s_ease-out] relative w-full max-w-sm p-7"
          onSubmit={async (e) => {
            e.preventDefault();
            setLoginError('');
            setLoggingIn(true);
            try {
              await api('/api/auth/login', {
                method: 'POST',
                body: JSON.stringify({ token }),
              });
              setNeedsLogin(false);
            } catch (err) {
              setLoginError((err as Error).message);
            } finally {
              setLoggingIn(false);
            }
          }}
        >
          <div className="mb-6 flex flex-col items-center gap-3 text-center">
            <BrandMark size={44} />
            <div>
              <h1 className="text-lg font-semibold text-ink">登录风月</h1>
              <p className="mt-1 text-[12px] leading-5 text-ink-mute">
                令牌在容器首次启动时打印到{' '}
                <code className="rounded bg-tint-strong px-1 py-0.5 font-mono text-[11px]">
                  docker logs fengyue
                </code>
                ，也可从数据目录的 token 文件读取。
              </p>
            </div>
          </div>
          <input
            type="password"
            value={token}
            onChange={(e) => setToken(e.target.value)}
            placeholder="访问令牌"
            className="w-full"
            autoFocus
          />
          {loginError && <div className="mt-2 text-[12px] text-rose-ink">{loginError}</div>}
          <Button
            type="submit"
            variant="primary"
            className="mt-4 w-full justify-center py-2"
            disabled={loggingIn}
          >
            {loggingIn ? <Spinner /> : <Sparkles size={14} />} 登录
          </Button>
        </form>
      </div>
    );
  }

  const navLink = (item: (typeof navItems)[number], onSelect: () => void) => {
    const Icon = item.icon;
    const active = tab === item.id;
    return (
      <button
        key={item.id}
        onClick={onSelect}
        className={`group relative flex w-full items-center gap-3 rounded-xl px-3 py-2 text-left transition-colors ${
          active ? 'bg-tint-strong text-ink' : 'text-ink-soft hover:bg-tint-strong hover:text-ink'
        }`}
      >
        {active && (
          <span className="absolute top-1/2 left-0 h-5 w-[2.5px] -translate-y-1/2 rounded-full bg-gradient-to-b from-indigo-400 to-violet-500" />
        )}
        <Icon
          size={17}
          className={active ? 'text-accent-ink' : 'text-ink-mute group-hover:text-ink-soft'}
        />
        <span className="flex-1 text-[13px] font-medium">{item.label}</span>
        {item.id === 'tasks' && pending > 0 && (
          <span className="rounded-full bg-indigo-500/20 px-1.5 py-0.5 text-[10px] font-semibold text-accent-ink tabular-nums">
            {pending}
          </span>
        )}
      </button>
    );
  };

  const sidebar = (
    <>
      <div className="flex h-16 shrink-0 items-center px-5">
        <Brand />
      </div>
      <nav className="flex min-h-0 flex-1 flex-col gap-6 overflow-y-auto px-3 py-2">
        {navGroups.map((group) => (
          <div key={group.title}>
            <div className="mb-1.5 px-3 text-[10px] font-semibold tracking-[0.16em] text-ink-mute uppercase">
              {group.title}
            </div>
            <div className="flex flex-col gap-0.5">
              {group.items.map((item) => navLink(item, () => navigate(item.id)))}
            </div>
          </div>
        ))}
      </nav>
      <div className="flex flex-col gap-2 border-t border-line/70 px-3 py-3">
        <div className="flex items-center gap-2 px-1">
          <span className="pl-1 text-[10px] font-semibold tracking-[0.14em] text-ink-mute uppercase">
            外观
          </span>
          <div className="ml-auto">
            <ThemePicker mode={themeMode} onChange={setThemeMode} compact />
          </div>
        </div>
        {navLink(settingsItem, () => navigate(settingsItem.id))}
        <div className="flex items-center gap-2 px-3 py-1 text-[10px] text-ink-mute">
          <span
            className={`h-1.5 w-1.5 rounded-full ${running > 0 ? 'animate-pulse bg-emerald-400' : 'bg-emerald-500/60'}`}
          />
          {running > 0 ? `${running} 个任务运行中` : '服务运行正常'}
          <span className="ml-auto font-mono">v0.1.0</span>
        </div>
      </div>
    </>
  );

  return (
    <div className="flex h-full overflow-hidden">
      <aside className="hidden w-[232px] shrink-0 flex-col border-r border-line/70 bg-surface/45 backdrop-blur-xl lg:flex">
        {sidebar}
      </aside>

      {sidebarOpen && (
        <div className="fixed inset-0 z-40 lg:hidden">
          <div
            className="absolute inset-0 bg-black/60 backdrop-blur-sm"
            onClick={() => setSidebarOpen(false)}
          />
          <aside className="animate-[fade-up_0.2s_ease-out] relative flex h-full w-[248px] flex-col border-r border-line bg-surface shadow-2xl">
            <button
              className="absolute top-4 right-4 rounded-lg p-1.5 text-ink-mute hover:bg-tint-strong hover:text-ink"
              onClick={() => setSidebarOpen(false)}
              aria-label="关闭导航"
            >
              <X size={16} />
            </button>
            {sidebar}
          </aside>
        </div>
      )}

      <main className="flex min-w-0 flex-1 flex-col">
        <header className="flex h-16 shrink-0 items-center gap-3 border-b border-line/70 bg-canvas/55 px-4 backdrop-blur-xl lg:px-7">
          <button
            className="rounded-lg border border-line p-2 text-ink-soft hover:bg-tint-strong lg:hidden"
            onClick={() => setSidebarOpen(true)}
            aria-label="打开导航"
          >
            <Menu size={16} />
          </button>
          <div className="min-w-0">
            <h1 className="truncate text-[16px] leading-tight font-semibold tracking-tight text-ink">
              {current.label}
            </h1>
            <p className="mt-0.5 hidden truncate text-[11px] text-ink-mute sm:block">
              {current.description}
            </p>
          </div>
          <div className="ml-auto flex items-center gap-2">
            <div className="hidden items-center gap-2 rounded-full border border-line bg-tint px-3 py-1.5 text-[11px] text-ink-mute md:flex">
              <span className="h-1.5 w-1.5 rounded-full bg-emerald-400" />
              本地运行
              {running > 0 && (
                <>
                  <span className="text-line-strong">|</span>
                  <span className="text-accent-ink">{running} 运行中</span>
                </>
              )}
            </div>
            <Button variant="primary" onClick={() => setQuick(true)}>
              <Search size={14} />
              <span className="hidden sm:inline">快速刮削</span>
            </Button>
          </div>
        </header>

        <div className="min-h-0 flex-1 overflow-hidden p-4 lg:p-6">
          {tab === 'overview' && <OverviewPage notify={notify} onNavigate={navigate} />}
          {tab === 'metadata' && <MetadataPage notify={notify} />}
          {tab === 'media' && <MediaPage notify={notify} />}
          {tab === 'libraries' && <LibrariesPage notify={notify} />}
          {tab === 'tasks' && <TasksPage notify={notify} />}
          {tab === 'feeds' && <FeedsPage notify={notify} />}
          {tab === 'schedules' && <SchedulesPage notify={notify} />}
          {tab === 'settings' && (
            <SettingsPage notify={notify} themeMode={themeMode} onThemeChange={setThemeMode} />
          )}
        </div>
      </main>

      {quick && (
        <Modal
          title="快速刮削"
          onClose={() => setQuick(false)}
          footer={
            <>
              <Button onClick={() => setQuick(false)}>取消</Button>
              <Button
                variant="primary"
                disabled={quickBusy || !quickNumber.trim()}
                onClick={() => void quickScrape()}
              >
                {quickBusy ? <Spinner /> : <Sparkles size={14} />} 加入队列
              </Button>
            </>
          }
        >
          <p className="mb-4 text-[12px] leading-6 text-ink-soft">
            输入番号发起一次刮削。来源路由与字段优先级按热配置执行；也可以把 JSON 文件放入数据目录的
            sources 子目录。
          </p>
          <div className="rounded-xl border border-line bg-canvas/50 p-3">
            <label className="mb-1.5 block text-[11px] font-medium tracking-wide text-ink-mute uppercase">
              番号
            </label>
            <input
              value={quickNumber}
              onChange={(e) => setQuickNumber(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === 'Enter') void quickScrape();
              }}
              placeholder="例如 ABC-123"
              className="w-full font-mono text-[14px]"
              autoFocus
            />
          </div>
          <div className="mt-3 flex items-center gap-2 text-[11px] text-ink-mute">
            <Badge tone="blue">提示</Badge>
            任务会进入持久化队列，可在「任务」页面查看实时日志。
          </div>
        </Modal>
      )}

      {toast && (
        <div
          key={toast.id}
          className="animate-[toast-in_0.22s_cubic-bezier(0.22,1,0.36,1)] fixed right-5 bottom-5 z-[60] flex max-w-sm items-start gap-2.5 rounded-xl border border-line-strong bg-elevated/95 px-4 py-3 text-[12.5px] text-ink shadow-2xl backdrop-blur-xl"
        >
          <span className="mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-indigo-500/15 text-accent-ink">
            <Sparkles size={12} />
          </span>
          <span className="leading-5">{toast.text}</span>
          <button
            className="ml-1 mt-0.5 text-ink-mute transition-colors hover:text-ink"
            onClick={() => setToast(null)}
            aria-label="关闭提示"
          >
            <X size={13} />
          </button>
        </div>
      )}
    </div>
  );
}
