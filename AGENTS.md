# AGENTS.md — Cliff 拆书系统开发指引

本文件面向在本仓库工作的 AI 代理与新加入的开发者。先读本文件，再动代码。

## 1. 项目概况

- 定位：小说逆向工程 / 拆书工具。导入原著 → 清洗切章 → DeepSeek 章节级分析 → 人物/伏笔知识库 → 全书报告与导出。
- 技术栈：Java 17 + Spring Boot 3.5（Maven，`-Pweb` 打包内嵌前端）；Vue 3 + TypeScript + Vite（`frontend/`）；SQLite（Spring JDBC，无 ORM）；DeepSeek BYOK（用户自带 Key）。
- 部署：单 JAR + systemd，生产机 Ubuntu 26.04（2 核 4 线程 / 18 GiB / OpenJDK 17），默认端口 8080；`scripts/install-service.sh`、`scripts/run.sh`；`scripts/backup.py` / `restore.py` 本地备份保留 7 天。
- 进度：P0（M1–M5）已全部交付并通过真实书验收；当前进入 **第二阶段（P1）**。需求以 `docs/PRD.md` 为准，P1 清单见其第 6.1 节。
- 目录：`src/main/java/com/cliff/{auth,book,manuscript,model,analysis,knowledge,report,storage,web,config}`；测试在同包路径下；`src/test/java/mockrunner/MockModelRunner.java` 是本地 mock 模型服务入口。

## 2. 构建与本地运行（Windows 开发机）

```bash
export JAVA_HOME="D:/tools/jdk/microsoft-jdk-17.0.17+10"
export PATH="$JAVA_HOME/bin:/d/tools/nvm/v22.19.0:$PATH"   # 必须 node22，系统 node18 会致 vite crypto.hash 报错
export MAVEN_OPTS="-Dfile.encoding=UTF-8"
mvn -Pweb clean package -Dnpm.executable=D:/tools/nvm/v22.19.0/npm.cmd
```

- 前端单独构建：`cd frontend && "D:/tools/nvm/v22.19.0/node.exe" "D:/tools/nvm/v22.19.0/node_modules/npm/bin/npm-cli.js" run build`。
- **`clean` 会删掉 `target/cp.txt`**。用类路径方式起服务前必须再生：`mvn -q dependency:build-classpath -Dmdep.outputFile=target/cp.txt`，否则 `NoClassDefFoundError: ObjectMapper`。
- 本地 mock 服务（9090）：
  `java -Dfile.encoding=UTF-8 -cp "target/classes;target/test-classes;$(cat target/cp.txt)" mockrunner.MockModelRunner --server.port=9090 --cliff.data-dir=.local/browser-data --spring.profiles.active=dev`
- 停服（Windows）：`PID=$(netstat -ano | grep ":9090" | grep LISTENING | awk '{print $5}' | head -1) && taskkill //PID $PID //T //F`。后台任务的 TaskStop 只杀 bash 包装，杀不掉 java。
- 只改前端时热刷新：`rm -rf target/classes/static && mkdir -p target/classes/static && cp -r frontend/dist/. target/classes/static/`；改后端类必须重启 java。
- 测试：`mvn test`（全量集成测试， RANDOM_PORT + 临时数据目录）；备份脚本测试 `python scripts/test_backup.py`、`python scripts/test_restore.py`。

## 3. 安全红线（不可违反）

1. **DeepSeek Key 保密**：真实 Key 只存在于用户环境变量 `DS_CLIFF`。不得把 Key 打印到输出/日志、写入明文文件、提交 git；验证时只报告长度与前缀。读取模式：
   `KEY=$(powershell.exe -NoProfile -Command "[Environment]::GetEnvironmentVariable('DS_CLIFF','User')" | tr -d '\r\n')`，再以环境变量传给子进程。**不要**用 `powershell | python - <<EOF`——heredoc 占用 stdin，管道里的 Key 会丢。
2. **不明文传输密码等敏感信息**：HTTPS 暂未配置（用户明确暂缓），但密码必须哈希存储（BCrypt）、会话走 HttpOnly Cookie，任何接口不得回显密码/Key。模型设置中的 Key 服务端加密存储、接口只回显掩码。
3. SSRF：模型 baseUrl 必须过 `ModelEndpointGuard`（禁内网/回环/重定向）。
4. 用户原文与分析数据只存私有数据目录（`cliff.data-dir` 下 `private/`），不进静态资源、不进日志（日志零书名残留是验收项）。
5. 越权防护：所有书籍相关接口先 `books.get(ownerId, bookId)` 校验归属（他人 403、不存在 404）。

## 4. Git 与本地配置约定

- 提交 message 用中文，格式如 `feat: 完成EPUB导入支持的开发`、`fix: 修复…`、`docs: …`。
- 机器专属本地配置一律 gitignore 不提交：`.local/`、`/config/`、`application-local.*`、`*.db`、`*.log` 等已在 `.gitignore`；新增本地文件先确认不会被误提交。
- 未经用户要求不 push、不改 git config、不 amend 已提交历史。

## 5. 架构约束（改代码前必读）

