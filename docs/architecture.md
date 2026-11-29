# 系统架构

## 总体形态

单体 Spring Boot 应用，内嵌 Vue 前端静态资源，单 JAR 部署；SQLite 单文件数据库；私有数据目录存原文与密钥材料。无消息队列、无外部缓存、无 ORM。

```
浏览器 (Vue 3 SPA)
   │  Cookie 会话 + CSRF
   ▼
Spring Boot (:8080)
   ├── Controller 层（鉴权入口 + 归属校验 + 参数校验）
   ├── Service 层（业务逻辑、事务）
   ├── JdbcTemplate → SQLite (data-dir/cliff.db)
   ├── PrivateStorage → data-dir/private/（原文、模型主密钥）
   └── DeepSeekClient → 用户 BYOK 的模型端点（经 ModelEndpointGuard）
```

## 后端模块职责（src/main/java/com/cliff/）

| 包 | 职责 | 关键类 |
| --- | --- | --- |
| auth | 账号、会话、注册开关、CSRF | AccountService、AuthController |
| book | 书籍 CRUD、归属校验、级联删除 | BookService |
| manuscript | 导入（TXT/MD/EPUB）、清洗、切章、章节校正、阅读、搜索 | ImportService、EpubTextExtractor、CleaningService、SplitService、ChapterService、SplitSuggestionService、TextStore |
| model | BYOK 模型设置、Key 加密、SSRF 防护、DeepSeek 调用 | ModelSettingsService、ModelEndpointGuard、DeepSeekClient |
| analysis | 持久分析任务、预算、缓存、结构化校验与修复、章节校正 | AnalysisService、AnalysisPrompts、ChapterAnalysis |
| knowledge | 人物/伏笔聚合与管理（确定性，零模型调用） | KnowledgeService |
| storyboard | 故事板生成：基于章节拆解的场景切分与线索标注（独立任务） | StoryboardService、StoryboardPrompts |
| report | 全书报告聚合、编辑、Markdown/JSON 导出 | ReportService、ExportService |
| storage | 私有目录与数据库路径 | PrivateStorage |
| web | 统一错误格式、健康检查 | ApiException、ApiExceptionHandler |
| config | 安全、数据库、JSON、传输过滤、配置属性 | SecurityConfig、DatabaseConfig、CliffProperties |

新功能放置规则：按业务域进对应包；跨域通用逻辑优先放已有 util 性质的类（如 TextStore），不新建抽象层。

## 核心数据流

1. **导入**：字节 → 编码识别/EPUB 解析 → 规范化 UTF-8 工作文本；原始字节存 `private/texts/{bookId}/original.bin`，工作文本存 `working.txt`；sources 表记录元数据。
2. **清洗**：规则预览 → 用户确认行号 → 重写 working.txt；**清洗会删除全部 chapters 并置 split_at=NULL**。
3. **切章**：规则引擎（SplitService）产出 chapters 行（start_offset/end_offset 指向 working.txt）；模型兜底（SplitSuggestionService）只产建议，用户应用后才落库。章节正文 = working.txt 按偏移 substring，不单独存正文。
4. **分析**：AnalysisService 建持久任务 → 逐章调 DeepSeekClient → JSON 校验（失败回传修复 ≤2 次）→ chapter_analyses 落库（含 raw_response）；cache_key = sha(章节原文) + prompt 版本，命中 analysis_cache 则跳过调用。
5. **故事板**：StoryboardService 只读有效章节拆解（不读原文）→ 按 20 章分块做场景切分（跨块续接场景由服务端合并）→ 全书一次剧情线标注（模型按书命名 1–8 条，服务端生成泳道 id）→ storyboard_tasks 落库（result_json 含 lanes 与 scenes[].lane）；人工校正存 storyboard_edits，按首次出现章号关联回章节。
6. **知识库/报告**：从"有效结果"（chapter_analysis_edits 优先于 AI 结果）确定性聚合，**不调模型**。
7. **删除书籍**：级联删行 + 清 analysis_cache + 删 texts 目录。

## 分析任务框架（新分析器必须复用）

- 任务持久化在 analysis_tasks（状态、进度、token、花费、错误），重启可恢复/重试。
- 预算：estimate 预估 → start 可设上限 → 超预算停止；支持取消与失败重试。
- 每章留档 raw_response、attempts、elapsed_ms；网络错误重试 NETWORK_ATTEMPTS=3。
- 输出预算 MAX_OUTPUT_TOKENS=16384（推理模型 reasoning_tokens 计入 max_tokens，见 docs/ai-workflow.md）。
- prompt 版本化（AnalysisPrompts.CHAPTER_VERSION），改 prompt 必须升版本使缓存失效。
- 故事板使用独立任务表（storyboard_tasks，粒度=块/次调用而非按章），复用预算、取消、网络重试、修复重试与 raw 留档约定（StoryboardService）。

## 存储布局（cliff.data-dir）

```
data-dir/
├── cliff.db                  # SQLite（WAL），全部业务数据 + Spring Session
└── private/
    ├── model.key             # 模型 Key 加密主密钥（0600）
    └── texts/{bookId}/
        ├── original.bin      # 导入原始字节（TXT/MD/EPUB 原样）
        └── working.txt       # 规范化 UTF-8 工作文本（清洗/切章/章节操作的对象）
```

## 安全架构

- 会话：Spring Session JDBC，HttpOnly Cookie；CSRF token 经 `/api/auth/csrf` 获取，非 GET 必带。
- 密码 BCrypt；首个账号注册后注册关闭。
- 归属校验：所有书籍接口先 `books.get(ownerId, bookId)`（他人 403、不存在 404）。
- BYOK Key：AES-GCM 加密存 model_settings（key_cipher/key_nonce），主密钥在 private/model.key；接口只回显掩码。
- SSRF：ModelEndpointGuard 校验 baseUrl（禁内网/回环/非 http(s)，HttpClient 禁重定向）。
- 传输：默认允许明文 HTTP（仅限可信内网或回环）；应用不做运行时 TLS 强制，公网必须由前置代理终止 TLS。
- 关键请求加密（默认开启）：服务启动生成临时 X25519 密钥对，`GET /api/crypto/params` 公开公钥；浏览器为每个受保护请求生成临时密钥对，ECDH → HKDF-SHA256 → AES-256-GCM（AAD 绑定方法与路径），信封 v2 携带 epk/iv/ct。覆盖登录、注册与模型设置三个请求体；每次请求现取参数，服务重启换钥对浏览器透明。该层只降低被动局域网嗅探风险，不防主动中间人，不替代 TLS。
- 日志不输出书名、原文、Key 等用户数据。

## 部署

单 JAR + systemd（scripts/install-service.sh：/opt/cliff、cliff 系统账号、每日备份 timer）；备份/恢复为 Python 脚本（backup.py/restore.py，保留 7 天）。生产机资源有限（2 核 4 线程），避免引入重依赖与常驻后台线程池膨胀。