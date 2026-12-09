import { useEffect, useState } from 'react';
import {
  ChevronDown,
  ChevronRight,
  Database,
  KeyRound,
  RefreshCw,
  Rss,
  Save,
  Server,
  SlidersHorizontal,
  Trash2,
} from 'lucide-react';
import { api, type Settings, type Source } from '../api';
import { CNKeywords } from '../components/CNKeywords';
import { PathTemplates } from '../components/PathTemplates';
import { ThemePicker } from '../components/ThemePicker';
import {
  Badge,
  Button,
  Field,
  IconButton,
  Modal,
  PageToolbar,
  SectionTitle,
  Toggle,
  Loading,
  ErrorState,
} from '../components/ui';
import { useConfirm } from '../confirm';
import type { ThemeMode } from '../theme';

interface SystemInfo {
  version: string;
  data_dir: string;
  database: string;
  auth_enabled: boolean;
  cdp_enabled: boolean;
}

// 与 internal/config.DefaultSettings 保持一致，供「恢复默认」与空值预览使用。
const builtinTemplates: Record<string, string> = {
  video: '{studio}/{number}/{number}{cd?}{ext}',
  nfo: '{studio}/{number}/{number}.nfo',
  poster: '{studio}/{number}/poster.jpg',
  fanart: '{studio}/{number}/fanart.jpg',
  thumb: '{studio}/{number}/thumb.jpg',
};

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

