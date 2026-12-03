# 存储与迁移

状态：已实现（骨架，表结构随各域任务增加迁移）。

## 责任与源码真相

- 负责：数据目录布局的唯一决策（[internal/appdir/appdir.go](../../internal/appdir/appdir.go)）；SQLite 打开与 PRAGMA（[internal/store/store.go](../../internal/store/store.go)）；嵌入式迁移（`internal/store/migrations/*.sql`）。
- 不负责：业务表语义（见 [database.md](../database.md)）、备份（见 [ops.md](ops.md)）。
- 约定：所有 SQL 集中在各域仓储，不散落在 handler。

## 运行时路径

1. `serve` 启动 → `appdir.Resolve(dataDir)` 创建并返回 `Dirs{Root, Database, Private, Texts, Logs}`（权限 0700）。
2. `store.Open(dirs.Database)` → DSN `_pragma=journal_mode(WAL)&foreign_keys(1)&busy_timeout(5000)&synchronous(NORMAL)`，`SetMaxOpenConns(1)`。
3. 迁移：按文件名排序应用 `NNNN-*.sql`，每个文件在事务内执行并写 `PRAGMA user_version = N`；已应用版本跳过。

## 状态与存储

- 数据目录：`cliff.db`（+ WAL/SHM）、`private/texts/<bookId>/`（导入原文）、`logs/`。
- 用户原始文本只存在私有目录与数据库，不进静态资源、不进日志。
- 迁移文件一经发布不可修改，只能新增递增编号文件（见 [code-standards.md](../code-standards.md)）。

## 约束与失败行为

- 数据库打不开/迁移失败 → serve 启动失败，错误写 stderr 与日志后退出（不降级运行）。
- 迁移中途失败 → 该文件事务回滚，`user_version` 不前进，进程退出。
- `SetMaxOpenConns(1)` 是刻意设计：单用户写入串行，避免 SQLITE_BUSY 抖动；不要在未论证前放开。
- chapter_id 在下游表无外键是刻意设计（清洗会删章节），见 [database.md](../database.md)。

## 验证

- [internal/store/store_test.go](../../internal/store/store_test.go)：迁移版本、NOCASE 唯一性、外键级联、重开幂等。
- [internal/appdir/appdir_test.go](../../internal/appdir/appdir_test.go)：目录创建与布局。
- 新增迁移必须带对应域集成测试（临时目录沙箱）。
