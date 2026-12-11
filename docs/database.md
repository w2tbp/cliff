# 数据库设计

PostgreSQL 14+；仓储层直接 SQL（`github.com/jackc/pgx/v5` stdlib），无 ORM。迁移为自写嵌入式方案：`internal/store/migrations/NNNN-*.sql` 按序应用，`schema_migrations` 记录版本、文件校验和与应用时间（见 [storage.md](subsystems/storage.md)）。

> 状态：`0001`–`0011` 已实现（账号/会话、书籍/来源/章节、模型设置、分析任务与场景、故事板、模型候选列表、灵感碎片、原文与工作文本、审计字段、三词小说）。具体列以迁移文件为准，行为契约见 [docs/subsystems/](subsystems/README.md)。

## 迁移机制

- 启动时先取 PostgreSQL advisory lock（进程间互斥），再读 `schema_migrations`；每个待应用迁移单独事务执行，成功后写入 `version` / `checksum` / `applied_at`。
- 已应用迁移的 checksum 与当前文件不一致 → 拒绝启动；数据库存在未知版本 → 拒绝启动。
- 新增结构变更 = 新建递增编号 SQL 文件；**禁止修改已发布的迁移文件**（校验和会失配）。
- 主键一律 `TEXT`（应用侧 UUID）；时间一律 `TEXT`（UTC RFC3339）；布尔用 `BOOLEAN`；金额/价格用 `DOUBLE PRECISION`（人民币元）；密钥密文用 `BYTEA`。
- 用户名大小写不敏感：`accounts.username` 本身保留输入值，`lower(username)` 唯一索引兜底；查询统一 `lower(username) = lower($1)`。
- 需要"最新一条/稳定排序"的表增加内部 `row_seq BIGINT GENERATED ALWAYS AS IDENTITY`，排序用 `updated_at/created_at DESC, row_seq DESC`，替代 SQLite 的隐式 `rowid`。
- 外键级联删除只用于"归属链"（account→book→source/source_texts/chapters/model_settings/task 行）；**chapter_id 在下游表故意不设外键**（见下）。

## 表清单

### 0001 账号与会话（已实现）

| 表 | 说明 |
| --- | --- |
| accounts | id、username、password_hash（Argon2id PHC）、created_at；`lower(username)` 唯一索引 |
| sessions | id、account_id→accounts 级联；csrf_token、created_at、expires_at（含过期索引） |

### 0002 匿名 CSRF 会话（已实现）

| 表 | 说明 |
| --- | --- |
| sessions（重建） | 同 0001，但 `account_id` 允许 NULL：登录/注册前需匿名会话承载 CSRF；账号删除时匿名行保留、登录行级联删除 |

### 0003 书与原文（已实现）

| 表 | 说明 |
| --- | --- |
| books | id、owner_id→accounts 级联；title、author（默认 ''）、created_at（列表状态由 sources/chapters 派生：empty/imported/ready） |
| sources | id 主键、book_id 唯一→books 级联；filename、encoding、byte_size、char_count（非空白字符数）、content_sha（工作文本 `source_texts.working` 的 sha256）、cleaned（BOOLEAN）、split_at（NULL=未切章）、imported_at |
| chapters | book_id→books 级联；position、title、start_offset/end_offset（UTF-8 字节偏移，指向 `source_texts.working`）、char_count、content_sha、confidence（high/medium/low/manual）、abnormal（''/TOO_SHORT/TOO_LONG/ORDER） |

- 清洗 apply、删除章节与调序会重算 `sources.char_count/content_sha`；合并/拆分更新涉及章节的 `char_count/content_sha`。

### 0004 模型设置（已实现）

| 表 | 说明 |
| --- | --- |
| model_settings | user_id 主键；base_url、model、input_price/output_price（DOUBLE PRECISION）、key_cipher/key_nonce（BYTEA，AES-GCM）、updated_at |

### 0005 场景分析、场景与校正（已实现）

