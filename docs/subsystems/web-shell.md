# Web 外壳（路由 / 信封 / SPA）

状态：已实现（骨架）。

## 责任与源码真相

- 负责：HTTP 路由组装与 SPA 回退（[internal/server/server.go](../../internal/server/server.go)）；响应信封与业务错误（[internal/httpx/](../../internal/httpx/)）；前端产物内嵌（[internal/webui/](../../internal/webui/)）；CSP 等安全响应头。
- 不负责：鉴权逻辑（见 [auth.md](auth.md)）、各域业务。
- 前端约定：新前端 `web/` 重建期间沿用 [frontend/AGENTS.md](../../frontend/AGENTS.md) 的既有约定（API 封装、Naive 主题、二次确认等），重建完成后将其迁移为 `web/AGENTS.md`。

## 运行时路径

1. `server.New(cfg, db, log)` 组装 `http.ServeMux`，各域注册子路由（`/api/v1/...`）。
2. `httpx.OK(w, data)` 包装信封 `{code:200, message:"success", data, errorCode:null, timestamp}`；失败信封 `code` = HTTP 状态。
3. `httpx.WriteError`：`*httpx.Error{Status, Code, Message}` 原样输出；未知错误 → 500 `INTERNAL_ERROR`（只记录错误类型，不含用户数据）。
4. 非 `/api/` 请求：命中静态文件 → 返回（Cache-Control: no-cache）；未命中 → 回退 `index.html`（history 路由）。
5. `/api/` 未匹配 → 404 `NOT_FOUND` 信封，绝不回退 HTML。

## 状态与存储

- 无状态；静态产物编译时嵌入（`//go:embed all:dist`），`web/` 构建输出到 `internal/webui/dist`。
- 本期无文件流端点；所有 JSON 接口一律信封，新增流式豁免须在 [api.md](../api.md) 登记。

## 约束与失败行为

- handler 只做鉴权/归属/参数校验；业务错误必须走 `httpx.Error`，禁止裸字符串。
- SPA 回退仅限非 API 路径；`/api/` 前缀永远返回 JSON。
- CSP：`default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'`。`style-src` 的 `unsafe-inline` 是 Naive UI CSS-in-JS 所需，不得为其他目的放宽。
- 方法不匹配 → 405；未知路径 → 404 信封。

## 验证

- [internal/server/server_test.go](../../internal/server/server_test.go)：health 信封、未知 API 404、SPA 回退、405。
- 前端构建后跑真实浏览器验收（见 [development.md](../development.md)）。
