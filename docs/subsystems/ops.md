# 运维（部署 / 备份 / 日志）

状态：已实现（serve、backup、restore、日志、version）。

## 责任与源码真相

- 负责：子命令（[internal/cli/cli.go](../../internal/cli/cli.go)）、一体化备份/恢复（[internal/backup](../../internal/backup)）、服务单实例锁（[internal/store/lock.go](../../internal/store/lock.go)）、文件日志与轮转（[internal/applog/applog.go](../../internal/applog/applog.go)）、systemd 部署形态。
- 不负责：业务数据语义（见 [database.md](../database.md)）。

## 运行时路径

1. `cliff serve [-data-dir] [-addr] [-database-url]`：环境变量 `CLIFF_DATA_DIR`/`SERVER_PORT`/`CLIFF_BIND_ADDRESS`/`CLIFF_DATABASE_URL` 为默认，flag 覆盖；启动时解析目录、开日志、连接 PostgreSQL 并跑迁移、取会话级 advisory lock（同一数据库只允许一个服务实例）、起 HTTP；SIGINT/SIGTERM 优雅退出（10s）。DSN 缺失或连接失败直接退出，错误信息不含密码。
2. `cliff backup -o <file> [-data-dir] [-database-url]`：要求输出文件不存在（拒绝覆盖）→ 读取当前迁移版本 → 外部 `pg_dump -Fc --no-owner --no-privileges` 生成数据库转储 → 计算 sha256/大小 → 若存在 `private/model.key` 一并打包 → 写 manifest → tar.gz 落盘（0600）。日志目录默认排除。
3. `cliff restore <归档> [-data-dir] [-database-url] [-force]`：校验归档结构与 manifest（允许清单、无路径穿越、无重复/非普通文件、格式版本、大小与 SHA-256）→ 解包到临时目录 → 取服务锁，服务运行中则拒绝 → 检查目标库是否为空，非空且无 `--force` 拒绝 → `pg_restore`（非空库加 `--clean --if-exists`，始终 `--single-transaction --exit-on-error`）→ 重新连接核对 `schema_migrations` 与 manifest 版本一致 → 原子恢复 `private/model.key`（0600）→ 打印下一步。
4. `cliff version`。

## 归档格式

```
manifest.json          # formatVersion=1、appVersion、migrationVersion、createdAt、files{size,sha256}
database.dump          # pg_dump -Fc 自定义格式
private/model.key      # 可选；存在时打包
```

- 归档为 `tar.gz`，文件模式 0600；不包含 `logs/`。
- 归档含全部数据库内容（含用户原文）与模型主密钥，属于敏感数据：必须加密存储、限制访问权限，并可与二进制分开保管。
- `pg_dump` 在服务运行时取一致性快照，备份期间可继续服务；恢复必须停服（服务锁保证）。

## 状态与存储

- 日志：`logs/app.log`，5MiB 轮转为 `app.log.old`，同时输出 stderr；启动失败仅 stderr（无目录可写时降级）。
- 日志不含用户原文、密码、Key、模型响应正文、数据库连接串；`pg_dump`/`pg_restore` 的 stderr 会截断并脱敏 DSN 与密码。
- 数据目录只有 `private/model.key` 与 `logs/`；用户内容全在 PostgreSQL。
- 备份产物默认放在用户指定路径；系统不自动滚动清理，保留策略由部署方（如 systemd timer + 日志轮转/对象存储）负责。

## 约束与失败行为

- **外部工具依赖**：`pg_dump` / `pg_restore` 必须已安装且版本不低于数据库服务器（PostgreSQL 14+）；缺失时明确报「未找到 pg_dump：请安装 PostgreSQL 客户端工具…」，不静默降级。
- **凭据**：DSN 只在进程内解析为 libpq `PG*` 环境变量传给子进程，不进入 argv；密码不出现在日志与错误信息中。数据库名可以出现在 `pg_restore --dbname` 参数中，密码不行。
- 恢复是破坏性操作：默认拒绝非空目标库，必须显式 `--force`；检测到服务持有锁 → 拒绝并提示先停服。归档任何校验失败都在触碰数据库前终止。
- 恢复失败时 `pg_restore --single-transaction` 回滚数据库改动；`model.key` 最后写入，避免半恢复状态。
- 备份写入失败会删除不完整输出，不覆盖已有文件；备份失败不清理旧备份。
- 单二进制 + 外部 PostgreSQL 部署：systemd unit 指定 `ExecStart=/opt/cliff/cliff serve -data-dir /var/lib/cliff`；`CLIFF_DATABASE_URL` 放 `EnvironmentFile=/etc/cliff/cliff.env`（0600，仅服务账号可读），不要写进 unit 或命令行；升级 = 替换二进制 + 重启（迁移自动）。
- PostgreSQL 与 cliff 同机时可在 unit 加 `After=postgresql.service` / `Wants=postgresql.service`；使用外部库时改为网络就绪依赖，并自行保证库可用与备份。
- 构建侧用 `make dist` 产出 `build/cliff-linux-amd64`（或 arm64）。
- 默认监听 127.0.0.1:8080；公网必须前置 TLS 反代（明文仅限内网，2026-11-29 决策）。

## 验证

- [internal/backup/archive_test.go](../../internal/backup/archive_test.go)：归档往返、manifest 校验、SHA-256 不符拒绝、未知文件/路径穿越拒绝、拒绝覆盖既有输出、`pg_dump` 不可用清晰报错、PG 环境变量密码传递、假 `pg_dump` 生成备份、非空库无 `--force` 拒绝。
- 手工演练：`backup` → 恢复到全新数据库 → 启动服务并读取书籍/章节内容；恢复时服务运行 → 明确拒绝；非空库无 `--force` → 拒绝；`--force` 后成功；恢复后迁移版本与归档记录一致。
- serve 冒烟：health 信封（`status` + `version`）、SPA 回退、数据目录与日志创建（已存在于 server/store 测试）。
- 数据库不可达时 serve 快速失败，日志无 DSN 明文；可用错误密码/错误端口验证。
