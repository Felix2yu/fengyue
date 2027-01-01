import { goto } from '$app/navigation';
import { resolve } from '$app/paths';

/**
 * 应用外壳（侧边栏 / toast / 导航）的共享状态。
 * 路由组件拿不到布局的 props，通知与跳转走模块单例，布局只负责渲染。
 */

let toast = $state<{ text: string; id: number } | null>(null);
let sidebarOpen = $state(false);
let toastTimer: ReturnType<typeof setTimeout> | undefined;

/** 弹出一条 3.2 秒后自动消失的提示（与原 App.tsx 的 toast 语义一致）。 */
export function notify(text: string): void {
  toast = { text, id: Date.now() };
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => {
    toast = null;
  }, 3200);
}

export function getToast(): { text: string; id: number } | null {
  return toast;
}

export function dismissToast(): void {
  clearTimeout(toastTimer);
  toast = null;
}

export function isSidebarOpen(): boolean {
  return sidebarOpen;
}

export function setSidebarOpen(next: boolean): void {
  sidebarOpen = next;
}

/** 切换标签页：与原 App.tsx 的 navigate 一致 —— 关抽屉、URL 不变时不重复入栈。 */
export async function navigate(tab: string, query?: string): Promise<void> {
  const path = `/${tab}${query ? `?${query}` : ''}`;
  sidebarOpen = false;
  if (path === `${window.location.pathname}${window.location.search}`) return;
  await goto(resolve(path));
}
