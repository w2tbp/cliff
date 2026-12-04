# 模型调用（DeepSeek）

状态：已实现（`internal/ai`）。模型契约细节见 [ai-workflow.md](../ai-workflow.md)，运行形态决策见 [architecture.md](../architecture.md)。

## 责任与源码真相

- 负责：模型设置（BYOK，Key 加密存储、`hasKey` 状态回显）、模型候选列表维护（按账号增删）、DeepSeekClient、EndpointGuard（SSRF 防护）、错误映射、网络重试。
- 前端入口：左侧导航「系统配置」页内的「模型设置」区块（[SettingsView.vue](../../web/src/modules/settings/SettingsView.vue) 组合 [ModelSettings.vue](../../web/src/modules/ai/ModelSettings.vue)），不再使用顶部弹窗。
- 不负责：业务 prompt 组装、结果校验与修复、预算估算（各分析域负责）。
- 表：`model_settings`（每账号一条）、`model_options`（每账号一条 JSON 列表，无行 = 内置默认）。

## 运行时路径

1. 保存设置：请求体（传输加密）→ 参数校验（baseUrl/模型名/单价/Key 长度）→ EndpointGuard 校验 baseUrl → Key AES-256-GCM 加密落库（主密钥文件在数据目录，不进 git）→ 响应只给配置项与 `hasKey`。
2. 模型候选列表：从未维护过时 GET 返回内置默认（deepseek-flash 2/8、deepseek-v4-pro 9/27，元/百万 token）；任何增删都把整个列表落库，删除到空后保持为空，不回填默认。列表只服务前端候选与单价预填，保存设置仍以 `model_settings` 为准。
3. 调用：业务域构造 messages → DeepSeekClient 发 `POST {baseUrl}/chat/completions`（temperature 0.3，stream=false，默认 max_tokens=16384）→ 解析 JSON → 业务域校验 → 原始响应随结果落库。
4. 失败映射：401/403 → `MODEL_AUTH`；429 → `MODEL_RATE_LIMIT`；402 → `MODEL_QUOTA`；其他非 200 与重定向 → `MODEL_UNAVAILABLE`；网络错误重试 3 次（200/400ms 退避）后 `MODEL_UNAVAILABLE`；空内容/解析失败/输出被截断 → `MODEL_PARSE`。
5. 预算：场景分析估算 = prompt 开销 900 tokens/次 + 输出预估 5000 tokens/章；故事板泳道标注按批次单独估算；单价可配；预算检查在任务开始前（见 [scene-analysis.md](scene-analysis.md)、[storyboard.md](storyboard.md)）。

## 状态与存储

- Key 只以密文存在 `model_settings.key_cipher`/`key_nonce`；解密仅发生在调用瞬间，内存即用即弃，不落日志。
- 主密钥由服务端首次启动生成于数据目录，权限 0600；单文件 32 字节，损坏则启动报错。
- 保存设置时 `apiKey` 为 null/缺省/空白表示保留已存 Key；`DELETE /api/v1/ai/key` 清空密文。

## 约束与失败行为

- **Key 安全红线**：真实 Key 只在用户环境变量 DS_CLIFF；任何日志/接口/导出不得出现明文；验证只报告长度/前缀。
- 设置响应只有 `hasKey` 布尔，不回显 Key 明文、掩码或片段；`Connection` 的 Key 字段不导出，避免误序列化。
- EndpointGuard：生产仅 HTTPS；禁凭据、查询参数、锚点；解析主机拒绝回环、私网、链路本地、CGNAT、组播等地址；字面量 IP 同样校验；客户端禁止跟随重定向。测试通过显式主机白名单放行 httptest 端点，无生产降级开关。
- 推理模型 reasoning_tokens 计入 max_tokens：输出预算 ≥16384；`finish_reason=length` 单独上报"输出被截断"。
- 超时固定：DNS 5s、连接与 TLS 各 10s、响应头与整体各 120s；单账号串行调用为主，暂无并发配置。
- 生产直连 DeepSeek API，不引入 dsh/pi 运行时；场景分析与故事板泳道标注是模型调用，卡片分组/泳道调整/看板展示零调用。

## 验证

- `internal/ai/ai_test.go`：Guard（协议/凭据/解析失败/内网与 CGNAT/字面量 IP/白名单）、密钥库（0600、加解密、重载、损坏）、设置全生命周期（保留与清除 Key、响应不含 Key）、模型列表（默认项、增删、重名与非法输入、清空不回填、账号隔离）、错误码映射、重定向不跟随、网络重试次数、客户端复验端点。
- `internal/server/ai_http_test.go`：路由鉴权、默认设置、非法 baseUrl、账号隔离、保存/清除/`hasKey`、无 Key 连接测试、模型列表增删路由与重名/不存在错误码；不发起真实模型请求。
- 假模型端点用 httptest，不连真实网络；真实 Key 仅人工验收且报告花费。
