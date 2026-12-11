# 系统架构

## 总体形态

单 Go 二进制：stdlib `net/http` 服务 + 内嵌 Vue SPA（history 路由回退）+ 外部 PostgreSQL（`pgx/v5` stdlib）。无 Web 框架、无 ORM、无消息队列、无外部缓存。数据目录私有，模型调用走用户 BYOK。

**产品定位（2026-12-03 范围收缩，2026-12-04 升级为创作工作台）**：产品从「私有拆书工作台」升级为「创作工作台」，slogan「先做个垃圾出来，别想着一次成功」。拆书保留为功能模块与主线，场景拆解 + 故事板是其唯一交付物；全书报告、导出、人物/伏笔知识库、全文搜索、独立章节分析页不在本期。灵感碎片作为账号级独立模块于 2026-12-04 落地，三词小说于 2026-12-11 落地，均不参与拆书主线。

```
浏览器（Vue 3 SPA：左侧导航 / 登录页 / 拆书 / 灵感碎片 / 三词小说 / 系统配置）
   │ Cookie 会话 + CSRF；/api/v1 统一信封；关键请求体 X25519 加密
   ▼
cliff 二进制（internal/server 路由组装；版本经 /api/v1/health 暴露）
   ├── 域包：auth / book / manuscript / ai / analysis / storyboard / inspiration / trinovel
   ├── 基础设施：store（PostgreSQL+迁移）/ httpx（信封错误）/ appdir / applog / webui / config
   ├── private/（模型主密钥）
   └── DeepSeekClient → 用户 BYOK 端点（经 EndpointGuard，直连官方 API）
```

分层约定：handler 只做鉴权/归属校验/参数校验；业务在 service；SQL 集中在域仓储；跨域通用逻辑只在基础设施包。

**写路径与审计（0010）**：handler 完成登录与归属校验后，把当前账号 ID 作为显式参数传入 service 与仓储，由写 SQL 落 `created_by`/`updated_by` 与 UTC 时间。后台分析/故事板 worker 不使用请求 context 取 actor（`context.Background()` 与重启恢复都会丢失），而是从 `analysis_tasks`/`storyboard_tasks` 的 `owner_id` 恢复任务归属账号。审计字段只入库，不进入 API DTO 与前端；详见 [database.md](database.md)。

## 后端模块（internal/）

| 包 | 职责 | 契约 |
| --- | --- | --- |
| cli | 子命令 serve/backup/restore/version | [ops.md](subsystems/ops.md) |
| config | 环境变量与默认值 | [development.md](development.md) |
| appdir | 数据目录唯一决策点 | [storage.md](subsystems/storage.md) |
| applog | 文件日志 + 5MiB 轮转 | [ops.md](subsystems/ops.md) |
| store | PostgreSQL 连接、连接池、嵌入式迁移、服务单实例锁 | [storage.md](subsystems/storage.md) |
| backup | 一体化备份/恢复（pg_dump、manifest、model.key） | [ops.md](subsystems/ops.md) |
| httpx | 响应信封、业务错误 | [web-shell.md](subsystems/web-shell.md) |
| server | 路由组装、静态资源、SPA 回退 | [web-shell.md](subsystems/web-shell.md) |
| webui | 内嵌前端产物 | [web-shell.md](subsystems/web-shell.md) |
| auth | 账号、会话、CSRF、注册闸门、限流、传输加密 | [auth.md](subsystems/auth.md) |
| book | 书籍 CRUD、归属校验、级联删除 | [manuscript.md](subsystems/manuscript.md) |
| manuscript | 导入、清洗、切章、章节校正、原文阅读 | [manuscript.md](subsystems/manuscript.md) |
| ai | BYOK 设置、Key 加密、EndpointGuard、DeepSeekClient | [ai.md](subsystems/ai.md) |
| analysis | 场景化分析任务、边界校验、缓存、预算、重跑反馈、场景校正 | [scene-analysis.md](subsystems/scene-analysis.md) |
| storyboard | 泳道标注、场景分组与卡片校正、看板数据 | [storyboard.md](subsystems/storyboard.md) |
| inspiration | 灵感碎片 CRUD、标签归一、账号归属 | [inspiration.md](subsystems/inspiration.md) |
| trinovel | 三词小说出题（单次模型调用）、碎片快照、作品 CRUD | [trinovel.md](subsystems/trinovel.md) |

