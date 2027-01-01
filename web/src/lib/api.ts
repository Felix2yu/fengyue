import { ApiError as TransportApiError, createHttpClient } from './http-client';

export interface Metadata {
  id: number;
  number: string;
  title_key: string;
  region: string;
  content_type: string;
  title: string;
  release_date: string;
  studio: string;
  publisher: string;
  series: string;
  director: string;
  actors: string[];
  tags: string[];
  plot: string;
  poster_url: string;
  thumb_url: string;
  fanart: string[];
  scores: Record<string, unknown>;
  raw?: Record<string, Record<string, unknown>>;
  field_sources?: Record<string, string>;
  locked_fields: string[];
  created_at: string;
  updated_at: string;
}

export interface MediaFile {
  id: number;
  path: string;
  library_id: number;
  metadata_id: number | null;
  number: string;
  title_key: string;
  region: string;
  title: string;
  size: number;
  definition: string;
  mosaic: string;
  has_subtitle: boolean;
  censored: boolean;
  uncensored: boolean;
  updated_at: string;
}

export interface Library {
  id: number;
  name: string;
  root_path: string;
  target_root: string;
  region: string;
  templates: Record<string, string>;
  move_mode: string;
  automation: string;
  auto_organize: boolean;
  write_nfo: boolean;
  copy_resources: boolean;
  skip_patterns: string[];
  trailer_pattern: string;
  min_file_size: number;
  subtitle_extensions: string[];
  file_count?: number;
  metadata_count?: number;
  warnings?: string[];
}

export interface CNKeyword {
  id: number;
  keyword: string;
  kind: string;
  synonyms: string[];
  enabled: boolean;
}

/** 标签体系的规范词：中文名必填，别名只作为解析入口。 */
export interface Tag {
  id: number;
  key: string;
  label_zh: string;
  label_en: string;
  scope: string;
  status: string;
  aliases: string[];
  count: number;
  created_at?: string;
  updated_at?: string;
}

/** 厂牌规范名与别名注册表；条目上的 studio 存的就是规范名。 */
export interface Studio {
  id: number;
  name: string;
  aliases: string[];
  count: number;
  created_at?: string;
  updated_at?: string;
}

export interface TaskItem {
  id: number;
  type: string;
  status: string;
  priority: number;
  attempts: number;
  payload?: Record<string, unknown>;
  result?: Record<string, unknown>;
  error?: string;
  created_at: string;
  updated_at?: string;
  started_at?: string;
  finished_at?: string;
}

export interface Actor {
  id: number;
  name: string;
  aliases: string[];
  poster_url: string;
  bio: string;
  birth_date: string;
  gender: string;
  work_count: number;
  user_tags: { id: number; name: string }[];
  scraped_at?: string;
  updated_at: string;
}

export interface TaskPage extends Page<TaskItem> {
  counts: Record<string, number>;
}

export interface TaskLog {
  id: number;
  level: string;
  text: string;
  at: string;
}

export interface Feed {
  id: number;
  name: string;
  url: string;
  interval_min: number;
  auto_scrape: boolean;
  content_type: string;
  enabled: boolean;
  last_fetch?: string;
}

export interface FeedItem {
  id: number;
  number: string;
  title: string;
  url: string;
  published: string;
  scraped: boolean;
}

export interface Schedule {
  id: number;
  name: string;
  cron: string;
  task_type: string;
  payload: Record<string, unknown>;
  enabled: boolean;
  next_run?: string;
  last_run?: string;
}

export interface Source {
  id: string;
  name: string;
  type: string;
  enabled: boolean;
  content_types: string[];
  url_template?: string;
  base_url?: string;
  directory?: string;
  fields: Record<string, string>;
  headers?: Record<string, string>;
  cookies?: Record<string, string>;
  api_token?: string;
  timeout_sec?: number;
}

export interface Settings {
  sources: Source[];
  content_routes: Record<string, string[]>;
  field_priority: Record<string, string[]>;
  field_blacklist: Record<string, string[]>;
  scraping: {
    download_poster: boolean;
    download_fanart: boolean;
    use_cache: boolean;
    concurrency: number;
    timeout_sec: number;
    auto_organize: boolean;
    user_agent: string;
  };
  worker: { concurrency: number; poll_ms: number };
  feature_tags: { favorite: string };
  media_extensions: string[];
  subtitle_extensions: string[];
  default_templates: Record<string, string>;
}

export interface Page<T> {
  items: T[];
  total: number;
  offset: number;
  limit: number;
}

export class ApiError extends Error {
  constructor(
    public status: number,
    message: string,
  ) {
    super(message);
  }
}

// 传输层（30s 超时、调用方 AbortSignal 合并、断网/超时归一、统一读 body）来自
// web-presets 逐字节同步的 ./http-client.ts；这里只适配风月自有的 FastAPI 风格
// 错误 envelope（{"detail": "..."}），成功响应沿用副本的 content-type 归一。
const httpClient = createHttpClient({
  resolveErrorMessage: ({ json, text, status }) => {
    const detail = (json as { detail?: unknown } | null)?.detail;
    if (typeof detail === 'string' && detail !== '') return detail;
    // 非 JSON 错误体沿用旧实现的兜底文案。
    return text || `请求失败 (${status})`;
  },
});

export async function api<T>(path: string, init?: RequestInit): Promise<T> {
  const headers = new Headers(init?.headers);
  // 与旧实现一致：仅在有请求体且未显式指定 Content-Type 时补 JSON 头。
  if (init?.body && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json');
  }
  try {
    return await httpClient.request<T>(path, { ...init, headers });
  } catch (err) {
    // 副本的统一 ApiError（status/code/message/body）转回风月页面既有的本地
    // ApiError（status + message）：App 登录门与 MetadataPage 404 分支继续用 instanceof。
    if (err instanceof TransportApiError) {
      throw new ApiError(err.status, err.message);
    }
    throw err;
  }
}

export function query(params: Record<string, string | number | boolean | undefined>): string {
  const search = new URLSearchParams();
  for (const [key, value] of Object.entries(params)) {
    if (value !== undefined && value !== '') search.set(key, String(value));
  }
  const encoded = search.toString();
  return encoded ? `?${encoded}` : '';
}

export function sizeText(size: number): string {
  if (size < 1024) return `${size} B`;
  if (size < 1024 * 1024) return `${(size / 1024).toFixed(1)} KB`;
  if (size < 1024 * 1024 * 1024) return `${(size / 1024 / 1024).toFixed(1)} MB`;
  return `${(size / 1024 / 1024 / 1024).toFixed(2)} GB`;
}

export function imageUrl(url: string): string {
  return url ? `/api/proxy?url=${encodeURIComponent(url)}` : '';
}

// 片库封面优先取本地缓存 / 媒体目录同级图片，端点内部再回退到远程代理。
export function coverUrl(id: number): string {
  return `/api/metadata/${id}/cover`;
}

// 评分以 scores.primary 为准（人工修改写的就是它），旧数据可能只有站点键。
export function scoreValue(scores: Record<string, unknown> | undefined): string {
  if (!scores) return '';
  const primary = scores.primary;
  if (primary !== undefined && primary !== null && primary !== '') return String(primary);
  const first = Object.values(scores)[0];
  return first === undefined || first === null ? '' : String(first);
}

export const automationLabels: Record<string, string> = {
  none: '不监控',
  register: '仅登记',
  scrape: '登记后刮削',
};

export function automationLabel(value: string): string {
  return automationLabels[value] ?? value;
}

export function shortTime(value?: string): string {
  if (!value) return '-';
  return value.replace('T', ' ').slice(0, 16);
}
