# 产品 AI 工作流与生成规范

本文件约束**产品内部的 AI 能力**（场景分析、故事板泳道标注、三词小说出题、反馈重跑），与根 AGENTS.md 中"AI 编程助手行为规范"是两回事，不要混用。运行形态决策（直连 API，不用 dsh/pi）见 [architecture.md](architecture.md)。

## 场景化契约（scene-v1，2026-12-03）

- **分析单元是场景**：每章一次融合调用，同时产出场景切分（边界锚点句）与各场景拆解；成本与按章拆解持平。
- **规则边界强制**：符号分隔行（整行仅符号 ≤20 字）与章内小标题（短行、无句末标点、两侧空行）为绝对边界，场景不可跨；空行为默认边界，允许整段转场/弱场景带标注并入相邻场景；模型在规则段内用原文锚点细分，服务端定位偏移并逐字校验。
- **无缝覆盖**：场景偏移连续铺满本章；悬空/承上严格互补时确定性合并跨章场景，零额外调用；悬空无承接保持单场景并提示。
- **输出字段**：title、type、summary、function、viewpoint、events（claimType + quote）、characters（quote）、conflict、emotion、hook、边界锚点、悬空/承上标记；不含子节拍、局部 A/B 方案、节拍字段。
- **超长章节**：>12000 字按规则段分批（每批 ≤12000），批间复用悬空/承上合并。
- 契约变更必须升版本号（`scene-v1` → `scene-v2`）并同步校验器与前端类型。

## 三词小说出题（trinovel-v1，2026-12-11）

- 入口：`POST /api/v1/trinovel/ideas`，同步单次调用；prompt 在 `internal/trinovel/prompts.go`（`trinovel-v1`）。
- 输出契约：仅一个 JSON 对象 `{"protagonist":"姓名","words":["词1","词2","词3"]}`；主人公 2–8 字，恰好 3 个互异词、每个 1–12 字。
- 校验与修复：服务端严格解析（拒绝未知字段）并按上述规则校验；失败附问题清单修复 1 次，仍失败 → 502 `TRINOVEL_INVALID`。
- 上下文：不发送灵感碎片内容（模块解耦 + 避免提示注入），不发送用户正文；无缓存。
- 成本与留档：`max_tokens=200`、不设预算、不记 token 账、不保存 raw_response（单次微调用，与 `/ai/test` 同类豁免）；上游错误按统一映射透传。
- 该功能是"任务框架"的明确豁免：无需持久化/取消/重试/预算；若未来扩展为长文生成，必须回到任务框架。

## 调用链（所有模型调用必须走这条链）

```
Service（任务/预算/缓存/重跑反馈）
  → DeepSeekClient.chat(settings, apiKey, system, user, maxTokens, jsonOutput)
      → EndpointGuard.validate(baseUrl)        # SSRF 防护
      → POST {baseUrl}/chat/completions        # temperature=0.3, stream=false
      → 错误映射：401/403→MODEL_AUTH, 429→MODEL_RATE_LIMIT, 402→MODEL_QUOTA,
                  其他非200→MODEL_UNAVAILABLE, 空内容→MODEL_PARSE
  → AnalysisService.validate（JSON 解析 + 字段枚举 + quote 逐字校验 + 锚点定位 + 场景覆盖/边界校验）
  → 失败：ScenePrompts.repair(previous, errors) 回传修复，最多 2 次
  → 落库 result_json + raw_response + token/耗时；反馈重跑追加 history_json
```

禁止绕过该链直接发 HTTP 调模型；故事板复用任务框架（持久化、预算、取消/重试、留档），不另起调用链。三词小说出题复用 DeepSeekClient + EndpointGuard，但不建任务框架（同步单次微调用）。

## BYOK 与密钥

- Key 由用户在「模型设置」提供，AES-GCM 加密存库，主密钥在 private/model.key；接口只回显是否已配置（`hasKey`），不回显任何 Key 片段。
- 开发联调真实 Key 来自用户环境变量 DS_CLIFF：只在进程环境内传递，不落盘、不入日志、不入 git（详见根 AGENTS.md 安全红线）。
- 本地开发用 httptest 假模型端点模拟（测试源码），不连真实网络。

## Prompt 规范

