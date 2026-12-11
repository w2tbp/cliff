# AGENTS.md — Cliff 项目规则入口

本文件只放"应该怎么做"：规则、约定与索引。需求在 [docs/PRD.md](docs/PRD.md)（权威来源），工程契约在 [docs/subsystems/](docs/subsystems/README.md)，当前任务以用户指令与需求文档为准。三层不要混写。

## 1. 项目与现状

- 项目：Cliff · 创作工作台——面向创作者的私有 Web 工作台，slogan「先做个垃圾出来，别想着一次成功」。拆书是功能模块与主线：导入原著 → 清洗切章 → 场景化 AI 拆解 → 故事板（**拆书主线唯一交付物**）；灵感碎片（堆肥堆）、三词小说与系统配置为并列入口。2026-12-03 范围收缩：全书报告与导出、人物/伏笔知识库、全文搜索、独立章节分析页、模型切章建议砍出本期；灵感碎片（堆肥堆）已于 2026-12-04 作为独立模块落地，三词小说于 2026-12-11 作为独立模块落地，大纲生成为后续模块。
- 当前阶段：**Go 全栈重写完成**（2026-12-03 启动，决策见 PRD）。形态：单 Go 二进制 + 内嵌 Vue SPA + 外部 PostgreSQL；旧 Java 后端与旧前端已删除；原文与工作文本已入库，`backup`/`restore` 为可用的一体化备份恢复命令。
- 版本号：唯一来源为 `main.version`（`make build` 用 `git describe` 注入），经 `GET /api/v1/health` 的 `version` 字段暴露；前端统一由 `AppVersion` 读取展示，禁止硬编码。
- 产品原则：AI 辅助而非代替用户判断；所有 AI 生成内容可编辑、可追溯（保留原文证据与 raw_response）；用户数据私有、可彻底删除；成本受控（BYOK、预算、确定性聚合优先）。
- 功能路线：拆书闭环（导入 → 清洗切章 → 场景分析 → 故事板）为主线；灵感碎片（堆肥堆）、三词小说已作为独立模块落地；大纲生成是后续拓展模块，需求未确认前不做设计、不写代码。

## 2. 技术栈（不得擅自更换或新增）

- 后端：Go 1.26+；HTTP 用 stdlib `net/http`（不引入 Web 框架）；PostgreSQL 用 `github.com/jackc/pgx/v5` stdlib（纯 Go，无 CGO）+ 自写嵌入式迁移（`schema_migrations` 版本 + 校验和 + advisory lock）；Argon2id 与 HKDF 用 `golang.org/x/crypto`；编码识别用 `golang.org/x/text`。
- 前端：Vue 3 + TypeScript + Vite + Vue Router + Pinia + Axios；UI 用 Naive UI，但仅限表单/对话框/表格/标签/消息，必须经主题覆盖保留暖色纸张风格。
- AI：DeepSeek BYOK，统一走 DeepSeekClient + EndpointGuard（见 [docs/subsystems/ai.md](docs/subsystems/ai.md) 与 [docs/ai-workflow.md](docs/ai-workflow.md)）。
- 部署：单二进制 + 外部 PostgreSQL + systemd；数据库连接串只从 `CLIFF_DATABASE_URL` / `-database-url` 读取，禁止写入日志；备份/恢复为内置子命令（外部 `pg_dump -Fc` / `pg_restore`，工具版本不低于数据库服务器版本）。
- **新增第三方依赖必须先说明理由并获确认**；生产机资源有限（2 核 4 线程），拒绝重依赖。

## 3. 代码结构

```
main.go            # 二进制入口（thin：只调 internal/cli）
internal/cli       # 子命令：serve / backup / restore / version
internal/<domain>  # auth book manuscript ai analysis storyboard inspiration trinovel
internal/backup    # 一体化备份/恢复（pg_dump、manifest、model.key）
internal/appdir    # 数据目录唯一决策点
internal/applog    # 文件日志 + 轮转
internal/store     # PostgreSQL 连接、嵌入式迁移
internal/testdb    # 测试用隔离 schema
internal/httpx     # 响应信封与业务错误
internal/server    # HTTP 路由组装、SPA 回退
internal/webui     # 内嵌前端产物（web/ 的构建输出）
web/               # 新前端源码（Vite）
docs/              # 需求（PRD）与工程契约（subsystems）
```

- 新功能按业务域进对应包；模块职责与数据流见 [docs/subsystems/](docs/subsystems/README.md)。
- 前端规范见 [web/AGENTS.md](web/AGENTS.md)。
- 不允许随意修改：已发布的 db 迁移文件、需求文档（`docs/PRD.md` 与 `docs/prd/`，仅本地维护）中已冻结的决策、`.gitignore` 的保密条目。

## 4. 编码约定

