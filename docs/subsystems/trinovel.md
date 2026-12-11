# 三词小说

状态：已实现（迁移 0011）。

## 责任与源码真相

- 负责：账号私有的出题（一次模型调用生成主人公姓名 + 恰好 3 个词）、随机附带一条本人灵感碎片、三词小说作品 CRUD（[internal/trinovel](../../internal/trinovel/)）。
- 不负责：正文质量校验（不校验三个词是否出现在正文）、书籍/分析/故事板关联、持久任务与预算、raw_response 留档、碎片编辑（碎片只读快照）。
- 源码：`model.go`（DTO、校验与常量）、`prompts.go`（`trinovel-v1` 出题与修复提示）、`repo.go`（SQL）、`service.go`（出题与业务）、`handler.go`（路由与请求解析）。

## 运行时路径

1. `POST /api/v1/trinovel/ideas`：认证注入 owner → `inspiration.Random`（`ORDER BY random() LIMIT 1`，可为 nil）→ `ai.Connection`（无 Key 400 `NO_MODEL_KEY`）→ `ai.Chat(..., maxTokens=200, jsonOutput=true)` → 严格解析 JSON（拒绝未知字段）→ 校验主人公 2–8 字、恰好 3 个互异词且每个 1–12 字 → 不合格带问题清单修复一次 → 返回 `{protagonist,words,fragment}`，`fragment` 为 `{id,content}` 快照或 `null`。
2. `GET /api/v1/trinovel/novels`：owner 全量列表，按 `created_at DESC, row_seq DESC`。
3. `POST /api/v1/trinovel/novels`：校验题目、正文（1–2000 字）与碎片快照（id/content 同填同空，正文 ≤2000 字）→ UUID + UTC RFC3339 落库 → 201。
4. `PUT /api/v1/trinovel/novels/{id}`：先归属校验（他人 403、不存在 404）→ 仅覆盖 `content/updated_at/updated_by`；题目与碎片快照不可改。
5. `DELETE /api/v1/trinovel/novels/{id}`：先归属校验 → 硬删除 → 204。

## 状态与存储

- 表 `three_word_novels`（迁移 0011）：`id`、`row_seq`、`owner_id`→accounts 级联、`protagonist`、`words_json`（字符串数组 JSON）、`fragment_id`/`fragment_content`（可空，**无外键**）、`content`、审计四字段（`created_by`/`updated_by` 可空，`created_at`/`updated_at` UTC RFC3339）；索引 `(owner_id, created_at)`。写入显式带 actor（账号本人），与 0010 审计约定一致。
- 出题结果不落库（不保存 prompt、raw_response 或 token）；只有用户保存的作品才入库。
- 碎片为保存时的快照：碎片被删除后作品仍保留当时的 id 与正文。
- 列表全量返回，不分页；账号删除时随外键级联删除。

## 约束与失败行为

- 模型输出不合法：修复 1 次后仍失败 → 502 `TRINOVEL_INVALID`（中文问题清单）；上游错误按 `ai` 统一映射（`MODEL_AUTH`/`MODEL_RATE_LIMIT`/`MODEL_QUOTA`/`MODEL_UNAVAILABLE`/`MODEL_PARSE`）。
- 无模型 Key → 400 `NO_MODEL_KEY`，不发起调用；本人无碎片不影响出题。
- 碎片内容不进入 prompt（模块解耦 + 避免提示注入）；不校验正文是否包含三个词。
- 出题不设预算、不记 token 账：单次输出上限 200 token，与 `/ai/test` 同属轻量同步调用。
- 校验失败 → 400 `INVALID_INPUT`；他人资源 → 403 `FORBIDDEN`；不存在 → 404 `NOT_FOUND`；未登录 → 401 `UNAUTHENTICATED`；非 GET 缺 CSRF → 403 `CSRF_INVALID`。
- 写入硬删除，不可恢复；前端必须二次确认。

## 验证

- [internal/trinovel/trinovel_test.go](../../internal/trinovel/trinovel_test.go)：出题（无碎片/本人碎片/他人碎片）、JSON 修复与失败、无 Key 透传、CRUD 归属与校验边界、碎片删除后快照保留。
- [internal/server/trinovel_http_test.go](../../internal/server/trinovel_http_test.go)：401、CSRF 403、无 Key 400、完整 HTTP CRUD（含越权 403、404、非法输入 400、204）。
- 手工：登录 → 左侧导航「三词小说」→ 抽取题目（需已配置模型 Key）→ 写作 → 收进小说集 → 卡片弹窗查看 → 编辑正文 → 删除；未配置 Key 时显示模型设置提示。
