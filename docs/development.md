# 开发环境与验收

## 构建（Windows 开发机）

```bash
export JAVA_HOME="D:/tools/jdk/microsoft-jdk-17.0.17+10"
export PATH="$JAVA_HOME/bin:/d/tools/nvm/v22.19.0:$PATH"   # 必须 node22，系统 node18 会致 vite crypto.hash 报错
export MAVEN_OPTS="-Dfile.encoding=UTF-8"
mvn -Pweb clean package -Dnpm.executable=D:/tools/nvm/v22.19.0/npm.cmd
```

- 前端单独构建：`cd frontend && "D:/tools/nvm/v22.19.0/node.exe" "D:/tools/nvm/v22.19.0/node_modules/npm/bin/npm-cli.js" run build`。
- 前端结构：`src/api/`（v1 信封、CSRF、加密、类型）、`src/modules/`（按页面分模块）、`src/stores/`（auth/books）、`src/router/`（history 模式）。`npm run build` 已含 vue-tsc --noEmit。
- Naive UI 用运行时 CSS-in-JS，CSP 的 `style-src` 必须保留 `'unsafe-inline'`（`script-src` 仍只允许 `'self'`）。
- Linux/通用环境：JDK 17 + Node 22 + `mvn -Pweb clean package` 即可。

## 本地运行与调试

- 启动 JAR：Linux/Git Bash 用 `bash scripts/run.sh`，Windows 用 `scripts\run.bat`（纯 cmd 入口，内部调 PowerShell，不依赖 Git Bash；参数/环境变量与 run.sh 一致：`--jar/--port/--data-dir/--dev`、`CLIFF_JAR/SERVER_PORT/CLIFF_DATA_DIR/JAVA_BIN/JAVA_OPTS`）。
- **`clean` 会删掉 `target/cp.txt`**。类路径方式起服务前必须再生：`mvn -q dependency:build-classpath -Dmdep.outputFile=target/cp.txt`，否则 `NoClassDefFoundError: ObjectMapper`。
- 本地 mock 服务（9090，不消耗真实额度）：
  `java -Dfile.encoding=UTF-8 -cp "target/classes;target/test-classes;$(cat target/cp.txt)" mockrunner.MockModelRunner --server.port=9090 --cliff.data-dir=.local/browser-data --spring.profiles.active=dev`
  - mock 模型端口是 **9099**：页面「模型设置」里把 Base URL 改为 `http://127.0.0.1:9099`、Key 填任意占位即可。MockModelRunner 的 MockGuardConfig 会放宽 SSRF 校验，普通启动仍禁止回环地址。
- 停服（Windows）：`PID=$(netstat -ano | grep ":9090" | grep LISTENING | awk '{print $5}' | head -1) && taskkill //PID $PID //T //F`。后台任务的 TaskStop 只杀 bash 包装，杀不掉 java。
- 只改前端时热刷新：`rm -rf target/classes/static && mkdir -p target/classes/static && cp -r frontend/dist/. target/classes/static/`；改后端类必须重启 java。
- API 调试：cookie jar 保存会话；`GET /api/v1/auth/csrf` 取 token，非 GET 带 `X-CSRF-TOKEN`；所有业务接口前缀 `/api/v1`，成功响应在 `data` 内。
- 测试额外账号：首账号后注册关闭，用 jdbc 直插 accounts（Argon2id hash，注入 PasswordEncoder 生成）+ `POST /api/v1/auth/login`。
- 关键请求加密（默认开启）：登录/注册/模型设置请求体由浏览器用服务端 X25519 公钥自动加密，无需口令或配置。`application-dev.yml` 默认关闭，故 `--dev` 本地运行走明文；需要本地验证加密链路时加环境变量 `CLIFF_TRANSPORT_ENCRYPTION=true`（优先级高于 dev 配置）。该加密只覆盖三个请求体，页面、Cookie 与其余 API 仍是明文，不能替代 TLS。

## 已知陷阱速查

- **shell 中文**：curl 内联 `-d '{中文}'` 会被码页损坏致 400；用 UTF-8 文件体 `--data-binary @file.json`。Python 控制台先 `export PYTHONIOENCODING=utf-8`。grep 日志加 `-a`。
- **Key 传递**：`KEY=$(powershell.exe -NoProfile -Command "[Environment]::GetEnvironmentVariable('DS_CLIFF','User')" | tr -d '\r\n')` 再以环境变量传子进程；**不要** `powershell | python - <<EOF`（heredoc 占用 stdin，管道丢失）。
- **EPUB**：目录页（首行 Table Of Contents/目录）、nav 项、封面短文档要跳过；XHTML 的 `<?xml?>` 声明会被 Swing HTML 解析器当正文，解析前剥离；编码嗅探按 XML 声明/meta charset（`Matcher.find()` 只能调一次，第二次找的是下一个匹配）；spine href 有相对路径与百分号编码两种坑。
- **Windows 文件锁**：Python `with sqlite3.connect()` 不关连接，用 `contextlib.closing`；删文件前释放占用句柄。
- **browser-use 验收**：二次确认现在是 Naive dialog，点击页面内「取消/确认」按钮即可，不再覆写 `window.confirm`；`wait_for` 的 text 须数组且按单节点匹配（跨节点组合文本会失败，用 snapshot 确认）；Vue 受控输入用 native setter + dispatch input。
- **multipart 中文文件名**在 Windows curl 下会乱码（仅显示问题，扩展名判断正常）。
- Jackson：避免 `ObjectNode.withArray`；record null 字段序列化后是 NullNode，AssertJ 断言用 `.isNull()`。

## 验收基线

- 全量 `mvn test` 全绿（当前 71 个）；`python scripts/test_backup.py`、`python scripts/test_restore.py` 共 6/6。
- 浏览器验收用 Qoder 自带浏览器（in-app browser，node_repl 驱动：`tab.ax` 设值/点击、`automation.snapshot` 取 uid 点击、`automation.evaluateScript` 断言、`tab.screenshot` 截图）走真实流程：注册/登录 → 导入（含 EPUB）→ 清洗 → 切章/校正 → 分析 → 故事板 → 知识库 → 报告/导出/删除；控制台零报错（导入前 /source 的 404 NO_SOURCE、未生成分析时章节分析的 404 属预期）。需视口仿真（如 390px 移动端）时改用 headless Chrome CDP 脚本。
- 深链接刷新：在 `/books/{id}` 直接刷新必须仍进入工作区（SpaController 回退 + 会话 Cookie）；退出后登录页首个请求不应出现 CSRF 403。
- 真实书素材：《食南之徒》EPUB（用户本机 `F:/documentes/电子书/小说/马伯庸/`），基准约 17.4 万字、16 章；用真实 Key 跑分析前控制章数与预算，花费要报告。
- 性能基线：500 章导出 <5s，百万字搜索 <500ms（ReportIntegrationTest / ManuscriptIntegrationTest）。
- 里程碑节奏：PRD 同步 → 后端+集成测试 → 前端+浏览器验收 → 全量构建 → 中文 message 提交。