| 表 | 说明 |
| --- | --- |
| analysis_tasks | id、row_seq、book_id、owner_id；status、model、prompt_version、budget（可空）、estimate、total/done/failed_chapters、input/output_tokens、cost、error、created_at/updated_at |
| chapter_analyses | id、row_seq、task_id→analysis_tasks 级联；**book_id/chapter_id 无外键**；status、attempts、cached（BOOLEAN）、cache_key、result_json（scene-v1：场景切分 + 各场景拆解）、raw_response、history_json（历次重跑/修复的 feedback + 结果 + raw 留档）、chapter_sha、token/耗时、updated_at |
| analysis_cache | cache_key 主键（sha(prompt 版本+接续期望+批次正文)）→ result_json；book_id 供删书清理；正文变化后按 key 自然失效 |
| scenes | id、book_id→books 级联；ordinal（全书顺序）、title、type（normal/flashback/dream/letter/retelling/embedded）、segments_json（各章内起止偏移与章 id，**无外键**）、analysis_json（AI 拆解原样）、source_sha、created_at |
| scene_edits | scene_id 主键（场景重建后自然失效）；overrides_json（文本字段覆盖）、base_source_sha、edited_at |

- 反馈重跑不走 `analysis_cache`；结果覆盖 `chapter_analyses` 当前值，上一版追加进 `history_json`。
- 跨章场景在 `scenes` 中表现为一条记录、多个 segments；合并由服务端在分析落库时确定性完成。
- 章节被删除后 scenes 保留（segments 指向已不存在的 chapter_id），界面按"未关联章节"展示。
- 重新分析重建 scenes：替换涉及当前章节的行、保留仅指向已删章节的行；`scene_edits` 随 scenes 级联删除。
- 分组不是分析层数据，存于 `storyboard_edits`（0006）。

### 0006 故事板（已实现）

| 表 | 说明 |
| --- | --- |
| storyboard_tasks | id、row_seq、book_id/owner_id 级联；status、model、prompt_version、estimate、budget（可空）、total_scenes/done_scenes、input/output_tokens、cost、source_sha、result_json（lanes 泳道 + scenes[].lane）、raw_response、error、created_at/updated_at |
| storyboard_edits | book_id 主键（覆盖式）；base_task_id（校正所基于的任务）、result_json（lanes、场景归属 scenes[].lane、分组 groups）、edited_at |

### 0007 模型候选列表（已实现）

| 表 | 说明 |
| --- | --- |
| model_options | user_id 主键→accounts 级联；models_json（`[{model,inputPrice,outputPrice}]`）、updated_at |

- 无行表示"从未维护"，接口返回内置默认项；任何增删都整表落库，删除到空后保持为空，不回填默认。

### 0008 灵感碎片（已实现）

| 表 | 说明 |
| --- | --- |
| inspirations | id、row_seq、owner_id→accounts 级联；content（Markdown 源文本，1–5000 字）、tags_json（字符串数组 JSON，≤8 个且每个 ≤16 字）、created_at、updated_at；索引 `(owner_id, updated_at)` |

- 账号级全局数据，不关联书/场景；列表全量返回，标签筛选与搜索在前端完成。

### 0009 原文与工作文本（已实现）

| 表 | 说明 |
| --- | --- |
| source_texts | book_id 主键→books 级联；original（BYTEA，导入原始字节）、working（BYTEA，规范化 UTF-8 工作文本，清洗/切章/章节操作的唯一对象）、updated_at（UTC RFC3339） |

- 一本书最多一行，与 `sources` 一一对应；导入与替换导入在同一事务内写入，删书靠外键级联清除。
- 章节偏移是 `working` 的 UTF-8 字节偏移；章节读取用 `substr(working, start+1, end-start)` 在库内切片，避免把整段文本传到应用层。
- `substr` 只减少网络传输量；PostgreSQL 仍需在服务端解压（detoast）完整的 `working` 值，大文本读取的 CPU/IO 成本不可避免。

### 0010 审计字段（已实现）

| 表 | 说明 |
| --- | --- |
| 14 张业务表 | 统一增加 `created_by`、`updated_by`（`TEXT NULL REFERENCES accounts(id) ON DELETE SET NULL`）与 `created_at`、`updated_at`（`TEXT NOT NULL`，UTC RFC3339） |

