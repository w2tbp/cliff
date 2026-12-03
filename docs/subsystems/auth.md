# 认证与安全

状态：已实现（Go 域包 `internal/auth`，集成测试 `internal/auth/auth_test.go`；旧实现参考 `src/main/java/com/cliff/auth/`）。

## 责任与源码真相

- 负责：账号（Argon2id）、会话（HttpOnly Cookie + 服务端 sessions 表）、CSRF、注册闸门、登录限流、关键请求体传输加密（X25519）。
- 不负责：模型 Key 的加密存储（见 [ai.md](ai.md)，同用传输加密基建）。
- 表：`accounts`、`sessions`（[0001-init.sql](../../internal/store/migrations/0001-init.sql)、[0002-session-anon.sql](../../internal/store/migrations/0002-session-anon.sql)：`account_id` 可空以承载匿名 CSRF 会话）。

## 运行时路径

1. 注册/登录：请求体（若加密则先解密）→ 校验 → Argon2id 校验 → 旧会话作废 → 新建 session + CSRF → Set-Cookie `CLIFF_SESSION`（HttpOnly, SameSite=Strict, Path=/）→ 返回 `AccountView`。
2. 后续请求：中间件查 session（12h TTL）→ 注入账号；非 GET 请求必须带 `X-CSRF-TOKEN`，与会话内 CSRF 比对。
3. 登出：删除 session、清 Cookie、返回 204；前端随后重新拉取 CSRF 保持登录页可用。

## 端点（详见 [api.md](../api.md)）

- `GET /api/v1/auth/status` → `{registrationAllowed}`（无账号或 `CLIFF_REGISTRATION_OPEN=true` 时允许注册）。
- `GET /api/v1/auth/csrf` → `{token, headerName}`（headerName 固定 `X-CSRF-TOKEN`）。
- `POST /api/v1/auth/register`（201）/ `POST /api/v1/auth/login` → `AccountView`。
- `GET /api/v1/auth/me` → `AccountView`；`POST /api/v1/auth/logout` → 204。
- `GET /api/v1/crypto/params` → `{enabled, algorithm, publicKey}`（X25519 进程级临时密钥对）。

## 传输加密（默认开启）

- 算法：X25519 + HKDF-SHA256 + AES-256-GCM；HKDF 零盐 info `cliff-transport-v2`；AAD 为 `"<METHOD> <requestURI>"`；信封 `{v:2, epk, iv, ct}`。
- 覆盖范围：仅登录、注册、模型设置的请求体；其余接口明文。只降低被动嗅探风险，不替代 TLS。
- 关闭：`CLIFF_TRANSPORT_ENCRYPTION=false`（本地调试）。
- 失败：畸形/缺失 → 400 `CRYPTO_REQUIRED` 或 `CRYPTO_INVALID`；密文超 64KB → 413 `PAYLOAD_TOO_LARGE`。

## 约束与失败行为

- Argon2id 参数与旧实现一致：salt 16B、hash 32B、并行 1、内存 19456KiB、迭代 2；存储为 PHC 字符串。
- 任何接口不得回显密码/Key；日志不得出现凭据。
- 未登录 → 401 `UNAUTHENTICATED`「请先登录」；CSRF 失效 → 403 `CSRF_INVALID`「安全令牌已过期，请刷新后重试」。
- 登录限流：内存窗口计数，默认 10 次/窗口，超限 429。
- 首账号后注册关闭；注册闸门看账号数而非配置。

## 验证

- 集成测试（`internal/auth/auth_test.go`）：注册→登录→me→登出；重复注册拒绝；错密码 401；未登录 401；缺 CSRF 403；限流 429；加密请求体成功解密与畸形拒绝；过期会话 401 并清理。
- 真实浏览器验收：注册/登录/退出/深链接刷新（见 [development.md](../development.md)）。
