# 书籍与导入

状态：书籍 CRUD 与导入已实现；清洗、切章、章节校正与阅读待实现（`internal/book`、`internal/manuscript`）。

## 责任与源码真相

- 负责：书籍 CRUD 与归属校验、来源导入（TXT / Markdown / EPUB）、私有原文存储、文本清洗、切章、章节人工操作、章节阅读。
- 不负责：场景与 AI 分析（见 [scene-analysis.md](scene-analysis.md)）、故事板（见 [storyboard.md](storyboard.md)）。
- 不做：全文搜索、模型切章建议、章节正文在线编辑（2026-12-03 砍出本期）。
- 表：`books`、`sources`、`chapters`（[database.md](../database.md)）。

## 运行时路径

1. 导入：上传文件 → 编码识别（UTF-8 / GBK / GB18030，`golang.org/x/text`）→ 解析（EPUB 解 zip + XHTML 正文，跳过目录页/封面/nav）→ 原文写入 `private/texts/<bookId>/`，记 sha 与字数 → 标记 `sources`。
2. 清洗：对原文应用清洗规则（空白规范化、广告/水印行剔除等）→ 预览 → **apply 才落库**；apply 同时清空该书的 chapters 与切章状态（刻意行为）。
3. 切章：按标题规则切分 → 写入 `chapters`（偏移指向 working.txt，正文按偏移取子串）→ 支持人工校正（改名、合并、拆分、删除、调序）。删除章节 = 与相邻章边界合并，正文不丢失。
4. 阅读：`GET /chapters/{id}` 返回按偏移截取的正文与元数据；故事板跳转由前端按 quote 在章内定位高亮。
5. 删书：级联删行 + 清缓存 + 删 texts 目录。

## 状态与存储

- 书状态机：`imported → cleaned → split`；后续分析状态在 [scene-analysis.md](scene-analysis.md)。
- 章节正文 sha 变化会使下游分析缓存失效（缓存键含章节 sha），但**不删除**已有分析/场景记录。
- `chapters` 与下游表无外键：清洗/重切删除章节后，分析/场景保留为"未关联章节"。
- 原文文件与数据库分离：数据库存章节偏移与元数据，`private/texts/` 存原件与工作文本。

## 约束与失败行为

- 所有书籍接口先 `books.Get(ownerId, bookId)`：不存在 404 `NOT_FOUND`，他人书籍 403 `FORBIDDEN`。
- 导入上限 20MB；非法格式/空文本 → 400；解析失败 → 400 并给出中文原因（不落半成品）。
- 替换导入 = 删除旧来源与章节，必须二次确认文案说明后果。
- 章节操作必须保持偏移连续且总和等于 working.txt 长度；非法偏移/顺序 → 400 `INVALID_INPUT`。
- EPUB 解析陷阱（目录页、`<?xml?>` 声明、spine 相对路径/百分号编码、nav 项）沿用旧实现经验，见 [LESSONS.md](../../LESSONS.md) 与 [development.md](../development.md)。

## 验证

- 已覆盖：`internal/book/book_test.go`（CRUD、状态推导、归属 403/404、删除清理文件）、`internal/manuscript/manuscript_test.go`（UTF-8/GBK/EPUB 导入、编码错误、替换导入清章节、20MiB 上限、预览 500 字）、`internal/server/book_http_test.go`（登录后建书→导入→来源→越权→删除全链路）。
- 待补：清洗 apply 清章节、切章与校正（合并/拆分/删除/调序）、阅读截取。
- 浏览器验收：导入 → 清洗 → 切章/校正 → 阅读定位。
