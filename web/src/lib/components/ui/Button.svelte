<script lang="ts">
  import type { Snippet } from 'svelte';

  type Variant = 'primary' | 'secondary' | 'ghost' | 'danger' | 'subtle';

  let {
    children,
    onclick,
    variant = 'secondary',
    size = 'md',
    disabled,
    title,
    type = 'button',
    class: className = '',
    el = $bindable(null),
  }: {
    children?: Snippet;
    onclick?: () => void;
    variant?: Variant;
    size?: 'sm' | 'md';
    disabled?: boolean;
    title?: string;
    type?: 'button' | 'submit';
    class?: string;
    /** 绑定底层 <button>：危险确认要把初始焦点放到「取消」上。 */
    el?: HTMLButtonElement | null;
  } = $props();
</script>

<button
  bind:this={el}
  {type}
  {title}
  {disabled}
  {onclick}
  class="btn btn--{variant} {size === 'sm' ? 'btn--sm' : ''} {className}"
>
  {@render children?.()}
</button>
