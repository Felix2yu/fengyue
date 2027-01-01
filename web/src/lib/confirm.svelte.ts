import type { Snippet } from 'svelte';

export interface ConfirmOptions {
  title: string;
  /** 纯文本直接给字符串；带 <b> 等标记的描述用 snippet。 */
  description?: string | Snippet;
  confirmLabel?: string;
  /** 默认按危险操作呈现，普通操作传 false。 */
  danger?: boolean;
  action: () => void | Promise<void>;
}

/**
 * 统一的二次确认状态层（原 confirm.tsx 的 useConfirm）：危险操作不再散落
 * window.confirm，措辞与按钮层级保持一致。状态是模块单例，宿主组件
 * ConfirmDialog 在 +layout 里挂载一次；任意页面/子组件用 askConfirm(...) 发起。
 */
export const confirmState = $state<{ current: ConfirmOptions | null }>({ current: null });

/** 打开确认框；与原 useConfirm().ask 一致，先清掉上一次的错误文案。 */
export function askConfirm(next: ConfirmOptions): void {
  confirmState.current = next;
}
