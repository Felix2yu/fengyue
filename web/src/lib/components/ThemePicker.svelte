<script lang="ts">
  import { Monitor, Moon, Sun } from '@lucide/svelte';
  import type { ThemeMode } from '../theme.svelte.ts';

  const options: { id: ThemeMode; label: string; icon: typeof Sun }[] = [
    { id: 'light', label: '浅色', icon: Sun },
    { id: 'dark', label: '暗色', icon: Moon },
    { id: 'system', label: '跟随系统', icon: Monitor },
  ];

  let {
    mode,
    onchange,
    compact = false,
  }: {
    mode: ThemeMode;
    onchange: (mode: ThemeMode) => void;
    compact?: boolean;
  } = $props();
</script>

<div
  role="group"
  aria-label="外观主题"
  class="inline-flex items-center rounded-[10px] border border-line bg-tint p-0.5 {compact
    ? 'gap-0'
    : 'gap-0.5'}"
>
  {#each options as option (option.id)}
    <button
      type="button"
      title={option.label}
      aria-label={option.label}
      aria-pressed={mode === option.id}
      onclick={() => onchange(option.id)}
      class="inline-flex items-center justify-center gap-1.5 rounded-lg font-medium transition-colors {compact
        ? 'h-7 w-7'
        : 'px-2.5 py-1.5 text-[12px]'} {mode === option.id
        ? 'bg-tint-active text-accent-ink'
        : 'text-ink-mute hover:bg-tint-strong hover:text-ink'}"
    >
      <option.icon size={compact ? 14 : 13} />
      {#if !compact}<span>{option.label}</span>{/if}
    </button>
  {/each}
</div>
