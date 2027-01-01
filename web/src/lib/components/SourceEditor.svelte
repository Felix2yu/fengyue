<script lang="ts">
  import { Rss } from '@lucide/svelte';
  import type { Source } from '../api';
  import Button from './ui/Button.svelte';
  import Field from './ui/Field.svelte';
  import Modal from './ui/Modal.svelte';

  let {
    source,
    onClose,
    onSave,
  }: {
    source: Source;
    onClose: () => void;
    onSave: (next: Source) => void;
  } = $props();

  const mapToLines = (map?: Record<string, string>) =>
    Object.entries(map ?? {})
      .map(([key, value]) => `${key}=${value}`)
      .join('\n');

  const linesToMap = (text: string): Record<string, string> => {
    const out: Record<string, string> = {};
    for (const raw of text.split('\n')) {
      const line = raw.trim();
      if (!line) continue;
      const index = line.indexOf('=');
      if (index < 0) out[line] = '';
      else out[line.slice(0, index).trim()] = line.slice(index + 1).trim();
    }
    return out;
  };

  const listToText = (list: string[] | undefined) => (list ?? []).join(', ');
  const textToList = (text: string) =>
    text
      .split(/[,，\s]+/)
      .map((item) => item.trim())
      .filter(Boolean);

  // 打开瞬间取一次 source 快照：编辑器只在挂载时初始化，之后一律改本地草稿。
  // 闭包内读取（一次性初值语义），避免 state_referenced_locally 把它当响应式引用。
  const initial = (() => source)();
  let draft = $state<Source>({ ...initial });
  let cookies = $state(mapToLines(initial.cookies));
  let headers = $state(mapToLines(initial.headers));
  let fields = $state(mapToLines(initial.fields));
  let contentTypes = $state(listToText(initial.content_types));

  const isBuiltin = $derived(draft.type === 'builtin');
</script>

{#snippet footer()}
  <Button onclick={onClose}>取消</Button>
  <Button
    variant="primary"
    onclick={() =>
      onSave({
        ...draft,
        content_types: textToList(contentTypes),
        cookies: linesToMap(cookies),
        headers: linesToMap(headers),
        fields: linesToMap(fields),
      })}
  >
    确定
  </Button>
{/snippet}

<Modal title={`编辑来源 · ${source.name}`} {onClose} {footer}>
  <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
    <Field label="名称">
      <input
        value={draft.name}
        oninput={(e) => (draft = { ...draft, name: e.currentTarget.value })}
        class="w-full"
      />
    </Field>
    <Field
      label="内容类型"
      hint="留空按站点默认；可写 censored/uncensored 或产地 jp/cn/western，逗号分隔"
    >
      <input
        value={contentTypes}
        oninput={(e) => (contentTypes = e.currentTarget.value)}
        class="w-full font-mono text-[11.5px]"
        placeholder="censored, uncensored / western"
      />
    </Field>
    <div class="sm:col-span-2">
      <Field label="Cookie" hint="每行 key=value，用于需要登录或年龄确认的站点">
        <textarea
          value={cookies}
          oninput={(e) => (cookies = e.currentTarget.value)}
          rows={3}
          spellcheck="false"
          class="w-full resize-none font-mono text-[11.5px]"
          placeholder="age_check=1"></textarea>
      </Field>
    </div>
    <div class="sm:col-span-2">
      <Field label="请求头" hint="每行 key=value">
        <textarea
          value={headers}
          oninput={(e) => (headers = e.currentTarget.value)}
          rows={2}
          spellcheck="false"
          class="w-full resize-none font-mono text-[11.5px]"
          placeholder="Referer=https://example.com"></textarea>
      </Field>
    </div>
    {#if isBuiltin}
      <Field label="API Token" hint="少数站点需要">
        <input
          value={draft.api_token ?? ''}
          oninput={(e) => (draft = { ...draft, api_token: e.currentTarget.value })}
          class="w-full font-mono text-[11.5px]"
        />
      </Field>
      <Field label="自定义域名" hint="留空使用内置地址">
        <input
          value={draft.base_url ?? ''}
          oninput={(e) => (draft = { ...draft, base_url: e.currentTarget.value })}
          class="w-full font-mono text-[11.5px]"
          placeholder="https://javdb.com"
        />
      </Field>
    {:else}
      <div class="sm:col-span-2">
        <Field label="字段映射" hint="每行 字段名=JSON 路径；路径支持点分与数组下标">
          <textarea
            value={fields}
            oninput={(e) => (fields = e.currentTarget.value)}
            rows={6}
            spellcheck="false"
            class="w-full resize-none font-mono text-[11.5px]"
            placeholder="title=data.title&#10;poster_url=data.cover.url"></textarea>
        </Field>
      </div>
      {#if draft.type === 'http'}
        <div class="sm:col-span-2">
          <Field label="URL 模板" hint="可用变量 Number / ContentType / TimeoutSec">
            <input
              value={draft.url_template ?? ''}
              oninput={(e) => (draft = { ...draft, url_template: e.currentTarget.value })}
              class="w-full font-mono text-[11.5px]"
              placeholder="https://api.example.com/v1/&#123;&#123;.Number&#125;&#125;"
            />
          </Field>
        </div>
      {/if}
      {#if draft.type === 'file'}
        <div class="sm:col-span-2">
          <Field label="数据目录" hint="相对数据目录或绝对路径">
            <input
              value={draft.directory ?? ''}
              oninput={(e) => (draft = { ...draft, directory: e.currentTarget.value })}
              class="w-full font-mono text-[11.5px]"
              placeholder="sources"
            />
          </Field>
        </div>
      {/if}
    {/if}
  </div>
  <div class="mt-3 flex items-center gap-1.5 text-[11px] text-ink-mute">
    <Rss size={12} /> 该来源当前{source.enabled ? '已启用' : '已停用'}，开关在列表行首修改。
  </div>
</Modal>
