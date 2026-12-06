# 书籍与导入

状态：已实现（`internal/book`、`internal/manuscript`）：书籍 CRUD 与导入、清洗、切章、章节校正与阅读；原文与工作文本存 PostgreSQL（迁移 0009）。

## 责任与源码真相

- 负责：书籍 CRUD 与归属校验、来源导入（TXT / Markdown / EPUB）、原文/工作文本存储、文本清洗、切章、章节人工操作、章节阅读。
- 不负责：场景与 AI 分析（见 [scene-analysis.md](scene-analysis.md)）、故事板（见 [storyboard.md](storyboard.md)）。
- 不做：全文搜索、模型切章建议、章节正文在线编辑（2026-12-03 砍出本期）。
- 表：`books`、`sources`、`chapters`、`source_texts`（[database.md](../database.md)）。

## 运行时路径

1. 导入：上传文件 → 编码识别（UTF-8 / GBK / GB18030，`golang.org/x/text`）→ 解析（EPUB 解 zip + XHTML 正文，跳过目录页/封面/nav）→ 原始字节与规范化工作文本写入 `source_texts`，`sources` 元数据（sha、字数）在同一事务落库 → 标记 `split_at=NULL`。
2. 清洗：规则 `url`（≤120 字）、`ad`（≤80 字）、`watermark`（≤60 字），只匹配裁剪后的非空行，首个命中规则生效 → 预览 → **apply 才落库**。apply 删除选中行（缺省=全部命中行），事务内重写 `source_texts.working` 并重算 `sources.char_count/content_sha`，同时清空该书的 chapters 与切章状态（刻意行为）。
3. 切章：标题规则（`第X章/回/节/卷/集/部/篇`、`序章/序言/楔子/引子/前言/尾声/终章/后记/番外/卷首语`、`chapter N`；标题行 ≤40 字、后缀 ≤30 字）→ 空白前缀为「开篇」、无标题为「全文」→ 写入 `chapters`（UTF-8 字节偏移指向 `source_texts.working`）→ 标记 `split_at`。置信度：命名章 medium；数字章在全书写 high 且连续时 high，否则 medium；无标题 low。人工校正后为 manual。
4. 校正：改名、合并（仅顺序相邻）、按章内 Unicode 字符偏移拆分（第二段标题加「（续）」）、删除、调序。合并/拆分重算涉及章节的 `char_count/content_sha`；**删除章节同时删除对应正文**，事务内重写 working、后续偏移前移并重算 `sources`；调序重写 working（章节正文不变）并重算 `sources.content_sha`。校正后位置始终连续为 0..n-1。
5. 阅读：`GET /chapters/{id}` 用 SQL `substr(working, start+1, end-start)` 在库内截取章节正文并返回 `{chapter, content}`；故事板跳转由前端按 quote 在章内定位高亮。
6. 删书：`books` 级联删除 `sources`、`source_texts`、`chapters` 等行 + 清 analysis_cache；无文本文件清理步骤。

## 状态与存储

- 书状态机：`imported → cleaned → split`；后续分析状态在 [scene-analysis.md](scene-analysis.md)。
- 章节正文 sha 变化会使下游分析缓存失效（缓存键含章节 sha），但**不删除**已有分析/场景记录。
- `chapters` 与下游表无外键：清洗/重切删除章节后，分析/场景保留为"未关联章节"。
- 原文与工作文本以 BYTEA 存 `source_texts`，与元数据同库；章节只存偏移，不重复存正文。
- `substr(bytea, …)` 避免把整段 20–64 MB 文本传到应用层，但 PostgreSQL 仍需服务端 detoast 完整的 `working`；大文本读取成本与 TOAST 解压相关。

## 约束与失败行为

- 所有书籍接口先 `books.Get(ownerId, bookId)`：不存在 404 `NOT_FOUND`，他人书籍 403 `FORBIDDEN`。
- 导入上限 20MB；非法格式/空文本 → 400；解析失败 → 400 并给出中文原因（不落半成品）；导入与替换导入在单事务内写元数据与文本。
- 替换导入 = 删除旧来源（含 `source_texts`）与章节，必须二次确认文案说明后果。
- 章节操作必须保持偏移连续且总和等于 `octet_length(source_texts.working)`；越界/错位 → 500 `TEXT_OUT_OF_SYNC`「请重新切分」；偏移落在多字节字符中间同样按不同步拒绝。非法标题 400 `INVALID_TITLE`、非相邻合并 400 `NOT_ADJACENT`、重复合并 400 `INVALID_MERGE`、非法拆分位 400 `INVALID_OFFSET`、缺章排序 400 `INVALID_ORDER`、清洗行未命中 400 `INVALID_LINE`。
- 章节不存在 → 404 `CHAPTER_NOT_FOUND`；未导入原文时清洗/切章 → 404 `NO_SOURCE`。
- EPUB 解析陷阱（目录页、`<?xml?>` 声明、spine 相对路径/百分号编码、nav 项）沿用旧实现经验，见 [LESSONS.md](../../LESSONS.md) 与 [development.md](../development.md)。

## 验证

- 已覆盖：`internal/book/book_test.go`（CRUD、状态推导、归属 403/404、删书级联清除 `source_texts`）、`internal/manuscript/manuscript_test.go`（UTF-8/GBK/EPUB 导入、编码错误、替换导入清章节、20MiB 上限、预览 500 字）、`internal/manuscript/chapters_test.go`（数字解析、切章规则/置信度/异常标记、清洗预览与 apply 清章节、章节正文截取、改名/合并/拆分/删除/调序、越界与非法输入）、`internal/manuscript/textstore_test.go`（~1.8 MB 大文本、字节偏移章节切片、多字节边界拒绝、偏移失配、并发读写原子性）、`internal/server/book_http_test.go` 与 `manuscript_http_test.go`（登录后建书→导入→清洗→切章→阅读→校正→越权/缺章→删除全链路）。
- 浏览器验收（新前端完成后）：导入 → 清洗 → 切章/校正 → 阅读定位。
