# Cliff · 拆书工作台

把一本小说读薄、读透的私有 Web 工具：导入原著 → 清洗切章 → 逐章场景分析 → **故事板**。故事板按剧情线分泳道、按故事顺序对齐，卡片展示场景冲突与情感转换；AI 只做场景拆解与泳道标注，其余为确定性聚合与人工校正。

2026-12-03 起产品范围收缩为**故事板单交付**：全书报告与导出、人物/伏笔知识库、全文搜索、独立章节分析页、模型切章建议不在本期。堆肥堆（灵感碎片管理）已作为独立模块落地，大纲生成为后续模块。

## 当前状态

**Go 全栈已完成重写**（单 Go 二进制 + 内嵌 Vue SPA + SQLite）：认证、书籍与导入、清洗切章、场景分析、故事板、灵感碎片与前端均已落地；`backup`/`restore` 子命令暂为占位。

## 功能（本期目标）

- **导入**：`.txt` / `.md` / `.epub`，单文件 ≤ 20 MiB；自动识别 UTF-8 / GBK / GB18030；EPUB 按 spine 提取正文并跳过目录、导航与封面。
- **清洗与切章**：清洗规则先预览后执行（apply 会清空章节）；规则切章；章节合并、拆分、改题、排序、删除；章节阅读与跳转定位。
- **场景分析（BYOK）**：每章一次融合调用，产出场景切分与场景拆解；规则边界强制、模型锚点细分、跨章悬空/承上合并；超 12000 字分批；预算、取消、重试、花费累计；按章可带反馈重跑。
- **故事板**：全书一次泳道标注（1–8 条剧情线）；泳道按故事顺序对齐、支持全屏；连续场景可合并为卡、拆组、命名；卡片侧栏完整拆解与逐字证据，文本字段可编辑，quote/边界/类型只读。
- **灵感碎片**：账号级闪念记录（正文 ≤2000 字、≤8 个标签）；快速记录、编辑、删除与前端搜索/标签筛选，零模型调用，不参与拆书主线。
- **私有与安全**：入口与接口双重鉴权，书籍严格归属校验；原文与分析数据仅存私有数据目录；书籍可彻底删除（含文件与缓存）；DeepSeek Key 加密存储、只回显掩码。

## 技术栈

Go 1.26+（stdlib net/http、modernc.org/sqlite）· Vue 3 + TypeScript + Vite + Vue Router + Pinia + Axios + Naive UI（主题覆盖）· DeepSeek（BYOK）；单二进制 + systemd 部署。

## 开发与运行

```bash
export GOPROXY=https://goproxy.cn,direct
make build        # 构建 cliff 二进制（先构建前端再内嵌产物）
make dist         # 交叉编译发布产物到 build/（linux/amd64、linux/arm64、windows/amd64）
./cliff serve -data-dir .local/dev-data -addr 127.0.0.1:9090
```

前端构建需要 Node 22（系统 Node 18 会让 Vite 报错）；构建、测试、环境变量与已知陷阱详见 [docs/development.md](docs/development.md)。

## 文档

- [docs/PRD.md](docs/PRD.md)：需求索引与已确认决策（本地维护，不纳入 git）。
- [docs/architecture.md](docs/architecture.md)：系统架构、数据流、AI 运行形态与安全架构。
- [docs/subsystems/](docs/subsystems/README.md)：各子系统工程契约。
- [AGENTS.md](AGENTS.md)：在本仓库工作的代理与开发者必读（规则、安全红线、工作流）。
