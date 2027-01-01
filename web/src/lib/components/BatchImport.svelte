<script lang="ts">
  import { tick } from 'svelte';
  import { CheckCircle2, ListPlus, TriangleAlert } from '@lucide/svelte';
  import { api } from '../api';
  import Badge from './ui/Badge.svelte';
  import Button from './ui/Button.svelte';
  import Field from './ui/Field.svelte';
  import Modal from './ui/Modal.svelte';
  import Spinner from './ui/Spinner.svelte';

  interface ImportResult {
    created: { number: string; id: number }[];
    existed: { number: string; id: number }[];
    invalid: { line: string; reason: string }[];
    queued: number;
    total: number;
  }

  const example = `ABC-123
SSIS-001
FC2-PPV-1234567
123456-789`;

  let {
    onClose,
    onDone,
    notify,
  }: {
    onClose: () => void;
    onDone?: () => void;
    notify: (text: string) => void;
  } = $props();

  let text = $state('');
  let scrape = $state(true);
  let contentType = $state('');
  let region = $state('');
  let busy = $state(false);
  let result = $state<ImportResult | null>(null);
  let textEl = $state<HTMLTextAreaElement | null>(null);

  // 程序式聚焦替代 autofocus（svelte a11y_autofocus）：等 Modal/Overlay 的初始焦点
  // 落定后再聚焦番号输入框；「继续添加」重挂载时同样生效。
  $effect(() => {
    const el = textEl;
    if (el) void tick().then(() => el.focus());
  });

  const lines = $derived(
    text
      .split('\n')
      .map((line) => line.trim())
      .filter(Boolean),
  );

  async function submit(): Promise<void> {
    if (lines.length === 0) {
      notify('请先粘贴番号，每行一个');
      return;
    }
    busy = true;
    try {
      const res = await api<ImportResult>('/api/metadata/import', {
        method: 'POST',
        body: JSON.stringify({
          text,
          scrape,
          content_type: contentType || undefined,
          region: region || undefined,
        }),
      });
      result = res;
      text = '';
      onDone?.();
    } catch (err) {
      notify((err as Error).message);
    } finally {
      busy = false;
    }
  }
</script>

{#snippet resultFooter()}
  <Button onclick={onClose}>关闭</Button>
  <Button variant="primary" onclick={() => (result = null)}>继续添加</Button>
{/snippet}

{#snippet formFooter()}
  <Button onclick={onClose}>取消</Button>
  <Button variant="primary" disabled={busy} onclick={() => void submit()}>
    {#if busy}<Spinner />{:else}<ListPlus size={14} />{/if} 导入 {lines.length || ''} 条
  </Button>
{/snippet}

<Modal title="添加影片" {onClose} footer={result ? resultFooter : formFooter}>
  {#if result}
    <div class="flex flex-col gap-3">
      <div class="grid grid-cols-3 gap-2">
        {#each [['新建条目', result.created.length, 'green'], ['已存在', result.existed.length, 'slate'], ['无法识别', result.invalid.length, 'rose']] as entry (entry[0])}
          <div class="rounded-xl border border-line bg-tint px-3 py-2.5 text-center">
            <div class="text-[20px] leading-none font-semibold text-ink tabular-nums">
              {String(entry[1])}
            </div>
            <div class="mt-1 text-[10.5px] text-ink-mute">
              <Badge tone={entry[2] as 'green' | 'slate' | 'rose'}>{String(entry[0])}</Badge>
            </div>
          </div>
        {/each}
      </div>
      <div class="flex items-center gap-2 text-[12px] text-ink-soft">
        <CheckCircle2 size={13} class="text-emerald-ink" />
        已入队刮削 <span class="font-mono text-ink">{result.queued}</span> 条，可在「任务」页看进度
      </div>
      {#if result.created.length > 0}
        <Field label="新建" hint={`${result.created.length} 条`}>
          <div class="flex flex-wrap gap-1">
            {#each result.created as item (item.id)}
              <code
                class="rounded bg-tint-strong px-1.5 py-0.5 font-mono text-[11px] text-accent-ink"
              >
                {item.number}
              </code>
            {/each}
          </div>
        </Field>
      {/if}
      {#if result.existed.length > 0}
        <Field label="已存在（跳过建档）" hint={`${result.existed.length} 条`}>
          <div class="flex flex-wrap gap-1">
            {#each result.existed as item (item.id)}
              <code
                class="rounded bg-tint-strong px-1.5 py-0.5 font-mono text-[11px] text-ink-soft"
              >
                {item.number}
              </code>
            {/each}
          </div>
        </Field>
      {/if}
      {#if result.invalid.length > 0}
        <div class="rounded-xl border border-rose-500/25 bg-rose-500/[0.06] p-3">
          <div class="mb-1.5 flex items-center gap-1.5 text-[11.5px] font-medium text-rose-ink">
            <TriangleAlert size={12} /> 以下内容未能建档
          </div>
          <div class="flex flex-col gap-1">
            {#each result.invalid as item, index (`${item.line}-${index}`)}
              <div class="text-[11px] leading-4">
                <code class="font-mono text-ink-soft">{item.line}</code>
                <span class="ml-2 text-ink-mute">{item.reason}</span>
              </div>
            {/each}
          </div>
        </div>
      {/if}
    </div>
  {:else}
    <div class="flex flex-col gap-3">
      <Field label="番号" hint="每行一个，可直接粘贴 txt / CSV 中的一列；重复行自动去重">
        <textarea
          bind:value={text}
          bind:this={textEl}
          onkeydown={(event) => {
            if ((event.metaKey || event.ctrlKey) && event.key === 'Enter') {
              event.preventDefault();
              void submit();
            }
          }}
          rows={8}
          spellcheck="false"
          placeholder={example}
          class="w-full resize-none font-mono text-[12.5px] leading-6"></textarea>
      </Field>
      <div class="grid grid-cols-1 gap-2 sm:grid-cols-3">
        <label
          class="flex cursor-pointer items-start gap-2 rounded-xl border border-line px-3 py-2"
        >
          <input type="checkbox" bind:checked={scrape} class="mt-0.5" />
          <span>
            <span class="block text-[12px] font-medium text-ink">导入后自动刮削</span>
            <span class="block text-[10.5px] text-ink-mute">
              关闭则只建档，之后可在片库多选重新刮削
            </span>
          </span>
        </label>
        <label class="flex flex-col gap-1 rounded-xl border border-line px-3 py-2">
          <span class="text-[12px] font-medium text-ink">产地</span>
          <select bind:value={region} class="w-full">
            <option value="">默认（日本）</option>
            <option value="jp">日本</option>
            <option value="cn">国产</option>
            <option value="western">欧美</option>
          </select>
        </label>
        <label class="flex flex-col gap-1 rounded-xl border border-line px-3 py-2">
          <span class="text-[12px] font-medium text-ink">内容类型</span>
          <select bind:value={contentType} class="w-full">
            <option value="">自动识别</option>
            <option value="censored">有码</option>
            <option value="uncensored">无码</option>
          </select>
        </label>
      </div>
      <div class="text-[11px] leading-5 text-ink-mute">
        单次最多 500 行。番号需可识别（如 ABC-123、SSIS-001、123456-789），
        无法识别的行会在导入结果里逐条列出。
      </div>
    </div>
  {/if}
</Modal>
