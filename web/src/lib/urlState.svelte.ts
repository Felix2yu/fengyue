import { replaceState } from '$app/navigation';
import { resolve } from '$app/paths';
import { page, type ReadonlyURLSearchParams } from '$app/state';
import { SvelteURLSearchParams } from 'svelte/reactivity';

/**
 * 把页面筛选/选中状态放进当前 URL 查询串，刷新或前进后退都能恢复。
 * 只改查询串，不新增历史记录，避免逐字输入把后退栈撑满。
 *
 * 数据源是 SvelteKit 的 page.url：replaceState 走 Kit 的替换（同步 page store），
 * 前进后退由路由本身回放，读取侧永远拿到当前地址栏的值。
 */

/**
 * 当前查询串（在组件渲染期调用即可订阅变化）。
 * Kit 的 page.url.searchParams 是只读视图，这里只暴露读取（.get/.has）。
 */
export function urlParams(): ReadonlyURLSearchParams {
  return page.url.searchParams;
}

/** 合并一个补丁进查询串；空值删键，值变了才替换历史。 */
export function setParams(
  patch: Record<string, string | number | boolean | null | undefined>,
): void {
  const next = new SvelteURLSearchParams(window.location.search);
  for (const [key, value] of Object.entries(patch)) {
    if (value === undefined || value === null || value === '') next.delete(key);
    else next.set(key, String(value));
  }
  const search = next.toString();
  const target = `${window.location.pathname}${search ? `?${search}` : ''}${window.location.hash}`;
  if (target !== `${window.location.pathname}${window.location.search}${window.location.hash}`) {
    // resolve() 校验路径命中路由（svelte/no-navigation-without-resolve）；target 含 search/hash。
    void replaceState(resolve(target), page.state);
  }
}
