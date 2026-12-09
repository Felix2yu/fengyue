import { useEffect, useState } from 'react';
import {
  AlertTriangle,
  ArrowUp,
  FolderOpen,
  Info,
  Library as LibraryIcon,
  Pencil,
  Plus,
  RefreshCw,
  Scissors,
  Trash2,
} from 'lucide-react';
import { api, automationLabel, type Library, type Settings } from '../api';
import { PathTemplates } from '../components/PathTemplates';
import {
  Badge,
  Button,
  Empty,
  Field,
  IconButton,
  Modal,
  PageToolbar,
  SectionTitle,
  Loading,
  ErrorState,
} from '../components/ui';
import { useConfirm } from '../confirm';
import { templateSlots } from '../templates';

type Draft = {
  name: string;
  root_path: string;
  target_root: string;
  region: string;
  automation: string;
  move_mode: string;
  auto_organize: boolean;
  write_nfo: boolean;
  copy_resources: boolean;
  skip_patterns: string;
  trailer_pattern: string;
  min_file_size: number;
  templates: Record<string, string>;
};

function toDraft(lib: Library | null, defaults: Record<string, string> = {}): Draft {
  return {
    name: lib?.name ?? '',
    root_path: lib?.root_path ?? '',
    target_root: lib?.target_root ?? '',
    region: lib?.region ?? 'jp',
    automation: lib?.automation ?? 'register',
    move_mode: lib?.move_mode ?? 'move',
    auto_organize: lib?.auto_organize ?? false,
    write_nfo: lib?.write_nfo ?? true,
    copy_resources: lib?.copy_resources ?? true,
    skip_patterns: (lib?.skip_patterns ?? []).join('\n'),
    trailer_pattern: lib?.trailer_pattern ?? '',
    min_file_size: lib?.min_file_size ?? 0,
    // 新库直接带入全局默认，输入框里就是可编辑的真实模板，不必手打或靠灰色占位猜。
    templates: { ...(lib?.templates ?? defaults) },
  };
}

const moveModeLabels: Record<string, string> = {
  move: '移动',
  copy: '复制',
  hardlink: '硬链接',
  symlink: '软链接',
};

const regionOptions = [
  { value: 'jp', label: '日本', hint: '按番号识别，走日本站点刮削' },
  { value: 'cn', label: '国产', hint: '文件名【演员】提取，关键词切词，不外部刮削' },
  { value: 'western', label: '欧美', hint: '站点.日期.片名解析，走 ThePornDB' },
];

