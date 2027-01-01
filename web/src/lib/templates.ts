// 路径模板的语义层：变量清单、插槽定义、渲染与校验。
// 这里不放组件 —— 常量与纯函数留在组件文件里会让 Fast Refresh 失效，
// 也会让「预览用的示例值」和「真实渲染规则」散落在 JSX 里难以核对。

export interface TemplateVariable {
  name: string;
  label: string;
  sample: string;
  note: string;
}

// 与 internal/organize 的 fields 严格对应：改名必须两边同时改。
export const templateVariables: TemplateVariable[] = [
  {
    name: 'number',
    label: '番号',
    sample: 'ABC-123',
    note: '识别结果，原样保留不做清理；无番号条目用标题兜底',
  },
  { name: 'region', label: '产地', sample: 'jp', note: 'jp / cn / western' },
  { name: 'title_key', label: '标题键', sample: 'cn:麻豆传媒', note: '无番号条目的去重键' },
  { name: 'studio', label: '制作商', sample: 'Prestige', note: '缺失时输出 Unknown' },
  {
    name: 'title',
    label: '标题',
    sample: '标题示例',
    note: '刮削得到的标题，已清理文件名非法字符',
  },
  { name: 'actor', label: '首位演员', sample: '演员名', note: '只取演员列表第一个' },
  { name: 'year', label: '发行年份', sample: '2024', note: '取自发行日期的前四位' },
  {
    name: 'content_type',
    label: '内容类型',
    sample: 'censored',
    note: 'censored / uncensored / unknown',
  },
  { name: 'definition', label: '分辨率', sample: '1080p', note: '从文件名识别，识别不到为空' },
  { name: 'mosaic', label: '马赛克标签', sample: '有码', note: '有码 / 无码 / 破解 / 流出' },
  { name: 'cd', label: '分片标记', sample: 'cd1', note: '文件名含 CD1 / part1 时出现' },
  { name: 'sub', label: '中字标记', sample: '中字', note: '检测到字幕时出现' },
  { name: 'ext', label: '扩展名', sample: '.mp4', note: '原文件扩展名，含点' },
];

export const templateSlots: { key: string; label: string; desc: string }[] = [
  { key: 'video', label: '视频文件', desc: '必须含 {number} 与 {ext}，否则同名文件会互相覆盖' },
  { key: 'nfo', label: 'NFO 元数据', desc: 'Kodi / Emby 识别的 xml 文件' },
  { key: 'poster', label: '海报', desc: '竖版封面，建议固定文件名 poster.jpg' },
  { key: 'fanart', label: '剧照', desc: '横版背景图 fanart.jpg' },
  { key: 'thumb', label: '缩略图', desc: '可选，列表用的小图' },
];

/** 预览用示例值：与 internal/organize/organize_test.go 的 TestRenderMatchesTemplatePreview 对应。 */
export const sampleFields: Record<string, string> = {
  number: 'ABC-123',
  region: 'jp',
  title_key: 'jp:ABC-123',
  studio: 'Prestige',
  title: '标题示例',
  actor: '演员名',
  year: '2024',
  content_type: 'censored',
  definition: '1080p',
  mosaic: '有码',
  cd: 'cd1',
  sub: '中字',
  ext: '.mp4',
};

/** 与 Go 侧 organize.Render 同语义：[] 内变量全为空时整段省略，{x?} 为空时连同分隔符省略，其余缺值输出 Unknown。 */
export function renderTemplate(tpl: string, fields: Record<string, string>): string {
  const withGroups = tpl.replace(/\[([^[\]]*)\]/g, (_match, inner: string) => {
    const tokens = [...inner.matchAll(/\{([a-z_]+)\??\}/g)];
    if (tokens.length === 0) return inner;
    return tokens.some((token) => (fields[token[1]] ?? '') !== '') ? inner : '';
  });
  return withGroups.replace(/\{([a-z_]+)(\?)?\}/g, (_match, name: string, optional?: string) => {
    const value = fields[name] ?? '';
    if (value === '' || value === 'Unknown') return optional ? '' : 'Unknown';
    return value;
  });
}

export function templateIssues(key: string, tpl: string): string[] {
  const issues: string[] = [];
  const known = new Set(templateVariables.map((item) => item.name));
  for (const match of tpl.matchAll(/\{([a-z_]+)\??\}/g)) {
    if (!known.has(match[1])) issues.push(`未知变量 {${match[1]}}，会被原样写进路径`);
  }
  const open = (tpl.match(/\[/g) ?? []).length;
  const close = (tpl.match(/\]/g) ?? []).length;
  if (open !== close) issues.push('方括号数量不匹配，可选组不会生效');
  if (key === 'video') {
    if (!tpl.includes('{number}')) issues.push('缺少 {number}，不同番号会写进同一路径');
    if (!tpl.includes('{ext}')) issues.push('缺少 {ext}，落盘文件将没有扩展名');
  }
  if (tpl.trim() === '') issues.push('模板为空，整理时会落到根目录同名文件');
  return issues;
}
