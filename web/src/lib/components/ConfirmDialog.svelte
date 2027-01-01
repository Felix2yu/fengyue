<script lang="ts">
  // 全局确认对话框宿主：状态在 confirm.svelte.ts，这里只负责渲染与执行。
  // action 抛错就地显示，不再吞成未处理的 Promise 静默失败。
  import { confirmState } from '../confirm.svelte.ts';
  import Button from './ui/Button.svelte';
  import Overlay from './ui/Overlay.svelte';
  import Spinner from './ui/Spinner.svelte';

  let options = $derived(confirmState.current);
  let busy = $state(false);
  let error = $state('');
  // 危险确认打开时焦点落在「取消」而不是破坏性主按钮（批次 3/4 统一契约）。
  let cancelBtn = $state<HTMLButtonElement | null>(null);

  function close(): void {
    if (busy) return;
    confirmState.current = null;
    error = '';
  }

  async function run(): Promise<void> {
    const opts = confirmState.current;
    if (!opts) return;
    busy = true;
    error = '';
    try {
      await opts.action();
      confirmState.current = null;
    } catch (err) {
      error = (err as Error).message || '操作失败，请重试';
    } finally {
      busy = false;
    }
  }
</script>

{#if options}
  <Overlay onClose={close} ariaLabel={options.title} initialFocus={() => cancelBtn}>
    <div class="px-5 pt-4 pb-2">
      <h2 class="text-[14px] font-semibold text-ink">{options.title}</h2>
      {#if options.description}
        <div class="mt-2 text-[12.5px] leading-6 text-ink-soft">
          {#if typeof options.description === 'string'}
            {options.description}
          {:else}
            {@render options.description()}
          {/if}
        </div>
      {/if}
      {#if error}
        <div role="alert" class="mt-2 text-[12px] leading-5 text-rose-ink">{error}</div>
      {/if}
    </div>
    <div class="flex justify-end gap-2 border-t border-line bg-canvas/40 px-5 py-3">
      <Button bind:el={cancelBtn} onclick={close} disabled={busy}>取消</Button>
      <Button
        variant={options.danger === false ? 'primary' : 'danger'}
        disabled={busy}
        onclick={() => void run()}
      >
        {#if busy}<Spinner />{/if}
        {options.confirmLabel ?? '确认'}
      </Button>
    </div>
  </Overlay>
{/if}
