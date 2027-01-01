<script lang="ts">
  import { Search } from '@lucide/svelte';

  let {
    value,
    onchange,
    placeholder,
    label,
    class: className = '',
  }: {
    value: string;
    onchange: (value: string) => void;
    placeholder?: string;
    /** 读屏名称；缺省回落到 placeholder，保证控件一定有可访问名称。 */
    label?: string;
    class?: string;
  } = $props();
</script>

<div class="search-field {className}">
  <Search size={14} class="search-field__icon" aria-hidden="true" />
  <input
    {value}
    oninput={(event) => onchange(event.currentTarget.value)}
    {placeholder}
    aria-label={label ?? placeholder}
    class="search-field__input"
  />
</div>
