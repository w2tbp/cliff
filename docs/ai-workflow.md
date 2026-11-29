# 产品 AI 工作流与生成规范

本文件约束**产品内部的 AI 能力**（拆书分析器、模型兜底切章、未来的追问等），与根 AGENTS.md 中"AI 编程助手行为规范"是两回事，不要混用。

## 调用链（所有模型调用必须走这条链）

```
Service（任务/预算/缓存）
  → DeepSeekClient.chat(settings, apiKey, system, user, maxTokens, jsonOutput)
      → ModelEndpointGuard.validate(baseUrl)   # SSRF 防护
      → POST {baseUrl}/chat/completions        # temperature=0.3, stream=false
      → 错误映射：401/403→MODEL_AUTH, 429→MODEL_RATE_LIMIT, 402→MODEL_QUOTA,
                  其他非200→MODEL_UNAVAILABLE, 空内容→MODEL_PARSE
  → AnalysisService.validate（JSON 解析 + ChapterAnalysis Bean Validation + quote 逐字校验）
  → 失败：AnalysisPrompts.repair(previous, errors) 回传修复，最多 2 次
  → 落库 result_json + raw_response + token/耗时
```

禁止绕过该链直接发 HTTP 调模型；新分析器复用 AnalysisService 的任务框架（持久化、预算、取消/重试、留档），不另起调用链。

## BYOK 与密钥

- Key 由用户在「模型设置」提供，AES-GCM 加密存库，主密钥在 private/model.key；接口只回显掩码。
- 开发联调真实 Key 来自用户环境变量 DS_CLIFF：只在进程环境内传递，不落盘、不入日志、不入 git（详见根 AGENTS.md 安全红线）。
- 本地开发用 mockrunner.MockModelRunner（test 源码）模拟模型端点，避免消耗真实额度。

## Prompt 规范

- 系统 prompt 集中在 AnalysisPrompts，带版本号（CHAPTER_VERSION="chapter-v1"）；故事板 prompt 在 StoryboardPrompts（storyboard-scene-v1 / storyboard-thread-v2，PROMPT_VERSION 为两者拼接）。
- **改 prompt 必须升版本**：cache_key = sha(章节原文) + prompt 版本，不升版本则旧缓存不失效。
- 输出契约：只输出一个 JSON 对象；字段名固定；描述用中文；quote 必须原文逐字 ≤50 字；claimType 不得把推断标 fact；不得虚构原文不存在的人物/事件/地点。
- 枚举变更（如 function 六选一）= 契约变更，必须升版本并同步校验器与前端类型。

## 输出校验与修复

- 服务端校验在 AnalysisService.validate：JSON 结构 + ChapterAnalysis 上的 Bean Validation + quote 原文逐字比对；前端 TS 类型不代替服务端校验。
- 故事板校验（StoryboardService）：场景必须连续覆盖本次全部章节、首尾落在范围内、相邻场景不留空章、fromChapter≤toChapter；剧情线数组长度等于场景数、名称为非空 ≤12 字、去重后 1–8 条。
- 校验失败把错误明细回传模型修复，≤2 次；仍失败则该章（故事板为该次调用）标记失败，可重试。
- quote 校验：必须在章节原文中逐字存在。

## 预算与推理模型陷阱

- **reasoning_tokens 计入 max_tokens**（deepseek-flash 等推理模型）。MAX_OUTPUT_TOKENS=16384 是实测修复值（4096 会概率性耗尽致空输出）；新分析器输出预算宁大勿小。
- 空内容 + finish_reason=length → 专门提示"模型输出预算耗尽（推理过长）"，不要当成普通解析失败。
- 任务级预算：estimate 预估（含 PROMPT_OVERHEAD_TOKENS=900/章）→ start 可设上限 → 超预算停止；网络错误重试 3 次。
- 预估按真机实测校准（2026-11-28）：拆解每章输出约 5,000 token（OUTPUT_TOKENS_ESTIMATE）；故事板每 20 章块约 18,000、剧情线调用按每章 500（下限 2,000）。推理 token 计入输出是预估偏小的主因，改模型/effort 后需重新校准。
- 成本控制原则（PRD 7.1）：不是每章调全部分析器；能合并的合并，能条件触发的条件触发；技法类分析只抽样关键章节。

## 生成内容治理

- 保留原始输入与 raw_response，保证可追溯。
- AI 结果与人工校正分层存储；用户确认前不覆盖已有内容。
- 长文本按章分段处理（章节是天然分段单元）；跨章聚合优先确定性计算，确需模型时走任务框架。
- 故事板（P1）是跨章结构分析：输入为有效章节拆解（摘要/事件/冲突/情绪/钩子），不重读原文；每个 20 章块一次场景切分调用，最后全书一次线索标注调用，预估调用数 = 块数 + 1。
- 聚合类功能（知识库、报告、曲线）零新增模型调用。

## P1 新增分析器检查清单

1. 复用任务框架与调用链；定义 prompt 常量与版本号。
2. 定义 JSON 契约 + 校验器规则 + repair 提示。
3. 输出预算 ≥16384 起步，处理 finish_reason=length。
4. 缓存键包含原文 sha 与 prompt 版本；失效传播接入。
5. 预算/取消/重试/花费累计接入；raw_response 留档。
6. 集成测试用 mock 模型覆盖：成功、校验失败修复、预算耗尽、取消、重试。