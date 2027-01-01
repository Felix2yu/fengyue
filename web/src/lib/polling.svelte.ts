/**
 * 页面当前是否存在非折叠的文本选区。
 * 轮询刷新会重建列表 DOM，导致浏览器选区丢失；用户正在选中/复制时必须跳过。
 */
export function hasTextSelection(): boolean {
  const selection = window.getSelection();
  return !!selection && !selection.isCollapsed && selection.toString().length > 0;
}

// 用户是否手动暂停了自动刷新。模块级 $state：模板里读 isPollingPaused()
// 即完成订阅，暂停/恢复会立刻反映到所有读它的地方。
let paused = $state(false);

/** 用户是否手动暂停了自动刷新。 */
export function isPollingPaused(): boolean {
  return paused;
}

/** 全局暂停/恢复自动刷新，所有页面的轮询共用同一状态。 */
export function setPollingPaused(next: boolean): void {
  paused = next;
}

/** 是否应跳过这一轮后台刷新：手动暂停、页面不可见，或用户正在选择文本。 */
export function shouldSkipPoll(): boolean {
  return paused || document.hidden || hasTextSelection();
}
