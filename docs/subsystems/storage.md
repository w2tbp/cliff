# 存储与迁移

状态：已实现（PostgreSQL，迁移 0001–0010）。

## 责任与源码真相

- 负责：数据目录布局的唯一决策（[internal/appdir/appdir.go](../../internal/appdir/appdir.go)）；PostgreSQL 连接与连接池、嵌入式迁移（[internal/store/store.go](../../internal/store/store.go)）；测试 schema 隔离（[internal/testdb/testdb.go](../../internal/testdb/testdb.go)）。
- 不负责：业务表语义（见 [database.md](../database.md)）、备份（见 [ops.md](ops.md)）。
- 约定：所有 SQL 集中在各域仓储，不散落在 handler；占位符统一 `$n`。

## 运行时路径

1. `serve` 启动 → 读取 `CLIFF_DATABASE_URL`（可被 `-database-url` 覆盖）→ `store.Open(dsn)`。
2. `store.Open` → `sql.Open("pgx", dsn)` → `PingContext`（10s 超时）→ 设置连接池（最大 10 / 空闲 5）→ `migrate`。
3. 迁移：在独立连接上 `pg_advisory_lock` → `CREATE TABLE IF NOT EXISTS schema_migrations` → 读取已应用版本与 checksum → 逐文件校验 checksum → 未应用迁移在单事务内执行并插入 `schema_migrations(version, checksum)` → 释放锁。
4. 服务运行：各域仓储直接使用 `*store.DB`（内嵌 `*sql.DB`），时间以 UTC RFC3339 文本读写，JSON 以文本读写。
5. 测试：`testdb.DSN(t)` 在 `CLIFF_TEST_DATABASE_URL` 指向的库中创建独立 schema，DSN 追加 `search_path`，测试结束 `DROP SCHEMA ... CASCADE`。

## 状态与存储

- 业务数据：外部 PostgreSQL（`schema_migrations` + 业务表，含原文/工作文本 `source_texts`）。
- 数据目录：`private/model.key`（模型 Key 主密钥）、`logs/`；不再有 `cliff.db` 与书籍文本文件。
- 用户原始文本与工作文本只存在 PostgreSQL，不进静态资源、不进日志。
- 迁移文件一经发布不可修改，只能新增递增编号文件（checksum 会在启动时校验）。

## 约束与失败行为

- DSN 缺失 → 启动失败并提示设置 `CLIFF_DATABASE_URL` 或 `-database-url`；连接失败/迁移失败 → 启动失败，错误写 stderr 与日志后退出（不降级运行）。
- 迁移中途失败 → 该文件事务回滚，`schema_migrations` 不前进，进程退出。
- checksum 不一致或数据库存在未知版本 → 拒绝启动，防止代码与库结构漂移。
- DSN 可能含密码，错误日志只保留脱敏后的连接错误；禁止把 DSN 写入日志或提交到仓库。
- chapter_id 在下游表无外键是刻意设计（清洗会删章节），见 [database.md](../database.md)。

## 验证

- [internal/store/store_test.go](../../internal/store/store_test.go)：迁移版本与 checksum 记录、大小写不敏感唯一性、唯一冲突 SQLSTATE、外键级联、重开幂等、服务锁释放后重取、checksum 被篡改时拒绝启动。
- [internal/store/audit_test.go](../../internal/store/audit_test.go)：0010 审计字段回填、账号删除 `SET NULL`、时间列默认值。
- [internal/appdir/appdir_test.go](../../internal/appdir/appdir_test.go)：目录创建与布局。
- 新增迁移必须带对应域集成测试（独立 schema 沙箱）；全量测试需本机 PostgreSQL 与 `CLIFF_TEST_DATABASE_URL`，见 [development.md](../development.md)。