export default function LibrariesPage({ notify }: { notify: (text: string) => void }) {
  const [libs, setLibs] = useState<Library[]>([]);
  const [settings, setSettings] = useState<Settings | null>(null);
  const [editing, setEditing] = useState<Library | 'new' | null>(null);
  const [draft, setDraft] = useState<Draft>(toDraft(null));
  const [browsing, setBrowsing] = useState(false);
  const [browsePath, setBrowsePath] = useState('');
  const [browseTarget, setBrowseTarget] = useState<'root_path' | 'target_root'>('root_path');
  const [roots, setRoots] = useState<string[]>([]);
  const [entries, setEntries] = useState<{ name: string; path: string; is_dir: boolean }[]>([]);
  const [refresh, setRefresh] = useState(0);
  const confirm = useConfirm();
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState('');

  useEffect(() => {
    let cancelled = false;
    api<{ items: Library[] }>('/api/libraries')
      .then((res) => {
        if (cancelled) return;
        setLibs(res.items);
        setLoadError('');
        setLoading(false);
      })
      .catch((err: Error) => {
        if (cancelled) return;
        setLoadError(err.message);
        setLoading(false);
      });
    api<Settings>('/api/config')
      .then((res) => {
        if (!cancelled) setSettings(res);
      })
      .catch((err: Error) => {
        if (!cancelled) notify(err.message);
      });
    return () => {
      cancelled = true;
    };
  }, [refresh, notify]);

  const defaults = settings?.default_templates ?? {};

  const openEditor = (lib: Library | 'new') => {
    setEditing(lib);
    setDraft(toDraft(lib === 'new' ? null : lib, settings?.default_templates ?? {}));
  };

  const save = async () => {
    if (draft.move_mode === 'move' && !draft.target_root.trim()) {
      notify('选择“移动”时必须指定整理目标位置');
      return;
    }
    const templates = Object.fromEntries(
      templateSlots
        .map((slot) => [slot.key, (draft.templates[slot.key] ?? '').trim()])
        .filter(([, value]) => value !== ''),
    );
    const payload = {
      name: draft.name,
      root_path: draft.root_path,
      target_root: draft.target_root.trim(),
      region: draft.region,
      automation: draft.automation,
      move_mode: draft.move_mode,
      auto_organize: draft.auto_organize,
      write_nfo: draft.write_nfo,
      copy_resources: draft.copy_resources,
      skip_patterns: draft.skip_patterns
        .split('\n')
        .map((v) => v.trim())
        .filter(Boolean),
      trailer_pattern: draft.trailer_pattern,
      min_file_size: draft.min_file_size,
      templates,
    };
    try {
      const res =
        editing === 'new'
          ? await api<{ warnings?: string[] }>('/api/libraries', {
              method: 'POST',
              body: JSON.stringify(payload),
            })
          : editing
            ? await api<{ warnings?: string[] }>(`/api/libraries/${editing.id}`, {
                method: 'PATCH',
                body: JSON.stringify(payload),
              })
            : null;
      setEditing(null);
      setRefresh((v) => v + 1);
      notify(res?.warnings?.length ? `媒体库已保存；${res.warnings.join('；')}` : '媒体库已保存');
    } catch (err) {
      notify((err as Error).message);
    }
  };

  const browse = async (path?: string) => {
    try {
      const res = await api<{
        path: string;
        roots?: string[];
        entries: { name: string; path: string; is_dir: boolean }[];
      }>(`/api/files${path ? `?path=${encodeURIComponent(path)}` : ''}`);
      setBrowsePath(res.path);
      setRoots(res.roots ?? []);
      setEntries(res.entries.filter((e) => e.is_dir));
    } catch (err) {
      notify((err as Error).message);
    }
  };

  const parentPath = (path: string) => {
    const trimmed = path.replace(/\/+$/, '');
    const index = trimmed.lastIndexOf('/');
    return index <= 0 ? '/' : trimmed.slice(0, index);
  };

  const openBrowser = (field: 'root_path' | 'target_root') => {
    setBrowseTarget(field);
    setBrowsing(true);
    void browse(draft[field].trim() || undefined);
  };

  return (
    <div className="flex h-full min-h-0 flex-col gap-4">
      <PageToolbar>
        <span className="flex items-center gap-2 text-[12.5px] text-ink-soft">
          <LibraryIcon size={15} className="text-accent-ink" />
          已登记 <span className="font-semibold text-ink">{libs.length}</span> 个媒体库
        </span>
        <span className="hidden text-[11px] text-ink-mute sm:inline">
          扫描目录、识别番号，并写入片库索引
        </span>
        <Button variant="primary" className="ml-auto" onClick={() => openEditor('new')}>
          <Plus size={14} /> 新建媒体库
        </Button>
      </PageToolbar>

      <div className="min-h-0 flex-1 overflow-y-auto">
        {loading && libs.length === 0 ? (
          <div className="panel">
            <Loading />
          </div>
        ) : loadError ? (
          <div className="panel">
            <ErrorState
              text={loadError}
              onRetry={() => {
                setLoading(true);
                setRefresh((v) => v + 1);
              }}
            />
          </div>
        ) : libs.length === 0 ? (
          <div className="panel">
            <Empty
              text="还没有媒体库。新建一个库并扫描，即可把视频登记进片库。"
              icon={<LibraryIcon size={20} />}
            />
          </div>
        ) : (
          <div className="entity-list">
            {libs.map((lib) => (
              <div key={lib.id} className="entity-row">
                <div className="entity-row__head">
                  <span className="entity-icon">
                    <FolderOpen size={18} />
                  </span>
                  <div className="entity-main">
                    <div className="entity-title">
                      <span>{lib.name}</span>
                    </div>
                    <div className="entity-meta" title={lib.root_path}>
                      {lib.root_path}
                    </div>
                    {lib.target_root && (
                      <div className="entity-sub" title={lib.target_root}>
                        整理至 {lib.target_root}
                      </div>
                    )}
                  </div>
                  <div className="entity-actions">
                    <IconButton title="编辑" onClick={() => openEditor(lib)}>
                      <Pencil size={13} />
                    </IconButton>
                    <IconButton
                      title="删除"
                      onClick={() =>
                        confirm.ask({
                          title: `删除媒体库「${lib.name}」？`,
                          description: (
                            <>
                              将移除该库的 <b>{lib.file_count ?? 0}</b> 条文件索引 （
                              <b>{lib.metadata_count ?? 0}</b> 个关联条目仍保留在片库），
                              磁盘文件与已落盘的 NFO、图片都不受影响。再次扫描该目录可重新登记。
                            </>
                          ),
                          confirmLabel: '删除媒体库',
                          action: async () => {
                            try {
                              const res = await api<{
                                deleted_media_files: number;
                                orphan_metadata: number;
                              }>(`/api/libraries/${lib.id}`, { method: 'DELETE' });
                              setRefresh((v) => v + 1);
                              notify(
                                `已删除媒体库，移除 ${res.deleted_media_files} 条文件索引${
                                  res.orphan_metadata > 0
                                    ? `；现有 ${res.orphan_metadata} 个条目没有挂载文件`
                                    : ''
                                }`,
                              );
                            } catch (err) {
                              notify((err as Error).message);
                            }
                          },
                        })
                      }
                    >
                      <Trash2 size={13} />
                    </IconButton>
                  </div>
                </div>

                <div className="entity-tags">
                  <Badge
                    tone={
                      lib.region === 'western' ? 'amber' : lib.region === 'cn' ? 'green' : 'slate'
                    }
                  >
                    {regionOptions.find((option) => option.value === lib.region)?.label ?? '日本'}
                  </Badge>
                  <Badge tone="blue" dot>
                    {automationLabel(lib.automation)}
                  </Badge>
                  <Badge>{moveModeLabels[lib.move_mode] ?? lib.move_mode}</Badge>
                  {lib.auto_organize && <Badge tone="green">自动整理</Badge>}
                  {lib.write_nfo && <Badge>写 NFO</Badge>}
                  {lib.copy_resources && <Badge>复制图片</Badge>}
                </div>

                {lib.warnings?.length ? (
                  <div className="warning-note">
                    <AlertTriangle size={12} className="mt-0.5 shrink-0" />
                    <span className="min-w-0">
                      {lib.warnings.map((warning) => (
                        <span key={warning} className="block truncate" title={warning}>
                          {warning}
                        </span>
                      ))}
                    </span>
                  </div>
                ) : null}

                <div className="entity-stats">
                  <div className="entity-stat">
                    <div className="entity-stat__value">{lib.file_count ?? 0}</div>
                    <div className="entity-stat__label">已登记文件</div>
                  </div>
                  <div className="entity-stat">
                    <div className="entity-stat__value">{lib.metadata_count ?? 0}</div>
                    <div className="entity-stat__label">关联条目</div>
                  </div>
                  <div className="entity-stat">
                    <div className="entity-stat__value">
                      {lib.min_file_size > 0 ? `${Math.round(lib.min_file_size / 1048576)}M` : '关'}
                    </div>
                    <div className="entity-stat__label">最小体积</div>
                  </div>
                </div>

                <div className="entity-foot">
                  <span>{lib.trailer_pattern ? '已配置预告片过滤' : '未配置预告片过滤'}</span>
                  <div className="entity-foot__actions">
                    <Button
                      onClick={() =>
                        confirm.ask({
                          title: `整理媒体库「${lib.name}」的全部文件？`,
                          description: (
                            <>
                              将为该库已登记的 <b>{lib.file_count ?? 0}</b> 个文件入队整理任务。
                              {lib.move_mode === 'move' && (
                                <>
                                  当前为「移动」，文件会搬到 <b>{lib.target_root}</b>
                                  ，原位置不再保留。
                                </>
                              )}{' '}
                              已在排队或运行中的相同整理任务会自动跳过。
                            </>
                          ),
                          confirmLabel: '开始整理',
                          action: async () => {
                            try {
                              const res = await api<{ queued: number; skipped: number }>(
                                `/api/libraries/${lib.id}/organize`,
                                { method: 'POST' },
                              );
                              notify(
                                `已入队 ${res.queued} 个整理任务${
                                  res.skipped > 0 ? `；跳过 ${res.skipped} 个` : ''
                                }`,
                              );
                            } catch (err) {
                              notify((err as Error).message);
                            }
                          },
                        })
                      }
                    >
                      <Scissors size={13} /> 整理全库
                    </Button>
                    <Button
                      onClick={async () => {
                        try {
                          const res = await api<{ task_id: number }>(
                            `/api/libraries/${lib.id}/scan`,
                            { method: 'POST' },
                          );
                          notify(`扫描任务 #${res.task_id} 已入队`);
                        } catch (err) {
                          notify((err as Error).message);
                        }
                      }}
                    >
                      <RefreshCw size={13} /> 扫描
                    </Button>
                  </div>
                </div>
              </div>
            ))}
          </div>
        )}
      </div>

      {editing && (
        <Modal
          title={editing === 'new' ? '新建媒体库' : `编辑媒体库 · ${editing.name}`}
          onClose={() => setEditing(null)}
          wide
          footer={
            <>
              <Button onClick={() => setEditing(null)}>取消</Button>
              <Button variant="primary" onClick={() => void save()}>
                保存
              </Button>
            </>
          }
        >
          <div className="mb-5">
            <SectionTitle>基础信息</SectionTitle>
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <Field label="名称">
                <input
                  value={draft.name}
                  onChange={(e) => setDraft({ ...draft, name: e.target.value })}
                  className="w-full"
                  placeholder="例如：主片库"
                />
              </Field>
              <Field label="整理方式">
                <select
                  value={draft.move_mode}
                  onChange={(e) => setDraft({ ...draft, move_mode: e.target.value })}
                  className="w-full"
                >
                  <option value="move">move · 移动</option>
                  <option value="copy">copy · 复制</option>
                  <option value="hardlink">hardlink · 硬链接</option>
                  <option value="symlink">symlink · 软链接</option>
                </select>
              </Field>
              <Field label="片区" hint="决定扫描解析与刮削链路，建库后仍可修改">
                <select
                  value={draft.region}
                  onChange={(e) => setDraft({ ...draft, region: e.target.value })}
                  className="w-full"
                >
                  {regionOptions.map((option) => (
                    <option key={option.value} value={option.value}>
                      {option.label} · {option.hint}
                    </option>
                  ))}
                </select>
              </Field>
              <div className="sm:col-span-2">
                <Field label="扫描根目录" hint="绝对路径，且必须位于安全目录内">
                  <div className="flex gap-1.5">
                    <input
                      value={draft.root_path}
                      onChange={(e) => setDraft({ ...draft, root_path: e.target.value })}
                      className="min-w-0 flex-1 font-mono text-[12px]"
                      placeholder="/media/library"
                    />
                    <Button onClick={() => openBrowser('root_path')}>浏览</Button>
                  </div>
                </Field>
              </div>
              <div className="sm:col-span-2">
                <Field
                  label="整理目标位置"
                  hint={draft.move_mode === 'move' ? '“移动”必填' : '可选，留空沿用根目录'}
                >
                  <div className="flex gap-1.5">
                    <input
                      value={draft.target_root}
                      onChange={(e) => setDraft({ ...draft, target_root: e.target.value })}
                      className="min-w-0 flex-1 font-mono text-[12px]"
                      placeholder="/media/organized"
                    />
                    <Button onClick={() => openBrowser('target_root')}>浏览</Button>
                  </div>
                </Field>
              </div>
              <div className="sm:col-span-2 rounded-lg border border-line/60 bg-canvas/40 px-3 py-2 text-[10.5px] leading-5 text-ink-mute">
                整理方式只决定落盘动作，扫描本身不会搬动文件。要让文件进入整理目标位置，可在库卡片点
                「整理全库」，或同时开启全局与本库的「刮削后自动整理」。
              </div>
              <div className="sm:col-span-2">
                <Field label="自动化级别">
                  <div className="grid grid-cols-1 gap-2 sm:grid-cols-3">
                    {[
                      { value: 'none', label: '不监控', hint: '只保留手动扫描' },
                      { value: 'register', label: '仅登记', hint: '发现文件写入索引' },
                      { value: 'scrape', label: '登记后刮削', hint: '自动抓取元数据' },
                    ].map((option) => (
                      <button
                        key={option.value}
                        onClick={() => setDraft({ ...draft, automation: option.value })}
                        className={`choice ${draft.automation === option.value ? 'choice--active' : ''}`}
                      >
                        <div className="text-[12px] font-medium text-ink">{option.label}</div>
                        <div className="mt-0.5 text-[10.5px] text-ink-mute">{option.hint}</div>
                      </button>
                    ))}
                  </div>
                </Field>
              </div>
            </div>
          </div>

          <div className="mb-5">
            <SectionTitle>副作用</SectionTitle>
            <div className="grid grid-cols-1 gap-2 sm:grid-cols-3">
              {(
                [
                  ['auto_organize', '刮削后自动整理', '需全局也开启'],
                  ['write_nfo', '写 NFO', '生成 Kodi 兼容元数据'],
                  ['copy_resources', '复制海报 / 剧照', '随视频一同归档'],
                ] as const
              ).map(([key, label, hint]) => (
                <label
                  key={key}
                  className={`choice flex cursor-pointer items-start gap-2.5 ${draft[key] ? 'choice--active' : ''}`}
                >
                  <input
                    type="checkbox"
                    checked={draft[key]}
                    onChange={(e) => setDraft({ ...draft, [key]: e.target.checked })}
                    className="mt-0.5"
                  />
                  <span>
                    <span className="block text-[12px] font-medium text-ink">{label}</span>
                    <span className="block text-[10.5px] text-ink-mute">{hint}</span>
                  </span>
                </label>
              ))}
            </div>
          </div>

          <div className="mb-5">
            <SectionTitle>识别规则</SectionTitle>
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <Field label="跳过正则" hint="每行一条，命中文件名即跳过">
                <textarea
                  rows={3}
                  value={draft.skip_patterns}
                  onChange={(e) => setDraft({ ...draft, skip_patterns: e.target.value })}
                  className="w-full resize-none font-mono text-[11px]"
                />
              </Field>
              <Field label="预告片正则" hint="命中文件名不入库">
                <input
                  value={draft.trailer_pattern}
                  onChange={(e) => setDraft({ ...draft, trailer_pattern: e.target.value })}
                  className="w-full font-mono text-[11px]"
                />
              </Field>
              <Field label="最小文件体积" hint="字节，0 表示不限制">
                <input
                  type="number"
                  value={draft.min_file_size}
                  onChange={(e) => setDraft({ ...draft, min_file_size: Number(e.target.value) })}
                  className="w-full"
                />
              </Field>
            </div>
          </div>

          <div>
            <SectionTitle right={<Badge tone="slate">留空继承全局默认</Badge>}>
              路径模板
            </SectionTitle>
            <PathTemplates
              value={draft.templates}
              defaults={defaults}
              onChange={(templates) => setDraft({ ...draft, templates })}
              allowEmpty
              emptyHint="留空则使用设置页的全局默认模板"
            />
          </div>
        </Modal>
      )}

      {browsing && (
        <Modal
          title="选择目录"
          onClose={() => setBrowsing(false)}
          footer={
            <>
              <Button onClick={() => setBrowsing(false)}>取消</Button>
              <Button
                variant="primary"
                onClick={() => {
                  setDraft((prev) => ({ ...prev, [browseTarget]: browsePath }));
                  setBrowsing(false);
                }}
              >
                选择当前目录
              </Button>
            </>
          }
        >
          <div className="mb-2 flex flex-wrap items-center gap-1.5">
            <span className="text-[11px] text-ink-mute">安全目录根</span>
            {roots.length > 0 ? (
              roots.map((root) => (
                <Button
                  key={root}
                  size="sm"
                  onClick={() => void browse(root)}
                  className="font-mono"
                >
                  {root}
                </Button>
              ))
            ) : (
              <span className="text-[11px] text-ink-mute">未限制（ALLOW_ALL）</span>
            )}
          </div>
          <div className="mb-2 flex items-center gap-2">
            <Button
              size="sm"
              onClick={() => void browse(parentPath(browsePath))}
              disabled={!browsePath || browsePath === '/'}
            >
              <ArrowUp size={12} /> 上一级
            </Button>
            <span className="min-w-0 flex-1 truncate rounded-lg border border-line bg-canvas/40 px-2.5 py-1 font-mono text-[11px] text-ink-soft">
              {browsePath || '安全目录根'}
            </span>
          </div>
          <div className="max-h-72 overflow-y-auto rounded-xl border border-line">
            {entries.map((entry) => (
              <button
                key={entry.path}
                className="flex w-full items-center gap-2 border-b border-line/60 px-3 py-2 text-left font-mono text-[12px] text-ink-soft transition-colors last:border-0 hover:bg-tint-strong hover:text-ink"
                onClick={() => void browse(entry.path)}
              >
                <FolderOpen size={13} className="text-accent-ink/80" />
                <span className="truncate">{entry.name}/</span>
              </button>
            ))}
            {entries.length === 0 && (
              <div className="px-3 py-8 text-center text-[12px] text-ink-mute">没有子目录</div>
            )}
          </div>
          <div className="mt-2 flex items-center gap-2 text-[11px] text-ink-mute">
            <Info size={12} /> 仅显示目录，当前目录可被直接选择。
          </div>
        </Modal>
      )}

      {confirm.element}
    </div>
  );
}
