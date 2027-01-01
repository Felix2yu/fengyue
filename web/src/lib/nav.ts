import {
  Activity,
  Boxes,
  CircleUserRound,
  CalendarClock,
  Clapperboard,
  FolderTree,
  LayoutDashboard,
  Library,
  Network,
  Rss,
  ScrollText,
  Settings2,
  Tags,
  type LucideIcon,
} from '@lucide/svelte';

export type Tab =
  | 'overview'
  | 'categories'
  | 'tags'
  | 'actors'
  | 'metadata'
  | 'media'
  | 'libraries'
  | 'tasks'
  | 'feeds'
  | 'schedules'
  | 'logs'
  | 'network'
  | 'settings';

export interface NavItem {
  id: Tab;
  label: string;
  description: string;
  icon: LucideIcon;
}

export const navGroups: { title: string; items: NavItem[] }[] = [
  {
    title: '工作台',
    items: [
      { id: 'overview', label: '总览', description: '运行状态与最近动态', icon: LayoutDashboard },
    ],
  },
  {
    title: '内容',
    items: [
      { id: 'metadata', label: '片库', description: '番号条目与来源择优', icon: Clapperboard },
      { id: 'categories', label: '分类', description: '演员 / 标签 / 制作信息导航', icon: Boxes },
      { id: 'tags', label: '标签', description: '规范词审核、合并与别名', icon: Tags },
      { id: 'actors', label: '演员', description: '演员头像墙与资料', icon: CircleUserRound },
      { id: 'media', label: '媒体文件', description: '本地视频索引', icon: FolderTree },
      { id: 'libraries', label: '媒体库', description: '目录、模板与自动化', icon: Library },
    ],
  },
  {
    title: '自动化',
    items: [
      { id: 'tasks', label: '任务', description: '持久化队列与执行日志', icon: Activity },
      { id: 'feeds', label: '订阅', description: 'RSS / Atom 发现源', icon: Rss },
      { id: 'schedules', label: '计划', description: 'cron 定时触发器', icon: CalendarClock },
      { id: 'logs', label: '日志', description: '应用级日志流水', icon: ScrollText },
      { id: 'network', label: '网络检测', description: '来源与渲染服务连通性', icon: Network },
    ],
  },
];

export const settingsItem: NavItem = {
  id: 'settings',
  label: '设置',
  description: '冷 / 热配置与维护',
  icon: Settings2,
};

export const navItems: NavItem[] = [...navGroups.flatMap((group) => group.items), settingsItem];
