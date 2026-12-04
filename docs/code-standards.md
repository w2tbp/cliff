# 代码与测试规范

规则入口见 [AGENTS.md](../AGENTS.md)。本文件只讲"怎么写"：变更纪律、错误处理、测试、Go/前端风格、提交。

## 变更纪律

- 修改范围最小化：只动与当前任务相关的代码；顺手发现的问题记下来另说，不夹带。
- 先复用再新增：搜一遍是否已有实现；重复逻辑先提取，但**不做提前抽象**——三行重复优于一个错误的抽象。
- 行为变化必须同步更新对应子系统契约（[docs/subsystems/](subsystems/README.md)），同一变更内完成。
- 数据库变更只允许新增迁移文件（`internal/store/migrations/NNNN-*.sql` 递增编号），已发布的迁移文件不可改。
- prompt 契约变更必须同时升 prompt 版本（缓存键依赖它），并在 [docs/ai-workflow.md](ai-workflow.md) 记录。
- 不删除或弱化已有测试来"过关"；不硬编码特定 ID/文本让测试变绿。

## 错误处理

- **读失败 = 未知，不是空**：配置、文件、备份读取失败时保留原值并向上报错，不得当作空值覆盖写回。
- 所有业务错误走 `httpx.Error{Status, Code, Message}`：Code 为 `UPPER_SNAKE_CASE` 机器码，Message 为面向用户的中文提示。
- 内部错误只记录类型与上下文（不含用户原文、不含 Key），响应统一 500 `INTERNAL_ERROR`，不外泄内部细节。
- 错误只处理一次：要么在边界处包装上报，要么就地处理，不重复打日志。
- 失败必须可见：不允许吞掉错误或空 `if err != nil {}` 跳过。

## 测试纪律

- 每个业务域至少覆盖：成功路径、非法输入（400）、未登录（401）、越权（403）、不存在（404）。
- 集成测试优先：真实 PostgreSQL（`CLIFF_TEST_DATABASE_URL`，每测试独立 schema）+ httptest；**测试不连真实网络**，模型端点一律 httptest 假服务。
- 测试必须能失败：新增测试先确认在旧行为上 FAIL，再让修复使其 PASS。
- 测试之间互不依赖、可并行（`t.Parallel()` 仅在无共享状态时使用）；数据库用 `testdb.DSN(t)` 创建独立 schema，文件沙箱用 `t.TempDir()`。
- 断言行为而非实现细节：不 mock 自己写的域代码，只 mock 外部边界（HTTP、时钟如必要）。

## Go 风格

- `gofmt` 为唯一格式标准；`go vet ./...` 必须零告警。
- 包名短小、全小写、无下划线；一个包一个职责（见 AGENTS.md 的结构图）。
- handler 薄：只做鉴权、归属校验、参数解析与响应；业务逻辑在 service；SQL 集中在域仓储（`*.store.go` 或 `store` 子包内）。
- 跨域通用能力（信封、错误、迁移、目录、日志）只放 `internal/httpx|store|appdir|applog`。
- 接口定义在使用方一侧，只在确有替换需求（如模型客户端假实现）时引入接口；不预埋接口。
- 错误值用 `errors.Is/As` 判断；不比较错误字符串。
- 并发：先用同步实现；确需并发时明确数据归属，共享状态用 mutex 而非 channel 包装一切；分析任务并发级别可配置且默认低。
- 时间统一 UTC RFC3339 存库；金额 `DOUBLE PRECISION`（元）、字数 INTEGER、布尔 BOOLEAN；SQL 占位符统一 `$n`。

## 前端风格

- Vue 3 `<script setup lang="ts">`；禁止 `any`；后端可空字段显式 `| null`。
- 所有请求走 `web/src/api/http.ts`（CSRF、信封解包、传输加密、blob 都在其中）；组件内禁止裸 fetch/axios。
- 类型集中在 `web/src/api/types.ts`，与后端 DTO 一一对应；改 API 同步所有使用点。
- Naive UI 仅限表单/对话框/表格/标签/消息，必须经主题覆盖保留暖色纸张风格；页面布局用既有设计语言。
- 破坏性操作（替换导入、删除书籍/章节、回退校正、清除 Key）必须二次确认，文案写明后果与是否可撤销。
- 操作反馈用统一 `message`；错误显示后端中文 message，不自造覆盖文案。
- 未关联章节的条目必须显示"未关联章节"纯文本，不可点击。
- 金额保留 4 位小数（元）；字数用 `toLocaleString`。

## 提交规范

- 提交信息中文，按 Conventional Commits 前缀：`feat:` / `fix:` / `docs:` / `refactor:` / `test:` / `chore:`。
- 一个提交一个主题；提交前跑完验证门：`gofmt -l` 无输出、`go vet ./...`、`go test ./...`、涉及前端时 `npm run build`。
- 不提交机器专属配置、数据库、日志、真实 Key；未经用户要求不 push。
