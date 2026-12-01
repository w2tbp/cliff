# Cliff · 拆书工作台

把一本小说读薄、读透：导入原著，清洗切章，用大模型逐章拆解事件、人物、冲突与钩子，沉淀为人物/伏笔知识库，最终聚合出可编辑、可导出的全书报告。面向小说与网文创作者的私有 Web 工具。

## 功能（P0 已交付）

- **导入**：`.txt` / `.md` / `.epub`，单文件 ≤ 20 MiB；文本自动识别 UTF-8 / GBK / GB18030，可手动指定；EPUB 按 spine 顺序提取正文，自动跳过目录、导航与封面。
- **清洗与切章**：广告/水印/网址规则先预览后执行；规则切章（第 N 章/回/节、卷、序章、楔子、番外）+ 模型兜底切章；章节合并、拆分、改题、排序、删除，全文搜索定位。
- **AI 拆解（BYOK）**：自带 DeepSeek Key，服务端加密存储、接口只回显掩码；逐章输出摘要、事件（事实/推断/评价分级 + 原文证据）、人物、冲突、情绪弧线、章末钩子；持久化任务，支持预算上限、取消与失败重试。
- **知识库**：人物档案与状态变化、疑似伏笔确认/否定/编辑/改归属；人工校正优先于 AI 结果，改动自动使下游分析失效。
- **报告与导出**：全书报告基于有效结果确定性聚合（不额外消耗模型），阶段摘要、人物出场、伏笔线索、功能弧线与钩子分布；可编辑，导出 Markdown / JSON（可选含证据与原文摘录）。
- **私有与安全**：入口与接口双重鉴权，书籍严格归属校验；原文与分析数据仅存私有数据目录；书籍可彻底删除（含文件与缓存）。

后续版本（P1）规划见 [docs/PRD.md](docs/PRD.md) 第 6 节：人物关系网络、伏笔追踪、情绪/爽点曲线、文风卡、交互式追问等。

## 技术栈

Java 17 · Spring Boot 3.5 · SQLite · Vue 3 + TypeScript + Vite + Vue Router + Pinia + Naive UI · DeepSeek（BYOK）

## 快速开始

要求：JDK 17+、Node.js 22+、Maven 3.9+。

```bash
# 构建（内嵌前端，产出 target/cliff.jar）
mvn -Pweb clean package

# 本机调试运行（仅监听 127.0.0.1:8080）
bash scripts/run.sh --dev
# Windows（cmd/PowerShell，不依赖 Git Bash）
scripts\run.bat --dev
```

浏览器打开 `http://127.0.0.1:8080`：注册首个账号（此后注册自动关闭）→ 新建书籍 → 导入原文 → 清洗切章 → 在「模型设置」填入自己的 DeepSeek Key → AI 拆解 → 知识库 → 报告与导出。

仅开发前端时：`cd frontend && npm install && npm run dev`。

## 生产部署（Linux + systemd）

要求：Java 17+、Python 3.9+、systemd。

```bash
# 注册系统服务（安装到 /opt/cliff，创建 cliff 账号、主服务与每日备份 timer）
sudo bash scripts/install-service.sh --jar /path/to/cliff.jar --port 8080 --data-dir /var/lib/cliff

# 或手动运行
bash scripts/run.sh --jar /path/to/cliff.jar --port 8080 --data-dir /var/lib/cliff
```

默认允许明文 HTTP，仅限可信内网使用；公网访问请自行在前置代理配置 HTTPS。登录、注册与模型设置的请求体默认使用 X25519 密钥交换 + AES-256-GCM 应用层加密，浏览器自动完成，无需配置；该功能只保护这三个请求体，不能替代 TLS。本地调试如需关闭，启动前设置 `CLIFF_TRANSPORT_ENCRYPTION=false`。

### 备份与恢复

```bash
# 手动备份（默认保留 7 天）
python3 scripts/backup.py --data-dir /var/lib/cliff --backup-dir /var/backups/cliff --keep-days 7

# 恢复（--archive 省略时用最新备份；--overwrite 允许覆盖非空数据目录）
python3 scripts/restore.py --backup-dir /var/backups/cliff --data-dir /var/lib/cliff
```

## 测试

```bash
mvn test                        # 全部集成测试（随机端口 + 临时数据目录）
python3 scripts/test_backup.py  # 备份脚本测试
python3 scripts/test_restore.py # 恢复脚本测试
```

## 项目结构

```
src/main/java/com/cliff/
  auth/        账号、会话与鉴权
  book/        书籍管理与归属校验
  manuscript/  导入（含 EPUB 解析）、清洗、切章、阅读与搜索
  model/       BYOK 模型设置、SSRF 防护、DeepSeek 客户端
  analysis/    分析任务、预算控制、章节结构化输出与校验
  knowledge/   人物/伏笔知识库与校正
  report/      全书报告聚合、编辑与导出
  storage/     私有存储与 SQLite
frontend/      Vue 3 工作台
scripts/       运行、systemd 注册、备份与恢复
docs/PRD.md    产品需求与已确认决策
AGENTS.md      AI 代理/开发者工作指引（构建陷阱、安全红线、架构约束）
```

## 文档

- [docs/PRD.md](docs/PRD.md)：产品需求、分期范围与验收标准。
- [AGENTS.md](AGENTS.md)：在本仓库工作的代理与开发者必读——构建命令、安全红线、架构约束与已知陷阱。