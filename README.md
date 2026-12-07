# Cliff · 创作工作台

面向创作者的私有 Web 工作台：一边**拆书**（导入原著 → 清洗切章 → 逐章场景分析 → 故事板），一边用**灵感碎片**留住闪念。拆书负责读懂故事的结构，灵感碎片负责攒下自己的素材。

**先做个垃圾出来，别想着一次成功**

2026-12-03 起拆书范围收缩为**故事板单交付**：全书报告与导出、人物/伏笔知识库、全文搜索、独立章节分析页、模型切章建议不在本期。2026-12-04 产品升级为创作工作台，导航调整为左侧「拆书 / 灵感碎片 / 系统配置」；灵感碎片作为独立模块落地，大纲生成为后续模块。

## 当前状态

**Go 全栈已完成重写**（单 Go 二进制 + 内嵌 Vue SPA + PostgreSQL）：认证、书籍与导入、清洗切章、场景分析、故事板、灵感碎片、系统配置与前端均已落地；原文与工作文本已入库，`backup`/`restore` 提供一体化备份恢复。

## 功能（本期目标）

- **导入**：`.txt` / `.md` / `.epub`，单文件 ≤ 20 MiB；自动识别 UTF-8 / GBK / GB18030；EPUB 按 spine 提取正文并跳过目录、导航与封面。
- **清洗与切章**：清洗规则先预览后执行（apply 会清空章节）；规则切章；章节合并、拆分、改题、排序、删除；章节阅读与跳转定位。
- **场景分析（BYOK）**：每章一次融合调用，产出场景切分与场景拆解；规则边界强制、模型锚点细分、跨章悬空/承上合并；超 12000 字分批；预算、取消、重试、花费累计；按章可带反馈重跑。
- **故事板**：全书一次泳道标注（1–8 条剧情线）；泳道按故事顺序对齐、支持全屏；连续场景可合并为卡、拆组、命名；卡片侧栏完整拆解与逐字证据，文本字段可编辑，quote/边界/类型只读。
- **灵感碎片**：账号级闪念记录（正文 ≤2000 字、≤8 个标签）；快速记录、编辑、删除与前端搜索/标签筛选，零模型调用，不参与拆书主线。
- **系统配置**：账号信息与 BYOK 模型设置；模型候选列表按账号维护，Key 加密保存、只回显掩码。
- **创作工作台外壳**：左侧导航（拆书 / 灵感碎片 / 系统配置），窄屏折叠为抽屉；登录页与主界面页脚展示构建版本。
- **私有与安全**：入口与接口双重鉴权，书籍严格归属校验；原文、工作文本与业务/分析数据全部存 PostgreSQL，数据目录只保留 `private/model.key` 与日志；删书级联清除原文与缓存；DeepSeek Key 加密存储、只回显掩码。

## 技术栈

Go 1.26+（stdlib net/http、pgx/v5）· PostgreSQL 14+ · Vue 3 + TypeScript + Vite + Vue Router + Pinia + Axios + Naive UI（主题覆盖）· DeepSeek（BYOK）；单二进制 + 外部 PostgreSQL + systemd 部署。

## 开发与运行

```bash
export GOPROXY=https://goproxy.cn,direct
make build        # 构建 cliff 二进制（先构建前端再内嵌产物）
make dist         # 交叉编译发布产物到 build/（linux/amd64、linux/arm64、windows/amd64）
export CLIFF_DATABASE_URL='postgres://cliff@127.0.0.1:5432/cliff?sslmode=disable'
./cliff serve -data-dir .local/dev-data -addr 127.0.0.1:9090
./cliff backup -o /path/to/cliff-backup.tar.gz
./cliff restore /path/to/cliff-backup.tar.gz --force   # 先停服；非空库需显式 --force
```

备份依赖与数据库同版本或更新版本的 `pg_dump`/`pg_restore`（PostgreSQL 14+）。归档含数据库与模型密钥，属于敏感数据，请加密存储。

启动前需准备 PostgreSQL 14+ 数据库并设置 `CLIFF_DATABASE_URL`（或 `-database-url`）；前端构建需要 Node 22（系统 Node 18 会让 Vite 报错）。数据库初始化、测试、环境变量与已知陷阱详见 [docs/development.md](docs/development.md)。

## 文档

- [docs/PRD.md](docs/PRD.md)：需求索引与已确认决策（本地维护，不纳入 git）。
- [docs/architecture.md](docs/architecture.md)：系统架构、数据流、AI 运行形态与安全架构。
- [docs/subsystems/](docs/subsystems/README.md)：各子系统工程契约。
- [AGENTS.md](AGENTS.md)：在本仓库工作的代理与开发者必读（规则、安全红线、工作流）。
