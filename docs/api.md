# API 约定

## 通用规则

- 前缀 `/api/v1`；JSON 请求/响应 UTF-8；资源 id 为 UUID 字符串。
- 响应信封：成功 `{code:200,message:"success",data:…,errorCode:null,timestamp}`；失败 `{code:<HTTP 状态>,message:"中文提示",data:null,errorCode:"MACHINE_CODE",timestamp}`（ApiResponseAdvice / ApiExceptionHandler）。
  - 导出接口返回文件流，不套信封。
  - 参数校验失败 → 400 `INVALID_INPUT`；未捕获异常 → 500 `INTERNAL_ERROR`（日志只记异常类名，不记用户数据）。
- 鉴权：Spring Session HttpOnly Cookie。非 GET 请求必须带 `X-CSRF-TOKEN`（先 `GET /api/v1/auth/csrf` 获取，前端自动维护）。
- 归属：所有 `/api/v1/books/{bookId}/…` 先校验归属——他人 403 `FORBIDDEN`，不存在 404。
- 业务异常用 `ApiException(HttpStatus, errorCode, message)` 抛出；errorCode 用大写下划线机器码，message 用中文。
- 分页暂无；列表全量返回（书籍/章节规模有限）。搜索 `GET …/search?q=` 返回 total + hits（前 50）。

## 关键请求加密（默认开启）

服务启动时生成临时 X25519 密钥对；`CLIFF_TRANSPORT_ENCRYPTION=false`（或 `cliff.transport-encryption=false`）可关闭，仅建议本地调试使用。

- `GET /api/v1/crypto/params`（免鉴权）→ `{enabled, algorithm, publicKey}`；`algorithm` 为 `X25519-HKDF-SHA256-AES-256-GCM`，`publicKey` 为 base64 原始 32 字节；关闭时 `algorithm`/`publicKey` 为 null。
- 受保护请求：`POST /api/v1/auth/login`、`POST /api/v1/auth/register`、`PUT /api/v1/ai/settings`。启用后请求体必须是信封 `{"v":2,"epk":"<base64>","iv":"<base64>","ct":"<base64>"}`：浏览器生成临时 X25519 密钥对，与服务端公钥 ECDH，HKDF-SHA256（32 字节零盐、info `cliff-transport-v2`）派生 32 字节密钥，AES-256-GCM 加密，AAD 为 `"<METHOD> <requestURI>"`（含 `/api/v1` 前缀）。
- 失败语义：非信封或版本不符 → 400 `CRYPTO_REQUIRED`；解密/AAD 校验失败或公钥非法 → 400 `CRYPTO_INVALID`；加密体超过 64KB → 413 `PAYLOAD_TOO_LARGE`。
- 前端在每次受保护请求前现取 params，服务重启更换临时密钥无需用户操作。该加密只覆盖上述请求体，页面、Cookie 与其余 API 仍依赖内网或 TLS 保护，不能防主动中间人。

## 端点清单

### 认证 /api/v1/auth
| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | /status | 注册开关与登录态 |
| GET | /csrf | CSRF token（响应 data 为 `{token, headerName}`） |
| POST | /register | 注册（首个账号后关闭，403；请求体须为 v2 加密信封） |
| POST | /login | 登录（限流窗口 cliff.auth-attempts-per-window；请求体须为 v2 加密信封） |
| GET | /me | 当前用户 |
| POST | /logout | 退出（204） |

### 书籍 /api/v1/books
GET（列表）、POST（创建）、GET /{id}、DELETE /{id}（彻底删除：行+文件+缓存）。

### 原文 /api/v1/books/{bookId}
| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | /import | multipart：file、encoding（可选）、replace（默认 false）；支持 .txt/.md/.epub ≤20MiB |
| GET | /source | 来源元数据 + 前 500 字预览；未导入 404 NO_SOURCE |
| GET | /cleaning/preview | 规则 + 命中行 |
| POST | /cleaning/apply | body {lines?}；**清空章节** |
| POST | /split | 规则切章 |
| POST | /split/suggest | 模型兜底建议（消耗 token） |
| POST | /split/apply | body {boundaries} 应用建议 |

### 章节 /api/v1/books/{bookId}
GET /chapters、GET /chapters/{id}/content、PATCH /chapters/{id}（改题）、POST /chapters/merge {ids}、POST /chapters/{id}/split {offset}、DELETE /chapters/{id}、POST /chapters/reorder {ids}、GET /search?q=。

### 模型 /api/v1/ai
GET /settings（Key 掩码）、PUT /settings（请求体须为 v2 加密信封）、DELETE /key、POST /test（连通性测试）。

### 分析 /api/v1/books/{bookId}/analysis
GET（最近任务 + 章节行）、POST /estimate、POST /start {budget?}（0<budget≤10000）、POST /{taskId}/cancel、POST /{taskId}/retry、GET /chapters/{chapterId}、PUT /chapters/{chapterId}/edit {result}、DELETE /chapters/{chapterId}/edit（恢复 AI 结果）。

### 知识库 /api/v1/books/{bookId}/knowledge
人物：GET /characters、POST /characters、PATCH /characters/{id}、POST /characters/{id}/merge、DELETE /characters/{id}。
伏笔：GET /foreshadows、POST /foreshadows、POST /foreshadows/{id}/decide（确认/否定）、PATCH /foreshadows/{id}、DELETE /foreshadows/{id}。

### 报告与导出 /api/v1/books/{bookId}
GET /report、PUT /report/edit、DELETE /report/edit；
GET /export/report.md、GET /export/data.json，query `quotes`/`excerpts`（默认 false）；返回附件文件流（RFC 5987 UTF-8 文件名），不套信封。

### 故事板 /api/v1/books/{bookId}/storyboard
| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | / | 最近任务 + 看板（含过期标记）+ 就绪状态与阻塞原因 |
| POST | /estimate | 预估调用次数/token/费用（需已有章节拆解） |
| POST | /start | body {budget?}（0<budget≤10000）；未拆完或有失效拆解 400 |
| POST | /{taskId}/cancel | 取消运行中的任务 |
| PUT | /edit | body {lanes:[{id,name}], scenes:[{index,lane}]}；整体保存剧情线与场景归属，lanes 1–8 条、名称唯一 ≤12 字，scenes 必须覆盖全部场景 |
| DELETE | /edit | 恢复自动剧情线标注 |

### 其他
GET /api/v1/health → {"status":"UP"}（免鉴权）。
GET /api/v1/crypto/params → 传输加密公钥（免鉴权，见上）。

### 页面路由（非 API，SPA 回退）
`/login`、`/books/{bookId}` 由 SpaController 返回 `index.html`；其余未匹配路径由前端路由兜底。

## 新增 API 检查清单

1. Controller 只做：Principal → 归属校验 → 参数校验（Bean Validation）→ 调 Service；DTO 独立文件。
2. 业务错误抛 ApiException；不要返回裸字符串错误；不要绕过响应信封（文件流除外）。
3. 非 GET 自动纳入 CSRF；确认 SecurityConfig 放行规则不被破坏。
4. 同步前端 `src/api/types.ts` 与模块 `*.api.ts`；集成测试覆盖越权（403/401）与非法输入（400）。
