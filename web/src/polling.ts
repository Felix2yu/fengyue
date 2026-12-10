import { useSyncExternalStore } from 'react';

/**
 * 页面当前是否存在非折叠的文本选区。
 * 轮询刷新会重建列表 DOM，导致浏览器选区丢失；用户正在选中/复制时必须跳过。
 */
export function hasTextSelection(): boolean {
  const selection = window.getSelection();
  return !!selection && !selection.isCollapsed && selection.toString().length > 0;
}

let paused = false;
const listeners = new Set<() => void>();

/** 用户是否手动暂停了自动刷新。 */
export function isPollingPaused(): boolean {
  return paused;
}

/** 全局暂停/恢复自动刷新，所有页面的轮询共用同一状态。 */
export function setPollingPaused(next: boolean): void {
  if (paused === next) return;
  paused = next;
  listeners.forEach((listener) => listener());
}

function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

/** 订阅全局自动刷新开关。 */
export function usePollingPaused(): boolean {
  return useSyncExternalStore(subscribe, isPollingPaused, isPollingPaused);
}

/** 是否应跳过这一轮后台刷新：手动暂停、页面不可见，或用户正在选择文本。 */
export function shouldSkipPoll(): boolean {
  return paused || document.hidden || hasTextSelection();
}
