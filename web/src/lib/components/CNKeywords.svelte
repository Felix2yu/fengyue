<script lang="ts">
  import { Check, Pencil, Plus, Trash2, X } from '@lucide/svelte';
  import { api, type CNKeyword } from '../api';
  import { askConfirm } from '../confirm.svelte.ts';
  import Badge from './ui/Badge.svelte';
  import Button from './ui/Button.svelte';
  import IconButton from './ui/IconButton.svelte';
  import SectionTitle from './ui/SectionTitle.svelte';

  let { notify }: { notify: (text: string) => void } = $props();

  // 同义词归一：文件名命中关键词或任一别名时，按类型写入标签、厂牌或演员。
  const kinds = [
    { value: 'tag', label: '标签' },
    { value: 'studio', label: '厂牌' },
    { value: 'actor', label: '演员' },
  ];

  const kindLabel = (kind: string) => kinds.find((item) => item.value === kind)?.label ?? kind;

  let items = $state<CNKeyword[]>([]);
  let keyword = $state('');
  let kind = $state('tag');
  let synonyms = $state('');
  let editing = $state<CNKeyword | null>(null);
  let editKeyword = $state('');
  let editKind = $state('tag');
  let editSynonyms = $state('');
  let busy = $state(false);

  function load(): void {
    api<{ items: CNKeyword[] }>('/api/cn-keywords')
      .then((res) => (items = res.items))
      .catch((err: Error) => notify(err.message));
  }

  $effect(() => {
    load();
  });

  const splitSynonyms = (text: string) =>
    text
      .split(/[,，、\n]/)
      .map((v) => v.trim())
      .filter(Boolean);

  async function create(): Promise<void> {
    if (!keyword.trim()) {
      notify('关键词不能为空');
      return;
    }
    busy = true;
    try {
      await api<CNKeyword>('/api/cn-keywords', {
        method: 'POST',
        body: JSON.stringify({ keyword: keyword.trim(), kind, synonyms: splitSynonyms(synonyms) }),
      });
      keyword = '';
      synonyms = '';
      load();
      notify('关键词已添加，重新扫描国产媒体库后生效');
    } catch (err) {
      notify((err as Error).message);
    } finally {
      busy = false;
    }
  }

  function startEdit(item: CNKeyword): void {
    editing = item;
    editKeyword = item.keyword;
    editKind = item.kind || 'tag';
    editSynonyms = item.synonyms.join(', ');
  }

  async function saveEdit(): Promise<void> {
    if (!editing) return;
    busy = true;
    try {
      await api<CNKeyword>(`/api/cn-keywords/${editing.id}`, {
        method: 'PATCH',
        body: JSON.stringify({
          keyword: editKeyword.trim(),
          kind: editKind,
          synonyms: splitSynonyms(editSynonyms),
        }),
      });
      editing = null;
      load();
      notify('关键词已更新，重新扫描国产媒体库后生效');
    } catch (err) {
      notify((err as Error).message);
    } finally {
      busy = false;
    }
  }

  async function toggle(item: CNKeyword): Promise<void> {
    try {
      await api<CNKeyword>(`/api/cn-keywords/${item.id}`, {
        method: 'PATCH',
        body: JSON.stringify({ enabled: !item.enabled }),
      });
      load();
    } catch (err) {
      notify((err as Error).message);
    }
  }

  function remove(item: CNKeyword): void {
    askConfirm({
      title: `删除关键词「${item.keyword}」？`,
      description: '只影响后续扫描；已经写进条目的标签会保留。',
      confirmLabel: '删除',
      action: async () => {
        try {
          await api(`/api/cn-keywords/${item.id}`, { method: 'DELETE' });
          load();
        } catch (err) {
          notify((err as Error).message);
        }
      },
    });
  }
</script>

{#snippet countBadge()}
  <Badge tone="green">{items.length} 个</Badge>
{/snippet}

<section class="panel p-5">
  <SectionTitle right={countBadge}>国产关键词归一</SectionTitle>
  <p class="mb-2 text-[11px] leading-5 text-ink-mute">
    手动维护国产片关键词与同义词。重新扫描国产媒体库时，文件名命中关键词或任一别名，
    就按类型写入：标签进标签体系（并替换掉别名标签），厂牌写 studio，演员追加到演员名单。
  </p>
  <div class="flex max-h-[300px] flex-col gap-1.5 overflow-y-auto pr-1">
    {#each items as item (item.id)}
      {#if editing?.id === item.id}
        <div
          class="flex items-center gap-1.5 rounded-xl border border-line/60 bg-tint px-2.5 py-1.5"
        >
          <input
            bind:value={editKeyword}
            class="w-32 shrink-0 text-[12px]"
            placeholder="关键词"
            aria-label="关键词"
          />
          <select bind:value={editKind} class="w-20 shrink-0 text-[11.5px]" aria-label="命中类型">
            {#each kinds as option (option.value)}
              <option value={option.value}>{option.label}</option>
            {/each}
          </select>
          <input
            bind:value={editSynonyms}
            class="min-w-0 flex-1 text-[11.5px]"
            placeholder="同义词，逗号分隔"
            aria-label="同义词"
          />
          <IconButton title="保存" onclick={() => void saveEdit()} disabled={busy}>
            <Check size={13} />
          </IconButton>
          <IconButton title="取消" onclick={() => (editing = null)}>
            <X size={13} />
          </IconButton>
        </div>
      {:else}
        <div class="flex items-center gap-2 rounded-xl border border-line/60 bg-tint px-2.5 py-1.5">
          <input
            type="checkbox"
            checked={item.enabled}
            onchange={() => void toggle(item)}
            aria-label={`启用 ${item.keyword}`}
          />
          <div class="min-w-0 flex-1">
            <div class="flex items-center gap-1.5">
              <Badge
                tone={item.kind === 'studio' ? 'green' : item.kind === 'actor' ? 'amber' : 'blue'}
              >
                {kindLabel(item.kind)}
              </Badge>
              <span class="truncate text-[12px] {item.enabled ? 'text-ink' : 'text-ink-mute'}">
                {item.keyword}
              </span>
            </div>
            <div class="truncate text-[10px] text-ink-mute">
              {item.synonyms.length ? item.synonyms.join(' / ') : '无同义词'}
            </div>
          </div>
          <IconButton title="编辑关键词" onclick={() => startEdit(item)}>
            <Pencil size={13} />
          </IconButton>
          <IconButton title="删除关键词" onclick={() => remove(item)}>
            <Trash2 size={13} />
          </IconButton>
        </div>
      {/if}
    {/each}
    {#if items.length === 0}
      <div class="py-6 text-center text-[12px] text-ink-mute">
        还没有关键词。添加后重新扫描国产媒体库即可套用。
      </div>
    {/if}
  </div>
  <div
    class="mt-2 flex flex-col gap-1.5 rounded-xl border border-line/60 bg-canvas/40 px-3 py-2 sm:flex-row sm:items-center"
  >
    <input
      bind:value={keyword}
      class="w-full sm:w-36"
      placeholder="关键词，如 麻豆传媒"
      aria-label="新增关键词"
    />
    <select bind:value={kind} class="w-full sm:w-24" aria-label="新增关键词类型">
      {#each kinds as option (option.value)}
        <option value={option.value}>{option.label}</option>
      {/each}
    </select>
    <input
      bind:value={synonyms}
      class="min-w-0 flex-1"
      placeholder="同义词，逗号分隔，如 麻豆, MD"
      aria-label="新增同义词"
    />
    <Button onclick={() => void create()} disabled={busy}>
      <Plus size={12} /> 添加
    </Button>
  </div>
</section>
