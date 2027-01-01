<script lang="ts">
  import type { Snippet } from 'svelte';

  let {
    children,
    onclick,
    title,
    active,
    disabled,
  }: {
    children?: Snippet;
    onclick?: () => void;
    title?: string;
    active?: boolean;
    disabled?: boolean;
  } = $props();
</script>

<button
  type="button"
  {title}
  aria-label={title}
  aria-pressed={active}
  {disabled}
  {onclick}
  class="icon-btn {active ? 'icon-btn--active' : ''}"
>
  {@render children?.()}
</button>