export default function SettingsPage({
  notify,
  themeMode,
  onThemeChange,
}: {
  notify: (text: string) => void;
  themeMode: ThemeMode;
  onThemeChange: (mode: ThemeMode) => void;
}) {
  const [system, setSystem] = useState<SystemInfo | null>(null);
  const [auth, setAuth] = useState<{ auth_enabled: boolean; image_token_enabled: boolean } | null>(
    null,
  );
  const [saved, setSaved] = useState<Settings | null>(null);
  const [draft, setDraft] = useState<Settings | null>(null);
  const [refresh, setRefresh] = useState(0);
  const [saving, setSaving] = useState(false);
  const [advanced, setAdvanced] = useState(false);
  const [advancedText, setAdvancedText] = useState('');
  const [editingSource, setEditingSource] = useState<Source | null>(null);
  const confirm = useConfirm();
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState('');
  const reload = () => {
    setLoading(true);
    setRefresh((v) => v + 1);
  };

  useEffect(() => {
    let cancelled = false;
    api<SystemInfo>('/api/system')
      .then(setSystem)
      .catch((err: Error) => notify(err.message));
    api<{ auth_enabled: boolean; image_token_enabled: boolean }>('/api/auth/status')
      .then(setAuth)
      .catch((err: Error) => notify(err.message));
    api<Settings>('/api/config')
      .then((res) => {
        if (cancelled) return;
        setSaved(res);
        setDraft(res);
        setAdvancedText(JSON.stringify(res, null, 2));
        setLoadError('');
        setLoading(false);
      })
      .catch((err: Error) => {
        if (cancelled) return;
        setLoadError(err.message);
        setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [refresh, notify]);

  const dirty = Boolean(draft && saved && JSON.stringify(draft) !== JSON.stringify(saved));

  const patch = (changes: Partial<Settings>) =>
    setDraft((prev) => (prev ? { ...prev, ...changes } : prev));
  const patchScraping = (changes: Partial<Settings['scraping']>) =>
    setDraft((prev) => (prev ? { ...prev, scraping: { ...prev.scraping, ...changes } } : prev));
  const patchWorker = (changes: Partial<Settings['worker']>) =>
    setDraft((prev) => (prev ? { ...prev, worker: { ...prev.worker, ...changes } } : prev));
  const patchSource = (next: Source) =>
    setDraft((prev) =>
      prev
        ? { ...prev, sources: prev.sources.map((item) => (item.id === next.id ? next : item)) }
        : prev,
    );

  const save = async (payload?: Settings) => {
    if (!draft) return;
    const body = payload ?? draft;
    setSaving(true);
    try {
      const res = await api<Settings>('/api/config', {
        method: 'PATCH',
        body: JSON.stringify(body),
      });
      setSaved(res);
      setDraft(res);
      setAdvancedText(JSON.stringify(res, null, 2));
      notify('热配置已保存，下一次任务执行即生效');
    } catch (err) {
      notify((err as Error).message);
    } finally {
      setSaving(false);
    }
  };

  const applyAdvanced = () => {
    try {
      const parsed = JSON.parse(advancedText) as Settings;
      setDraft(parsed);
      notify('JSON 已解析，请点「保存热配置」写入');
    } catch {
      notify('配置不是合法 JSON');
    }
  };

  if (loadError && !draft) {
    return <ErrorState text={loadError} onRetry={reload} />;
  }
  if (!draft || loading) {
    return <Loading text="正在读取热配置…" />;
  }

  return (
    <div className="h-full overflow-y-auto">
      <div className="mx-auto flex max-w-6xl flex-col gap-4 pb-4">
        <section className="panel flex flex-wrap items-center gap-4 p-5">
          <div>
            <div className="text-[13px] font-semibold text-ink">外观</div>
            <p className="mt-1 text-[11px] leading-5 text-ink-mute">
              选择浅色、暗色，或跟随操作系统自动切换；偏好保存在当前浏览器。
            </p>
          </div>
          <div className="sm:ml-auto">
            <ThemePicker mode={themeMode} onChange={onThemeChange} />
          </div>
        </section>

        <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
          <section className="panel p-5">
            <SectionTitle>运行状态</SectionTitle>
            <div className="flex flex-col gap-3">
              <div className="flex items-center gap-3">
                <span className="entity-icon">
                  <Database size={16} />
                </span>
                <div className="min-w-0 flex-1">
                  <div className="text-[11px] text-ink-mute">版本</div>
                  <div className="font-mono text-[13px] text-ink-soft">
                    v{system?.version ?? '—'}
                  </div>
                </div>
              </div>
              <div className="flex items-center gap-3">
                <span className="entity-icon">
                  <KeyRound size={16} />
                </span>
                <div className="min-w-0 flex-1">
                  <div className="text-[11px] text-ink-mute">API 鉴权</div>
                  <div className="mt-0.5">
                    <Badge dot tone={auth?.auth_enabled ? 'green' : 'rose'}>
                      {auth?.auth_enabled ? '已启用' : '已关闭'}
                    </Badge>
                    {auth?.image_token_enabled && <Badge>图片令牌</Badge>}
                  </div>
                </div>
              </div>
              <div className="flex items-center gap-3">
                <span className="entity-icon">
                  <Server size={16} />
                </span>
                <div className="min-w-0 flex-1">
                  <div className="text-[11px] text-ink-mute">外部浏览器渲染（FENGYUE_CDP_URL）</div>
                  <div className="mt-0.5">
                    <Badge dot tone={system?.cdp_enabled ? 'green' : 'slate'}>
                      {system?.cdp_enabled ? '已配置' : '未配置'}
                    </Badge>
                  </div>
                </div>
              </div>
              <div className="mt-1 flex flex-col gap-2 rounded-xl border border-line/60 bg-canvas/30 p-3">
                <div>
                  <div className="text-[10px] tracking-wide text-ink-mute uppercase">数据目录</div>
                  <div
                    className="mt-0.5 truncate font-mono text-[11px] text-ink-soft"
                    title={system?.data_dir}
                  >
                    {system?.data_dir ?? '—'}
                  </div>
                </div>
                <div>
                  <div className="text-[10px] tracking-wide text-ink-mute uppercase">数据库</div>
                  <div
                    className="mt-0.5 truncate font-mono text-[11px] text-ink-soft"
                    title={system?.database}
                  >
                    {system?.database ?? '—'}
                  </div>
                </div>
              </div>
            </div>
          </section>

          <section className="panel flex flex-col p-5">
            <SectionTitle right={<Badge tone="blue">{draft.sources.length} 个</Badge>}>
              来源与凭据
            </SectionTitle>
            <p className="mb-2 text-[11px] leading-5 text-ink-mute">
              内置站点（builtin）只需开关与 Cookie；file / http 来源用字段映射把 JSON
              路径映射到元数据字段，路径支持点分与数组下标，如 data.actress.0.name。
            </p>
            <div className="flex max-h-[380px] min-h-0 flex-1 flex-col gap-1.5 overflow-y-auto pr-1">
              {draft.sources.map((source) => (
                <div
                  key={source.id}
                  className="flex items-center gap-2 rounded-xl border border-line/60 bg-tint px-2.5 py-1.5"
                >
                  <input
                    type="checkbox"
                    checked={source.enabled}
                    onChange={(event) => patchSource({ ...source, enabled: event.target.checked })}
                    aria-label={`启用 ${source.name}`}
                  />
                  <div className="min-w-0 flex-1">
                    <div className="flex items-baseline gap-1.5">
                      <span
                        className={`truncate text-[12px] ${source.enabled ? 'text-ink' : 'text-ink-mute'}`}
                      >
                        {source.name}
                      </span>
                      <span className="font-mono text-[10px] text-ink-mute">{source.type}</span>
                    </div>
                    <div className="truncate text-[10px] text-ink-mute">
                      {source.content_types?.length
                        ? source.content_types.join(' / ')
                        : '全部内容类型'}
                      {source.type === 'builtin'
                        ? ` · ${Object.keys(source.cookies ?? {}).length} Cookie`
                        : ` · ${Object.keys(source.fields ?? {}).length} 字段`}
                    </div>
                  </div>
                  <IconButton title="编辑来源" onClick={() => setEditingSource(source)}>
                    <SlidersHorizontal size={13} />
                  </IconButton>
                </div>
              ))}
              {draft.sources.length === 0 && (
                <div className="flex flex-1 items-center justify-center py-8 text-[12px] text-ink-mute">
                  未配置来源
                </div>
              )}
            </div>
          </section>
        </div>

        <CNKeywords notify={notify} />

        <section className="panel p-5">
          <SectionTitle>刮削与队列</SectionTitle>
          <div className="grid grid-cols-1 gap-2 sm:grid-cols-2 lg:grid-cols-3">
            <Toggle
              checked={draft.scraping.download_poster}
              onChange={(next) => patchScraping({ download_poster: next })}
              label="下载海报与缩略图"
              hint="关闭后片库网格会退化为按需回源"
            />
            <Toggle
              checked={draft.scraping.download_fanart}
              onChange={(next) => patchScraping({ download_fanart: next })}
              label="下载剧照"
              hint="每部影片可能有多张"
            />
            <Toggle
              checked={draft.scraping.use_cache}
              onChange={(next) => patchScraping({ use_cache: next })}
              label="复用上次抓取结果"
              hint="关闭则每次都重新请求全部来源"
            />
            <Toggle
              checked={draft.scraping.auto_organize}
              onChange={(next) => patchScraping({ auto_organize: next })}
              label="刮削后自动整理"
              hint="仍需媒体库开启自动整理"
            />
            <Field label="并发来源数" hint="同时请求几个站点">
              <input
                type="number"
                min={1}
                max={16}
                value={draft.scraping.concurrency}
                onChange={(event) =>
                  patchScraping({ concurrency: Number(event.target.value) || 1 })
                }
                className="w-full"
              />
            </Field>
            <Field label="单来源超时" hint="秒">
              <input
                type="number"
                min={1}
                max={120}
                value={draft.scraping.timeout_sec}
                onChange={(event) =>
                  patchScraping({ timeout_sec: Number(event.target.value) || 1 })
                }
                className="w-full"
              />
            </Field>
            <Field label="请求 UA" hint="留空自动跟随 CDP 浏览器真实 UA；填写则固定使用">
              <input
                type="text"
                value={draft.scraping.user_agent ?? ''}
                onChange={(event) => patchScraping({ user_agent: event.target.value })}
                placeholder="留空 = 自动跟随 CDP"
                spellCheck={false}
                className="w-full font-mono text-[11px]"
              />
            </Field>
            <Field label="worker 数" hint="同时执行几个任务">
              <input
                type="number"
                min={1}
                max={8}
                value={draft.worker.concurrency}
                onChange={(event) => patchWorker({ concurrency: Number(event.target.value) || 1 })}
                className="w-full"
              />
            </Field>
            <Field label="空闲轮询间隔" hint="毫秒，越小响应越快、CPU 越高">
              <input
                type="number"
                min={50}
                max={5000}
                step={50}
                value={draft.worker.poll_ms}
                onChange={(event) => patchWorker({ poll_ms: Number(event.target.value) || 50 })}
                className="w-full"
              />
            </Field>
            <Field label="收藏标签名" hint="改名前已收藏的条目不会自动迁移">
              <input
                value={draft.feature_tags.favorite}
                onChange={(event) =>
                  patch({ feature_tags: { favorite: event.target.value.trim() || 'favorite' } })
                }
                className="w-full"
              />
            </Field>
          </div>
          <div className="mt-3 grid grid-cols-1 gap-3 sm:grid-cols-2">
            <Field label="视频扩展名" hint="逗号分隔，扫描只认这些后缀">
              <input
                value={listToText(draft.media_extensions)}
                onChange={(event) => patch({ media_extensions: textToList(event.target.value) })}
                className="w-full font-mono text-[11.5px]"
              />
            </Field>
            <Field label="字幕扩展名" hint="逗号分隔，用于判断是否中字">
              <input
                value={listToText(draft.subtitle_extensions)}
                onChange={(event) => patch({ subtitle_extensions: textToList(event.target.value) })}
                className="w-full font-mono text-[11.5px]"
              />
            </Field>
          </div>
        </section>

        <section className="panel p-5">
          <PageToolbar>
            <div>
              <h3 className="text-[13px] font-semibold text-ink">默认路径模板</h3>
              <p className="mt-0.5 text-[11px] text-ink-mute">
                媒体库留空模板时使用这里的值；改完全局对新整理立即生效，已落盘的文件不会自动改名。
              </p>
            </div>
            <div className="ml-auto flex items-center gap-1.5">
              {dirty && (
                <Badge tone="amber" dot>
                  未保存
                </Badge>
              )}
              <IconButton title="重新加载" onClick={() => setRefresh((v) => v + 1)}>
                <RefreshCw size={14} />
              </IconButton>
              <Button variant="primary" disabled={!dirty || saving} onClick={() => void save()}>
                <Save size={13} /> 保存热配置
              </Button>
            </div>
          </PageToolbar>
          <div className="mt-3">
            <PathTemplates
              value={draft.default_templates}
              defaults={builtinTemplates}
              onChange={(templates) => patch({ default_templates: templates })}
            />
          </div>
        </section>

        <section className="panel overflow-hidden">
          <button
            className="flex w-full items-center gap-2 px-5 py-3 text-left transition-colors hover:bg-tint"
            onClick={() => setAdvanced((value) => !value)}
          >
            {advanced ? <ChevronDown size={14} /> : <ChevronRight size={14} />}
            <span className="text-[13px] font-semibold text-ink">高级：完整热配置 JSON</span>
            <span className="ml-2 text-[11px] text-ink-mute">
              字段优先级、内容路由与未在表单中暴露的键仍可在此编辑
            </span>
          </button>
          {advanced && (
            <div className="border-t border-line/60 px-4 pb-4">
              <textarea
                aria-label="完整热配置 JSON"
                value={advancedText}
                onChange={(event) => setAdvancedText(event.target.value)}
                spellCheck={false}
                className="mt-3 h-[42vh] w-full resize-none font-mono text-[11.5px] leading-5"
              />
              <div className="mt-2 flex items-center gap-2">
                <Button onClick={applyAdvanced}>解析到表单</Button>
                <span className="text-[11px] text-ink-mute">
                  只解析不写库；确认无误后再点右上角保存。
                </span>
              </div>
            </div>
          )}
        </section>

        <section className="panel p-5">
          <SectionTitle right={<Badge tone="rose">不可撤销</Badge>}>维护</SectionTitle>
          <div className="flex flex-wrap items-center gap-3">
            <span className="entity-icon">
              <Trash2 size={17} />
            </span>
            <div className="min-w-0 flex-1">
              <div className="text-[13px] text-ink">回收未引用资源</div>
              <div className="text-[11px] leading-5 text-ink-mute">
                按引用关系判定并删除不再被任何条目使用的图片与剧照，不是 LRU 清理。
              </div>
            </div>
            <Button
              variant="danger"
              onClick={() =>
                confirm.ask({
                  title: '回收未引用的图片资源？',
                  description:
                    '将扫描 resources 表，删除没有任何条目引用的海报、缩略图与剧照文件。删除后需要重新刮削或按需回源才能恢复。',
                  confirmLabel: '开始清理',
                  action: async () => {
                    try {
                      const res = await api<{ task_id: number }>('/api/cleanup', {
                        method: 'POST',
                      });
                      notify(`清理任务 #${res.task_id} 已入队`);
                    } catch (err) {
                      notify((err as Error).message);
                    }
                  },
                })
              }
            >
              <Trash2 size={13} /> 清理资源
            </Button>
          </div>
          <div className="mt-4 flex items-center gap-2 border-t border-line/60 pt-3 text-[11px] text-ink-mute">
            <Database size={13} />
            SQLite 是唯一数据源；NFO 与图片是派生副产物，禁止从 NFO 反推元数据。
          </div>
        </section>
      </div>

      {editingSource && (
        <SourceEditor
          source={editingSource}
          onClose={() => setEditingSource(null)}
          onSave={(next) => {
            patchSource(next);
            setEditingSource(null);
            notify('来源已修改，保存热配置后生效');
          }}
        />
      )}
      {confirm.element}
    </div>
  );
}

function SourceEditor({
  source,
  onClose,
  onSave,
}: {
  source: Source;
  onClose: () => void;
  onSave: (next: Source) => void;
}) {
  const [draft, setDraft] = useState<Source>({ ...source });
  const [cookies, setCookies] = useState(mapToLines(source.cookies));
  const [headers, setHeaders] = useState(mapToLines(source.headers));
  const [fields, setFields] = useState(mapToLines(source.fields));
  const [contentTypes, setContentTypes] = useState(listToText(source.content_types));

  const isBuiltin = draft.type === 'builtin';

  return (
    <Modal
      title={`编辑来源 · ${source.name}`}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>取消</Button>
          <Button
            variant="primary"
            onClick={() =>
              onSave({
                ...draft,
                content_types: textToList(contentTypes),
                cookies: linesToMap(cookies),
                headers: linesToMap(headers),
                fields: linesToMap(fields),
              })
            }
          >
            确定
          </Button>
        </>
      }
    >
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <Field label="名称">
          <input
            value={draft.name}
            onChange={(event) => setDraft({ ...draft, name: event.target.value })}
            className="w-full"
          />
        </Field>
        <Field
          label="内容类型"
          hint="留空按站点默认；可写 censored/uncensored 或产地 jp/cn/western，逗号分隔"
        >
          <input
            value={contentTypes}
            onChange={(event) => setContentTypes(event.target.value)}
            className="w-full font-mono text-[11.5px]"
            placeholder="censored, uncensored / western"
          />
        </Field>
        <div className="sm:col-span-2">
          <Field label="Cookie" hint="每行 key=value，用于需要登录或年龄确认的站点">
            <textarea
              value={cookies}
              onChange={(event) => setCookies(event.target.value)}
              rows={3}
              spellCheck={false}
              className="w-full resize-none font-mono text-[11.5px]"
              placeholder="age_check=1"
            />
          </Field>
        </div>
        <div className="sm:col-span-2">
          <Field label="请求头" hint="每行 key=value">
            <textarea
              value={headers}
              onChange={(event) => setHeaders(event.target.value)}
              rows={2}
              spellCheck={false}
              className="w-full resize-none font-mono text-[11.5px]"
              placeholder="Referer=https://example.com"
            />
          </Field>
        </div>
        {isBuiltin ? (
          <>
            <Field label="API Token" hint="少数站点需要">
              <input
                value={draft.api_token ?? ''}
                onChange={(event) => setDraft({ ...draft, api_token: event.target.value })}
                className="w-full font-mono text-[11.5px]"
              />
            </Field>
            <Field label="自定义域名" hint="留空使用内置地址">
              <input
                value={draft.base_url ?? ''}
                onChange={(event) => setDraft({ ...draft, base_url: event.target.value })}
                className="w-full font-mono text-[11.5px]"
                placeholder="https://javdb.com"
              />
            </Field>
          </>
        ) : (
          <>
            <div className="sm:col-span-2">
              <Field label="字段映射" hint="每行 字段名=JSON 路径；路径支持点分与数组下标">
                <textarea
                  value={fields}
                  onChange={(event) => setFields(event.target.value)}
                  rows={6}
                  spellCheck={false}
                  className="w-full resize-none font-mono text-[11.5px]"
                  placeholder={'title=data.title\nposter_url=data.cover.url'}
                />
              </Field>
            </div>
            {draft.type === 'http' && (
              <div className="sm:col-span-2">
                <Field label="URL 模板" hint="可用变量 Number / ContentType / TimeoutSec">
                  <input
                    value={draft.url_template ?? ''}
                    onChange={(event) => setDraft({ ...draft, url_template: event.target.value })}
                    className="w-full font-mono text-[11.5px]"
                    placeholder="https://api.example.com/v1/{{.Number}}"
                  />
                </Field>
              </div>
            )}
            {draft.type === 'file' && (
              <div className="sm:col-span-2">
                <Field label="数据目录" hint="相对数据目录或绝对路径">
                  <input
                    value={draft.directory ?? ''}
                    onChange={(event) => setDraft({ ...draft, directory: event.target.value })}
                    className="w-full font-mono text-[11.5px]"
                    placeholder="sources"
                  />
                </Field>
              </div>
            )}
          </>
        )}
      </div>
      <div className="mt-3 flex items-center gap-1.5 text-[11px] text-ink-mute">
        <Rss size={12} /> 该来源当前{source.enabled ? '已启用' : '已停用'}，开关在列表行首修改。
      </div>
    </Modal>
  );
}
