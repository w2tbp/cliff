# API 约定与端点清单

> 本清单是 Go 重写的目标契约，随各域任务落地；状态以 [subsystems 索引](subsystems/README.md) 为准。2026-12-03 范围收缩：不含知识库、报告、导出、搜索、模型切章建议。

## 通用规则

- 前缀 `/api/v1`；JSON UTF-8；资源 id 为 UUID 字符串。
- 响应信封：成功 `{code:200, message:"success", data:…, errorCode:null, timestamp}`；失败 `{code:<HTTP 状态>, message:"中文提示", data:null, errorCode:"MACHINE_CODE", timestamp}`（`internal/httpx`）。
  - 参数校验失败 → 400（`INVALID_INPUT` 或域内具体机器码）；未知异常 → 500 `INTERNAL_ERROR`（日志只记异常类型，不记用户数据）。
- 鉴权：HttpOnly Cookie `CLIFF_SESSION`（12h）。非 GET 必须带 `X-CSRF-TOKEN`（先 `GET /api/v1/auth/csrf`）。
- 归属：所有 `/api/v1/books/{bookId}/…` 先校验归属——他人 403 `FORBIDDEN`，不存在 404 `NOT_FOUND`。
- 未登录 401 `UNAUTHENTICATED`「请先登录」；CSRF 失效 403 `CSRF_INVALID`「安全令牌已过期，请刷新后重试」。
- 列表全量返回（单用户规模有限，不分页）。

## 关键请求加密（默认开启）

服务启动生成进程级临时 X25519 密钥对；`CLIFF_TRANSPORT_ENCRYPTION=false` 可关闭（仅本地调试）。

- `GET /api/v1/crypto/params`（免鉴权）→ `{enabled, algorithm, publicKey}`；`algorithm` 为 `X25519-HKDF-SHA256-AES-256-GCM`，`publicKey` 为 base64 原始 32 字节；关闭时 `algorithm`/`publicKey` 为 null。
- 受保护请求：`POST /api/v1/auth/login`、`POST /api/v1/auth/register`、`PUT /api/v1/ai/settings`。启用后请求体必须是信封 `{"v":2,"epk":"<base64>","iv":"<base64>","ct":"<base64>"}`：浏览器临时密钥对与服务端公钥 ECDH → HKDF-SHA256（32 字节零盐、info `cliff-transport-v2`）→ AES-256-GCM，AAD 为 `"<METHOD> <requestURI>"`（含 `/api/v1` 前缀）。
- 失败语义：非信封或版本不符 → 400 `CRYPTO_REQUIRED`；解密/AAD 失败 → 400 `CRYPTO_INVALID`；加密体超 64KB → 413 `PAYLOAD_TOO_LARGE`。
- 前端每次受保护请求前现取 params；服务重启换钥对浏览器透明。该层不防主动中间人，不替代 TLS。

## 端点清单

### 认证 /api/v1/auth
| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | /status | `{registrationAllowed}` |
| GET | /csrf | `{token, headerName}`（headerName=`X-CSRF-TOKEN`；无会话时创建匿名会话，供登录/注册取 CSRF） |
| POST | /register | 注册（201；首账号后关闭 → 403 `REGISTRATION_CLOSED`；请求体须为 v2 加密信封） |
| POST | /login | 登录（限流 10 次/窗口 → 429；请求体须为 v2 加密信封） |
| GET | /me | 当前账号 |
| POST | /logout | 退出（204） |

### 书籍 /api/v1/books
GET（列表）、POST（创建）、GET /{id}、DELETE /{id}（彻底删除：数据库行含原文 + 缓存）。

### 原文与章节 /api/v1/books/{bookId}
| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | /import | multipart：file、encoding（可选）、replace（默认 false）；.txt/.md/.epub ≤20MiB |
| GET | /source | 来源元数据 + 预览；未导入 404 `NO_SOURCE` |
| GET | /cleaning/preview | 清洗规则 + 命中行 |
| POST | /cleaning/apply | body `{lines?}`；**清空章节** |
| POST | /split | 规则切章 |
| GET | /chapters | 章节列表 |
| GET | /chapters/{id} | 章节正文（按字节偏移用 SQL substr 截取）与元数据；故事板跳转由前端按 quote 定位高亮 |
| PATCH | /chapters/{id} | 改章节标题 |
| POST | /chapters/merge | body `{ids}` |
| POST | /chapters/{id}/split | body `{offset}`：章内 Unicode 字符偏移（1..len-1） |
| DELETE | /chapters/{id} | 删除章节（**同时删除对应正文**，后续偏移前移） |
| POST | /chapters/reorder | body `{ids}` |

- 清洗预览 → `{rules:[{id,description}], matches:[{line,offset,text,ruleId}]}`；apply → `{removed, source}`。`lines` 缺省表示全部命中行。
- 切章 → `{count, chapters}`；章节对象字段 `id/title/position/startOffset/endOffset/charCount/contentSha/confidence/abnormal`；偏移为 `source_texts.working` 的 UTF-8 字节偏移。
- 章节正文 → `{chapter, content}`；改名/合并/拆分/删除/调序返回最新章节列表（改名返回单个章节）。

### 模型 /api/v1/ai
GET /settings（配置项 + `hasKey`，不回显 Key）、PUT /settings（请求体须为 v2 加密信封；`apiKey` 缺省/空白保留旧 Key）、DELETE /key（清空 Key）、POST /test（连通性测试，消耗少量 token；无 Key 400 `NO_MODEL_KEY`）。

