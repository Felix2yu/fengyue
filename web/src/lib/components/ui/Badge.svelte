<script lang="ts">
  import type { Snippet } from 'svelte';

  export type Tone = 'slate' | 'blue' | 'green' | 'amber' | 'rose';

  let {
    children,
    tone = 'slate',
    dot = false,
  }: {
    children?: Snippet;
    tone?: Tone;
    dot?: boolean;
  } = $props();
</script>

<span class="badge badge--{tone}">
  {#if dot}<span class="badge__dot"></span>{/if}
  {@render children?.()}
</span>
