# 模型调用（DeepSeek）

状态：设计定稿，待实现（`internal/ai`）。模型契约细节见 [ai-workflow.md](../ai-workflow.md)，运行形态决策见 [architecture.md](../architecture.md)。

## 责任与源码真相

- 负责：模型设置（BYOK，Key 加密存储与掩码回显）、DeepSeekClient、EndpointGuard（SSRF 防护）、错误映射、重试与修复、预算估算。
- 不负责：业务 prompt 的组装与结果校验（各分析域负责）。
- 表：`model_settings`（每账号一条）。

## 运行时路径

1. 保存设置：请求体（传输加密）→ EndpointGuard 校验 baseUrl → Key AES-256-GCM 加密落库（服务端密钥文件在数据目录，不进 git）→ 回显只给掩码与模型名。
2. 调用：业务域构造 messages → DeepSeekClient 发 `POST {baseUrl}/chat/completions`（temperature 0.3，stream=false，max_tokens=16384）→ 解析 JSON → 业务域校验（quote 逐字等）→ 失败进入修复（≤2 次）→ 原始响应随结果落库。
3. 失败映射：401/403 → `MODEL_AUTH`；429 → `MODEL_RATE_LIMIT`；402 → `MODEL_QUOTA`；其他非 200 → `MODEL_UNAVAILABLE`；网络错误重试 3 次后 `MODEL_UNAVAILABLE`；空内容/解析失败 → `MODEL_PARSE`。
4. 预算：场景分析估算 = prompt 开销 900 tokens/次 + 输出预估 5000 tokens/章；故事板泳道标注按批次单独估算；单价可配；预算检查在任务开始前（见 [scene-analysis.md](scene-analysis.md)、[storyboard.md](storyboard.md)）。

## 状态与存储

- Key 只以密文存在 `model_settings.api_key_encrypted`；解密仅发生在调用瞬间，内存即用即弃，不落日志。
- 秘钥文件由服务端首次启动生成，位于数据目录，权限 0600。

## 约束与失败行为

- **Key 安全红线**：真实 Key 只在用户环境变量 DS_CLIFF；任何日志/接口/导出不得出现明文；验证只报告长度/前缀。
- EndpointGuard：仅 http(s)；禁回环、私网、链路本地；禁止跟随重定向。测试用假端点通过显式白名单放行。
- 推理模型 reasoning_tokens 计入 max_tokens：输出预算 ≥16384；`finish_reason=length` 单独上报"输出被截断"。
- 超时与并发可配；单账号串行调用为主，避免限流。
- 生产直连 DeepSeek API，不引入 dsh/pi 运行时；场景分析与故事板泳道标注是模型调用，卡片分组/泳道调整/看板展示零调用。

## 验证

- 集成测试（计划 `internal/ai/ai_test.go`）：设置掩码回显、Guard 拒绝内网/重定向、错误码映射、重试与修复上限、Key 不出现在日志。
- 假模型端点用 httptest，不连真实网络；真实 Key 仅人工验收且报告花费。
