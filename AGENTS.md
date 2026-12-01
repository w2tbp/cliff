# AGENTS.md — Cliff 项目规则入口

本文件是 AI 编程助手在本仓库工作的**规则入口与索引**：只放"应该怎么做"，项目知识在 docs/，当前任务以需求文档与用户指令为准。三层不要混写。

## 1. Project Overview

- 项目：Cliff · 拆书工作台——小说逆向工程私有 Web 工具。导入原著 → 清洗切章 → 大模型逐章拆解 → 人物/伏笔知识库 → 全书报告与导出。
- 核心原则：AI 辅助而非代替用户判断；所有 AI 生成内容可编辑、可追溯（保留原文证据与 raw_response）；用户数据私有、可彻底删除；成本受控（BYOK、预算、确定性聚合优先）。
- 进度：P0（M1–M5）已交付，v0.1.1 已发布；P1 故事板已开发，其余 P1 需求收集中，范围见 docs/prd/02-范围与分期.md。

## 2. Tech Stack（不得擅自更换或新增）

- 后端：Java 17 + Spring Boot 3.5，Maven（`-Pweb` 内嵌前端）；Spring JDBC + SQLite + Liquibase，**无 ORM**。
- 前端：Vue 3 + TypeScript + Vite + Vue Router + Pinia + Axios；UI 采用 Naive UI，但仅限表单/对话框/表格/标签/消息，必须经主题覆盖保留暖色纸张风格。
- AI：DeepSeek BYOK，统一走 DeepSeekClient + ModelEndpointGuard（见 docs/ai-workflow.md）。
- 部署：单 JAR + systemd；备份/恢复 Python 脚本。
- **新增第三方依赖必须先说明理由并获确认**；生产机资源有限（2 核 4 线程），拒绝重依赖。

## 3. Project Structure

```
src/main/java/com/cliff/{auth,book,manuscript,ai,analysis,knowledge,storyboard,report,common,infrastructure,config}
src/main/resources/db/        # Liquibase 迁移（只增不改）
src/test/java/                # 同包集成测试 + mockrunner.MockModelRunner
frontend/src/                 # Vue SPA（api/stores/router/theme/modules）
scripts/                      # run.sh / install-service.sh / backup.py / restore.py
docs/                         # 项目知识（见下方索引）
```

- 新功能按业务域进对应包；模块职责与数据流见 docs/architecture.md。
- 不允许随意修改：已发布的 db 迁移文件、SecurityConfig 的鉴权/CSRF 规则、.gitignore 的保密条目。
- 模块专属规范：后端见 [src/AGENTS.md](src/AGENTS.md)，前端见 [frontend/AGENTS.md](frontend/AGENTS.md)（子目录 AGENTS.md 是否自动加载取决于工具，必要时主动阅读）。

## 4. Coding Guidelines

- 优先复用已有实现；不重复造轮子；避免不必要的抽象与设计模式；修改范围最小化。
- 不改与当前任务无关的代码；不擅自删除已有功能；不擅自改数据库结构（确需变更走新增迁移）。
- **不要擅自修改现有架构；确需调整先说明原因与影响，获确认后实施。**
- 分层：Controller 只做鉴权入口/归属校验/参数校验；业务在 Service；数据访问统一 JdbcTemplate。
- API 统一前缀 `/api/v1`，响应信封 `{code,message,data,errorCode,timestamp}`（导出等流式响应除外）；前端只经 `src/api/http.ts` 请求。
- 异常统一 ApiException(code, 中文 message)；错误码机器可读，提示面向用户。
- 默认不写注释；只在"为什么"不明显时写一行。
- 语言细节见模块 AGENTS.md（Java / TypeScript）。

## 5. Domain Knowledge

核心概念与业务规则在 **[docs/domain.md](docs/domain.md)**，动业务代码前必读。不可违反的不变量：

- 有效结果 = 人工校正优先于 AI；知识库/报告是确定性聚合，**零新增模型调用**。
- 失效传播：原文 sha + prompt 版本构成缓存键；改 prompt 必须升版本。
- 清洗 apply 会清空章节；chapter_id 在下游表**无外键是刻意设计**，不要"修复"。
- AI 结果与校正分层存储，用户确认前不覆盖；quote 必须原文逐字。
- 书籍接口先归属校验；首账号后注册关闭。

## 6. AI Agent Rules

### 自主权边界
- 可以自行：阅读代码、提出方案、编写代码、运行测试与本地构建、浏览器验收。
- 必须先获确认：删除用户数据、破坏性数据库操作、大规模重构、新增依赖、git push、任何对外可见操作。

