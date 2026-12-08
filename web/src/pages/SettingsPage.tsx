import { useEffect, useState } from 'react';
import { Database, KeyRound, RefreshCw, Save, Server, Sparkles, Trash2 } from 'lucide-react';
import { api, type Settings } from '../api';
import { ThemePicker } from '../components/ThemePicker';
import { Badge, Button, IconButton, PageToolbar, SectionTitle } from '../components/ui';
import type { ThemeMode } from '../theme';

interface SystemInfo {
  version: string;
  data_dir: string;
  database: string;
  auth_enabled: boolean;
  cdp_enabled: boolean;
}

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
  const [settings, setSettings] = useState<Settings | null>(null);
  const [text, setText] = useState('');
  const [dirty, setDirty] = useState(false);
  const [refresh, setRefresh] = useState(0);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    api<SystemInfo>('/api/system')
      .then(setSystem)
      .catch((err: Error) => notify(err.message));
    api<{ auth_enabled: boolean; image_token_enabled: boolean }>('/api/auth/status')
      .then(setAuth)
      .catch((err: Error) => notify(err.message));
    api<Settings>('/api/config')
      .then((res) => {
        setSettings(res);
        setText(JSON.stringify(res, null, 2));
        setDirty(false);
      })
      .catch((err: Error) => notify(err.message));
  }, [refresh, notify]);

  const save = async () => {
    let patch: Record<string, unknown>;
    try {
      patch = JSON.parse(text) as Record<string, unknown>;
    } catch {
      notify('配置不是合法 JSON');
      return;
    }
    setSaving(true);
    try {
      const res = await api<Settings>('/api/config', {
        method: 'PATCH',
        body: JSON.stringify(patch),
      });
      setSettings(res);
      setText(JSON.stringify(res, null, 2));
      setDirty(false);
      notify('热配置已保存，任务执行前自动读取新值');
    } catch (err) {
      notify((err as Error).message);
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="h-full overflow-y-auto">
      <div className="mx-auto flex max-w-5xl flex-col gap-4 pb-4">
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
                <span className="flex h-9 w-9 items-center justify-center rounded-xl bg-indigo-500/12 text-accent-ink">
                  <Sparkles size={16} />
                </span>
                <div className="min-w-0 flex-1">
                  <div className="text-[11px] text-ink-mute">版本</div>
                  <div className="font-mono text-[13px] text-ink-soft">
                    v{system?.version ?? '—'}
                  </div>
                </div>
              </div>
              <div className="flex items-center gap-3">
                <span className="flex h-9 w-9 items-center justify-center rounded-xl bg-amber-500/12 text-amber-ink">
                  <KeyRound size={16} />
                </span>
                <div className="min-w-0 flex-1">
                  <div className="text-[11px] text-ink-mute">API 鉴权</div>
                  <div className="mt-0.5">
                    <Badge dot tone={auth?.auth_enabled ? 'green' : 'rose'}>
                      {auth?.auth_enabled ? '已启用' : '已关闭'}
                    </Badge>
                    {auth?.image_token_enabled && <Badge tone="violet">图片令牌</Badge>}
                  </div>
                </div>
              </div>
              <div className="flex items-center gap-3">
                <span className="flex h-9 w-9 items-center justify-center rounded-xl bg-cyan-500/12 text-cyan-ink">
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
            <SectionTitle
              right={
                <Badge tone={settings?.sources?.length ? 'blue' : 'slate'}>
                  {settings?.sources?.length ?? 0} 个
                </Badge>
              }
            >
              来源概览
            </SectionTitle>
            <div className="flex max-h-[420px] min-h-0 flex-1 flex-col gap-2 overflow-y-auto pr-1">
              {(settings?.sources ?? []).map((source) => (
                <div
                  key={source.id}
                  className="flex items-center gap-2.5 rounded-xl border border-line/60 bg-tint px-3 py-2"
                >
                  <Badge dot tone={source.enabled ? 'green' : 'slate'}>
                    {source.enabled ? '启用' : '停用'}
                  </Badge>
                  <div className="min-w-0 flex-1">
                    <div className="flex items-center gap-1.5">
                      <span className="truncate text-[12.5px] text-ink">{source.name}</span>
                      <span className="font-mono text-[10px] text-ink-soft">{source.type}</span>
                    </div>
                    <div className="mt-0.5 truncate text-[10.5px] text-ink-mute">
                      {source.content_types?.length
                        ? source.content_types.join(' / ')
                        : '全部内容类型'}
                    </div>
                  </div>
                  <span className="shrink-0 text-[10px] text-ink-soft">
                    {source.type === 'builtin'
                      ? `${Object.keys(source.cookies ?? {}).length} Cookie`
                      : `${Object.keys(source.fields ?? {}).length} 字段`}
                  </span>
                </div>
              ))}
              {(settings?.sources ?? []).length === 0 && (
                <div className="flex flex-1 items-center justify-center py-8 text-[12px] text-ink-mute">
                  未配置来源
                </div>
              )}
            </div>
          </section>
        </div>

        <section className="panel overflow-hidden">
          <PageToolbar>
            <div>
              <h3 className="text-[13px] font-semibold text-ink">热配置</h3>
              <p className="mt-0.5 text-[11px] text-ink-mute">
                冷配置（路径、token、安全目录）由环境变量控制，需重启容器；下列内容改完立即生效。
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
          <div className="px-3 pb-3">
            <textarea
              value={text}
              onChange={(e) => {
                setText(e.target.value);
                setDirty(true);
              }}
              spellCheck={false}
              className="h-[52vh] w-full resize-none font-mono text-[11.5px] leading-5"
            />
          </div>
          <div className="border-t border-line/60 px-4 py-3 text-[11px] leading-5 text-ink-mute">
            sources 支持 file / http 两种 JSON
            来源与内置站点适配器（builtin：javbus、javdb、dmm、mgstage、theporndb）； file / http
            的字段映射使用点分路径，例如 data.actress.0.name。内置站点的 Cookie、api_token 在对应
            source 上配置，字段解析规则不在此处修改。
          </div>
        </section>

        <section className="panel p-5">
          <SectionTitle right={<Badge tone="rose">不可撤销</Badge>}>维护</SectionTitle>
          <div className="flex flex-wrap items-center gap-3">
            <span className="flex h-10 w-10 items-center justify-center rounded-xl bg-rose-500/10 text-rose-ink">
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
              onClick={async () => {
                if (!window.confirm('清理未引用的资源文件？此操作不可撤销。')) return;
                try {
                  const res = await api<{ task_id: number }>('/api/cleanup', { method: 'POST' });
                  notify(`清理任务 #${res.task_id} 已入队`);
                } catch (err) {
                  notify((err as Error).message);
                }
              }}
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
    </div>
  );
}