- 优先复用已有实现；不重复造轮子；避免不必要的抽象与设计模式；修改范围最小化。
- 不改与当前任务无关的代码；不擅自删除已有功能；不擅自改数据库结构（确需变更走新增迁移）。
- **不擅自修改架构；确需调整先说明原因与影响，获确认后实施。**
- 分层：handler 只做鉴权入口/归属校验/参数校验；业务在 service；SQL 集中在域仓储；跨域通用逻辑放基础设施包（httpx/store/appdir/applog）。
- 业务写 SQL 必须显式写审计字段（`created_by`/`updated_by`/`created_at`/`updated_at`）：actor 沿 handler → service → 仓储显式传参，后台任务用任务行 `owner_id`；不得用请求 context 传递。详见 [docs/database.md](docs/database.md)。
- API 统一前缀 `/api/v1`，响应信封 `{code,message,data,errorCode,timestamp}`（本期无流式端点；新增豁免须在 docs/api.md 登记）；前端只经 `web/src/api/http.ts` 请求。
- 业务错误统一 `httpx.Error{Status, Code, Message}`（大写下划线机器码 + 中文提示）；handler 不得返回裸错误字符串。
- 默认不写注释；只在"为什么"不明显时写一行；注释与提交信息用中文。
- 完整的变更纪律、测试纪律与 Go 风格见 [docs/code-standards.md](docs/code-standards.md)。

## 5. 领域知识

核心概念与业务规则在 [docs/domain.md](docs/domain.md)，动业务代码前必读。不可违反的不变量：

- 有效结果 = 人工校正优先于 AI；看板卡片内容由场景有效拆解确定性聚合，**零新增模型调用**；模型调用只发生在场景分析、故事板泳道标注与三词小说出题。
- **分析单元是场景**：每章一次融合调用产出场景切分（符号分隔/小标题绝对边界，空行默认边界，模型锚点细分）与各场景拆解；>12000 字按规则段分批；跨章场景由悬空/承上标记确定性合并，不增加调用。
- 按章反馈重跑附带上一版结果，一次性、绕缓存、留档；重新生成后旧场景校正与故事板校正失效。
- 失效传播：原文 sha + prompt 版本构成缓存键；改 prompt 必须升版本。
- 清洗 apply 会清空章节；chapter_id 在下游表**无外键是刻意设计**，不要"修复"。
- AI 结果与校正分层存储，用户确认前不覆盖；quote 必须原文逐字；场景边界、类型、quote 只读。
- 卡片分组（连续场景合并/拆组/命名）**仅服务故事板**，不改分析数据；泳道与分组有人工校正层，重新生成后旧校正失效。
- 书籍接口先归属校验；首账号后注册关闭。
- 灵感碎片是账号级独立数据，不关联书籍，不参与分析/缓存/故事板数据流；CRUD 零模型调用（三词小说出题只读随机取一条碎片）。
- 三词小说是账号级独立数据：出题一次调用生成主人公 + 恰好 3 个词，随机附一条本人灵感碎片（可为空）；碎片内容不进 prompt、不校验正文是否含三个词；保存后可追溯题目与碎片快照，仅正文可改。
- 审计字段（0010 起）覆盖业务表：创建/更新记录 actor 与 UTC 时间，删除不留痕；字段只入库，不暴露 API/UI；`sessions`、`analysis_cache`、`schema_migrations` 不在范围。
- AI 运行时直连 DeepSeek API；dsh/pi 仅开发期工具（见 [docs/architecture.md](docs/architecture.md)）。

## 6. AI Agent 规则

### 自主权边界
- 可以自行：阅读代码、提出方案、编写代码、运行测试与本地构建、浏览器验收。
- 必须先获确认：删除用户数据、破坏性数据库操作、大规模重构、新增依赖、git push、任何对外可见操作。

### 决策优先级（冲突时先指出，不要擅自选择）
1. 用户明确提出的需求
2. 已确认的 docs/PRD.md（含已冻结决策）
3. docs/subsystems/ 工程契约
4. 现有代码实现
5. AI 自行提出的方案

### 开发工作流
1. 理解需求：读 PRD 相关段落，明确边界（已确认/不做/未确认）。
2. 分析现有代码与契约：找到涉及子系统的设计文档，检查可复用实现。
3. 制定方案：说明思路、修改文件、潜在影响（尤其缓存失效与越权面）。
4. 执行开发：最小修改，无关代码不动。
5. 验证结果：gofmt + `go vet` + 全量 `go test ./...`；UI 改动用 Qoder 自带浏览器（in-app browser）走真实流程验收。
6. 总结交付：汇报修改文件、测试结果、遗留问题；行为变化同步更新对应子系统文档。

