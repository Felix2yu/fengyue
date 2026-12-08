import { useEffect, useState } from 'react';
import { FolderOpen, Pencil, Plus, RefreshCw, Trash2 } from 'lucide-react';
import { api, type Library, type Settings } from '../api';
import { Badge, Button, Field, Modal, SectionTitle } from '../components/ui';

type Draft = {
  name: string;
  root_path: string;
  automation: string;
  move_mode: string;
  auto_organize: boolean;
  write_nfo: boolean;
  copy_resources: boolean;
  skip_patterns: string;
  trailer_pattern: string;
  min_file_size: number;
  templates: string;
};

function toDraft(lib: Library | null, settings: Settings | null): Draft {
  return {
    name: lib?.name ?? '',
    root_path: lib?.root_path ?? '',
    automation: lib?.automation ?? 'register',
    move_mode: lib?.move_mode ?? 'move',
    auto_organize: lib?.auto_organize ?? false,
    write_nfo: lib?.write_nfo ?? true,
    copy_resources: lib?.copy_resources ?? true,
    skip_patterns: (lib?.skip_patterns ?? []).join('\n'),
    trailer_pattern: lib?.trailer_pattern ?? '',
    min_file_size: lib?.min_file_size ?? 0,
    templates: JSON.stringify(lib?.templates ?? settings?.default_templates ?? {}, null, 2),
  };
}

