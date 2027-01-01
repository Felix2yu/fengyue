<script lang="ts">
  import '../index.css';
  import { onMount } from 'svelte';
  import { page } from '$app/state';
  import { Check, KeyRound, ListPlus, Menu, Pause, Play, X } from '@lucide/svelte';
  import { ApiError, api } from '../lib/api';
  import { navGroups, navItems, settingsItem, type NavItem } from '../lib/nav';
  import { isPollingPaused, setPollingPaused, shouldSkipPoll } from '../lib/polling.svelte';
  import { theme } from '../lib/theme.svelte';
  import {
    dismissToast,
    getToast,
    isSidebarOpen,
    navigate,
    notify,
    setSidebarOpen,
  } from '../lib/shell.svelte';
  import { registerServiceWorker } from '../lib/pwa';
  import Button from '../lib/components/ui/Button.svelte';
  import Spinner from '../lib/components/ui/Spinner.svelte';
  import ThemePicker from '../lib/components/ThemePicker.svelte';
  import BatchImportModal from '../lib/components/BatchImport.svelte';
  import ConfirmDialog from '../lib/components/ConfirmDialog.svelte';

  let { children } = $props();

  let ready = $state(false);
  let needsLogin = $state(false);
  let token = $state('');
  let loginError = $state('');
  let loggingIn = $state(false);
  let tokenInput = $state<HTMLInputElement | null>(null);

  // 程序式聚焦替代 autofocus（svelte a11y_autofocus）：令牌输入框挂载后聚焦。
  $effect(() => tokenInput?.focus());
  let pending = $state(0);
  let running = $state(0);
  let quick = $state(false);
  let sidebarOpen = $derived(isSidebarOpen());
  let toast = $derived(getToast());
  let pollingPaused = $derived(isPollingPaused());

  // 当前标签页从地址栏推导（原 App 的 tabFromPath），未知路径回落总览。
  const tab = $derived.by(() => {
    const segment = page.url.pathname.split('/').filter(Boolean)[0];
    return navItems.some((item) => item.id === segment) ? segment : 'overview';
  });
  const current = $derived(navItems.find((item) => item.id === tab) ?? navItems[0]);

  onMount(() => {
    registerServiceWorker();
  });

  // 启动握手：先问鉴权状态，需要登录再探一次 /api/system 区分 401。
  $effect(() => {
    void (async () => {
      try {
        const res = await api<{ auth_enabled: boolean }>('/api/auth/status');
        if (!res.auth_enabled) {
          ready = true;
          return;
        }
        try {
          await api('/api/system');
          ready = true;
        } catch (err) {
          if (err instanceof ApiError && err.status === 401) needsLogin = true;
          ready = true;
        }
      } catch {
        ready = true;
      }
    })();
  });

  // 任务角标轮询：5 秒一次，页面不可见 / 选中文本 / 手动暂停时跳过。
  $effect(() => {
    if (!ready || needsLogin) return;
    const load = () => {
      api<{ total: number }>('/api/tasks?status=pending&limit=1')
        .then((res) => (pending = res.total))
        .catch(() => undefined);
      api<{ total: number }>('/api/tasks?status=running&limit=1')
        .then((res) => (running = res.total))
        .catch(() => undefined);
    };
    load();
    const timer = setInterval(() => {
      // 页面不可见或用户正在选中文本时跳过，避免打断复制。
      if (shouldSkipPoll()) return;
      load();
    }, 5000);
    return () => clearInterval(timer);
  });

  async function submitLogin(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    loginError = '';
    loggingIn = true;
    try {
      await api('/api/auth/login', {
        method: 'POST',
        body: JSON.stringify({ token }),
      });
      needsLogin = false;
    } catch (err) {
      loginError = (err as Error).message;
    } finally {
      loggingIn = false;
    }
  }
</script>

