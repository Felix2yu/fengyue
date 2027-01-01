<script lang="ts">
  import { AlertTriangle, Braces, RotateCcw } from '@lucide/svelte';
  import {
    renderTemplate,
    sampleFields,
    templateIssues,
    templateSlots,
    templateVariables,
  } from '../templates';
  import Badge from './ui/Badge.svelte';
  import Button from './ui/Button.svelte';
  import SectionTitle from './ui/SectionTitle.svelte';

  let {
    value,
    defaults,
    onchange,
    allowEmpty = false,
    emptyHint = '留空则使用全局默认模板',
  }: {
    value: Record<string, string>;
    defaults: Record<string, string>;
    onchange: (next: Record<string, string>) => void;
    /** 媒体库可留空继承全局默认；全局默认不可留空。 */
    allowEmpty?: boolean;
    emptyHint?: string;
  } = $props();

  let active = $state('video');
  let missingPreview = $state(false);
  let inputEls = $state<Record<string, HTMLInputElement | null>>({});

  const fields = $derived(
    missingPreview
      ? { ...sampleFields, studio: '', cd: '', sub: '', actor: '', definition: '' }
      : sampleFields,
  );

  const rows = $derived(
    templateSlots.map((slot) => {
      const tpl = value[slot.key] ?? '';
      const fallback = defaults[slot.key] ?? '';
      const effective = tpl.trim() === '' ? fallback : tpl;
      return {
        slot,
        tpl,
        fallback,
        issues: templateIssues(slot.key, effective),
        preview: renderTemplate(effective, fields),
      };
    }),
  );

  const activeLabel = $derived(templateSlots.find((slot) => slot.key === active)?.label ?? '');

  function update(key: string, next: string): void {
    onchange({ ...value, [key]: next });
  }

  function insert(token: string): void {
    const input = inputEls[active];
    const current = value[active] ?? '';
    if (!input) {
      update(active, current + token);
      return;
    }
    const start = input.selectionStart ?? current.length;
    const end = input.selectionEnd ?? current.length;
    const next = current.slice(0, start) + token + current.slice(end);
    update(active, next);
    requestAnimationFrame(() => {
      input.focus();
      const caret = start + token.length;
      input.setSelectionRange(caret, caret);
    });
  }
</script>

{#snippet variableButton(variable: (typeof templateVariables)[number])}
  <button
    type="button"
    onclick={() => insert(`{${variable.name}}`)}
    class="flex items-start gap-2 rounded-lg border border-line bg-tint px-2 py-1.5 text-left transition-colors hover:border-line-strong hover:bg-tint-strong"
    title={`插入 {${variable.name}}`}
  >
    <code class="shrink-0 rounded bg-canvas/60 px-1 font-mono text-[10.5px] text-accent-ink">
      {`{${variable.name}}`}
    </code>
    <span class="min-w-0 flex-1">
      <span class="block truncate text-[11px] text-ink-soft">
        {variable.label}
        <span class="ml-1 text-ink-mute">例 {variable.sample}</span>
      </span>
      <span class="block truncate text-[10px] text-ink-mute">{variable.note}</span>
    </span>
  </button>
{/snippet}

{#snippet sectionRight()}
  <label class="flex items-center gap-1.5 text-[10.5px] text-ink-mute">
    <input type="checkbox" bind:checked={missingPreview} />
    按缺字段预览
  </label>
{/snippet}

<div class="flex flex-col gap-3">
  <div
    class="rounded-xl border border-line/60 bg-canvas/40 px-3 py-2 text-[11px] leading-5 text-ink-mute"
  >
    模板是相对「整理目标位置」的路径，用变量拼装。方括号
    <code class="rounded bg-tint-strong px-1 font-mono text-[10.5px]">[ ]</code>
    内是可选组：组内变量全为空时整段省略；<code
      class="rounded bg-tint-strong px-1 font-mono text-[10.5px]"
    >
      &#123;x?&#125;
    </code>
    表示该变量为空时连分隔符一起省略。缺失的非可选变量输出 Unknown。
  </div>

  {#each rows as row (row.slot.key)}
    <div class="rounded-xl border border-line bg-tint/60 p-3">
      <div class="flex flex-wrap items-baseline gap-x-2 gap-y-1">
        <span class="text-[12.5px] font-medium text-ink">{row.slot.label}</span>
        <span class="font-mono text-[10.5px] text-ink-mute">{row.slot.key}</span>
        <span class="text-[10.5px] text-ink-mute">{row.slot.desc}</span>
        <div class="ml-auto inline-flex items-center gap-2">
          {#if row.fallback && row.tpl.trim() === ''}
            <button
              class="inline-flex items-center gap-1 text-[10.5px] text-ink-mute transition-colors hover:text-accent-ink"
              onclick={() => update(row.slot.key, row.fallback)}
              title="把默认模板填进输入框，再按需修改"
            >
              <Braces size={10} /> 填入默认
            </button>
          {/if}
          {#if (row.tpl.trim() !== '' && row.tpl !== row.fallback) || (allowEmpty && row.tpl !== '')}
            <button
              class="inline-flex items-center gap-1 text-[10.5px] text-ink-mute transition-colors hover:text-accent-ink"
              onclick={() => update(row.slot.key, allowEmpty ? '' : row.fallback)}
              title={allowEmpty ? '改用全局默认' : '恢复默认'}
            >
              <RotateCcw size={10} />
              {allowEmpty ? '用全局默认' : '恢复默认'}
            </button>
          {/if}
        </div>
      </div>
      <input
        aria-label={`路径模板 ${row.slot.key}`}
        bind:this={inputEls[row.slot.key]}
        value={row.tpl}
        oninput={(event) => update(row.slot.key, event.currentTarget.value)}
        onfocus={() => (active = row.slot.key)}
        placeholder={row.fallback || emptyHint}
        spellcheck="false"
        class="mt-2 w-full font-mono text-[11.5px]"
      />
      <div class="mt-1.5 flex flex-wrap items-center gap-1.5 text-[10.5px] text-ink-mute">
        <span>落盘预览</span>
        <code class="min-w-0 rounded bg-canvas/60 px-1.5 py-0.5 font-mono break-all text-ink-soft">
          {row.preview || '（空）'}
        </code>
      </div>
      {#if row.issues.length > 0}
        <div class="mt-1.5 flex flex-col gap-0.5">
          {#each row.issues as issue (issue)}
            <span class="inline-flex items-center gap-1 text-[10.5px] leading-4 text-amber-ink">
              <AlertTriangle size={10} />
              {issue}
            </span>
          {/each}
        </div>
      {/if}
    </div>
  {/each}

  <div>
    <SectionTitle right={sectionRight}>
      可用变量 · 点选插入到「{activeLabel}」
    </SectionTitle>
    <div class="grid grid-cols-1 gap-1.5 sm:grid-cols-2">
      {#each templateVariables as variable (variable.name)}
        {@render variableButton(variable)}
      {/each}
    </div>
    <div class="mt-2 flex flex-wrap items-center gap-1.5">
      <Badge>
        <Braces size={9} /> 常用组合
      </Badge>
      <Button
        size="sm"
        onclick={() => update(active, `{studio}/{number}/{number}{cd?}{sub?}{ext}`)}
      >
        制作商 / 番号 / 番号
      </Button>
      <Button size="sm" onclick={() => update(active, `{number}/{number} [{title}]{ext}`)}>
        番号目录 + 标题
      </Button>
      <Button size="sm" onclick={() => update(active, `{year}/{studio}/{number}{ext}`)}>
        年份 / 制作商 / 番号
      </Button>
    </div>
  </div>
</div>