### 安全红线（不可违反）
1. **DeepSeek Key 保密**：真实 Key 只在用户环境变量 DS_CLIFF；不得打印、落盘、入日志、入 git；验证只报告长度/前缀。
2. **敏感信息保护**：密码 Argon2id、会话 HttpOnly Cookie、Key 加密存储只回显掩码；任何接口不得回显密码/Key。登录、注册与模型设置的请求体默认使用 X25519 + AES-256-GCM 应用层加密（`cliff.transport-encryption`，默认开启；`CLIFF_TRANSPORT_ENCRYPTION=false` 仅供本地调试）。默认部署允许内网明文（2026-11-29 用户决策），禁止将服务直接暴露公网明文，公网须自行配置 TLS。
3. SSRF：模型 baseUrl 必须过 EndpointGuard（禁内网/回环/非 http(s)、禁重定向）。
4. 用户原文与工作文本只存 PostgreSQL（`source_texts`），业务与分析数据同样在 PostgreSQL；数据目录只保留 `private/model.key` 与日志，两者都不进静态资源、不进日志。备份归档含数据库与模型密钥，必须加密存储。
5. 越权防护：书籍接口先 `books.Get(ownerId, bookId)`。

### Git 约定
- 提交 message 用中文：`feat: 完成…的开发` / `fix: 修复…` / `docs: …` / `refactor: …`。
- 机器专属本地配置一律 gitignore 不提交（.local/、/config/、application-local.*、*.db、*.log 等）。
- 未经用户要求不 push、不改 git config、不 amend 已提交历史。

## 7. 测试与验收

- 新业务逻辑必须有对应集成测试（每个测试独立 PostgreSQL schema；`CLIFF_TEST_DATABASE_URL` 提供测试库；httptest 假模型端点，不连真实网络）。
- 提交前：`gofmt -l` 无输出、`go vet ./...`、`CLIFF_TEST_DATABASE_URL=… go test ./...` 全绿；涉及前端时 `web/` 构建通过。
- 不允许为通过测试而删除/弱化有效测试；不允许硬编码掩盖业务问题。
- 越权（401/403）与非法输入（400）是必测面。
- UI 改动必须用 Qoder 自带浏览器（in-app browser，经 node_repl 驱动）按真实流程验收，控制台零报错；仅视口仿真（如移动端宽度）等自带浏览器无法覆盖的场景才回退 headless 浏览器脚本并说明；不能验证时明确说明。
- 验收基线与性能门槛见 [docs/development.md](docs/development.md)。

## 8. 文档体系（借鉴 magpie）

| 文档 | 职责 | 更新时机 |
| --- | --- | --- |
| 本文件 | 规则入口与索引，只放"应该怎么做" | 规则变化时 |
| `docs/PRD.md` + `docs/prd/` | 需求权威 + 已确认决策（**本地维护，git 不追踪**，决策记录见提交信息与本文档） | 需求/范围变化时 |
| [docs/subsystems/](docs/subsystems/README.md) | 每个子系统的工程契约：责任、状态、失败行为、验证方式 | **改行为必须同 PR 更新** |
| [docs/code-standards.md](docs/code-standards.md) | 代码/测试/提交规范 | 规范变化时 |
| [LESSONS.md](LESSONS.md) | 事后教训：踩过的坑与防再犯规则 | 每次踩坑追加 |
| [docs/architecture.md](docs/architecture.md) | 系统架构与数据流总览 | 架构变化时 |
| [docs/database.md](docs/database.md) | 表结构、迁移规则、关键语义 | 改表结构时 |
| [docs/api.md](docs/api.md) | API 约定与端点清单 | 改 API 时 |
| [docs/domain.md](docs/domain.md) | 业务概念与规则 | 改业务概念时 |
| [docs/ai-workflow.md](docs/ai-workflow.md) | 模型调用链、prompt/校验/预算规范 | 改模型契约时 |
| [docs/development.md](docs/development.md) | 构建运行命令、环境陷阱、验收基线 | 工具链变化时 |

- 子系统文档遵循 [docs/subsystems/README.md](docs/subsystems/README.md) 的模板与维护规则；事实只写一处，其余文档链接过去。

## Documentation Index

| 文档 | 内容 |
| --- | --- |
| [docs/PRD.md](docs/PRD.md) | 需求索引与已确认决策（详细需求按主题在 docs/prd/） |
| [docs/subsystems/](docs/subsystems/README.md) | 子系统工程契约索引 |
| [docs/code-standards.md](docs/code-standards.md) | 变更纪律、测试纪律、Go/前端规范、提交规范 |
| [LESSONS.md](LESSONS.md) | 项目教训记录 |
| [docs/architecture.md](docs/architecture.md) | 系统架构、模块职责、数据流、存储布局、安全架构 |
| [docs/database.md](docs/database.md) | 表结构、迁移规则、关键语义 |
| [docs/domain.md](docs/domain.md) | 业务概念、业务规则、范围边界 |
| [docs/ai-workflow.md](docs/ai-workflow.md) | 模型调用链、prompt/校验/预算规范、新分析器清单 |
| [docs/api.md](docs/api.md) | API 约定与端点清单 |
| [docs/development.md](docs/development.md) | 构建运行命令、环境陷阱、验收基线 |
| [README.md](README.md) | 面向用户的项目说明 |
