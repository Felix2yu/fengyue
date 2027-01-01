<script lang="ts">
  import { onMount, type Snippet } from 'svelte';

  let {
    children,
    onClose,
    side,
    wide,
    centered,
    ariaLabel,
    initialFocus,
  }: {
    children?: Snippet;
    onClose: () => void;
    side?: boolean;
    wide?: boolean;
    centered?: boolean;
    /** 对话框的可访问名称，Modal/Drawer 会传入标题。 */
    ariaLabel?: string;
    /** 打开时优先聚焦的控件（危险确认传「取消」按钮，避免回车键直接落到破坏性操作）。 */
    initialFocus?: () => HTMLElement | null;
  } = $props();

  let panel = $state<HTMLDivElement | null>(null);

  // 挂载期一次性行为（滚动锁、初始焦点、焦点陷阱、Esc）走 onMount：
  // 它不建立响应式依赖，父组件重渲染不会把焦点抢回去。
  onMount(() => {
    const previousOverflow = document.body.style.overflow;
    document.body.style.overflow = 'hidden';
    // 打开时记住来源焦点并把焦点移入面板（或调用方指定的初始控件）；
    // 关闭后恢复，键盘用户不会迷路。
    const previouslyFocused = document.activeElement as HTMLElement | null;
    (initialFocus?.() ?? panel)?.focus();
    const handler = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        onClose();
        return;
      }
      // 模态焦点陷阱：Tab 循环限制在面板内部（WCAG 2.4.3 / 2.1.2）。
      if (event.key !== 'Tab' || !panel) return;
      const focusables = Array.from(
        panel.querySelectorAll<HTMLElement>(
          'a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])',
        ),
      );
      if (focusables.length === 0) {
        event.preventDefault();
        panel.focus();
        return;
      }
      const first = focusables[0];
      const last = focusables[focusables.length - 1];
      const active = document.activeElement;
      if (event.shiftKey && (active === first || active === panel)) {
        event.preventDefault();
        last.focus();
      } else if (!event.shiftKey && active === last) {
        event.preventDefault();
        first.focus();
      }
    };
    window.addEventListener('keydown', handler);
    return () => {
      document.body.style.overflow = previousOverflow;
      window.removeEventListener('keydown', handler);
      previouslyFocused?.focus?.();
    };
  });
</script>

<div class="overlay" role="presentation">
  <div class="overlay__backdrop" onclick={onClose} aria-hidden="true"></div>
  <div
    bind:this={panel}
    role="dialog"
    aria-modal="true"
    aria-label={ariaLabel ?? '对话框'}
    tabindex={-1}
    class="overlay__panel {centered
      ? 'overlay__panel--detail'
      : side
        ? 'overlay__panel--side'
        : 'overlay__panel--center'} {wide && !side && !centered ? 'overlay__panel--wide' : ''}"
  >
    {@render children?.()}
  </div>
</div>
