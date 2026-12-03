# src/AGENTS.md — 后端开发规范

> **遗留模块（迁移中，只读参考）**：2026-12-03 起项目改用 Go 全栈重写（见根 [AGENTS.md](../AGENTS.md)）。本目录为 Spring Boot 旧实现，仅用于功能对等迁移参照：**不新增功能、不修不相关 bug**，对等验收后整体删除。新后端代码在仓库根 `internal/`。

先读根 [AGENTS.md](../AGENTS.md)、[docs/architecture.md](../docs/architecture.md)、[docs/database.md](../docs/database.md)；涉及模型调用再读 [docs/ai-workflow.md](../docs/ai-workflow.md)。

## 分层与包

- 业务域按 `com.cliff.{auth,book,manuscript,ai,analysis,knowledge,storyboard,report}` 分包，域内再分层：
  - `interfaces/`：Controller + `interfaces/dto`（请求/响应 DTO）；
  - `application/`：Service + `application/dto`（应用层视图/命令对象）；
  - `domain/`：领域规则、值对象、prompt、守卫（如 ModelEndpointGuard、ChapterAnalysis）；
  - `infrastructure/`：JdbcTemplate 仓储、文件与模型客户端。
- 通用能力：`common/api`（ApiResponse/ApiException/ApiError/ApiExceptionHandler/ApiResponseAdvice）、`common/web`（健康检查、SPA 路由回退）、`infrastructure/storage`（PrivateStorage、TextStore）、`config`。
- Controller：Principal → `books.get(ownerId, bookId)` 归属校验 → Bean Validation → 调 Service；不写业务逻辑。
- Service：业务与事务（@Transactional）；数据访问统一 JdbcTemplate + 手写 SQL（无 ORM，不要引入）。
- API 统一前缀 `/api/v1`；成功由 ApiResponseAdvice 包 `{code,message,data,errorCode,timestamp}`，导出等 ResponseEntity 原样返回。DTO 一律独立文件，不塞进 Controller。
- 配置属性集中在 CliffProperties（cliff.*），不擅自加配置项。

## Java 约定

- Java 17：record 做 DTO/视图，文本块写 prompt/SQL 片段；沿用现有命名与包结构。
- 业务错误抛 `ApiException(HttpStatus, "MACHINE_CODE", "中文提示")`；不要吞异常、不要返回裸错误字符串。
- Jackson：避免 `ObjectNode.withArray`；null 字段序列化为 NullNode。
- 时间用 `Instant.now().toString()` 存 TEXT；id 用 `UUID.randomUUID().toString()`。
- 文件写入走 TextStore 的临时文件 + 原子 move 模式；私有路径只经 PrivateStorage。
- 默认不写注释；只在"为什么"不明显时写一行（如 chapter_id 无外键的刻意设计）。

## 数据库

- 结构变更 = 新增 `db/00N-xxx.sql` + changelog.xml changeSet；**禁止改已发布迁移**。
- 改表结构同步更新 docs/database.md。
- 记住关键语义：清洗清空章节；chapter_id 下游无外键；有效结果 = 校正优先；缓存键 = sha(原文)+prompt 版本。

## 模型调用

- 一律走 DeepSeekClient + ModelEndpointGuard；任务/预算/重试复用既有任务框架（逐章分析走 AnalysisService，故事板走 StoryboardService），禁止自建 HTTP 调模型。
- 改 prompt 必须升版本号：AnalysisPrompts（逐章）或 StoryboardPrompts（故事板）；输出预算与 finish_reason=length 处理见 docs/ai-workflow.md。
- 聚合类功能（knowledge/report）零模型调用；故事板是结构分析，有模型调用，不要按聚合处理。

## 测试

- 集成测试模式：@SpringBootTest RANDOM_PORT + `cliff.auth-attempts-per-window=1000` + dev profile + @DynamicPropertySource 临时数据目录；参考 ManuscriptIntegrationTest。
- 额外账号用 jdbc 直插 accounts（注入 PasswordEncoder）+ login，不要走注册（首账号后关闭）。
- 必测：成功路径、越权 401/403、非法输入 400、边界（空文件/超限/编码不符）。
- 测试数据用 API/jdbc 构造，不依赖 .local 真实数据。
- 提交前全量 `mvn test` 全绿。