- 系统 prompt：场景拆解在 `internal/analysis/prompts.go`（`scene-v1`）；故事板泳道标注在 `internal/storyboard/prompts.go`（`storyboard-lane-v1`）；三词小说出题在 `internal/trinovel/prompts.go`（`trinovel-v1`，无缓存，版本仅作契约标识），任务表记录版本。
- **改 prompt 必须升版本**：缓存键 = sha(prompt 版本 + 接续期望 + 批次正文)，不升版本则旧缓存不失效。
- 输出契约：只输出一个 JSON 对象；字段名固定；描述用中文；quote 必须原文逐字 ≤50 字；claimType 不得把推断标 fact；不得虚构原文不存在的人物/事件/地点。
- 枚举变更（如 type、function 六选一）= 契约变更，必须升版本并同步校验器与前端类型。

## 输出校验与修复

- 服务端校验在 analysis：JSON 结构 + 字段校验 + quote 原文逐字比对 + 锚点定位 + 规则边界/无缝覆盖 + 悬空承上互补。
- 故事板校验（storyboard）：泳道 1–8 条、名称非空 ≤12 字且唯一；场景归属必须覆盖本批全部场景；超界泳道裁剪、未知场景归属丢弃、未知泳道回退第一条并记 warning。首批定义泳道，后续批次只校验归属并固定引用首批泳道 id。
- 校验失败把错误明细回传模型修复，≤2 次；仍失败则该章（故事板为该次调用）标记失败，可重试。
- 锚点定位失败：该细分作废、回落规则边界并记 warning，任务不因此失败。
- quote 校验：必须在章节原文中逐字存在。

## 预算与推理模型陷阱

- **reasoning_tokens 计入 max_tokens**（deepseek-flash 等推理模型）。MAX_OUTPUT_TOKENS=16384 是实测修复值（4096 会概率性耗尽致空输出）；新分析器输出预算宁大勿小。
- 空内容 + finish_reason=length → 专门提示"模型输出预算耗尽（推理过长）"，不要当成普通解析失败。
- 任务级预算：estimate 预估（PROMPT_OVERHEAD_TOKENS=900/次）→ start 可设上限 → 超预算停止；网络错误重试 3 次。
- 预估校准（2026-11-28 真机）：场景拆解每章输出约 5,000 token；故事板泳道标注 = 900 tokens/批开销 + 场景摘要字数 + 60 tokens/场景（下限 2,000）；每批 ≤800 场景且摘要 ≤30000 字，调用数 = 实际批数。以实测校准；推理 token 计入输出是预估偏小的主因，改模型/effort 后需重新校准。
- 成本控制原则：一次融合调用覆盖一章切分+拆解；>12000 字才分批；分组、泳道、归属调整零调用。

## 反馈重跑

- 按章重跑：可选反馈文本 + 服务端附上一版结构化结果，要求输出完整修正版；一次性生效、绕缓存、计入花费、追加 history_json。
- 故事板重生成：可选反馈 + 上一版泳道定义（仅 lanes，控制上下文），一次性、不读缓存；成功后旧分组/泳道/归属校正失效。
- 反馈文本不得包含原文长段（提示词只允许用户描述问题）；留档仅供追溯。

## 生成内容治理

- 保留原始输入与 raw_response，保证可追溯。
- AI 结果与人工校正分层存储；用户确认前不覆盖已有内容。
- 长文本按章分段处理（章节是天然分段单元）；跨章聚合优先确定性计算。
- 知识库/报告已砍出本期；看板卡片内容由场景有效拆解确定性聚合，零新增调用。

## 新增分析器检查清单

1. 复用任务框架与调用链；定义 prompt 常量与版本号。
2. 定义 JSON 契约 + 校验器规则 + repair 提示。
3. 输出预算 ≥16384 起步，处理 finish_reason=length。
4. 缓存键包含批次正文 sha、接续提示位与 prompt 版本；失效传播接入。
5. 预算/取消/重试/花费累计接入；raw_response 留档。
6. 集成测试用 mock 模型覆盖：成功、校验失败修复、预算耗尽、取消、重试、反馈重跑。

> 轻量同步调用（如 `trinovel-v1`）可豁免任务框架与预算，但必须复用 DeepSeekClient/EndpointGuard、定义版本与校验器，并用 mock 覆盖成功与修复失败。
