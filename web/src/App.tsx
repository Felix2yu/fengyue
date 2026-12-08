import { useCallback, useEffect, useState } from 'react';
import {
  Clock,
  Film,
  FolderOpen,
  HardDrive,
  ListTodo,
  Rss,
  Search,
  Settings as SettingsIcon,
  Sparkles,
  X,
} from 'lucide-react';
import { ApiError, api } from './api';
import { Button, Modal } from './components/ui';
import FeedsPage from './pages/FeedsPage';
import LibrariesPage from './pages/LibrariesPage';
import MediaPage from './pages/MediaPage';
import MetadataPage from './pages/MetadataPage';
import SchedulesPage from './pages/SchedulesPage';
import SettingsPage from './pages/SettingsPage';
import TasksPage from './pages/TasksPage';

type Tab = 'metadata' | 'media' | 'libraries' | 'tasks' | 'feeds' | 'schedules' | 'settings';

const nav: { id: Tab; label: string; icon: typeof Film }[] = [
  { id: 'metadata', label: '片库', icon: Film },
  { id: 'media', label: '媒体文件', icon: FolderOpen },
  { id: 'libraries', label: '媒体库', icon: HardDrive },
  { id: 'tasks', label: '任务', icon: ListTodo },
  { id: 'feeds', label: '订阅', icon: Rss },
  { id: 'schedules', label: '计划', icon: Clock },
  { id: 'settings', label: '设置', icon: SettingsIcon },
];

