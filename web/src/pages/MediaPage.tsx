import { useEffect, useState } from 'react';
import { FileVideo, RefreshCw, Scissors, Trash2 } from 'lucide-react';
import { api, query, shortTime, sizeText, type MediaFile, type Page } from '../api';
import { Badge, Button, Empty, IconButton, PageToolbar, SearchField } from '../components/ui';
import { useUrlParams } from '../urlState';

export default function MediaPage({ notify }: { notify: (text: string) => void }) {
  const [params, setParams] = useUrlParams();
  const search = params.get('q') ?? '';
  const definition = params.get('definition') ?? '';
  const offset = Math.max(0, Number(params.get('offset')) || 0);
  const setSearch = (value: string) => setParams({ q: value, offset: undefined });
  const setDefinition = (value: string) => setParams({ definition: value, offset: undefined });
  const setOffset = (value: number) => setParams({ offset: value || undefined });
  const [data, setData] = useState<MediaFile[]>([]);
  const [total, setTotal] = useState(0);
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

  const allSelected = data.length > 0 && data.every((file) => selected.has(file.id));
  const page = Math.floor(offset / limit) + 1;
  const pages = Math.max(1, Math.ceil(total / limit));

  return (
    <div className="flex h-full min-h-0 flex-col gap-4">
      <PageToolbar>
        <SearchField
          value={search}
          onChange={(value) => {
            setSearch(value);
            setOffset(0);
          }}
          placeholder="搜索文件路径"
          className="min-w-[200px] flex-1 md:max-w-sm"
        />
        <select
          value={definition}
          onChange={(e) => {
            setDefinition(e.target.value);
            setOffset(0);
          }}
          className="w-full sm:w-32"
        >
          <option value="">全部分辨率</option>
          <option value="2160p">4K</option>
          <option value="1080p">1080p</option>
          <option value="720p">720p</option>
          <option value="480p">480p</option>
        </select>
        <span className="text-[12px] text-ink-mute">
          共 <span className="text-ink-soft">{total}</span> 个文件
        </span>
        <div className="ml-auto flex items-center gap-1.5">
          {selected.size > 0 && (
            <Badge tone="blue" dot>
              已选 {selected.size}
            </Badge>
          )}
          <Button
            variant="danger"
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
          <IconButton title="刷新" onClick={() => setRefresh((v) => v + 1)}>
            <RefreshCw size={14} />
          </IconButton>
        </div>
      </PageToolbar>

      <div className="panel min-h-0 max-h-full overflow-auto">
        {data.length === 0 ? (
          <Empty text="没有匹配的文件" icon={<FileVideo size={20} />} />
        ) : (
          <table className="table-base">
            <thead>
              <tr>
                <th className="w-10">
                  <input
                    type="checkbox"
                    checked={allSelected}
                    onChange={() => {
                      if (allSelected) setSelected(new Set());
                      else setSelected(new Set(data.map((file) => file.id)));
                    }}
                    aria-label="全选"
                  />
                </th>
                <th>文件路径</th>
                <th>清晰度</th>
                <th>性质</th>
                <th>大小</th>
                <th>更新</th>
                <th className="w-12" />
              </tr>
            </thead>
            <tbody>
              {data.map((file) => (
                <tr key={file.id} className={selected.has(file.id) ? 'bg-indigo-500/[0.06]' : ''}>
                  <td>
                    <input
                      type="checkbox"
                      checked={selected.has(file.id)}
                      onChange={() => toggle(file.id)}
                      aria-label={`选择 ${file.path}`}
                    />
                  </td>
                  <td
                    className="max-w-2xl truncate font-mono text-[11.5px] text-ink-soft"
                    title={file.path}
                  >
                    {file.path}
                  </td>
                  <td>
                    <Badge tone={file.definition === '2160p' ? 'violet' : 'slate'}>
                      {file.definition || '-'}
                    </Badge>
                  </td>
                  <td>
                    <div className="flex flex-wrap gap-1">
                      {file.uncensored && <Badge tone="rose">无码</Badge>}
                      {file.censored && <Badge tone="blue">有码</Badge>}
                      {file.has_subtitle && <Badge tone="green">中字</Badge>}
                      {file.mosaic && <Badge tone="amber">{file.mosaic}</Badge>}
                      {!file.uncensored && !file.censored && !file.has_subtitle && !file.mosaic && (
                        <span className="text-[11px] text-ink-mute">—</span>
                      )}
                    </div>
                  </td>
                  <td className="text-[12px] text-ink-mute tabular-nums">{sizeText(file.size)}</td>
                  <td className="text-[12px] text-ink-mute">{shortTime(file.updated_at)}</td>
                  <td>
                    <IconButton
                      title="整理落盘"
                      onClick={() =>
                        void act('/api/organize', { media_file_id: file.id }, '整理任务已入队')
                      }
                    >
                      <Scissors size={13} />
                    </IconButton>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>

      <div className="flex shrink-0 items-center gap-3 text-[12px] text-ink-mute">
        <span>
          第 {page} / {pages} 页 · 每页 {limit} 条
        </span>
        <div className="ml-auto flex gap-1.5">
          <Button
            size="sm"
            disabled={offset === 0}
            onClick={() => setOffset(Math.max(0, offset - limit))}
          >
            上一页
          </Button>
          <Button
            size="sm"
            disabled={offset + limit >= total}
            onClick={() => setOffset(offset + limit)}
          >
            下一页
          </Button>
        </div>
      </div>
    </div>
  );
}