export default function LibrariesPage({ notify }: { notify: (text: string) => void }) {
  const [libs, setLibs] = useState<Library[]>([]);
  const [settings, setSettings] = useState<Settings | null>(null);
  const [editing, setEditing] = useState<Library | 'new' | null>(null);
  const [draft, setDraft] = useState<Draft>(toDraft(null, null));
  const [browsing, setBrowsing] = useState(false);
  const [browsePath, setBrowsePath] = useState('');
  const [entries, setEntries] = useState<{ name: string; path: string; is_dir: boolean }[]>([]);
  const [refresh, setRefresh] = useState(0);

  useEffect(() => {
    api<{ items: Library[] }>('/api/libraries')
      .then((res) => setLibs(res.items))
      .catch((err: Error) => notify(err.message));
    api<Settings>('/api/config')
      .then(setSettings)
      .catch((err: Error) => notify(err.message));
  }, [refresh, notify]);

  const openEditor = (lib: Library | 'new') => {
    setEditing(lib);
    setDraft(toDraft(lib === 'new' ? null : lib, settings));
  };

  const save = async () => {
    let templates: Record<string, string>;
    try {
      templates = JSON.parse(draft.templates) as Record<string, string>;
    } catch {
      notify('路径模板不是合法 JSON');
      return;
    }
    const payload = {
      name: draft.name,
      root_path: draft.root_path,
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
      if (editing === 'new') {
        await api('/api/libraries', { method: 'POST', body: JSON.stringify(payload) });
      } else if (editing) {
        await api(`/api/libraries/${editing.id}`, {
          method: 'PATCH',
          body: JSON.stringify(payload),
        });
      }
      setEditing(null);
      setRefresh((v) => v + 1);
      notify('媒体库已保存');
    } catch (err) {
      notify((err as Error).message);
    }
  };

  const browse = async (path?: string) => {
    try {
      const res = await api<{
        path: string;
        entries: { name: string; path: string; is_dir: boolean }[];
      }>(`/api/files${path ? `?path=${encodeURIComponent(path)}` : ''}`);
      setBrowsePath(res.path);
      setEntries(res.entries.filter((e) => e.is_dir));
    } catch (err) {
      notify((err as Error).message);
    }
  };

  return (
    <div className="flex h-full min-h-0 flex-col gap-2">
      <div className="panel flex items-center gap-2 px-2 py-2">
        <span className="text-xs text-slate-300">已登记 {libs.length} 个媒体库</span>
        <Button className="ml-auto" variant="primary" onClick={() => openEditor('new')}>
          <Plus size={13} /> 新建媒体库
        </Button>
      </div>
      <div className="min-h-0 flex-1 overflow-y-auto">
        {libs.length === 0 ? (
          <div className="panel py-16 text-center text-slate-500">
            还没有媒体库。新建一个库并扫描，即可把视频登记进片库。
          </div>
        ) : (
          <div className="grid grid-cols-[repeat(auto-fill,minmax(340px,1fr))] gap-2">
            {libs.map((lib) => (
              <div key={lib.id} className="panel p-3">
                <div className="flex items-center gap-2">
                  <FolderOpen size={15} className="text-blue-400" />
                  <span className="text-sm font-semibold text-slate-100">{lib.name}</span>
                  <div className="ml-auto flex gap-1">
                    <Button variant="subtle" title="编辑" onClick={() => openEditor(lib)}>
                      <Pencil size={13} />
                    </Button>
                    <Button
                      variant="subtle"
                      title="删除"
                      onClick={async () => {
                        if (!window.confirm(`删除媒体库「${lib.name}」的索引？磁盘文件不受影响。`))
                          return;
                        try {
                          await api(`/api/libraries/${lib.id}`, { method: 'DELETE' });
                          setRefresh((v) => v + 1);
                          notify('媒体库已删除');
                        } catch (err) {
                          notify((err as Error).message);
                        }
                      }}
                    >
                      <Trash2 size={13} />
                    </Button>
                  </div>
                </div>
                <div
                  className="mt-2 truncate font-mono text-[11px] text-slate-400"
                  title={lib.root_path}
                >
                  {lib.root_path}
                </div>
                <div className="mt-2 flex flex-wrap gap-1">
                  <Badge tone="blue">{lib.automation}</Badge>
                  <Badge>{lib.move_mode}</Badge>
                  {lib.auto_organize && <Badge tone="green">自动整理</Badge>}
                  {lib.write_nfo && <Badge tone="violet">写 NFO</Badge>}
                  {lib.copy_resources && <Badge tone="violet">复制图片</Badge>}
                </div>
                <div className="mt-3 flex items-center gap-2">
                  <span className="text-[11px] text-slate-500">
                    {Object.keys(lib.templates ?? {}).length} 条路径模板 · 最小 {lib.min_file_size}{' '}
                    B
                  </span>
                  <Button
                    className="ml-auto"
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
            ))}
          </div>
        )}
      </div>

      {editing && (
        <Modal
          title={editing === 'new' ? '新建媒体库' : `编辑媒体库 · ${editing.name}`}
          onClose={() => setEditing(null)}
          footer={
            <>
              <Button onClick={() => setEditing(null)}>取消</Button>
              <Button variant="primary" onClick={save}>
                保存
              </Button>
            </>
          }
        >
          <div className="grid grid-cols-2 gap-3">
            <Field label="名称">
              <input
                value={draft.name}
                onChange={(e) => setDraft({ ...draft, name: e.target.value })}
                className="w-full"
              />
            </Field>
            <Field label="整理方式">
              <select
                value={draft.move_mode}
                onChange={(e) => setDraft({ ...draft, move_mode: e.target.value })}
                className="w-full"
              >
                <option value="move">move</option>
                <option value="copy">copy</option>
                <option value="hardlink">hardlink</option>
                <option value="symlink">symlink</option>
              </select>
            </Field>
            <Field label="根目录" hint="绝对路径">
              <div className="flex gap-1">
                <input
                  value={draft.root_path}
                  onChange={(e) => setDraft({ ...draft, root_path: e.target.value })}
                  className="min-w-0 flex-1"
                />
                <Button
                  onClick={() => {
                    setBrowsing(true);
                    void browse();
                  }}
                >
                  浏览
                </Button>
              </div>
            </Field>
            <Field label="自动化级别">
              <select
                value={draft.automation}
                onChange={(e) => setDraft({ ...draft, automation: e.target.value })}
                className="w-full"
              >
                <option value="none">none · 不监控</option>
                <option value="register">register · 仅登记</option>
                <option value="scrape">scrape · 登记后刮削</option>
              </select>
            </Field>
          </div>
          <div className="mt-3 flex flex-wrap gap-4">
            {(
              [
                ['auto_organize', '刮削后自动整理'],
                ['write_nfo', '写 NFO'],
                ['copy_resources', '复制海报/剧照'],
              ] as const
            ).map(([key, label]) => (
              <label key={key} className="flex items-center gap-1.5 text-xs text-slate-300">
                <input
                  type="checkbox"
                  checked={draft[key]}
                  onChange={(e) => setDraft({ ...draft, [key]: e.target.checked })}
                  className="accent-blue-600"
                />
                {label}
              </label>
            ))}
          </div>
          <div className="mt-3 grid grid-cols-2 gap-3">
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
          </div>
          <div className="mt-3 grid grid-cols-2 gap-3">
            <Field label="最小文件体积" hint="字节，0 关闭">
              <input
                type="number"
                value={draft.min_file_size}
                onChange={(e) => setDraft({ ...draft, min_file_size: Number(e.target.value) })}
                className="w-full"
              />
            </Field>
            <Field label="路径模板" hint="JSON：video/nfo/poster/fanart/thumb">
              <textarea
                rows={3}
                value={draft.templates}
                onChange={(e) => setDraft({ ...draft, templates: e.target.value })}
                className="w-full resize-none font-mono text-[11px]"
              />
            </Field>
          </div>
          <p className="mt-2 text-[11px] text-slate-500">
            占位符：{'{number} {'}
            {'{title}'} {'{actor}'} {'{studio}'} {'{year}'} {'{cd?}'} {'{sub?}'} {'{definition}'}{' '}
            {'{mosaic?}'}。整理目标必须位于库根目录内。
          </p>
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
                  setDraft({ ...draft, root_path: browsePath });
                  setBrowsing(false);
                }}
              >
                选择当前目录
              </Button>
            </>
          }
        >
          <SectionTitle>{browsePath || '安全目录根'}</SectionTitle>
          <div className="max-h-72 overflow-y-auto rounded border border-slate-800">
            {entries.map((entry) => (
              <button
                key={entry.path}
                className="block w-full border-b border-slate-800/70 px-2 py-1.5 text-left font-mono text-xs text-slate-300 hover:bg-slate-800/60"
                onClick={() => void browse(entry.path)}
              >
                {entry.name}/
              </button>
            ))}
            {entries.length === 0 && (
              <div className="px-2 py-4 text-center text-slate-600">没有子目录</div>
            )}
          </div>
        </Modal>
      )}
    </div>
  );
}
