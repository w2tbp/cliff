# 灵感碎片

状态：已实现（迁移 0008）。

## 责任与源码真相

- 负责：账号私有灵感碎片的创建、列表、编辑、删除与标签归一（[internal/inspiration](../../internal/inspiration/)），并为三词小说提供随机取一条本人碎片的只读入口。
- 不负责：AI 整理/生成、书籍或场景关联、大纲生成；不参与拆书主线数据流。
- 源码：`model.go`（DTO 与校验）、`repo.go`（SQL）、`service.go`（归属与业务）、`handler.go`（路由与请求解析）。

## 运行时路径

1. `GET /api/v1/inspirations`：认证中间件注入账号 → handler 取 ownerID → service.List → repo 按 `updated_at DESC, row_seq DESC` 读取 → 信封返回数组。
2. `POST /api/v1/inspirations`：`DecodeJSON`（拒绝未知字段）→ 正文去空白、标签去空白去重（正文 1–5000 字，标签 ≤8 个且每个 ≤16 字）→ UUID + UTC RFC3339 落库 → 201。
3. `PUT /api/v1/inspirations/{id}`：先按 owner 取记录（他人 403、不存在 404）→ 校验 → 覆盖 content/tags/updated_at。
4. `DELETE /api/v1/inspirations/{id}`：先归属校验 → 删除行 → 204。
5. `Service.Random(ctx, ownerID)`：`ORDER BY random() LIMIT 1` 取一条本人碎片，无碎片返回 `nil`；仅被三词小说出题消费，不对外暴露路由。

## 正文格式（Markdown）

- `content` 存 Markdown 源文本（GFM，`breaks: true` 保留换行）；服务端只校验长度与空白，不解析、不渲染 Markdown。
- 前端渲染统一走 `web/src/modules/inspiration/markdown.ts`：`marked` 解析 + `DOMPurify` 消毒后 `v-html`；链接强制 `target="_blank" rel="noopener noreferrer"`，裸 URL 由 GFM autolink 自动转链接。
- 消毒白名单外禁止 `img/picture/video/audio/iframe` 与表单控件，禁用 `style/class/id` 属性；本期不支持图片（CSP `img-src` 亦禁止外链图片）。
- 渲染位置：详情弹窗、编辑预览、录入区预览（共享 `.inspiration-md` 排版）；卡片列表用去语法纯文本摘录（`markdownExcerpt`），保留原文单换行、分段空行与列表分行结构（最多 8 行截断），避免多行内容压缩成单行。
- 字体：灵感碎片页面、编辑器与预览、详情/编辑弹窗统一使用霞鹜文楷（`lxgw-wenkai-screen-webfont/lxgwwenkaigbscreen.css`），按 `unicode-range` 切分 `.woff2` 打包进前端静态资源随二进制内嵌，内网/离线可用，不放宽 CSP。
- 新增前端依赖（已确认）：`marked`、`dompurify`、`lxgw-wenkai-screen-webfont`，仅前端打包，不影响后端与服务端依赖。

## 状态与存储

- 表 `inspirations`（迁移 0008）：`id`、`owner_id`→accounts 级联、`content`（Markdown 源文本）、`tags_json`（字符串数组 JSON）、`created_at`、`updated_at`，内部 `row_seq` 做稳定排序；索引 `(owner_id, updated_at)`。
- 仅 PostgreSQL，无文件存储；账号删除时随外键级联删除。
- 列表全量返回，不分页；多条件筛选与排序在前端完成（单用户规模）：空格分隔多关键词同时匹配、多标签筛选（支持同时包含 AND / 满足任一 OR 切换）与无标签筛选、更新时间范围（全部 / 近 7 天 / 近 30 天 / 自定义起止日期）、排序（最近更新 / 最新创建 / 最早创建）及已选条件汇总一键清除。

## 约束与失败行为

- 正文或标签超限 → 400 `INVALID_INPUT`（中文提示）；非法 JSON/未知字段 → 400 `INVALID_INPUT`。
- 他人资源 → 403 `FORBIDDEN`；不存在 → 404 `NOT_FOUND`。
- 未登录 → 401 `UNAUTHENTICATED`；非 GET 缺 CSRF → 403 `CSRF_INVALID`（统一中间件）。
- `tags_json` 损坏按“读失败 = 未知”返回错误（500），不当作空标签。
- 删除为硬删除，不可恢复；前端必须二次确认。

## 验证

- [internal/inspiration/inspiration_test.go](../../internal/inspiration/inspiration_test.go)：CRUD、归属、校验边界、排序、损坏 JSON。
- [internal/server/inspiration_http_test.go](../../internal/server/inspiration_http_test.go)：401、CSRF 403、400、越权 403、404、201/200/204。
- 手工：登录 → 左侧导航「灵感碎片」→ 确认霞鹜文楷字体生效 → 记录带多行/分段/列表/加粗/裸 URL 的碎片 → 预览 → 卡片列表确认换行清晰不堆叠 → 点击卡片弹窗查看渲染与链接跳转（Esc/遮罩关闭，弹窗内「去编辑」直接进入编辑态）→ 编辑 → 多条件筛选（多关键词 + 多标签 AND/OR + 无标签 + 时间范围 + 排序 + 清除条件）→ 删除；手机宽度下验证筛选区无横向溢出、编辑弹窗占满可视区、键盘弹出时随 `visualViewport` 收缩不遮挡输入框。