- 覆盖：accounts、books、sources、chapters、model_settings、analysis_tasks、chapter_analyses、scenes、scene_edits、storyboard_tasks、storyboard_edits、model_options、inspirations、source_texts。
- 不在范围：`schema_migrations`（迁移元数据）、`sessions`（会话凭证，随登录/过期高频增删）、`analysis_cache`（纯派生缓存，无人工写入语义）。
- actor 语义：`created_by` 是插入该行的账号，`updated_by` 是最后一次更新该行的账号；HTTP 请求取当前登录账号，后台分析/故事板任务取任务归属账号（`owner_id`）。`accounts` 来自自助注册，没有上游账号，两列保持 NULL。
- 时间语义：`created_at` 在插入时写入后不再变化，`updated_at` 每次更新刷新；应用侧统一 `time.Now().UTC().Format(time.RFC3339)`，与既有 `TEXT` 时间约定一致。
- 只入库：审计字段不进入 API DTO 与前端；删除是硬删除，四字段不记录删除事件。后续如需删除/登录等行为审计，另建 `audit_events`，不扩展这四列。
- 回填策略：先加可空时间列，用既有时间/归属代理回填后再 `SET NOT NULL`。主要代理：books/sources/chapters/scenes/source_texts 的 actor 取所属书籍 `owner_id`；analysis_tasks/chapter_analyses/scenes 的 actor 取任务 `owner_id`；storyboard_tasks 取 `owner_id`；model_settings/model_options 取 `user_id`；inspirations 取 `owner_id`；scene_edits/storyboard_edits 取所属书籍 `owner_id`。时间代理：scene_edits/storyboard_edits 用 `edited_at`，sources 用 `imported_at`（updated 取 `COALESCE(split_at, imported_at)`），chapters 用来源 `imported_at` 或书籍 `created_at`，其余沿用原 `created_at`/`updated_at`。
- 偏差说明：设计稿曾建议时间列不加数据库默认值；迁移最终为 `created_at`/`updated_at` 保留了 `to_char(now() AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"')` 默认值。应用写入仍显式赋值，默认值只兜底测试夹具与手工 SQL，避免直插新行因 NOT NULL 失败。

### 0011 三词小说（已实现）

| 表 | 说明 |
| --- | --- |
| three_word_novels | id、row_seq、owner_id→accounts 级联；protagonist（2–8 字）、words_json（恰好 3 个互异词，JSON 数组）、fragment_id/fragment_content（可空，灵感碎片快照，**无外键**）、content（1–2000 字）；审计四字段同 0010；索引 `(owner_id, created_at)` |

- 题目与碎片为保存时快照：灵感碎片删除后作品行仍保留 `fragment_id/fragment_content`，界面按快照展示。
- 出题结果不落库；本表只存用户主动保存的作品。
- 审计 actor 为账号本人（`owner_id`），插入与更新显式写入。

## 关键语义（改代码前必读）

- **chapter_id 无外键是刻意设计**：章节可被删除/重切，下游分析/场景保留，按"未关联章节"展示。不要"修复"成外键级联。
- **清洗 apply**：`DELETE chapters WHERE book_id` + `sources.split_at=NULL`；分析/场景行不受影响（成为未关联条目）。
- **有效结果的分层**：场景校正（scene_edits）优先于 AI 拆解；故事板校正（storyboard_edits）优先于生成层；用户确认前不覆盖 AI 原始数据。
- **失效传播**：章节正文 sha 变化 → cache_key 失配 → 重新分析；场景 source_sha 变化 → scene_edits 与故事板校正失效提示。
- **prompt 版本**：cache_key 与任务表都记录版本；改 prompt 契约必须升版本（见 [LESSONS.md](../LESSONS.md)）。
- **场景分组仅故事板**：`groups` 存于故事板校正层，只允许连续场景；不改分析数据，重新生成后失效。
- **故事板过期**：`storyboard_tasks.source_sha` 是"场景 id + 生效拆解"的拼接签名；场景或拆解变化即失配 → 看板标记过期，不自动重算。
- **跨章合并**：仅当章末场景段「悬空」与下章首段「承上」严格互补时合并；悬空无承接保留为单场景并提示。
- **反馈重跑**：绕缓存、一次性、留档（history_json）、计入花费；成功后旧校正失效。
- **删书**：级联删行（含 `sources`、`source_texts`、`chapters`）+ 按 cache_key 清 analysis_cache；原文随 `source_texts` 行一起删除，不再有 texts 目录。
- **灵感碎片**：账号级独立数据，不进入书籍归属链；标签以 JSON 数组存储，读取失败按错误处理，不当作空标签。
- **三词小说**：账号级独立数据，不进入书籍归属链；碎片列无外键是刻意设计（碎片可删、作品保留快照），不要"修复"。
- **审计字段写入**：新增/修改业务行的 SQL 必须显式写 `created_by`/`updated_by` 与 `created_at`/`updated_at`（插入时两 actor 相同，更新只改 `updated_by`/`updated_at`）；actor 沿 handler → service → 仓储参数传递，后台任务使用任务行 `owner_id`。不要依赖数据库默认 actor（没有默认值），也不要用请求 context 取 actor（后台任务会丢上下文）。
- 不设知识库/报告表（2026-12-03 砍出本期）。
