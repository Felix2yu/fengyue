import { useEffect, useState } from 'react';
import { Check, EyeOff, Merge, Pencil, Plus, Tag as TagIcon, X } from 'lucide-react';
import { api, query, type Page, type Tag } from '../api';
import {
  Badge,
  Button,
  Empty,
  ErrorState,
  Field,
  IconButton,
  Loading,
  Modal,
  PageToolbar,
  SearchField,
  type Tone,
} from '../components/ui';
import { useConfirm } from '../confirm';

const scopes = [
  { value: 'global', label: '全局' },
  { value: 'jp', label: '日系' },
  { value: 'cn', label: '国产' },
  { value: 'western', label: '欧美' },
];

const statusMeta: Record<string, { label: string; tone: Tone }> = {
  pending: { label: '待审核', tone: 'amber' },
  active: { label: '已启用', tone: 'green' },
  hidden: { label: '已隐藏', tone: 'slate' },
};

const statusFilters = [
  { value: 'pending', label: '待审核' },
  { value: 'active', label: '已启用' },
  { value: 'hidden', label: '已隐藏' },
  { value: '', label: '全部' },
];

const scopeLabel = (scope: string) => scopes.find((item) => item.value === scope)?.label ?? scope;

const splitAliases = (text: string) =>
  text
    .split(/[,，、\n]/)
    .map((value) => value.trim())
    .filter(Boolean);

const emptyForm = {
  label_zh: '',
  label_en: '',
  scope: 'global',
  status: 'active',
  aliases: '',
  alias: '',
};

