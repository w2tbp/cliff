# 开发环境与验收

## 工具链

- Go 1.26+；`gofmt` 为唯一格式标准，`go vet ./...` 零告警。
- **GOPROXY 必须设置**（本机 proxy.golang.org 的 IPv6 不可达）：
  `export GOPROXY=https://goproxy.cn,direct`（按命令传入，不改全局 go env）。
- 前端构建必须 Node 22（系统 Node 18 会让 Vite 的 `crypto.hash` 报错）：
  `D:/tool/nvm/v22.15.1`。仅构建前端时需要 Node，运行服务只需要 Go 二进制。

## 构建

```bash
export GOPROXY=https://goproxy.cn,direct
make build      # 本机开发二进制：先构建前端再内嵌
make dist       # 发布产物：交叉编译 linux/amd64、linux/arm64、windows/amd64 到 build/
```

- `internal/webui/dist` 与 `build/` 为构建产物，不入库。
- 全新环境先 `make web`（或 `make build`）生成 dist，裸 `go build` / `go test ./...` 才能编译。
- 未安装 make 时：先 `cd web && npm run build`，再 `go build -ldflags "-X main.version=dev" -o cliff .`；交叉编译用 `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o build/cliff-linux-amd64 .`（arm64 同理）。
- 测试：`CLIFF_TEST_DATABASE_URL=… go test ./...`；提交前验证门：`gofmt -l .` 无输出、`go vet ./...`、全量测试绿。

## 本地 PostgreSQL

服务与测试都需要 PostgreSQL 14+。初始化示例（账号/库名可换，密码只放本地环境变量）：

```bash
sudo -u postgres psql -c "CREATE ROLE cliff LOGIN PASSWORD 'change-me'"
sudo -u postgres createdb -O cliff cliff
sudo -u postgres createdb -O cliff cliff_test
export CLIFF_DATABASE_URL='postgres://cliff:change-me@127.0.0.1:5432/cliff?sslmode=disable'
export CLIFF_TEST_DATABASE_URL='postgres://cliff:change-me@127.0.0.1:5432/cliff_test?sslmode=disable'
```

- 本机 peer 认证也可用 Unix socket：`postgres:///cliff_test?host=/var/run/postgresql`（需角色与 OS 用户同名）。
- `store.Open` 启动时自动建 `schema_migrations` 并应用 0001–0011，无需手工建表。
- 测试按测试创建独立 schema 并 `DROP SCHEMA ... CASCADE`，同一测试库可重复运行；账号需能建 schema。
- 数据库连接串只通过 `CLIFF_DATABASE_URL` / `CLIFF_TEST_DATABASE_URL` 或 `-database-url` 传入，不要提交到仓库；启动日志会对密码脱敏。

## 审计字段验证

- [internal/store/audit_test.go](../internal/store/audit_test.go) 覆盖 0010：在 0001–0009 结构上造旧数据后应用 0010，断言 14 张表的回填结果；同时验证账号删除 `SET NULL` 与时间列默认值。
- 各域测试覆盖每张表的创建/更新 actor 与时间断言；后台任务 actor 由 analysis/storyboard 测试覆盖（任务 `owner_id` 作为 actor）。
- 手工抽查（开发库）：
  ```sql
  SELECT id, created_by, updated_by, created_at, updated_at FROM books ORDER BY row_seq DESC LIMIT 5;
  SELECT id, created_by, updated_by FROM analysis_tasks ORDER BY created_at DESC LIMIT 5;
  ```
  预期：HTTP 写入 actor = 当前登录账号；后台任务 actor = 任务归属账号；`accounts.created_by/updated_by` 为 NULL。

## 备份与恢复

备份依赖外部 PostgreSQL 客户端工具：`pg_dump` / `pg_restore` 必须已安装，且版本不低于数据库服务器（PostgreSQL 14+）；工具不在 cliff 二进制内。找不到工具时会直接报「未找到 pg_dump…」并退出。

```bash
# 一体化备份：PostgreSQL 自定义格式转储 + private/model.key + manifest，tar.gz 打包
./cliff backup -o /secure/backups/cliff-$(date +%F).tar.gz

# 恢复：先停服；目标库为空可直接恢复，非空必须 --force
./cliff restore /secure/backups/cliff-2026-12-06.tar.gz --force
```

- 备份归档含数据库（全部用户内容）与模型主密钥，属于敏感数据，必须加密存储并限制访问权限；日志默认不进入归档。
- 恢复会先校验 manifest 的格式版本、文件清单、大小与 SHA-256，再检查服务锁与目标库是否为空；恢复后核对 `schema_migrations` 与归档记录一致，`model.key` 以 0600 落盘。
- 数据目录只有 `private/model.key` 与 `logs/`。

## 本地运行与调试