- **报告/知识库是确定性聚合，零新增模型调用**：基于"有效结果"（人工校正优先于 AI），不得在聚合路径里调模型。
- **失效传播**：章节内容/校正变化要使下游分析失效（cache_key = sha(原文) + prompt 版本）；清洗 apply 会 `DELETE chapters` 并置 `split_at=NULL`，必须重新切章。
- `chapter_analyses` / `knowledge_*` 的 `chapter_id` **无外键**：章节删除后残留行按"未关联章节"展示（显示层判断 `chapterId && chapterTitle`），不要靠外键级联。
- 分析 prompt 有版本号（`AnalysisPrompts.CHAPTER_VERSION`）；改 prompt 必须升版本，否则缓存不失效。
- 结构化输出：服务端 JSON 校验 + 失败回传模型修复（≤2 次）；前端 TS 类型不代替服务端校验。
- 成本控制：不是每章调全部分析器；能合并的合并、能条件触发的条件触发（PRD 7.1）。预算控制与取消/重试语义见 `AnalysisService`。
- Jackson：避免 `ObjectNode.withArray`（版本兼容问题）；record null 字段序列化后是 NullNode，断言用 `.isNull()`。

## 6. 第二阶段（P1）范围与注意事项

P1 清单（PRD 6.1，按依赖排序建议）：

| 能力 | 依赖 | 注意点 |
| --- | --- | --- |
| 人物关系网络 | 人物档案 + 事件 | P0 只有基础档案+状态变化；关系需新分析器或章节 prompt 升版，注意缓存失效 |
| 世界观设定 / 人物弧光 / 时间线 | 章节分析 + 事件 | 优先复用已有结构化数据做确定性聚合，确需模型时条件触发 |
| 主线/支线、剧情转折 | 章节功能 + 事件 | 转折依赖 function 字段（六选一），勿改枚举而不升 prompt 版本 |
| 伏笔追踪（埋设/推进/回收/逾期） | 已确认伏笔 | P0 不做自动回收；追踪只能基于用户确认后的伏笔对象 |
| 情绪/爽点/钩子曲线 | 章节情绪 + 评价 | 确定性聚合即可，零模型调用；分卷字段 P1 才引入（P0 固定 20 章/阶段） |
| 技法分析、文风卡与约束 | 原文 + 章节分析 | 关键章节或抽样，控制成本；文风定量指标可本地统计 |
| 混合检索与交互式追问 | 知识库 + 检索 | 追问是新增模型调用路径，必须走预算/ BYOK / SSRF 同一套防护 |
| 资产包、DOCX 导出 | 上述结果 | P0 导出只有 Markdown；DOCX 需新依赖，注意生产机离线部署 |

通用注意：
- 新分析器一律继承现有任务框架（持久化任务、预算、取消/重试、raw_response 留档），不要另起调用链。
- 推理模型（deepseek-flash 等）的 reasoning_tokens 计入 max_tokens；`MAX_OUTPUT_TOKENS=16384` 是踩坑后的值，新分析器输出预算宁大勿小，并处理 `finish_reason=length`。
- 每个里程碑沿用 P0 节奏：PRD 同步 → 后端+集成测试 → 前端+浏览器验收 → 全量构建 → 中文 message 提交。

## 7. 已知陷阱速查

- **shell 中文**：curl 内联 `-d '{中文}'` 会被码页损坏致 400；用 UTF-8 文件体 `--data-binary @file.json`。Python 控制台先 `export PYTHONIOENCODING=utf-8`。grep 日志加 `-a`。
- **EPUB**：目录页（首行 Table Of Contents/目录）、nav 项、封面短文档要跳过；XHTML 的 `<?xml?>` 声明会被 Swing HTML 解析器当正文，解析前剥离；编码嗅探按 XML 声明/meta charset（`Matcher.find()` 只能调一次，第二次找的是下一个匹配）；spine href 有相对路径与百分号编码两种坑。
- **Windows 文件锁**：Python `with sqlite3.connect()` 不关连接，用 `contextlib.closing`；删文件前释放占用句柄。
- **注册语义**：首个账号注册成功后注册关闭（`registrationAllowed=false`）；测试额外账号用 jdbc 直插 accounts + login。
- **browser-use 验收**：每次 navigate 后覆写 `window.confirm = () => true`；`wait_for` 的 text 须数组且按单节点匹配（跨节点组合文本会失败，用 snapshot 确认）；Vue 受控输入用 native setter + dispatch input。
- **multipart 中文文件名**在 Windows curl 下会乱码（仅显示问题，扩展名判断正常）。

## 8. 验收基线

- 全量 `mvn test` 必须全绿（当前 56 个）；备份/恢复脚本测试 6/6。
- 浏览器验收走真实流程：注册/登录 → 导入（含 EPUB）→ 清洗 → 切章/校正 → 分析 → 知识库 → 报告/导出/删除；控制台零报错。
- 真实书测试素材：《食南之徒》EPUB（用户本机 `F:/documentes/电子书/小说/马伯庸/`），转换基准约 17.4 万字、16 章；用真实 Key 跑分析前控制章数与预算，花费要报告。
- 性能基线：500 章导出 <5s，百万字搜索 <500ms（见 ReportIntegrationTest / ManuscriptIntegrationTest）。