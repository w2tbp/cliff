# 数据库设计

SQLite 单文件（`data-dir/cliff.db`），Spring JdbcTemplate 直接 SQL，无 ORM。迁移用 **Liquibase**：`src/main/resources/db/changelog.xml` + 编号 SQL 文件（001–006）。

## 迁移规则

- 新增结构变更 = 新建 `00N-xxx.sql` + changelog.xml 追加 changeSet；**禁止修改已发布的迁移文件**。
- 主键一律 `TEXT`（应用侧生成 UUID 字符串）；时间一律 `TEXT`（ISO-8601 Instant 字符串）。
- 布尔用 `INTEGER` 0/1；金额/价格用 `REAL`（人民币元）。
- 外键级联删除只用于"归属链"（account→book→source/chapters/…）；**chapter_id 在下游表故意不设外键**（见下）。

## 表清单

### 账号与会话（001）

| 表 | 说明 |
| --- | --- |
| accounts | id、username（NOCASE 唯一）、password_hash（Argon2id）、created_at |
| books | owner_id→accounts 级联；title、author（默认 ''） |
| SPRING_SESSION / SPRING_SESSION_ATTRIBUTES | Spring Session JDBC 标准表，会话跨重启有效 |

### 原文与章节（002）

| 表 | 说明 |
| --- | --- |
| sources | book_id 唯一；filename、encoding、byte_size、char_count（非空白字符数）、cleaned(0/1)、split_at（NULL=未切章） |
| chapters | book_id 级联；position、title、start_offset/end_offset（指向 working.txt）、char_count、confidence（high/medium/low/manual）、abnormal（''/TOO_SHORT/TOO_LONG/ORDER 等） |

### 模型与分析（003 + 004 增列）

| 表 | 说明 |
| --- | --- |
| model_settings | user_id 主键；base_url、model、input_price/output_price、key_cipher/key_nonce（AES-GCM） |
| analysis_tasks | book_id、owner_id；status、model、prompt_version、budget（可空）、estimate、total/done/failed_chapters、input/output_tokens、cost、error |
| chapter_analyses | task_id 级联；**book_id/chapter_id 无外键**；status、attempts、cached、cache_key、result_json、raw_response、content_sha（004 增列）、token/耗时 |
| analysis_cache | cache_key 主键（sha(原文)+prompt 版本）→ result_json；删书时按 key 清理 |

### 校正与知识库（004）

| 表 | 说明 |
| --- | --- |
| chapter_analysis_edits | chapter_id 主键；result_json、base_content_sha/base_updated_at（乐观基线）、edited_at |
| knowledge_characters | book_id+name 唯一；aliases（JSON 数组文本）、identity、user_confirmed、status（active/merged）、merged_into |
| knowledge_foreshadows | **chapter_id 可空且无外键**；content、quote、strength(1–5)、status（confirmed/rejected/pending）、origin（user/ai）、base_content_sha |

### 报告（005）

| 表 | 说明 |
| --- | --- |
| report_edits | book_id 主键；result_json（整份报告覆盖式编辑）、edited_at |

### 故事板（006）

| 表 | 说明 |
| --- | --- |
| storyboard_tasks | book_id/owner_id 级联；status、model、prompt_version、estimate、budget（可空）、total/done_calls、input/output_tokens、cost、source_sha、result_json（lanes 泳道 + scenes[].lane）、raw_response（各次调用原文数组）、error |
| storyboard_edits | book_id 主键（每书一条覆盖式校正）；base_task_id（校正所基于的任务）、result_json、edited_at |

## 关键语义（改代码前必读）

- **chapter_id 无外键是刻意设计**：章节可被删除/重切，下游分析与知识库条目保留，按"未关联章节"展示（显示层判断 chapterId 与 chapterTitle 同时存在）。不要"修复"成外键级联。
- **清洗 apply**：`DELETE chapters WHERE book_id` + `sources.split_at=NULL`；分析/知识库行不受影响（成为未关联条目）。
- **有效结果** = chapter_analysis_edits.result_json 优先，否则 chapter_analyses.result_json；知识库与报告只读有效结果。
- **失效传播**：章节原文变化 → content_sha 变化 → cache_key 失配 → 重新分析；编辑基线（base_content_sha）失配时提示冲突。
- **故事板过期**：storyboard_tasks.source_sha 是"章节 id + 有效拆解结果"的拼接签名；章节或拆解变化即失配 → 看板标记过期，不自动重算。
- **故事板校正**：storyboard_edits 存整份结果（含 lanes 与 scenes[].lane）并以 base_task_id 绑定生成任务；重新生成后旧校正不再套用（提示失效），删除该行即恢复自动标注。
- 删书：BookService 级联删行 + 按 cache_key 清 analysis_cache + 删 texts 目录。