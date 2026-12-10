import { useCallback, useEffect, useState } from 'react';
import { Check, KeyRound, ListPlus, Menu, Pause, Play, X } from 'lucide-react';
import { ApiError, api } from './api';
import { BatchImportModal } from './components/BatchImport';
import { ThemePicker } from './components/ThemePicker';
import { Button, Spinner } from './components/ui';
import { navGroups, navItems, settingsItem, type Tab } from './nav';
import { setPollingPaused, shouldSkipPoll, usePollingPaused } from './polling';
import ActorsPage from './pages/ActorsPage';
import CategoriesPage from './pages/CategoriesPage';
import FeedsPage from './pages/FeedsPage';
import LibrariesPage from './pages/LibrariesPage';
import LogsPage from './pages/LogsPage';
import NetworkPage from './pages/NetworkPage';
import MediaPage from './pages/MediaPage';
import MetadataPage from './pages/MetadataPage';
import OverviewPage from './pages/OverviewPage';
import { useThemeMode } from './theme';
import SchedulesPage from './pages/SchedulesPage';
import SettingsPage from './pages/SettingsPage';
import TagsPage from './pages/TagsPage';
import TasksPage from './pages/TasksPage';

function BrandMark({ size = 34 }: { size?: number }) {
  return (
    <img
      src="/brand/icon-small.svg"
      width={size}
      height={size}
      alt=""
      draggable={false}
      className="brand-mark shrink-0 select-none"
    />
  );
}

