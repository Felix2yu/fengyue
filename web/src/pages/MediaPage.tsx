import { useEffect, useState } from 'react';
import { ExternalLink, FileVideo, RefreshCw, Scissors, Trash2, Unlink } from 'lucide-react';
import { api, query, shortTime, sizeText, type Library, type MediaFile, type Page } from '../api';
import {
  Badge,
  Button,
  Empty,
  IconButton,
  PageToolbar,
  SearchField,
  Loading,
  ErrorState,
} from '../components/ui';
import { useConfirm } from '../confirm';
import { useUrlParams } from '../urlState';

const contentTypeOptions = [
  { value: '', label: '全部类型' },
  { value: 'censored', label: '有码' },
  { value: 'uncensored', label: '无码' },
];

const regionOptions = [
  { value: '', label: '全部产地' },
  { value: 'jp', label: '日本' },
  { value: 'cn', label: '国产' },
  { value: 'western', label: '欧美' },
];

export default function MediaPage({ notify }: { notify: (text: string) => void }) {
  const [params, setParams] = useUrlParams();
  const search = params.get('q') ?? '';
  const definition = params.get('definition') ?? '';
  const libraryId = params.get('library_id') ?? '';
  const contentType = params.get('type') ?? '';
  const region = params.get('region') ?? '';
  const uncensored = params.get('uncensored') ?? '';
  const offset = Math.max(0, Number(params.get('offset')) || 0);
  const setParam = (patch: Record<string, string | number | undefined>) =>
    setParams({ ...patch, offset: undefined });
  const setOffset = (value: number) => setParams({ offset: value || undefined });
  const [data, setData] = useState<MediaFile[]>([]);
  const [libraries, setLibraries] = useState<Library[]>([]);
  const [total, setTotal] = useState(0);
  const [refresh, setRefresh] = useState(0);
  const [selected, setSelected] = useState<Set<number>>(new Set());
  const confirm = useConfirm();
  const limit = 50;
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState('');

  useEffect(() => {
    api<{ items: Library[] }>('/api/libraries')
      .then((res) => setLibraries(res.items))
      .catch(() => undefined);
  }, [refresh]);

  useEffect(() => {
    let cancelled = false;
    const timer = setTimeout(() => {
      api<Page<MediaFile>>(
        `/api/media${query({
          search,
          definition,
          library_id: libraryId,
          region,
          content_type: contentType,
          uncensored: uncensored === '' ? undefined : uncensored === 'true',
          offset,
          limit,
          sort_by: 'updated_at',
        })}`,
      )
        .then((res) => {
          if (cancelled) return;
          setData(res.items);
          setTotal(res.total);
          setLoadError('');
          setLoading(false);
        })
        .catch((err: Error) => {
          if (cancelled) return;
          setLoadError(err.message);
          setLoading(false);
        });
    }, 160);
    return () => {
      cancelled = true;
      clearTimeout(timer);
    };
  }, [search, definition, libraryId, region, contentType, uncensored, offset, refresh, notify]);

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

  const openMetadata = (id: number) => {
    window.history.pushState(null, '', `/metadata?id=${id}`);
    window.dispatchEvent(new PopStateEvent('popstate'));
  };

  const removeSelected = () => {
    if (selected.size === 0) return;
    confirm.ask({
      title: `删除 ${selected.size} 条文件索引？`,
      description: '只从索引里移除登记记录，磁盘上的视频文件不会被删除；再次扫描该目录会重新登记。',
      confirmLabel: '删除索引',
      action: () =>
        act(
          '/api/media/batch/delete',
          { ids: [...selected] },
          `已删除 ${selected.size} 条索引（磁盘文件未动）`,
        ),
    });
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
          onChange={(value) => setParam({ q: value })}
          placeholder="搜索文件路径"
          className="min-w-[180px] flex-1 md:max-w-xs"
        />
        <select
          value={libraryId}
          aria-label="媒体库"
          onChange={(e) => setParam({ library_id: e.target.value })}
          className="w-full sm:w-36"
        >
          <option value="">全部媒体库</option>
          {libraries.map((library) => (
            <option key={library.id} value={library.id}>
              {library.name}
            </option>
          ))}
        </select>
        <select
          value={region}
          aria-label="产地"
          onChange={(e) => setParam({ region: e.target.value })}
          className="w-full sm:w-28"
        >
          {regionOptions.map((option) => (
            <option key={option.value} value={option.value}>
              {option.label}
            </option>
          ))}
        </select>
        <select
          value={contentType}
          aria-label="内容类型"
          onChange={(e) => setParam({ type: e.target.value })}
          className="w-full sm:w-28"
        >
          {contentTypeOptions.map((option) => (
            <option key={option.value} value={option.value}>
              {option.label}
            </option>
          ))}
        </select>
        <select
          value={uncensored}
          aria-label="马赛克状态"
          onChange={(e) => setParam({ uncensored: e.target.value })}
          className="w-full sm:w-24"
        >
          <option value="">全部马赛克</option>
          <option value="true">无码</option>
          <option value="false">有码</option>
        </select>
        <select
          value={definition}
          aria-label="清晰度"
          onChange={(e) => setParam({ definition: e.target.value })}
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
          <Button variant="danger" disabled={selected.size === 0} onClick={removeSelected}>
            <Trash2 size={13} /> 删除索引
          </Button>
          <IconButton title="刷新" onClick={() => setRefresh((v) => v + 1)}>
            <RefreshCw size={14} />
          </IconButton>
        </div>
      </PageToolbar>

      <div className="panel min-h-0 max-h-full overflow-auto">
        {loading && data.length === 0 ? (
          <Loading />
        ) : loadError ? (
          <ErrorState
            text={loadError}
            onRetry={() => {
              setLoading(true);
              setRefresh((v) => v + 1);
            }}
          />
        ) : data.length === 0 ? (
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
                <th className="w-28">番号</th>
                <th>文件路径</th>
                <th className="w-20">清晰度</th>
                <th className="w-40">性质</th>
                <th className="w-20">大小</th>
                <th className="w-28">更新</th>
                <th className="w-28" />
              </tr>
            </thead>
            <tbody>
              {data.map((file) => (
                <tr key={file.id} className={selected.has(file.id) ? 'is-selected' : ''}>
                  <td>
                    <input
                      type="checkbox"
                      checked={selected.has(file.id)}
                      onChange={() => toggle(file.id)}
                      aria-label={`选择 ${file.path}`}
                    />
                  </td>
                  <td>
                    {file.number || file.title ? (
                      <button
                        className="block max-w-[8rem] truncate text-left text-[12px] text-accent-ink transition-colors hover:underline"
                        title={file.title || '查看条目'}
                        onClick={() => file.metadata_id && openMetadata(file.metadata_id)}
                      >
                        {file.number || file.title}
                      </button>
                    ) : (
                      <span
                        className="text-[11px] text-amber-ink"
                        title="文件名里没有识别出番号或标题"
                      >
                        未识别
                      </span>
                    )}
                  </td>
                  <td
                    className="max-w-2xl truncate font-mono text-[11.5px] text-ink-soft"
                    title={file.path}
                  >
                    {file.path}
                  </td>
                  <td>
                    <Badge tone={file.definition === '2160p' ? 'blue' : 'slate'}>
                      {file.definition || '-'}
                    </Badge>
                  </td>
                  <td>
                    <div className="flex flex-wrap gap-1">
                      {file.region === 'cn' && <Badge tone="green">国产</Badge>}
                      {file.region === 'western' && <Badge tone="amber">欧美</Badge>}
                      {file.uncensored && <Badge tone="rose">无码</Badge>}
                      {file.censored && <Badge tone="blue">有码</Badge>}
                      {file.has_subtitle && <Badge tone="green">中字</Badge>}
                      {file.mosaic && <Badge tone="amber">{file.mosaic}</Badge>}
                      {!file.uncensored &&
                        !file.censored &&
                        !file.has_subtitle &&
                        !file.mosaic &&
                        file.region !== 'cn' &&
                        file.region !== 'western' && (
                          <span className="text-[11px] text-ink-mute">—</span>
                        )}
                    </div>
                  </td>
                  <td className="text-[12px] text-ink-mute tabular-nums">{sizeText(file.size)}</td>
                  <td className="text-[12px] text-ink-mute">{shortTime(file.updated_at)}</td>
                  <td>
                    <div className="flex items-center gap-1">
                      {file.metadata_id ? (
                        <IconButton
                          title="查看条目"
                          onClick={() => openMetadata(file.metadata_id as number)}
                        >
                          <ExternalLink size={13} />
                        </IconButton>
                      ) : null}
                      <IconButton
                        title={
                          file.number || file.title_key
                            ? '重新刮削此文件'
                            : '缺少番号与标题，无法刮削'
                        }
                        disabled={!file.number && !file.title_key}
                        onClick={() =>
                          void act(
                            '/api/scrape',
                            { media_file_id: file.id, number: file.number },
                            '刮削任务已入队',
                          )
                        }
                      >
                        <RefreshCw size={13} />
                      </IconButton>
                      <IconButton
                        title="整理落盘"
                        onClick={() =>
                          void act('/api/organize', { media_file_id: file.id }, '整理任务已入队')
                        }
                      >
                        <Scissors size={13} />
                      </IconButton>
                      <IconButton
                        title="解除与条目的绑定"
                        disabled={!file.metadata_id}
                        onClick={() =>
                          confirm.ask({
                            title: `解除 ${file.number || '该文件'} 的绑定？`,
                            description:
                              '文件本身保留在磁盘，只是不再挂在任何条目下；重新扫描或手动刮削可再次绑定。',
                            confirmLabel: '解除绑定',
                            action: () =>
                              act(`/api/media/${file.id}/detach`, {}, '已解除文件与条目的绑定'),
                          })
                        }
                      >
                        <Unlink size={13} />
                      </IconButton>
                    </div>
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

      {confirm.element}
    </div>
  );
}
