<script lang="ts">
  import type { Snippet } from 'svelte';

  let { children, right }: { children: Snippet; right?: Snippet } = $props();
</script>

<div class="section-title">
  <h3 class="section-title__text">{@render children()}</h3>
  {@render right?.()}
</div>