### 决策优先级（冲突时先指出，不要擅自选择）
1. 用户明确提出的需求
2. 已确认的 docs/PRD.md（含已确认决策）
3. docs/ 系统设计文档
4. 现有代码实现
5. AI 自行提出的方案

### 开发工作流
1. 理解需求：读 PRD 相关段落，明确边界（P0/P1/P2 不越界）。
2. 分析现有代码：找到涉及模块、接口、表结构，检查可复用实现。
3. 制定方案：说明思路、修改文件、潜在影响（尤其缓存失效与越权面）。
4. 执行开发：最小修改，无关代码不动。
5. 验证结果：编译 + 相关测试 + 全量构建；UI 改动用 Qoder 自带浏览器（in-app browser）走真实流程验收。
6. 总结交付：汇报修改文件、测试结果、遗留问题。

### 安全红线（不可违反）
1. **DeepSeek Key 保密**：真实 Key 只在用户环境变量 DS_CLIFF；不得打印、落盘、入日志、入 git；验证只报告长度/前缀；读取与传递方式见 docs/development.md。
2. **敏感信息保护**：密码 Argon2id、会话 HttpOnly Cookie、Key 加密存储只回显掩码；任何接口不得回显密码/Key。登录、注册与模型设置的请求体默认使用 X25519 + AES-256-GCM 应用层加密（`cliff.transport-encryption`，默认开启；`CLIFF_TRANSPORT_ENCRYPTION=false` 仅供本地调试）。默认部署允许内网明文（2026-11-29 用户决策），禁止将服务直接暴露公网明文，公网须自行配置 TLS。
3. SSRF：模型 baseUrl 必须过 ModelEndpointGuard。
4. 用户原文与分析数据只存私有数据目录，不进静态资源、不进日志。
5. 越权防护：书籍接口先 `books.get(ownerId, bookId)`。

### Git 约定
- 提交 message 用中文：`feat: 完成…的开发` / `fix: 修复…` / `docs: …`。
- 机器专属本地配置一律 gitignore 不提交（.local/、/config/、application-local.*、*.db、*.log 等）。
- 未经用户要求不 push、不改 git config、不 amend 已提交历史。

## 7. Testing

- 新业务逻辑必须有对应集成测试（RANDOM_PORT + 临时数据目录模式，参考现有 *IntegrationTest）。
- 修改现有功能先跑相关测试；提交前全量 `mvn test` 全绿 + 备份/恢复脚本测试。
- 不允许为通过测试而删除/弱化有效测试；不允许硬编码掩盖业务问题。
- 越权（401/403）与非法输入（400）是必测面。
- UI 改动必须用 Qoder 自带浏览器（in-app browser，经 node_repl 驱动）按真实流程验收，控制台零报错；仅视口仿真（如移动端宽度）等自带浏览器无法覆盖的场景才回退 headless 浏览器脚本并说明；不能验证时明确说明。
- 验收基线与性能门槛见 docs/development.md。

## 8. Documentation

- 新增重要模块/改架构 → 更新 docs/architecture.md；改表结构 → 更新 docs/database.md；改 API → 更新 docs/api.md；改业务概念/规则 → 更新 docs/domain.md；改模型调用契约 → 更新 docs/ai-workflow.md。
- 范围与验收变化 → 同步 docs/PRD.md。
- 复杂业务逻辑写一行"为什么"注释；不生成无实际价值的文档。
- 本文件只保留规则与索引；知识性内容一律进 docs/，避免入口膨胀。

## Documentation Index

| 文档 | 内容 |
| --- | --- |
| [docs/PRD.md](docs/PRD.md) | 需求索引与已确认决策（详细需求按主题在 docs/prd/，需求权威来源） |
| [docs/architecture.md](docs/architecture.md) | 系统架构、模块职责、数据流、存储布局、安全架构 |
| [docs/database.md](docs/database.md) | 表结构、迁移规则、关键语义 |
| [docs/domain.md](docs/domain.md) | 业务概念、业务规则、范围边界 |
| [docs/ai-workflow.md](docs/ai-workflow.md) | 产品 AI 调用链、prompt/校验/预算规范、新分析器清单 |
| [docs/api.md](docs/api.md) | API 约定与端点清单 |
| [docs/development.md](docs/development.md) | 构建运行命令、环境陷阱、验收基线 |
| [README.md](README.md) | 面向用户的项目说明 |