## 前端（web/）

- `api/http.ts`：axios 实例、`/api/v1` 基址、CSRF 自动获取/刷新、信封解包、关键请求加密；`api/types.ts` 集中后端 DTO 类型。
- `modules/{auth,library,workspace,analysis,storyboard,inspiration,trinovel,settings,ai}/`：视图 + 模块内 `*.api.ts`；复杂面板拆子组件。
- `stores/`：Pinia `auth` 与 `books`；`router/`：`/login`、`/`、`/inspirations`、`/trinovel`、`/settings`、`/books/:bookId`（工作区：阅读 / 场景分析 / 故事板三个标签页）。
- `App.vue`：登录后固定左侧导航（拆书 / 灵感碎片 / 三词小说 / 系统配置）与账号区；≤960px 折叠为汉堡抽屉；登录页不显示侧栏。`components/AppVersion.vue` 从 `/api/v1/health` 读取构建版本，登录页与各页脚统一展示。
- `theme/naive.ts`：Naive UI 主题覆盖（仅表单/对话框/表格/标签/消息），整体视觉沿用暖色纸张设计语言；保留移动端适配。
- 前端规范见 [web/AGENTS.md](../web/AGENTS.md)。

## 核心数据流

1. **导入**：上载字节 → 编码识别（UTF-8/GBK/GB18030）/ EPUB 解析 → 规范 UTF-8 工作文本；原始字节写入 `source_texts.original`，工作文本写入 `source_texts.working`（均为 BYTEA），sources 与文本在同一事务落库并记录元数据与 sha。
2. **清洗**：规则预览 → 用户确认 → 事务内重写 `source_texts.working`；**apply 删除全部 chapters 并置 split_at=NULL**（分析记录保留为未关联，界面可重新切章重跑）。
3. **切章**：规则引擎产出 chapters（UTF-8 字节偏移指向 `source_texts.working`，正文按偏移用 SQL `substr` 切片，不单独存）；人工可合并/拆分/改题/删/排序；不提供模型切章建议。
4. **场景分析（核心）**：逐章一次融合调用：规则段为强制边界（符号分隔行/小标题绝对不可跨；空行默认边界，整段过渡/弱场景可带标注并入相邻场景）；模型在规则段内用原文锚点细分场景并输出各场景拆解；服务端定位锚点、逐字校验，失败降级回落规则边界；章末「悬空」与下章首段「承上」严格互补时确定性合并为跨章场景；超 12000 字章节按规则段分批调用，批间复用悬空/承上合并；`chapter_analyses` 落库（含 raw_response），`scenes` 物化场景单元。
5. **故事板**：只读有效场景与场景校正 → **全书一次调用**标注剧情线（1–8 条泳道，超上下文按场景窗口分批并对齐泳道定义）；场景卡默认一场景一卡，人工可把连续场景合并为一张卡（分组）或拆组、命名；分组仅服务故事板，不改分析数据；分析变更后看板标记过期，手动重新生成（支持反馈）。
6. **删书**：级联删行（含 `source_texts` 原文）+ 按 cache_key 清 analysis_cache；无文件清理步骤。
7. **灵感碎片**：账号级 CRUD（正文 ≤2000 字 + ≤8 个标签）；仅 PostgreSQL，无模型调用与文件存储，不进入拆书数据流。
8. **三词小说**：账号级出题与作品 CRUD；出题同步调用一次模型（主人公 + 恰好 3 个词），随机附一条本人灵感碎片快照（可为空），碎片内容不进 prompt；作品只存 PostgreSQL，不进入拆书数据流。

## 分析任务框架（拆书模型调用入口）

