import { useCallback, useEffect, useState } from 'react';
import { Check, Pencil, Plus, Trash2, X } from 'lucide-react';
import { api, type CNKeyword } from '../api';
import { Badge, Button, IconButton, SectionTitle } from './ui';
import { useConfirm } from '../confirm';

// 同义词归一：文件名命中关键词或任一别名时，按类型写入标签、厂牌或演员。
const kinds = [
  { value: 'tag', label: '标签' },
  { value: 'studio', label: '厂牌' },
  { value: 'actor', label: '演员' },
];

const kindLabel = (kind: string) => kinds.find((item) => item.value === kind)?.label ?? kind;

export function CNKeywords({ notify }: { notify: (text: string) => void }) {
  const [items, setItems] = useState<CNKeyword[]>([]);
  const [keyword, setKeyword] = useState('');
  const [kind, setKind] = useState('tag');
  const [synonyms, setSynonyms] = useState('');
  const [editing, setEditing] = useState<CNKeyword | null>(null);
  const [editKeyword, setEditKeyword] = useState('');
  const [editKind, setEditKind] = useState('tag');
  const [editSynonyms, setEditSynonyms] = useState('');
  const [busy, setBusy] = useState(false);
  const confirm = useConfirm();

  const load = useCallback(() => {
    api<{ items: CNKeyword[] }>('/api/cn-keywords')
      .then((res) => setItems(res.items))
      .catch((err: Error) => notify(err.message));
  }, [notify]);

  useEffect(() => {
    load();
  }, [load]);

  const splitSynonyms = (text: string) =>
    text
      .split(/[,，、\n]/)
      .map((v) => v.trim())
      .filter(Boolean);

  const create = async () => {
    if (!keyword.trim()) {
      notify('关键词不能为空');
      return;
    }
    setBusy(true);
    try {
      await api<CNKeyword>('/api/cn-keywords', {
        method: 'POST',
        body: JSON.stringify({ keyword: keyword.trim(), kind, synonyms: splitSynonyms(synonyms) }),
      });
      setKeyword('');
      setSynonyms('');
      load();
      notify('关键词已添加，重新扫描国产媒体库后生效');
    } catch (err) {
      notify((err as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const startEdit = (item: CNKeyword) => {
    setEditing(item);
    setEditKeyword(item.keyword);
    setEditKind(item.kind || 'tag');
    setEditSynonyms(item.synonyms.join(', '));
  };

  const saveEdit = async () => {
    if (!editing) return;
    setBusy(true);
    try {
      await api<CNKeyword>(`/api/cn-keywords/${editing.id}`, {
        method: 'PATCH',
        body: JSON.stringify({
          keyword: editKeyword.trim(),
          kind: editKind,
          synonyms: splitSynonyms(editSynonyms),
        }),
      });
      setEditing(null);
      load();
      notify('关键词已更新，重新扫描国产媒体库后生效');
    } catch (err) {
      notify((err as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const toggle = async (item: CNKeyword) => {
    try {
      await api<CNKeyword>(`/api/cn-keywords/${item.id}`, {
        method: 'PATCH',
        body: JSON.stringify({ enabled: !item.enabled }),
      });
      load();
    } catch (err) {
      notify((err as Error).message);
    }
  };

  const remove = (item: CNKeyword) =>
    confirm.ask({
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

  return (
    <section className="panel p-5">
      <SectionTitle right={<Badge tone="green">{items.length} 个</Badge>}>
        国产关键词归一
      </SectionTitle>
      <p className="mb-2 text-[11px] leading-5 text-ink-mute">
        手动维护国产片关键词与同义词。重新扫描国产媒体库时，文件名命中关键词或任一别名，
        就按类型写入：标签进标签体系（并替换掉别名标签），厂牌写 studio，演员追加到演员名单。
      </p>
      <div className="flex max-h-[300px] flex-col gap-1.5 overflow-y-auto pr-1">
        {items.map((item) =>
          editing?.id === item.id ? (
            <div
              key={item.id}
              className="flex items-center gap-1.5 rounded-xl border border-line/60 bg-tint px-2.5 py-1.5"
            >
              <input
                value={editKeyword}
                onChange={(event) => setEditKeyword(event.target.value)}
                className="w-32 shrink-0 text-[12px]"
                placeholder="关键词"
                aria-label="关键词"
              />
              <select
                value={editKind}
                onChange={(event) => setEditKind(event.target.value)}
                className="w-20 shrink-0 text-[11.5px]"
                aria-label="命中类型"
              >
                {kinds.map((option) => (
                  <option key={option.value} value={option.value}>
                    {option.label}
                  </option>
                ))}
              </select>
              <input
                value={editSynonyms}
                onChange={(event) => setEditSynonyms(event.target.value)}
                className="min-w-0 flex-1 text-[11.5px]"
                placeholder="同义词，逗号分隔"
                aria-label="同义词"
              />
              <IconButton title="保存" onClick={() => void saveEdit()} disabled={busy}>
                <Check size={13} />
              </IconButton>
              <IconButton title="取消" onClick={() => setEditing(null)}>
                <X size={13} />
              </IconButton>
            </div>
          ) : (
            <div
              key={item.id}
              className="flex items-center gap-2 rounded-xl border border-line/60 bg-tint px-2.5 py-1.5"
            >
              <input
                type="checkbox"
                checked={item.enabled}
                onChange={() => void toggle(item)}
                aria-label={`启用 ${item.keyword}`}
              />
              <div className="min-w-0 flex-1">
                <div className="flex items-center gap-1.5">
                  <Badge
                    tone={
                      item.kind === 'studio' ? 'green' : item.kind === 'actor' ? 'amber' : 'blue'
                    }
                  >
                    {kindLabel(item.kind)}
                  </Badge>
                  <span
                    className={`truncate text-[12px] ${item.enabled ? 'text-ink' : 'text-ink-mute'}`}
                  >
                    {item.keyword}
                  </span>
                </div>
                <div className="truncate text-[10px] text-ink-mute">
                  {item.synonyms.length ? item.synonyms.join(' / ') : '无同义词'}
                </div>
              </div>
              <IconButton title="编辑关键词" onClick={() => startEdit(item)}>
                <Pencil size={13} />
              </IconButton>
              <IconButton title="删除关键词" onClick={() => remove(item)}>
                <Trash2 size={13} />
              </IconButton>
            </div>
          ),
        )}
        {items.length === 0 && (
          <div className="py-6 text-center text-[12px] text-ink-mute">
            还没有关键词。添加后重新扫描国产媒体库即可套用。
          </div>
        )}
      </div>
      <div className="mt-2 flex flex-col gap-1.5 rounded-xl border border-line/60 bg-canvas/40 px-3 py-2 sm:flex-row sm:items-center">
        <input
          value={keyword}
          onChange={(event) => setKeyword(event.target.value)}
          className="w-full sm:w-36"
          placeholder="关键词，如 麻豆传媒"
          aria-label="新增关键词"
        />
        <select
          value={kind}
          onChange={(event) => setKind(event.target.value)}
          className="w-full sm:w-24"
          aria-label="新增关键词类型"
        >
          {kinds.map((option) => (
            <option key={option.value} value={option.value}>
              {option.label}
            </option>
          ))}
        </select>
        <input
          value={synonyms}
          onChange={(event) => setSynonyms(event.target.value)}
          className="min-w-0 flex-1"
          placeholder="同义词，逗号分隔，如 麻豆, MD"
          aria-label="新增同义词"
        />
        <Button onClick={() => void create()} disabled={busy}>
          <Plus size={12} /> 添加
        </Button>
      </div>
      {/* 本组件自己的确认状态层必须就地挂载，否则 remove() 的 confirm.ask 没有任何渲染出口。 */}
      {confirm.element}
    </section>
  );
}