export default function App() {
  const [tab, setTab] = useState<Tab>('metadata');
  const [ready, setReady] = useState(false);
  const [needsLogin, setNeedsLogin] = useState(false);
  const [token, setToken] = useState('');
  const [loginError, setLoginError] = useState('');
  const [toast, setToast] = useState<{ text: string; id: number } | null>(null);
  const [pending, setPending] = useState(0);
  const [quick, setQuick] = useState(false);
  const [quickNumber, setQuickNumber] = useState('');

  const notify = useCallback((text: string) => {
    setToast({ text, id: Date.now() });
  }, []);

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
            else setReady(true);
          });
      })
      .catch(() => setReady(true));
  }, []);

  useEffect(() => {
    if (!ready) return;
    const load = () => {
      api<{ total: number }>(`/api/tasks?status=pending&limit=1`)
        .then((res) => setPending(res.total))
        .catch(() => undefined);
    };
    load();
    const timer = setInterval(load, 5000);
    return () => clearInterval(timer);
  }, [ready]);

  if (!ready) {
    return (
      <div className="flex h-full items-center justify-center text-slate-500">
        正在连接 fengyue…
      </div>
    );
  }

  if (needsLogin) {
    return (
      <div className="flex h-full items-center justify-center bg-[#0a0e17]">
        <form
          className="panel w-80 p-5"
          onSubmit={async (e) => {
            e.preventDefault();
            setLoginError('');
            try {
              await api('/api/auth/login', {
                method: 'POST',
                body: JSON.stringify({ token }),
              });
              setNeedsLogin(false);
            } catch (err) {
              setLoginError((err as Error).message);
            }
          }}
        >
          <div className="mb-4 flex items-center gap-2">
            <Sparkles size={18} className="text-blue-400" />
            <h1 className="text-base font-semibold text-slate-100">fengyue 登录</h1>
          </div>
          <p className="mb-3 text-[11px] leading-5 text-slate-500">
            令牌在容器首次启动时打印到 <code>docker logs fengyue</code>，也可从数据目录的 token
            文件读取。
          </p>
          <input
            type="password"
            value={token}
            onChange={(e) => setToken(e.target.value)}
            placeholder="访问令牌"
            className="w-full"
            autoFocus
          />
          {loginError && <div className="mt-2 text-xs text-rose-400">{loginError}</div>}
          <Button type="submit" variant="primary" className="mt-3 w-full justify-center">
            登录
          </Button>
        </form>
      </div>
    );
  }

  return (
    <div className="flex h-full overflow-hidden bg-[#0a0e17]">
      <aside className="flex w-[164px] shrink-0 flex-col border-r border-slate-800/80 bg-[#0d1220]">
        <div className="flex h-12 items-center gap-2 border-b border-slate-800/80 px-3">
          <Sparkles size={16} className="text-blue-400" />
          <span className="text-sm font-semibold tracking-wide text-slate-100">fengyue</span>
        </div>
        <nav className="flex-1 py-2">
          {nav.map((item) => {
            const Icon = item.icon;
            const active = tab === item.id;
            return (
              <button
                key={item.id}
                onClick={() => setTab(item.id)}
                className={`flex w-full items-center gap-2 px-3 py-2 text-left text-xs transition-colors ${
                  active
                    ? 'border-l-2 border-blue-500 bg-blue-950/30 text-blue-300'
                    : 'border-l-2 border-transparent text-slate-400 hover:bg-slate-800/40 hover:text-slate-200'
                }`}
              >
                <Icon size={14} />
                <span>{item.label}</span>
                {item.id === 'tasks' && pending > 0 && (
                  <span className="ml-auto rounded-full bg-blue-900/70 px-1.5 text-[10px] text-blue-200">
                    {pending}
                  </span>
                )}
              </button>
            );
          })}
        </nav>
        <div className="border-t border-slate-800/80 px-3 py-2 text-[10px] text-slate-600">
          Docker · Go + React
        </div>
      </aside>

      <main className="flex min-w-0 flex-1 flex-col">
        <header className="flex h-12 shrink-0 items-center gap-2 border-b border-slate-800/80 bg-[#0d1220] px-3">
          <h1 className="text-sm font-medium text-slate-200">
            {nav.find((item) => item.id === tab)?.label}
          </h1>
          <span className="text-[11px] text-slate-600">/</span>
          <span className="text-[11px] text-slate-500">
            {tab === 'metadata'
              ? '番号条目与来源择优'
              : tab === 'media'
                ? '本地视频索引'
                : tab === 'libraries'
                  ? '目录、模板与自动化'
                  : tab === 'tasks'
                    ? '持久化队列与日志'
                    : tab === 'feeds'
                      ? 'RSS / Atom 发现'
                      : tab === 'schedules'
                        ? 'cron 触发器'
                        : '冷/热配置与维护'}
          </span>
          <div className="ml-auto flex items-center gap-2">
            <Button onClick={() => setQuick(true)}>
              <Search size={13} /> 快速刮削
            </Button>
          </div>
        </header>
        <div className="min-h-0 flex-1 overflow-hidden p-2">
          {tab === 'metadata' && <MetadataPage notify={notify} />}
          {tab === 'media' && <MediaPage notify={notify} />}
          {tab === 'libraries' && <LibrariesPage notify={notify} />}
          {tab === 'tasks' && <TasksPage notify={notify} />}
          {tab === 'feeds' && <FeedsPage notify={notify} />}
          {tab === 'schedules' && <SchedulesPage notify={notify} />}
          {tab === 'settings' && <SettingsPage notify={notify} />}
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
                onClick={async () => {
                  try {
                    const res = await api<{ task_id: number }>('/api/scrape', {
                      method: 'POST',
                      body: JSON.stringify({ number: quickNumber.trim() }),
                    });
                    notify(`刮削任务 #${res.task_id} 已入队`);
                    setQuick(false);
                    setQuickNumber('');
                  } catch (err) {
                    notify((err as Error).message);
                  }
                }}
              >
                入队
              </Button>
            </>
          }
        >
          <p className="mb-3 text-xs text-slate-500">
            输入番号发起一次刮削；来源按热配置中的路由与字段优先级执行。也可直接把 JSON
            文件放入数据目录的 sources 子目录。
          </p>
          <input
            value={quickNumber}
            onChange={(e) => setQuickNumber(e.target.value)}
            placeholder="例如 ABC-123"
            className="w-full font-mono"
            autoFocus
          />
        </Modal>
      )}

      {toast && (
        <div className="fixed right-4 bottom-4 z-[60] flex max-w-sm items-center gap-2 rounded-lg border border-slate-700 bg-[#151d2e] px-3 py-2 text-xs text-slate-200 shadow-xl">
          <span>{toast.text}</span>
          <button
            className="ml-2 text-slate-500 hover:text-slate-200"
            onClick={() => setToast(null)}
          >
            <X size={13} />
          </button>
        </div>
      )}
    </div>
  );
}