模型候选列表（按账号维护，可自行增删）：GET /models（从未维护过时返回内置 deepseek-flash/deepseek-v4-pro）、POST /models（body `{model,inputPrice,outputPrice}`；重名 409 `MODEL_EXISTS`）、DELETE /models/{model}（不在列表 404 `MODEL_NOT_FOUND`）。三者均返回 `{models:[{model,inputPrice,outputPrice}]}`。

### 分析（场景化）/api/v1/books/{bookId}/analysis
| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | / | 最近任务 + 逐章状态 + 就绪/过期信息 |
| POST | /estimate | 预估调用数/token/费用（含 >12000 字分批） |
| POST | /start | body `{budget?}`（0<budget≤10000）；逐章融合调用 |
| POST | /{taskId}/cancel | 取消运行中任务 |
| POST | /{taskId}/retry | 重试失败章节/任务 |
| POST | /chapters/{chapterId}/rerun | body `{feedback?}`；带反馈重跑该章（一次性、绕缓存、留档） |
| GET | /scenes | 全书场景单元（含跨章 segments、生效拆解、未关联标记） |
| GET | /scenes/{sceneId} | 场景详情（拆解 + 证据 quote）；`edited/editStale` 表示校正生效或基线失效 |
| PUT | /scenes/{sceneId}/edit | body `{baseSourceSha, overrides}`；overrides 可含 `title/summary/function/conflict/emotion/hook/events[{content}]/characters[{note}]`，quote/边界/type 不可改；基线不匹配 → 409 `EDIT_STALE` |
| DELETE | /scenes/{sceneId}/edit | 恢复 AI 拆解 |

### 故事板 /api/v1/books/{bookId}/storyboard
| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | / | 最近任务 + 看板（含过期标记）+ 就绪状态与阻塞原因 |
| POST | /estimate | 预估（需已有生效场景；含分批） |
| POST | /start | body `{budget?, feedback?}`；全书泳道标注（每批 ≤800 场景且 ≤30000 字摘要）；无有效场景 → 409 `ANALYSIS_REQUIRED`；无 Key → 400 `NO_MODEL_KEY` |
| POST | /{taskId}/cancel | 取消运行中任务 |
| POST | /{taskId}/retry | 重试 `FAILED` 任务，body `{feedback?}` 可省略 |
| PUT | /edit | body `{lanes:[{id,name}], assignments:[{sceneId,lane}], groups:[{id,name,sceneIds}]}`；lanes 1–8、id/名称唯一 ≤12 字、场景全覆盖、group 只允许连续且互不重叠（名称 ≤20 字）；未生成 → 404 `NO_STORYBOARD`；返回完整看板 |
| DELETE | /edit | 恢复自动标注（清除分组/泳道/归属校正）；返回完整看板 |

### 灵感碎片 /api/v1/inspirations
| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | / | 本人碎片列表（`updated_at DESC`，全量返回，不分页） |
| POST | / | body `{content,tags}`；正文为 Markdown 源文本、1–5000 字，标签 ≤8 个且每个 ≤16 字；201 |
| PUT | /{id} | body 同 POST；全量覆盖正文与标签；他人 403、不存在 404 |
| DELETE | /{id} | 硬删除，204；他人 403、不存在 404 |

- 标签自动去空白与去重；返回 `{id,content,tags,createdAt,updatedAt}`。
- 正文以 Markdown 源文本存储，服务端不解析；渲染与链接跳转由前端完成（见 [subsystems/inspiration.md](subsystems/inspiration.md)）。
- 账号级全局数据，不关联书籍；关键词搜索与标签筛选由前端完成，无服务端查询参数。

### 三词小说 /api/v1/trinovel
| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | /ideas | 一次模型调用生成主人公（2–8 字）+ 恰好 3 个互异词（每个 1–12 字），随机附本人一条灵感碎片（可为 null）；无 Key 400 `NO_MODEL_KEY`；修复 1 次后仍不合法 → 502 `TRINOVEL_INVALID` |
| GET | /novels | 本人作品列表（`created_at DESC`，全量返回，不分页） |
| POST | /novels | body `{protagonist,words,fragment?,content}`；正文 1–2000 字；碎片 `{id,content}` 同填同空（快照）；201 |
| PUT | /novels/{id} | body `{content}`；仅正文可改；他人 403、不存在 404 |
| DELETE | /novels/{id} | 硬删除，204；他人 403、不存在 404 |

- 返回 `{id,protagonist,words,fragment,content,createdAt,updatedAt}`；`fragment` 为保存时快照，碎片删除后仍保留。
- 不校验正文是否包含三个词；出题结果不落库，不保存 prompt/raw_response、不计 token 账。

### 其他
- `GET /api/v1/health` → `{"status":"UP","version":"<构建版本>"}`（免鉴权；`version` 即 `main.version`，由 Makefile 注入，前端登录页与页脚统一展示）。
- `GET /api/v1/crypto/params`（免鉴权，见上）。
- 页面路由（非 API，SPA 回退）：`/login`、`/`、`/inspirations`、`/trinovel`、`/settings`、`/books/{bookId}`、`/books/{bookId}/storyboard` 返回 `index.html`。

## 新增 API 检查清单

1. handler 只做：账号注入 → 归属校验 → 参数校验 → 调 service；DTO 类型集中 `web/src/api/types.ts`。
2. 业务错误用 `httpx.Error`（大写下划线机器码 + 中文提示）；不返回裸错误；不绕过信封。
3. 非 GET 自动纳入 CSRF；不要破坏公开路径白名单（status/csrf/login/register/crypto/health）。
4. 同步前端模块 `*.api.ts`；集成测试覆盖越权（401/403）与非法输入（400）。
