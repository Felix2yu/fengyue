<script lang="ts">
  import type { Snippet } from 'svelte';
  import { X } from '@lucide/svelte';
  import Overlay from './Overlay.svelte';

  let {
    title,
    children,
    onClose,
    footer,
    wide = true,
    centered = false,
  }: {
    title: string;
    children?: Snippet;
    onClose: () => void;
    footer?: Snippet;
    wide?: boolean;
    centered?: boolean;
  } = $props();
</script>

<Overlay {onClose} side={!centered} {wide} {centered} ariaLabel={title}>
  <div class="modal-header">
    <h2 class="modal-header__title">{title}</h2>
    <button type="button" class="icon-btn" onclick={onClose} aria-label="关闭">
      <X size={15} aria-hidden="true" />
    </button>
  </div>
  <div class="modal-body">
    {@render children?.()}
  </div>
  {#if footer}<div class="modal-footer">{@render footer()}</div>{/if}
</Overlay>
