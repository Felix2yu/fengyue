import { useEffect, useState } from 'react';
import { RefreshCw, Scissors, Search, Trash2 } from 'lucide-react';
import { api, query, shortTime, sizeText, type MediaFile, type Page } from '../api';
import { Badge, Button, Empty } from '../components/ui';

export default function MediaPage({ notify }: { notify: (text: string) => void }) {
  const [data, setData] = useState<MediaFile[]>([]);
  const [total, setTotal] = useState(0);
  const [search, setSearch] = useState('');
  const [definition, setDefinition] = useState('');
  const [offset, setOffset] = useState(0);
  const [refresh, setRefresh] = useState(0);
  const [selected, setSelected] = useState<Set<number>>(new Set());
  const limit = 50;

  useEffect(() => {
    const timer = setTimeout(() => {
      api<Page<MediaFile>>(
        `/api/media${query({ search, definition, offset, limit, sort_by: 'updated_at' })}`,
      )
        .then((res) => {
          setData(res.items);
          setTotal(res.total);
        })
        .catch((err: Error) => notify(err.message));
    }, 160);
    return () => clearTimeout(timer);
  }, [search, definition, offset, refresh, notify]);

  const act = async (path: string, body: unknown, message: string) => {
    try {
      await api(path, { method: 'POST', body: JSON.stringify(body) });
      notify(message);
      setSelected(new Set());
      setRefresh((v) => v + 1);
    } catch (err) {
      notify((err as Error).message);
    }
  };

  const toggle = (id: number) => {
    const next = new Set(selected);
    if (next.has(id)) next.delete(id);
    else next.add(id);
    setSelected(next);
  };

  return (
    <div className="flex h-full min-h-0 flex-col gap-2">
      <div className="panel flex items-center gap-2 px-2 py-2">
        <div className="relative">
          <Search size={13} className="absolute top-2 left-2 text-slate-500" />
          <input
            value={search}
            onChange={(e) => {
              setSearch(e.target.value);
              setOffset(0);
            }}
            placeholder="搜索路径"
            className="w-64 pl-7"
          />
        </div>
        <select
          value={definition}
          onChange={(e) => {
            setDefinition(e.target.value);
            setOffset(0);
          }}
          className="w-28"
        >
          <option value="">全部分辨率</option>
          <option value="2160p">4K</option>
          <option value="1080p">1080p</option>
          <option value="720p">720p</option>
          <option value="480p">480p</option>
        </select>
        <span className="text-[11px] text-slate-500">共 {total} 个文件</span>
        <div className="ml-auto flex gap-1">
          <Button
            disabled={selected.size === 0}
            onClick={() =>
              act(
                '/api/media/batch/delete',
                { ids: [...selected] },
                `已删除 ${selected.size} 条索引（不删磁盘文件）`,
              )
            }
          >
            <Trash2 size={13} /> 删除索引
          </Button>
          <Button onClick={() => setRefresh((v) => v + 1)}>
            <RefreshCw size={13} /> 刷新
          </Button>
        </div>
      </div>
      <div className="panel min-h-0 flex-1 overflow-auto">
        {data.length === 0 ? (
          <Empty text="没有匹配的文件" />
        ) : (
          <table className="w-full border-collapse text-xs">
            <thead className="sticky top-0 bg-[#141b2a] text-left text-[11px] text-slate-400">
              <tr>
                <th className="w-8 px-2 py-1.5" />
                <th className="px-2 py-1.5 font-medium">路径</th>
                <th className="px-2 py-1.5 font-medium">清晰度</th>
                <th className="px-2 py-1.5 font-medium">性质</th>
                <th className="px-2 py-1.5 font-medium">大小</th>
                <th className="px-2 py-1.5 font-medium">更新</th>
                <th className="px-2 py-1.5" />
              </tr>
            </thead>
            <tbody>
              {data.map((file) => (
                <tr key={file.id} className="border-t border-slate-800/70 hover:bg-slate-800/40">
                  <td className="px-2 py-1.5">
                    <input
                      type="checkbox"
                      checked={selected.has(file.id)}
                      onChange={() => toggle(file.id)}
                      className="accent-blue-600"
                    />
                  </td>
                  <td
                    className="max-w-2xl truncate px-2 py-1.5 font-mono text-[11px] text-slate-300"
                    title={file.path}
                  >
                    {file.path}
                  </td>
                  <td className="px-2 py-1.5">
                    <Badge>{file.definition || '-'}</Badge>
                  </td>
                  <td className="px-2 py-1.5">
                    <div className="flex gap-1">
                      {file.uncensored && <Badge tone="rose">无码</Badge>}
                      {file.censored && <Badge tone="blue">有码</Badge>}
                      {file.has_subtitle && <Badge tone="green">中字</Badge>}
                      {file.mosaic && <Badge tone="amber">{file.mosaic}</Badge>}
                    </div>
                  </td>
                  <td className="px-2 py-1.5 text-slate-400">{sizeText(file.size)}</td>
                  <td className="px-2 py-1.5 text-slate-500">{shortTime(file.updated_at)}</td>
                  <td className="px-2 py-1.5">
                    <Button
                      variant="subtle"
                      title="整理落盘"
                      onClick={() =>
                        act('/api/organize', { media_file_id: file.id }, '整理任务已入队')
                      }
                    >
                      <Scissors size={13} />
                    </Button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>
      <div className="flex items-center gap-2 text-[11px] text-slate-500">
        <span>每页 {limit}</span>
        <div className="ml-auto flex gap-1">
          <Button disabled={offset === 0} onClick={() => setOffset(Math.max(0, offset - limit))}>
            上一页
          </Button>
          <Button disabled={offset + limit >= total} onClick={() => setOffset(offset + limit)}>
            下一页
          </Button>
        </div>
      </div>
    </div>
  );
}