{#snippet brandMark(size: number)}
  <img
    src="/brand/icon-small.svg"
    width={size}
    height={size}
    alt=""
    draggable="false"
    class="brand-mark shrink-0 select-none"
  />
{/snippet}

{#snippet brand()}
  <div class="flex items-center gap-2.5">
    {@render brandMark(34)}
    <div class="min-w-0">
      <div class="brand-name">风月</div>
      <div class="brand-sub mt-1">Fengyue</div>
    </div>
  </div>
{/snippet}

{#snippet navLink(item: NavItem)}
  <button
    onclick={() => navigate(item.id)}
    aria-current={tab === item.id ? 'page' : undefined}
    class="nav-item {tab === item.id ? 'nav-item--active' : ''}"
  >
    <item.icon size={17} class="nav-item__icon" />
    <span class="nav-item__label">{item.label}</span>
    {#if item.id === 'tasks' && pending > 0}<span class="nav-count">{pending}</span>{/if}
  </button>
{/snippet}

{#snippet sidebar()}
  <div class="flex h-16 shrink-0 items-center px-5">
    {@render brand()}
  </div>
  <nav class="flex min-h-0 flex-1 flex-col gap-6 overflow-y-auto px-3 py-2">
    {#each navGroups as group (group.title)}
      <div>
        <div class="nav-group-label mb-1.5 px-3">{group.title}</div>
        <div class="flex flex-col gap-0.5">
          {#each group.items as item (item.id)}
            {@render navLink(item)}
          {/each}
        </div>
      </div>
    {/each}
  </nav>
  <div class="flex flex-col gap-2 border-t border-line px-3 py-3">
    <div class="flex items-center gap-2 px-1">
      <span class="nav-group-label pl-1">外观</span>
      <div class="ml-auto">
        <ThemePicker mode={theme.mode} onchange={(next) => theme.setMode(next)} compact />
      </div>
    </div>
    {@render navLink(settingsItem)}
    <div class="flex items-center gap-2 px-3 py-1 text-[10px] text-ink-mute">
      <span class="status-dot {running > 0 ? '' : 'status-dot--idle'}"></span>
      {running > 0 ? `${running} 个任务运行中` : '服务运行正常'}
      <span class="ml-auto font-mono">v0.1.0</span>
    </div>
  </div>
{/snippet}

{#if !ready}
  <div class="flex h-full flex-col items-center justify-center gap-4 bg-canvas">
    {@render brandMark(44)}
    <div class="flex items-center gap-2 text-[13px] text-ink-soft">
      <Spinner /> 正在连接风月…
    </div>
  </div>
{:else if needsLogin}
  <div class="flex h-full items-center justify-center bg-canvas px-4">
    <form class="panel w-full max-w-sm animate-fade-up p-7" onsubmit={(e) => void submitLogin(e)}>
      <div class="mb-6 flex flex-col items-center gap-3 text-center">
        {@render brandMark(42)}
        <div>
          <h1 class="brand-name text-lg">登录风月</h1>
          <p class="mt-2 text-[12px] leading-5 text-ink-mute">
            令牌在容器首次启动时打印到
            <code class="rounded bg-tint-strong px-1 py-0.5 font-mono text-[11px]">
              docker logs fengyue
            </code>，也可从数据目录的 token 文件读取。
          </p>
        </div>
      </div>
      <input
        type="password"
        name="token"
        bind:this={tokenInput}
        autocomplete="current-password"
        aria-label="访问令牌"
        aria-invalid={loginError ? true : null}
        aria-describedby={loginError ? 'login-error' : null}
        bind:value={token}
        placeholder="访问令牌"
        class="w-full"
      />
      {#if loginError}
        <div id="login-error" role="alert" class="mt-2 text-[12px] text-rose-ink">{loginError}</div>
      {/if}
      <Button type="submit" variant="primary" class="mt-4 w-full" disabled={loggingIn}>
        {#if loggingIn}<Spinner />{:else}<KeyRound size={14} />{/if} 登录
      </Button>
    </form>
  </div>
{:else}
  <div class="flex h-full overflow-hidden">
    <aside class="sidebar-rail hidden w-[232px] shrink-0 flex-col lg:flex">
      {@render sidebar()}
    </aside>

    {#if sidebarOpen}
      <div class="fixed inset-0 z-40 lg:hidden">
        <div
          class="overlay__backdrop"
          onclick={() => setSidebarOpen(false)}
          aria-hidden="true"
        ></div>
        <aside class="sidebar-drawer relative flex h-full w-[248px] animate-fade-up flex-col">
          <button
            class="icon-btn absolute top-4 right-4"
            onclick={() => setSidebarOpen(false)}
            aria-label="关闭导航"
          >
            <X size={16} />
          </button>
          {@render sidebar()}
        </aside>
      </div>
    {/if}

    <main class="flex min-w-0 flex-1 flex-col">
      <header class="app-header flex h-16 shrink-0 items-center gap-3 px-4 lg:px-7">
        <button
          class="icon-btn lg:hidden"
          onclick={() => setSidebarOpen(true)}
          aria-label="打开导航"
        >
          <Menu size={16} />
        </button>
        <div class="min-w-0">
          <h1 class="app-title truncate">{current.label}</h1>
          <p class="mt-0.5 hidden truncate text-[11px] text-ink-mute sm:block">
            {current.description}
          </p>
        </div>
        <div class="ml-auto flex items-center gap-2">
          <Button
            variant={pollingPaused ? 'secondary' : 'ghost'}
            size="sm"
            onclick={() => setPollingPaused(!pollingPaused)}
            title={pollingPaused ? '恢复自动刷新' : '暂停自动刷新，页面不再自动拉取'}
          >
            {#if pollingPaused}<Play size={13} />{:else}<Pause size={13} />{/if}
            <span class="hidden sm:inline">{pollingPaused ? '恢复刷新' : '暂停刷新'}</span>
          </Button>
          <div class="status-pill hidden md:flex">
            <span class="status-dot"></span>
            本地运行
            {#if running > 0}
              <span class="text-line-strong">|</span>
              <span class="text-accent-ink">{running} 运行中</span>
            {/if}
          </div>
          <Button variant="primary" onclick={() => (quick = true)}>
            <ListPlus size={14} />
            <span class="hidden sm:inline">添加影片</span>
          </Button>
        </div>
      </header>

      <div class="min-h-0 flex-1 overflow-hidden p-4 lg:p-6">
        {@render children()}
      </div>
    </main>

    {#if quick}
      <BatchImportModal {notify} onClose={() => (quick = false)} />
    {/if}

    {#if toast}
      {#key toast.id}
        <div
          role="status"
          aria-live="polite"
          class="toast fixed right-5 bottom-5 z-[60] animate-toast-in"
        >
          <span class="toast__icon">
            <Check size={12} />
          </span>
          <span class="min-w-0 flex-1 leading-5">{toast.text}</span>
          <button
            class="text-ink-mute transition-colors hover:text-ink"
            onclick={dismissToast}
            aria-label="关闭提示"
          >
            <X size={13} />
          </button>
        </div>
      {/key}
    {/if}
  </div>
{/if}

<ConfirmDialog />
