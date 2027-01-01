<script lang="ts">
  import type { Snippet } from 'svelte';

  let { label, children, hint }: { label: string; children: Snippet; hint?: string } = $props();
</script>

<label class="field">
  <span class="field__label">
    {label}
    {#if hint}<span class="text-[11px] font-normal text-ink-mute">{hint}</span>{/if}
  </span>
  {@render children()}
</label>