// 标签管理：审核自动建档的 pending 标签、合并同义写法、维护多语言别名。
export default function TagsPage({ notify }: { notify: (text: string) => void }) {
  const [items, setItems] = useState<Tag[]>([]);
  const [status, setStatus] = useState('pending');
  const [search, setSearch] = useState('');
  const [applied, setApplied] = useState('');
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [refresh, setRefresh] = useState(0);
  const [busy, setBusy] = useState(false);
  const [creating, setCreating] = useState(false);
  const [editing, setEditing] = useState<Tag | null>(null);
  const [merging, setMerging] = useState<Tag | null>(null);
  const [targets, setTargets] = useState<Tag[]>([]);
  const [targetID, setTargetID] = useState(0);
  const [form, setForm] = useState(emptyForm);
  const confirm = useConfirm();

  // 输入停顿后再查，避免每敲一个字打一次接口。
  useEffect(() => {
    const timer = setTimeout(() => setApplied(search.trim()), 280);
    return () => clearTimeout(timer);
  }, [search]);

  useEffect(() => {
    let cancelled = false;
    api<Page<Tag>>(`/api/tags${query({ status, q: applied, limit: 300 })}`)
      .then((res) => {
        if (cancelled) return;
        setItems(res.items ?? []);
        setError('');
      })
      .catch((err: Error) => {
        if (cancelled) return;
        setError(err.message);
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [status, applied, refresh]);

  const patch = async (tag: Tag, body: Record<string, unknown>, hint: string) => {
    try {
      await api<Tag>(`/api/tags/${tag.id}`, { method: 'PATCH', body: JSON.stringify(body) });
      notify(hint);
      setRefresh((value) => value + 1);
    } catch (err) {
      notify((err as Error).message);
    }
  };

  const hide = (tag: Tag) =>
    confirm.ask({
      title: `隐藏标签「${tag.label_zh}」？`,
      description: '隐藏后不再出现在分类导航，条目上已有的关联会保留。',
      confirmLabel: '隐藏',
      danger: false,
      action: () => patch(tag, { status: 'hidden' }, '标签已隐藏'),
    });

  const openEdit = (tag: Tag) => {
    setEditing(tag);
    setForm({
      ...emptyForm,
      label_zh: tag.label_zh,
      label_en: tag.label_en,
      scope: tag.scope,
      status: tag.status,
    });
  };

  const saveEdit = async () => {
    if (!editing) return;
    setBusy(true);
    try {
      const updated = await api<Tag>(`/api/tags/${editing.id}`, {
        method: 'PATCH',
        body: JSON.stringify({
          label_zh: form.label_zh.trim(),
          label_en: form.label_en.trim(),
          scope: form.scope,
          status: form.status,
        }),
      });
      setEditing(updated);
      setForm((value) => ({
        ...value,
        label_zh: updated.label_zh,
        label_en: updated.label_en,
        scope: updated.scope,
        status: updated.status,
      }));
      notify('标签已保存，旧写法已保留为别名');
      setRefresh((v) => v + 1);
    } catch (err) {
      notify((err as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const addAlias = async () => {
    if (!editing || !form.alias.trim()) return;
    try {
      const updated = await api<Tag>(`/api/tags/${editing.id}/aliases`, {
        method: 'POST',
        body: JSON.stringify({ alias: form.alias.trim(), action: 'attach' }),
      });
      setEditing(updated);
      setForm((value) => ({ ...value, alias: '' }));
      setRefresh((v) => v + 1);
    } catch (err) {
      notify((err as Error).message);
    }
  };

  const removeAlias = async (alias: string) => {
    if (!editing) return;
    try {
      const updated = await api<Tag>(`/api/tags/${editing.id}/aliases`, {
        method: 'POST',
        body: JSON.stringify({ alias, action: 'detach' }),
      });
      setEditing(updated);
      setRefresh((v) => v + 1);
    } catch (err) {
      notify((err as Error).message);
    }
  };

  const openMerge = (tag: Tag) => {
    setMerging(tag);
    setTargetID(0);
    setTargets([]);
    api<Page<Tag>>(`/api/tags${query({ status: 'active', limit: 300 })}`)
      .then((res) => setTargets((res.items ?? []).filter((item) => item.id !== tag.id)))
      .catch((err: Error) => notify(err.message));
  };

  const submitMerge = () => {
    if (!merging || !targetID) return;
    const target = targets.find((item) => item.id === targetID);
    confirm.ask({
      title: `把「${merging.label_zh}」合并进「${target?.label_zh ?? targetID}」？`,
      description: '条目关联与别名都会转移到目标标签，源标签随即删除，合并后无法撤销。',
      confirmLabel: '合并',
      danger: false,
      action: async () => {
        await api(`/api/tags/${merging.id}/merge`, {
          method: 'POST',
          body: JSON.stringify({ target_id: targetID }),
        });
        setMerging(null);
        setRefresh((v) => v + 1);
        notify('标签已合并');
      },
    });
  };

  const create = async () => {
    if (!form.label_zh.trim()) {
      notify('中文名不能为空');
      return;
    }
    setBusy(true);
    try {
      await api<Tag>('/api/tags', {
        method: 'POST',
        body: JSON.stringify({
          label_zh: form.label_zh.trim(),
          label_en: form.label_en.trim(),
          scope: form.scope,
          aliases: splitAliases(form.aliases),
        }),
      });
      setCreating(false);
      setForm(emptyForm);
      setRefresh((v) => v + 1);
      notify('标签已创建');
    } catch (err) {
      notify((err as Error).message);
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="flex h-full min-h-0 flex-col gap-4">
      <PageToolbar>
        <span className="flex items-center gap-2 text-[12.5px] text-ink-soft">
          <TagIcon size={15} className="text-accent-ink" />
          审核自动建档的标签，合并同义写法并维护别名
        </span>
        <div className="ml-auto flex w-full items-center gap-2 sm:w-auto">
          <SearchField
            value={search}
            onChange={setSearch}
            placeholder="搜索标签或别名…"
            className="w-full sm:w-56"
          />
          <Button variant="primary" onClick={() => setCreating(true)}>
            <Plus size={13} /> 新建标签
          </Button>
        </div>
      </PageToolbar>

      <div className="flex shrink-0 flex-wrap gap-1.5">
        {statusFilters.map((item) => (
          <Button
            key={item.value || 'all'}
            size="sm"
            variant={item.value === status ? 'primary' : undefined}
            onClick={() => setStatus(item.value)}
          >
            {item.label}
          </Button>
        ))}
      </div>

      <div className="panel min-h-0 flex-1 overflow-y-auto p-4">
        {loading && items.length === 0 ? (
          <Loading />
        ) : error ? (
          <ErrorState text={error} onRetry={() => setRefresh((v) => v + 1)} />
        ) : items.length === 0 ? (
          <Empty
            text={status === 'pending' ? '没有待审核的标签' : '这一筛选下没有标签'}
            icon={<TagIcon size={20} />}
          />
        ) : (
          <div className="flex flex-col gap-2">
            {items.map((tag) => {
              const meta = statusMeta[tag.status] ?? { label: tag.status, tone: 'slate' as Tone };
              return (
                <div
                  key={tag.id}
                  className="flex flex-col gap-2 rounded-xl border border-line bg-tint px-3 py-2.5 sm:flex-row sm:items-center"
                >
                  <div className="min-w-0 flex-1">
                    <div className="flex flex-wrap items-center gap-1.5">
                      <span className="truncate text-[12.5px] text-ink" title={tag.label_zh}>
                        {tag.label_zh}
                      </span>
                      {tag.label_en && (
                        <span className="truncate text-[11px] text-ink-mute">{tag.label_en}</span>
                      )}
                      <Badge tone={meta.tone}>{meta.label}</Badge>
                      <Badge tone="blue">{scopeLabel(tag.scope)}</Badge>
                      <Badge>{tag.count} 部</Badge>
                    </div>
                    <div
                      className="mt-1 truncate text-[10.5px] text-ink-mute"
                      title={tag.aliases.join(' / ')}
                    >
                      {tag.aliases.length ? `别名：${tag.aliases.join(' / ')}` : '无别名'}
                    </div>
                  </div>
                  <div className="flex shrink-0 items-center gap-1">
                    {tag.status !== 'active' && (
                      <IconButton
                        title="审核通过"
                        onClick={() => void patch(tag, { status: 'active' }, '标签已通过审核')}
                      >
                        <Check size={13} />
                      </IconButton>
                    )}
                    {tag.status === 'active' && (
                      <IconButton title="隐藏" onClick={() => hide(tag)}>
                        <EyeOff size={13} />
                      </IconButton>
                    )}
                    <IconButton title="重命名与别名" onClick={() => openEdit(tag)}>
                      <Pencil size={13} />
                    </IconButton>
                    <IconButton title="合并到其他标签" onClick={() => openMerge(tag)}>
                      <Merge size={13} />
                    </IconButton>
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </div>

      {creating && (
        <Modal
          title="新建标签"
          onClose={() => setCreating(false)}
          footer={
            <>
              <Button onClick={() => setCreating(false)}>取消</Button>
              <Button variant="primary" onClick={() => void create()} disabled={busy}>
                创建
              </Button>
            </>
          }
        >
          <div className="flex flex-col gap-3">
            <Field label="中文名" hint="必填，展示与导航都用它">
              <input
                value={form.label_zh}
                onChange={(event) => setForm({ ...form, label_zh: event.target.value })}
                className="w-full"
                autoFocus
              />
            </Field>
            <Field label="英文名" hint="选填">
              <input
                value={form.label_en}
                onChange={(event) => setForm({ ...form, label_en: event.target.value })}
                className="w-full"
              />
            </Field>
            <Field label="作用域">
              <select
                value={form.scope}
                onChange={(event) => setForm({ ...form, scope: event.target.value })}
                className="w-full"
              >
                {scopes.map((item) => (
                  <option key={item.value} value={item.value}>
                    {item.label}
                  </option>
                ))}
              </select>
            </Field>
            <Field label="别名" hint="逗号或换行分隔，命中即归一到这条标签">
              <textarea
                value={form.aliases}
                onChange={(event) => setForm({ ...form, aliases: event.target.value })}
                rows={3}
                className="w-full"
              />
            </Field>
          </div>
        </Modal>
      )}

      {editing && (
        <Modal
          title={`编辑标签「${editing.label_zh}」`}
          onClose={() => setEditing(null)}
          footer={
            <>
              <Button onClick={() => setEditing(null)}>关闭</Button>
              <Button variant="primary" onClick={() => void saveEdit()} disabled={busy}>
                保存
              </Button>
            </>
          }
        >
          <div className="flex flex-col gap-3">
            <Field label="中文名" hint={`当前关联 ${editing.count} 部`}>
              <input
                value={form.label_zh}
                onChange={(event) => setForm({ ...form, label_zh: event.target.value })}
                className="w-full"
              />
            </Field>
            <Field label="英文名" hint="选填">
              <input
                value={form.label_en}
                onChange={(event) => setForm({ ...form, label_en: event.target.value })}
                className="w-full"
              />
            </Field>
            <div className="grid grid-cols-2 gap-2">
              <Field label="作用域">
                <select
                  value={form.scope}
                  onChange={(event) => setForm({ ...form, scope: event.target.value })}
                  className="w-full"
                >
                  {scopes.map((item) => (
                    <option key={item.value} value={item.value}>
                      {item.label}
                    </option>
                  ))}
                </select>
              </Field>
              <Field label="状态">
                <select
                  value={form.status}
                  onChange={(event) => setForm({ ...form, status: event.target.value })}
                  className="w-full"
                >
                  <option value="pending">待审核</option>
                  <option value="active">已启用</option>
                  <option value="hidden">已隐藏</option>
                </select>
              </Field>
            </div>
            <Field label="别名" hint="命中别名时归一到这条标签">
              <div className="flex flex-wrap gap-1.5">
                {editing.aliases.map((alias) => (
                  <span
                    key={alias}
                    className="flex items-center gap-1 rounded-lg border border-line bg-canvas/60 px-2 py-1 text-[11px] text-ink-soft"
                  >
                    {alias}
                    <button
                      type="button"
                      className="text-ink-mute transition-colors hover:text-rose-ink"
                      onClick={() => void removeAlias(alias)}
                      aria-label={`删除别名 ${alias}`}
                    >
                      <X size={11} />
                    </button>
                  </span>
                ))}
                {editing.aliases.length === 0 && (
                  <span className="text-[11px] text-ink-mute">暂无别名</span>
                )}
              </div>
              <div className="mt-1.5 flex items-center gap-1.5">
                <input
                  value={form.alias}
                  onChange={(event) => setForm({ ...form, alias: event.target.value })}
                  onKeyDown={(event) => {
                    if (event.key === 'Enter') {
                      event.preventDefault();
                      void addAlias();
                    }
                  }}
                  placeholder="新增别名后回车"
                  aria-label="新增别名"
                  className="min-w-0 flex-1"
                />
                <Button size="sm" onClick={() => void addAlias()} disabled={!form.alias.trim()}>
                  <Plus size={12} /> 添加
                </Button>
              </div>
            </Field>
          </div>
        </Modal>
      )}

      {merging && (
        <Modal
          title={`合并标签「${merging.label_zh}」`}
          onClose={() => setMerging(null)}
          footer={
            <>
              <Button onClick={() => setMerging(null)}>取消</Button>
              <Button variant="primary" onClick={submitMerge} disabled={!targetID}>
                下一步
              </Button>
            </>
          }
        >
          <Field label="合并到" hint="只列出已启用的标签">
            <select
              value={targetID}
              onChange={(event) => setTargetID(Number(event.target.value))}
              className="w-full"
            >
              <option value={0}>选择目标标签…</option>
              {targets.map((item) => (
                <option key={item.id} value={item.id}>
                  {item.label_zh}
                  {item.label_en ? `（${item.label_en}）` : ''} · {item.count} 部
                </option>
              ))}
            </select>
          </Field>
          <p className="mt-2 text-[11px] leading-5 text-ink-mute">
            合并会改写全部条目关联、吸收源标签的别名，然后删除源标签，无法撤销。
          </p>
        </Modal>
      )}

      {confirm.element}
    </div>
  );
}
