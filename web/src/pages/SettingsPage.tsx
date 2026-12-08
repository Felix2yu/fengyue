import { useEffect, useState } from 'react';
import { Database, KeyRound, Save, Trash2 } from 'lucide-react';
import { api, type Settings } from '../api';
import { Badge, Button, SectionTitle } from '../components/ui';

interface SystemInfo {
  version: string;
  data_dir: string;
  database: string;
  auth_enabled: boolean;
  cdp_enabled: boolean;
}

export default function SettingsPage({ notify }: { notify: (text: string) => void }) {
  const [system, setSystem] = useState<SystemInfo | null>(null);
  const [auth, setAuth] = useState<{ auth_enabled: boolean; image_token_enabled: boolean } | null>(
    null,
  );
  const [settings, setSettings] = useState<Settings | null>(null);
  const [text, setText] = useState('');
  const [dirty, setDirty] = useState(false);
  const [refresh, setRefresh] = useState(0);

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
    }
  };

  return (
    <div className="h-full overflow-y-auto">
      <div className="mx-auto flex max-w-4xl flex-col gap-3 py-3">
        <div className="panel p-3">
          <SectionTitle>运行状态</SectionTitle>
          <div className="grid grid-cols-2 gap-x-4 gap-y-1.5 text-xs">
            <div className="flex items-center gap-1.5">
              <Database size={13} className="text-blue-400" />
              <span className="muted">版本</span>
              <span>{system?.version ?? '-'}</span>
            </div>
            <div className="flex items-center gap-1.5">
              <KeyRound size={13} className="text-amber-400" />
              <span className="muted">API 鉴权</span>
              <Badge tone={auth?.auth_enabled ? 'green' : 'rose'}>
                {auth?.auth_enabled ? '已启用' : '已关闭'}
              </Badge>
            </div>
            <div className="col-span-2 truncate font-mono text-[11px] text-slate-400">
              数据目录：{system?.data_dir ?? '-'}
            </div>
            <div className="col-span-2 truncate font-mono text-[11px] text-slate-400">
              数据库：{system?.database ?? '-'}
            </div>
            <div className="col-span-2 flex items-center gap-1.5 text-[11px] text-slate-400">
              外部浏览器渲染
              <Badge tone={system?.cdp_enabled ? 'green' : 'slate'}>
                {system?.cdp_enabled ? '已配置' : '未配置'}
              </Badge>
              <span>由 FENGYUE_CDP_URL 控制</span>
            </div>
          </div>
        </div>

        <div className="panel p-3">
          <SectionTitle
            right={
              <div className="flex gap-1">
                <Button onClick={() => setRefresh((v) => v + 1)}>重新加载</Button>
                <Button variant="primary" disabled={!dirty} onClick={() => void save()}>
                  <Save size={13} /> 保存热配置
                </Button>
              </div>
            }
          >
            热配置
          </SectionTitle>
          <p className="mb-2 text-[11px] text-slate-500">
            冷配置（路径、token、安全目录）由环境变量控制，需重启容器；下列内容改完立即生效。
            sources 支持 file / http 两种 JSON 来源与内置站点适配器（builtin：javbus、javdb、dmm、
            mgstage、theporndb）；file / http 的字段映射使用点分路径，例如 data.actress.0.name。
            内置站点的 Cookie、api_token 在对应 source 上配置，字段解析规则不在此处修改。
          </p>
          <textarea
            value={text}
            onChange={(e) => {
              setText(e.target.value);
              setDirty(true);
            }}
            spellCheck={false}
            className="h-[52vh] w-full resize-none font-mono text-[11px] leading-5"
          />
        </div>

        <div className="panel p-3">
          <SectionTitle>来源概览</SectionTitle>
          <div className="flex flex-wrap gap-2">
            {(settings?.sources ?? []).map((source) => (
              <div
                key={source.id}
                className="flex items-center gap-2 rounded border border-slate-800 bg-slate-900/50 px-2 py-1.5 text-xs"
              >
                <Badge tone={source.enabled ? 'green' : 'slate'}>
                  {source.enabled ? '启用' : '停用'}
                </Badge>
                <span className="text-slate-200">{source.name}</span>
                <span className="font-mono text-[10px] text-slate-500">{source.type}</span>
                {source.type === 'builtin' ? (
                  <span className="text-[10px] text-slate-500">
                    {Object.keys(source.cookies ?? {}).length} Cookie
                    {source.api_token ? ' · 已配置 token' : ''}
                  </span>
                ) : (
                  <span className="text-[10px] text-slate-500">
                    {Object.keys(source.fields ?? {}).length} 字段
                  </span>
                )}
              </div>
            ))}
            {(settings?.sources ?? []).length === 0 && (
              <span className="text-xs text-slate-600">未配置来源</span>
            )}
          </div>
        </div>

        <div className="panel p-3">
          <SectionTitle>维护</SectionTitle>
          <div className="flex items-center gap-2">
            <span className="text-xs text-slate-400">
              回收不再被引用的图片与剧照资源（按引用判定，不是 LRU）。
            </span>
            <Button
              className="ml-auto"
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
        </div>
      </div>
    </div>
  );
}
