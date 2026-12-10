import { useEffect, useState } from 'react';
import { ArrowRight, Boxes, Search } from 'lucide-react';
import { api } from '../api';
import {
  Badge,
  Button,
  Empty,
  PageToolbar,
  SectionTitle,
  Loading,
  ErrorState,
} from '../components/ui';
import type { Tab } from '../nav';

interface CategoryCount {
  id?: number;
  value: string;
  count: number;
}

type Groups = Record<string, CategoryCount[]>;

const tabs = [
  { key: 'actor', label: '演员', param: 'actor' },
  { key: 'tag', label: '标签', param: 'tag' },
  { key: 'studio', label: '制作商', param: 'studio' },
  { key: 'publisher', label: '发行商', param: 'publisher' },
  { key: 'series', label: '系列', param: 'series' },
  { key: 'director', label: '导演', param: 'director' },
];

export default function CategoriesPage({
  notify,
  onNavigate,
}: {
  notify: (text: string) => void;
  onNavigate: (tab: Tab, query?: string) => void;
}) {
  const [groups, setGroups] = useState<Groups>({});
  const [pendingTags, setPendingTags] = useState(0);
  const [active, setActive] = useState('studio');
  const [search, setSearch] = useState('');
  const [refresh, setRefresh] = useState(0);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState('');

  useEffect(() => {
    let cancelled = false;
    api<{ groups: Groups; pending_tags?: number }>('/api/categories')
      .then((res) => {
        if (cancelled) return;
        setGroups(res.groups ?? {});
        setPendingTags(res.pending_tags ?? 0);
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

  const current = tabs.find((tab) => tab.key === active) ?? tabs[0];
  const items = (groups[active] ?? []).filter((item) =>
    item.value.toLowerCase().includes(search.trim().toLowerCase()),
  );

  return (
    <div className="flex h-full min-h-0 flex-col gap-4">
      <PageToolbar>
        <span className="flex items-center gap-2 text-[12.5px] text-ink-soft">
          <Boxes size={15} className="text-accent-ink" />
          按演员、标签与制作信息浏览片库
        </span>
        <div className="ml-auto flex w-full items-center gap-2 sm:w-64">
          <Search size={13} className="shrink-0 text-ink-mute" />
          <input
            value={search}
            aria-label="筛选当前分类"
            onChange={(e) => setSearch(e.target.value)}
            placeholder="筛选当前分类…"
            className="w-full"
          />
        </div>
      </PageToolbar>

      {pendingTags > 0 && (
        <div className="flex flex-wrap items-center gap-2 rounded-xl border border-amber-500/30 bg-amber-500/10 px-3 py-2 text-[12px] text-ink-soft">
          <span>有 {pendingTags} 个自动建档的标签等待审核，审核通过后才会进入标签导航</span>
          <Button size="sm" className="ml-auto" onClick={() => onNavigate('tags')}>
            去审核
          </Button>
        </div>
      )}

      <div className="flex shrink-0 flex-wrap gap-1.5">
        {tabs.map((tab) => (
          <Button
            key={tab.key}
            size="sm"
            variant={tab.key === active ? 'primary' : undefined}
            onClick={() => {
              setActive(tab.key);
              setSearch('');
            }}
          >
            {tab.label}
            <Badge tone={tab.key === active ? 'slate' : 'slate'}>
              {(groups[tab.key] ?? []).length}
            </Badge>
          </Button>
        ))}
      </div>

      <div className="panel min-h-0 flex-1 overflow-y-auto p-4">
        {loading && items.length === 0 ? (
          <Loading />
        ) : loadError ? (
          <ErrorState
            text={loadError}
            onRetry={() => {
              setLoading(true);
              setRefresh((v) => v + 1);
            }}
          />
        ) : items.length === 0 ? (
          <Empty text="这一分类还没有条目" icon={<Boxes size={20} />} />
        ) : (
          <>
            <SectionTitle right={<Badge>{items.length} 项</Badge>}>{current.label}</SectionTitle>
            <div className="mt-3 grid grid-cols-1 gap-2 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
              {items.map((item) => (
                <button
                  key={item.value}
                  onClick={() =>
                    onNavigate(
                      'metadata',
                      current.key === 'tag' && item.id
                        ? `tag_id=${item.id}&tag=${encodeURIComponent(item.value)}`
                        : `${current.param}=${encodeURIComponent(item.value)}`,
                    )
                  }
                  className="flex items-center gap-2 rounded-xl border border-line bg-tint px-3 py-2.5 text-left transition-colors hover:border-line-strong hover:bg-tint-strong"
                >
                  <span
                    className="min-w-0 flex-1 truncate text-[12.5px] text-ink"
                    title={item.value}
                  >
                    {item.value}
                  </span>
                  <Badge tone="blue">{item.count}</Badge>
                  <ArrowRight size={12} className="shrink-0 text-ink-mute" />
                </button>
              ))}
            </div>
          </>
        )}
      </div>
    </div>
  );
}
