package mcp

// AgentGuide 是 GET /api/agent-guide 的接入说明原文。
// 同一份文本同时作为 MCP 资源 fengyue://agent-guide 暴露，避免两处漂移。
const AgentGuide = `风月 API 接入说明
=====================
所有 /api/* 端点需 Authorization: Bearer <token>（浏览器登录后使用 Cookie）。
token 在容器首次启动时打印到 docker logs，也可从数据目录 token 文件读取。

只读：
  GET  /api/health                 就绪探测（免鉴权）
  GET  /api/stats                  全局计数（片库/文件/库/订阅/任务）
  GET  /api/metadata               分页浏览番号条目
  GET  /api/metadata/{id}          条目详情（含 raw、来源与 favorite 布尔）
  GET  /api/metadata/{id}/cover    封面图：WebP 缓存/本地资源/媒体目录优先，远程回退
  POST /api/metadata/{id}/cover/refresh 清除该条目的 WebP 封面缓存
  POST /api/libraries/{id}/activity 标记媒体库磁盘已活动（外部改盘后调用）
  GET  /api/media?library_id=&region=&content_type=
                                   媒体文件索引（含关联番号）
  GET  /api/libraries              媒体库列表（region 为建库时指定的片区）
  GET  /api/tasks?status=failed    查询任务状态
  GET  /api/config                 查看热配置（来源与字段优先级）
  GET  /api/categories             演员/标签/片商/发行商/系列/导演聚合计数（pending_tags 为待审核数）
  GET  /api/tags?status=&q=        标签规范词列表（含别名与挂载数）
  POST /api/tags                   {"label_zh":"巨乳","label_en":"Big Tits","aliases":["big-tits"]}
  PATCH /api/tags/{id}             改中文名/英文名/作用域/状态（active 审核通过、hidden 隐藏）
  POST /api/tags/{id}/merge        {"target_id":5} 合并标签，不可撤销
  POST /api/tags/{id}/split        {"label_zh":"新词","aliases":["x"],"metadata_ids":[1,2]}
                                   从源标签拆出新规范词，迁移指定别名与条目关联
  POST /api/tags/{id}/aliases      {"alias":"x","action":"attach|detach"}
  GET  /api/studios?q=             厂牌规范名列表（含别名与挂载数）
  POST /api/studios/merge          {"target_id":1,"source_id":2} 合并厂牌，改写条目 studio
  POST /api/studios/{id}/aliases   {"alias":"x","action":"attach|detach"}
  GET  /api/cn-keywords            国产关键词归一表（keyword + kind + synonyms）
  POST /api/cn-keywords            {"keyword":"麻豆传媒","kind":"tag","synonyms":["麻豆","MD"]}
                                   kind：tag 写标签、studio 写厂牌、actor 写演员
  PATCH/DELETE /api/cn-keywords/{id}
                                   关键词维护；重扫国产媒体库时按文件名套用
  GET  /api/actors                 演员列表（search/tag/sort_by/order）
  GET  /api/actors/{id}            演员详情与出演作品
  GET  /api/logs                   应用日志流水（level/q）；DELETE 清空
  POST /api/network/check          来源与 CDP 连通性检测

建档与刮削：
  POST /api/metadata               {"number":"ABC-123"} 仅建档，番号需可识别；
                                   {"region":"cn","title":"标题"} 国产无番号建档，按标题去重；
                                   重复返回 409（含已存在 id），新建返回 201
  POST /api/metadata/import        {"text":"ABC-123\nDEF-456","scrape":true,"region":"jp"}
                                   批量建档，逐行回执 invalid / existed
  POST /api/scrape                 {"number":"ABC-123"} 或 {"media_file_id":1} 发起刮削
  POST /api/metadata/batch/scrape  {"ids":[1,2]} 批量重新刮削
  POST /api/metadata/batch         {"ids":[1],"action":"favorite|unfavorite|delete"}
                                   批量接口 ids 单次最多 500 条
  POST /api/metadata/merge         {"target_id":1,"source_id":2,"rescrape":false}
  POST /api/metadata/{id}/adopt-source {"field":"title","site":"javdb"} 采用来源快照并锁定字段
  POST /api/actors                 {"name":"演员名"} 建档
  PATCH /api/actors/{id}           编辑演员资料
  POST /api/actors/{id}/scrape     演员刮削入队
  POST /api/actors/batch/scrape    {"ids":[1,2]} 批量刮削
  POST /api/actors/merge           {"target_id":1,"source_id":2} 合并同一人的多个艺名
  POST /api/actors/{id}/tags       {"tag":"标签","action":"attach|detach"} 走统一规范词
  POST /api/actors/{id}/aliases    {"alias":"艺名","action":"attach|detach"}

媒体库与整理：
  POST /api/libraries/{id}/scan    扫描并回收已消失文件的索引
  POST /api/organize               {"media_file_id":1} 按模板落盘
  POST /api/media/batch/delete     {"ids":[1]} 只删索引，不动磁盘
  POST /api/media/{id}/detach      解除文件与条目的绑定

任务：任务按类型入队，调度由各业务端点负责，没有通用的 POST /api/tasks。
  GET  /api/tasks/{id}/logs        单任务叙事日志
  POST /api/tasks/batch            {"task_ids":[1],"action":"cancel|delete|retry"}
                                   cancel 只对排队中生效，delete 只对已结束生效
                                   回执 affected / skipped，skipped 即被规则挡下的条数
写入类操作只经 REST；不要直接修改 SQLite。`
