<script lang="ts">
  // 单一动态路由承载全部标签页：路径首段命中导航表才切换，未知路径回落总览
  // （与原 App.tsx 的 tabFromPath 语义一致）。
  import { goto } from '$app/navigation';
  import { resolve } from '$app/paths';
  import { page } from '$app/state';
  import { onMount } from 'svelte';
  import { navItems } from './nav';
  import { navigate, notify } from './shell.svelte';
  import { theme } from './theme.svelte';
  import ActorsPage from './pages/ActorsPage.svelte';
  import CategoriesPage from './pages/CategoriesPage.svelte';
  import FeedsPage from './pages/FeedsPage.svelte';
  import LibrariesPage from './pages/LibrariesPage.svelte';
  import LogsPage from './pages/LogsPage.svelte';
  import MediaPage from './pages/MediaPage.svelte';
  import MetadataPage from './pages/MetadataPage.svelte';
  import NetworkPage from './pages/NetworkPage.svelte';
  import OverviewPage from './pages/OverviewPage.svelte';
  import SchedulesPage from './pages/SchedulesPage.svelte';
  import SettingsPage from './pages/SettingsPage.svelte';
  import TagsPage from './pages/TagsPage.svelte';
  import TasksPage from './pages/TasksPage.svelte';

  const tab = $derived.by(() => {
    const segment = page.url.pathname.split('/').filter(Boolean)[0];
    return navItems.some((item) => item.id === segment) ? segment : 'overview';
  });

  // 原 App 进入 / 时把地址补写成 /overview；同路由只替换历史，不重挂载。
  onMount(() => {
    if (page.url.pathname === '/') {
      // 路由 id 是 /[[tab]]，用路由 id + 参数解析出具体路径（resolve 对非路由字面量按 pathname 处理）。
      void goto(resolve('/[[tab]]', { tab: 'overview' }), { replaceState: true });
    }
  });
</script>

{#if tab === 'overview'}
  <OverviewPage {notify} onNavigate={navigate} />
{:else if tab === 'categories'}
  <CategoriesPage {notify} onNavigate={navigate} />
{:else if tab === 'tags'}
  <TagsPage {notify} />
{:else if tab === 'actors'}
  <ActorsPage {notify} />
{:else if tab === 'metadata'}
  <MetadataPage {notify} />
{:else if tab === 'media'}
  <MediaPage {notify} />
{:else if tab === 'libraries'}
  <LibrariesPage {notify} />
{:else if tab === 'tasks'}
  <TasksPage {notify} />
{:else if tab === 'feeds'}
  <FeedsPage {notify} />
{:else if tab === 'schedules'}
  <SchedulesPage {notify} />
{:else if tab === 'logs'}
  <LogsPage {notify} />
{:else if tab === 'network'}
  <NetworkPage {notify} />
{:else if tab === 'settings'}
  <SettingsPage {notify} themeMode={theme.mode} onThemeChange={(next) => theme.setMode(next)} />
{/if}
