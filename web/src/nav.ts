import {
  Activity,
  CalendarClock,
  Clapperboard,
  FolderTree,
  LayoutDashboard,
  Library,
  Rss,
  Settings2,
  type LucideIcon,
} from 'lucide-react';

export type Tab =
  'overview' | 'metadata' | 'media' | 'libraries' | 'tasks' | 'feeds' | 'schedules' | 'settings';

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
