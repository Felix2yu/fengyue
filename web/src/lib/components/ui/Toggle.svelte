<script lang="ts">
  // Toggle 是一个紧凑的开关，用于布尔型热配置。
  let {
    checked,
    onchange,
    label,
    hint,
  }: {
    checked: boolean;
    onchange: (next: boolean) => void;
    label: string;
    hint?: string;
  } = $props();
</script>

<button
  type="button"
  aria-pressed={checked}
  onclick={() => onchange(!checked)}
  class="toggle {checked ? 'toggle--on' : ''}"
>
  <span class="toggle__track">
    <span class="toggle__thumb"></span>
  </span>
  <span class="min-w-0">
    <span class="toggle__label">{label}</span>
    {#if hint}<span class="toggle__hint">{hint}</span>{/if}
  </span>
</button>
