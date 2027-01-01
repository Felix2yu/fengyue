<script lang="ts">
  import type { Snippet } from 'svelte';

  let { text, icon }: { text: string; icon?: Snippet } = $props();
</script>

<div class="empty">
  {#if icon}<div class="empty__icon">{@render icon()}</div>{/if}
  <span class="empty__text">{text}</span>
</div>
