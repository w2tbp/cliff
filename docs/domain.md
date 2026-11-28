# 业务领域模型

## 核心概念

### Book（书籍）
用户导入的一本原著。归属唯一账号；标题必填 ≤120 字，作者可空 ≤80 字。删除书籍 = 彻底删除（数据行 + 文件 + 缓存）。

### Source（原文来源）
一本书一条 source。原始字节永久保留（original.bin），工作文本（working.txt）是清洗/切章/章节操作的唯一对象。重复导入需显式 replace，会清空章节。

### Chapter（章节）
working.txt 上的一段偏移区间（start_offset/end_offset），不单独存正文。属性：position、title、confidence（high/medium/low/manual）、abnormal（TOO_SHORT/TOO_LONG/编号乱序等）。支持合并、拆分、改题、排序、删除——全部是偏移与 working.txt 的重写操作，必须保持偏移连续且总和等于文本长度。

### AnalysisTask（分析任务）
一次全书拆解的持久任务：预算上限、进度、token 与花费累计、取消/重试。逐章产出 ChapterAnalysis。

### ChapterAnalysis（章节分析）
结构化 JSON，字段（prompt 版本 chapter-v1）：
- summary（≤200 字）、function（铺垫|推进|转折|高潮|收束|过渡 六选一）、viewpoint
- events（3–8 条）：content + **claimType** + quote
- characters：name + note + quote
- conflict（可 null）、emotion（from/to/trigger）、hook（可 null，strength 1–5）

**claimType 三级**：fact=原文可直接确认；inference=意图/因果推断；evaluation=主观评价。推断不得标 fact。
**quote 证据**：原文逐字连续短句 ≤50 字，不得改写/拼接；无证据置 null。

### Character（人物档案）
书内唯一名字；别名列表、身份描述、出场章聚合、状态变化。用户可确认、编辑、合并（merged_into）、删除。P0 只做基础档案 + 状态变化，**关系网络是 P1**。

### Foreshadow（伏笔）
来源：章末钩子生成的疑似条目（origin=ai, status=pending）或用户手工补充（origin=user）。生命周期：pending → confirmed / rejected；confirmed 后可编辑、改归属章节；rejected 不再作为疑似展示。**P0 不做自动回收判断与追踪（P1）**。chapter_id 可空（章节被删后保留为"未关联章节"条目）。

### Report（全书报告）
有效结果的确定性聚合：阶段摘要（固定 20 章/阶段，分卷字段 P1）、人物出场、伏笔线索、功能弧线、钩子分布、结论。整份可编辑（report_edits 覆盖式），可导出 Markdown/JSON（默认不含 quote 与原文摘录，rich 选项包含）。

## 业务规则（不可违反）

1. **有效结果优先**：人工校正 > AI 结果；知识库与报告只基于有效结果聚合，聚合路径零模型调用。
2. **AI 生成内容必须可编辑、可追溯**：保留 raw_response 与原文证据（quote）；用户确认前不覆盖已有内容（校正与 AI 结果分层存储）。
3. **失效传播**：原文变化使下游分析缓存失效；编辑带基线（content_sha/updated_at）防冲突。
4. **清洗重置切章**：清洗后必须重新切章；分析与知识库条目保留为未关联状态。
5. **注册语义**：首个账号注册成功后注册关闭；单用户私有工具定位。
6. **归属隔离**：任何书籍数据接口先校验归属；他人资源 403，不存在 404。
7. **成本受控**：分析前预估、可设预算、可取消；花费对用户的报告必须真实累计。

## 范围边界（已确认决策，详见 PRD）

- P0 已交付：导入（TXT/MD/EPUB）→ 清洗切章 → 章节分析 → 人物/伏笔知识库 → 报告/导出/删除恢复。
- P1（当前阶段）：人物关系网络、世界观、人物弧光、主线/支线、伏笔追踪、时间线、情绪/爽点/钩子曲线、技法分析、文风卡、混合检索与追问、资产包、分卷字段、DOCX 导出。
- P2：创作方法库、技法卡片、跨书知识库、双书对比、服务创作模块。
- 本期不做：大纲、正文写作、审稿、协作。