function Brand({ compact = false }: { compact?: boolean }) {
  return (
    <div className="flex items-center gap-2.5">
      <BrandMark size={compact ? 30 : 34} />
      <div className="min-w-0">
        <div className="brand-name">风月</div>
        <div className="brand-sub mt-1">Fengyue</div>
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
  const [sidebarOpen, setSidebarOpen] = useState(false);
  const [themeMode, setThemeMode] = useThemeMode();
  const pollingPaused = usePollingPaused();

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
    const timer = setInterval(() => {
      // 页面不可见或用户正在选中文本时跳过，避免打断复制。
      if (shouldSkipPoll()) return;
      load();
    }, 5000);
    return () => clearInterval(timer);
  }, [ready, needsLogin]);

  const navigate = (next: Tab, query?: string) => {
    const path = `/${next}${query ? `?${query}` : ''}`;
    if (path !== `${window.location.pathname}${window.location.search}`) {
      window.history.pushState(null, '', path);
    }
    setTab(next);
    setSidebarOpen(false);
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
      <div className="flex h-full items-center justify-center bg-canvas px-4">
        <form
          className="panel animate-fade-up w-full max-w-sm p-7"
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
            <BrandMark size={42} />
            <div>
              <h1 className="brand-name text-lg">登录风月</h1>
              <p className="mt-2 text-[12px] leading-5 text-ink-mute">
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
            name="token"
            autoComplete="current-password"
            aria-label="访问令牌"
            aria-invalid={loginError ? true : undefined}
            aria-describedby={loginError ? 'login-error' : undefined}
            value={token}
            onChange={(e) => setToken(e.target.value)}
            placeholder="访问令牌"
            className="w-full"
            autoFocus
          />
          {loginError && (
            <div id="login-error" role="alert" className="mt-2 text-[12px] text-rose-ink">
              {loginError}
            </div>
          )}
          <Button type="submit" variant="primary" className="mt-4 w-full" disabled={loggingIn}>
            {loggingIn ? <Spinner /> : <KeyRound size={14} />} 登录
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
        aria-current={active ? 'page' : undefined}
        className={`nav-item ${active ? 'nav-item--active' : ''}`}
      >
        <Icon size={17} className="nav-item__icon" />
        <span className="nav-item__label">{item.label}</span>
        {item.id === 'tasks' && pending > 0 && <span className="nav-count">{pending}</span>}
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
            <div className="nav-group-label mb-1.5 px-3">{group.title}</div>
            <div className="flex flex-col gap-0.5">
              {group.items.map((item) => navLink(item, () => navigate(item.id)))}
            </div>
          </div>
        ))}
      </nav>
      <div className="flex flex-col gap-2 border-t border-line px-3 py-3">
        <div className="flex items-center gap-2 px-1">
          <span className="nav-group-label pl-1">外观</span>
          <div className="ml-auto">
            <ThemePicker mode={themeMode} onChange={setThemeMode} compact />
          </div>
        </div>
        {navLink(settingsItem, () => navigate(settingsItem.id))}
        <div className="flex items-center gap-2 px-3 py-1 text-[10px] text-ink-mute">
          <span className={`status-dot ${running > 0 ? '' : 'status-dot--idle'}`} />
          {running > 0 ? `${running} 个任务运行中` : '服务运行正常'}
          <span className="ml-auto font-mono">v0.1.0</span>
        </div>
      </div>
    </>
  );

  return (
    <div className="flex h-full overflow-hidden">
      <aside className="sidebar-rail hidden w-[232px] shrink-0 flex-col lg:flex">{sidebar}</aside>

      {sidebarOpen && (
        <div className="fixed inset-0 z-40 lg:hidden">
          <div className="overlay__backdrop" onClick={() => setSidebarOpen(false)} aria-hidden />
          <aside className="sidebar-drawer animate-fade-up relative flex h-full w-[248px] flex-col">
            <button
              className="icon-btn absolute top-4 right-4"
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
        <header className="app-header flex h-16 shrink-0 items-center gap-3 px-4 lg:px-7">
          <button
            className="icon-btn lg:hidden"
            onClick={() => setSidebarOpen(true)}
            aria-label="打开导航"
          >
            <Menu size={16} />
          </button>
          <div className="min-w-0">
            <h1 className="app-title truncate">{current.label}</h1>
            <p className="mt-0.5 hidden truncate text-[11px] text-ink-mute sm:block">
              {current.description}
            </p>
          </div>
          <div className="ml-auto flex items-center gap-2">
            <Button
              variant={pollingPaused ? 'secondary' : 'ghost'}
              size="sm"
              onClick={() => setPollingPaused(!pollingPaused)}
              title={pollingPaused ? '恢复自动刷新' : '暂停自动刷新，页面不再自动拉取'}
            >
              {pollingPaused ? <Play size={13} /> : <Pause size={13} />}
              <span className="hidden sm:inline">{pollingPaused ? '恢复刷新' : '暂停刷新'}</span>
            </Button>
            <div className="status-pill hidden md:flex">
              <span className="status-dot" />
              本地运行
              {running > 0 && (
                <>
                  <span className="text-line-strong">|</span>
                  <span className="text-accent-ink">{running} 运行中</span>
                </>
              )}
            </div>
            <Button variant="primary" onClick={() => setQuick(true)}>
              <ListPlus size={14} />
              <span className="hidden sm:inline">添加影片</span>
            </Button>
          </div>
        </header>

        <div className="min-h-0 flex-1 overflow-hidden p-4 lg:p-6">
          {tab === 'overview' && <OverviewPage notify={notify} onNavigate={navigate} />}
          {tab === 'categories' && <CategoriesPage notify={notify} onNavigate={navigate} />}
          {tab === 'tags' && <TagsPage notify={notify} />}
          {tab === 'actors' && <ActorsPage notify={notify} />}
          {tab === 'metadata' && <MetadataPage notify={notify} />}
          {tab === 'media' && <MediaPage notify={notify} />}
          {tab === 'libraries' && <LibrariesPage notify={notify} />}
          {tab === 'tasks' && <TasksPage notify={notify} />}
          {tab === 'feeds' && <FeedsPage notify={notify} />}
          {tab === 'schedules' && <SchedulesPage notify={notify} />}
          {tab === 'logs' && <LogsPage notify={notify} />}
          {tab === 'network' && <NetworkPage notify={notify} />}
          {tab === 'settings' && (
            <SettingsPage notify={notify} themeMode={themeMode} onThemeChange={setThemeMode} />
          )}
        </div>
      </main>

      {quick && <BatchImportModal notify={notify} onClose={() => setQuick(false)} />}

      {toast && (
        <div
          key={toast.id}
          role="status"
          aria-live="polite"
          className="toast animate-toast-in fixed right-5 bottom-5 z-[60]"
        >
          <span className="toast__icon">
            <Check size={12} />
          </span>
          <span className="min-w-0 flex-1 leading-5">{toast.text}</span>
          <button
            className="text-ink-mute transition-colors hover:text-ink"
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