- 启动：`CLIFF_DATABASE_URL=… ./cliff serve -data-dir .local/dev-data -addr 127.0.0.1:9090`（flag 覆盖环境变量，含 `-database-url`）。
- 环境变量：`CLIFF_DATABASE_URL`、`CLIFF_DATA_DIR`、`CLIFF_BIND_ADDRESS`（默认 127.0.0.1）、`SERVER_PORT`（默认 8080）、`CLIFF_REGISTRATION_OPEN`、`CLIFF_TRANSPORT_ENCRYPTION`。
- 停服（Windows）：`PID=$(netstat -ano | grep ":9090" | grep LISTENING | awk '{print $5}' | head -1) && taskkill //PID $PID //T //F`。后台任务的 TaskStop 只杀 bash 包装，杀不掉进程本身。
- 本地免费用模型联调：实现 `internal/ai` 后提供 httptest 式假端点（测试用）；手工联调可在「系统配置 → 模型设置」里填任意占位 Key + 本地假端点（EndpointGuard 对显式白名单放行）。
- API 调试：cookie jar 保存会话；`GET /api/v1/auth/csrf` 取 token，非 GET 带 `X-CSRF-TOKEN`；所有业务接口前缀 `/api/v1`，成功响应在 `data` 内。
- 关键请求加密默认开启：登录/注册/模型设置请求体由浏览器自动加密；`CLIFF_TRANSPORT_ENCRYPTION=false` 走明文便于 curl 调试。该加密只覆盖三个请求体，页面、Cookie 与其余 API 仍是明文，不能替代 TLS。

## 已知陷阱速查

- **shell 中文**：curl 内联 `-d '{中文}'` 会被码页损坏致 400；用 UTF-8 文件体 `--data-binary @file.json`。Python 控制台先 `export PYTHONIOENCODING=utf-8`。grep 日志加 `-a`。
- **Key 传递**：`KEY=$(powershell.exe -NoProfile -Command "[Environment]::GetEnvironmentVariable('DS_CLIFF','User')" | tr -d '\r\n')` 再以环境变量传子进程；**不要** `powershell | python - <<EOF`（heredoc 占用 stdin，管道丢失）。
- **EPUB**：目录页（首行 Table Of Contents/目录）、nav 项、封面短文档要跳过；XHTML 的 `<?xml?>` 声明要剥离；编码嗅探按 XML 声明/meta charset；spine href 有相对路径与百分号编码两种坑。
- **PostgreSQL 未就绪**：`connection refused` / `database ... does not exist` 先查 5432 监听、库与角色；测试另需 `CLIFF_TEST_DATABASE_URL`，缺失时测试会直接失败并提示。服务进程与测试连接需在结束时关闭，避免残留连接占满 `max_connections`。
- **浏览器验收（Qoder 自带浏览器）**：node_repl 驱动 `tab.ax` 设值/点击、`automation.snapshot` 取 uid 点击、`automation.evaluateScript` 断言、`tab.screenshot` 截图；二次确认是 Naive dialog，点页面内按钮；`wait_for` 的 text 须数组且按单节点匹配；Vue 受控输入用 native setter + dispatch input。**Browser 面板必须保持可见**：面板隐藏时渲染器暂停（`document.visibilityState=hidden`、rAF 不执行），截图与 Naive 弹窗开关过渡都会卡住。
- **multipart 中文文件名**在 Windows curl 下会乱码（仅显示问题，扩展名判断正常）。
- **推理模型 token**：reasoning_tokens 计入 max_tokens；输出预算 ≥16384，`finish_reason=length` 单独上报（见 [LESSONS.md](../LESSONS.md)）。

## 验收基线

- `gofmt -l .` 无输出；`go vet ./...`、`CLIFF_TEST_DATABASE_URL=… go test ./...` 全绿（用例数随实现增长，以全绿为准）。
- 浏览器验收用 Qoder 自带浏览器走真实流程：注册/登录 → 左侧导航切换（拆书 / 灵感碎片 / 三词小说 / 系统配置）→ 导入（含 EPUB）→ 清洗 → 切章/校正 → 分析 → 故事板（分组/泳道/侧栏编辑/反馈重跑）→ 删除；灵感碎片：左侧「灵感碎片」→ 记录 → 编辑 → 标签筛选 → 删除；三词小说：左侧「三词小说」→ 抽取题目 → 写作并保存 → 卡片查看 → 编辑正文 → 删除（无模型 Key 时验证提示）；系统配置：账号信息 + 模型设置；登录页与页脚显示构建版本（与 `/api/v1/health` 一致）；≤960px 视口验证汉堡抽屉可开关、页面无横向溢出。控制台零报错（导入前 /source 的 404 NO_SOURCE、未生成分析时故事板的 409 ANALYSIS_REQUIRED、未配置 Key 时出题的 400 NO_MODEL_KEY 属预期）。需视口仿真（如 390px 移动端）时改用 headless Chrome CDP 脚本并说明。
- 深链接刷新：在 `/books/{id}` 直接刷新必须仍进入工作区；退出后登录页首个请求不出现 CSRF 403。
- 真实书素材：《食南之徒》EPUB（用户本机 `F:/documentes/电子书/小说/马伯庸/`），基准约 17.4 万字、16 章；用真实 Key 跑分析前控制章数与预算，花费必须报告。
- 性能门槛：百万字切章 <5s；看板 1000 场景内渲染 <2s。
- 里程碑节奏：契约同步 → 后端 + 集成测试 → 前端 + 浏览器验收 → 全量构建 → 中文 message 提交。
