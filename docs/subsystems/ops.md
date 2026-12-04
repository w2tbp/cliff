# 运维（部署 / 备份 / 日志）

状态：部分实现（serve、日志、version）；`backup`/`restore` 子命令为占位，尚未实现。

## 责任与源码真相

- 负责：子命令（[internal/cli/cli.go](../../internal/cli/cli.go)）、文件日志与轮转（[internal/applog/applog.go](../../internal/applog/applog.go)）、备份/恢复、systemd 部署形态。
- 不负责：业务数据语义（见 [database.md](../database.md)）。

## 运行时路径

1. `cliff serve [-data-dir] [-addr] [-database-url]`：环境变量 `CLIFF_DATA_DIR`/`SERVER_PORT`/`CLIFF_BIND_ADDRESS`/`CLIFF_DATABASE_URL` 为默认，flag 覆盖；启动时解析目录、开日志、连接 PostgreSQL 并跑迁移、起 HTTP；SIGINT/SIGTERM 优雅退出（10s）。DSN 缺失或连接失败直接退出，错误信息不含密码。
2. `cliff backup [-data-dir] [-out]`（占位，设计）：`pg_dump -Fc`（连接串来自 `CLIFF_DATABASE_URL`）+ 复制 `private/texts/` 与 `private/model.key` + 生成 manifest（版本、时间、sha）；写入 `backups/`，保留 7 天滚动。
3. `cliff restore <备份> [-data-dir]`（占位，设计）：校验 manifest → 停写检查（要求服务未运行）→ `pg_restore` 到目标库 + 恢复私有文件 → 核对表数量/迁移版本与文件 sha。
4. `cliff version`。

## 状态与存储

- 日志：`logs/app.log`，5MiB 轮转为 `app.log.old`，同时输出 stderr；启动失败仅 stderr（无目录可写时降级）。
- 日志不含用户原文、密码、Key、模型响应正文、数据库连接串。
- 备份目录默认 `<data-dir>/../backups`，布局见 manifest；备份必须同时覆盖 PostgreSQL 与 `private/`（原文、`model.key`），只备份其中一半无法完整恢复。
- `backup`/`restore` 未实现前，运维需手工执行等价操作：`pg_dump -Fc` + `tar` 打包 `private/`；恢复时先停服，再 `pg_restore` 与解包。

## 约束与失败行为

- 恢复是破坏性操作：必须显式确认；服务运行中执行 → 拒绝并提示先停服。
- 备份失败不清理旧备份；恢复失败不改动现有数据（先校验后落盘）。
- 单二进制 + 外部 PostgreSQL 部署：systemd unit 指定 `ExecStart=/opt/cliff/cliff serve -data-dir /var/lib/cliff`；`CLIFF_DATABASE_URL` 放 `EnvironmentFile=/etc/cliff/cliff.env`（0600，仅服务账号可读），不要写进 unit 或命令行；升级 = 替换二进制 + 重启（迁移自动）。
- PostgreSQL 与 cliff 同机时可在 unit 加 `After=postgresql.service` / `Wants=postgresql.service`；使用外部库时改为网络就绪依赖，并自行保证库可用与备份。
- 构建侧用 `make dist` 产出 `build/cliff-linux-amd64`（或 arm64）。
- 默认监听 127.0.0.1:8080；公网必须前置 TLS 反代（明文仅限内网，2026-11-29 决策）。

## 验证

- 备份/恢复实现后须补 Go 测试与手工演练：备份 → 删库/删文件 → 恢复 → 数据完整；损坏备份拒绝恢复；恢复后 `schema_migrations` 版本与二进制一致。
- serve 冒烟：health 信封（`status` + `version`）、SPA 回退、数据目录与日志创建（已存在于 server/store 测试）。
- 数据库不可达时 serve 快速失败，日志无 DSN 明文；可用错误密码/错误端口验证。