- 任务持久化在 `analysis_tasks`（状态、进度、token、花费、错误），重启可恢复/重试。
- 预算：estimate 预估 → start 可设上限 → 超预算拒绝或停止；支持取消与失败重试。
- 每章留档 raw_response、attempts、elapsed_ms；网络错误重试 3 次。
- 输出预算 MAX_OUTPUT_TOKENS=16384（推理模型 reasoning_tokens 计入 max_tokens）。
- prompt 版本化：缓存键 = sha(章节/批次正文 + 接续提示位) + prompt 版本；改 prompt 必须升版本。
- **用户反馈重跑**：按章重跑可选填反馈，调用附带上一版结构化结果 + 反馈，要求输出完整修正版；反馈只对本次生效、绕缓存、留档。
- 故事板使用独立 `storyboard_tasks`（全书一次标注，超限分批），复用预算、取消、重试与 raw 留档约定。
- 三词小说出题是明确豁免：同步单次微调用（≤200 输出 token），不建任务、不设预算、不记 token 账；仍复用 DeepSeekClient + EndpointGuard 与统一错误映射。

## 存储布局（data-dir）

```
data-dir/
├── private/
│   └── model.key             # 模型 Key 加密主密钥（0600）
└── logs/app.log              # 运行日志（5MiB 轮转）
```

业务数据（含导入原文与工作文本 `source_texts`）存放在外部 PostgreSQL（DSN 来自 `CLIFF_DATABASE_URL` / `-database-url`），数据目录只保存模型主密钥与日志。备份使用 `cliff backup` 一体化归档数据库与 `model.key`，日志默认排除。

## AI 运行形态决策（2026-12-03）

**生产管线直连 DeepSeek API（现有 DeepSeekClient + EndpointGuard 路线），不引入 dsh（DeepSeek Harness）或 pi 作为运行时。**

- 成本：直连按 token 实付，固定 system prompt 前缀可吃上下文缓存，预算、预估、批处理可精确到每次调用；dsh/pi 是 Agent Harness，工具循环与多轮上下文使同任务 token 数倍且不稳定，dsh 本体不统计费用（需社区插件）。
- 效果：场景拆解依赖严格 JSON 契约 + 服务端校验（锚点定位、quote 逐字、repair ≤2）；Agent 框架的系统提示与工具循环会干扰"只输出一个 JSON 对象"的约束，批量长文抽取的确定性更差。
- 工程：cliff 是单 Go 二进制、2 核 4 线程部署；dsh 是 275 个 npm 包的开发者预览（官方声明会有破坏性变更），pi 是 Node/TS 运行时，均违背"拒绝重依赖"。
- dsh/pi 仅限**开发期工具**（写代码、prompt 评测）或将来 P1 交互式深挖/追问的执行器候选，不进入生产运行时。

## 安全架构

- 会话：服务端 `sessions` 表 + HttpOnly Cookie `CLIFF_SESSION`（SameSite=Strict，12h）；CSRF 经 `/api/v1/auth/csrf` 获取，非 GET 必带 `X-CSRF-TOKEN`。
- 密码 Argon2id；首个账号后注册关闭（`CLIFF_REGISTRATION_OPEN` 可强制开放）；登录限流 10 次/窗口。
- 归属校验：所有书籍接口先 `books.Get(ownerId, bookId)`（他人 403、不存在 404）。
- BYOK Key：AES-256-GCM 加密存 model_settings，主密钥在 `private/model.key`；接口只回显 `hasKey`，日志永不出现。
- SSRF：EndpointGuard 校验 baseUrl（禁内网/回环/非 http(s)，禁重定向）。
- 传输：默认允许内网明文；公网必须前置 TLS 反代。关键请求体（登录/注册/模型设置）默认走 X25519 + HKDF + AES-256-GCM 应用层加密，只降低被动嗅探风险，不替代 TLS。
- CSP：`default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'`；`style-src` 放开内联仅因 Naive UI CSS-in-JS，不得进一步放宽。
- 日志不输出书名、原文、Key 等用户数据。

## 部署

单二进制 + 外部 PostgreSQL + systemd（`/opt/cliff`、`cliff` 系统账号、`EnvironmentFile` 提供 `CLIFF_DATABASE_URL`、每日备份 timer）；备份/恢复为内置子命令：`cliff backup -o …` 用外部 `pg_dump -Fc` 打包数据库、`model.key` 与 manifest，`cliff restore …` 校验后 `pg_restore` 并要求服务已停止。生产机资源有限（2 核 4 线程），拒绝重依赖与常驻膨胀。
