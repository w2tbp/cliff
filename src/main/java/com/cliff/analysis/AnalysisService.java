package com.cliff.analysis;

import com.cliff.manuscript.ChapterService;
import com.cliff.manuscript.TextStore;
import com.cliff.model.DeepSeekClient;
import com.cliff.model.ModelSettingsService;
import com.cliff.web.ApiException;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.fasterxml.jackson.databind.node.ObjectNode;
import jakarta.annotation.PreDestroy;
import jakarta.validation.ConstraintViolation;
import jakarta.validation.Validator;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.time.Instant;
import java.util.HexFormat;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.stream.Collectors;
import org.springframework.boot.context.event.ApplicationReadyEvent;
import org.springframework.context.event.EventListener;
import org.springframework.http.HttpStatus;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

@Service
public class AnalysisService {
    private static final int PROMPT_OVERHEAD_TOKENS = 900;
    // 实测 deepseek-flash 默认高 effort 的推理 token 计入输出，每章约 5 千
    private static final int OUTPUT_TOKENS_ESTIMATE = 5000;
    private static final int MAX_OUTPUT_TOKENS = 16384;
    private static final int NETWORK_ATTEMPTS = 3;
    private static final int MAX_REPAIRS = 2;

    private final JdbcTemplate jdbc;
    private final ChapterService chapters;
    private final TextStore texts;
    private final ModelSettingsService settings;
    private final DeepSeekClient client;
    private final Validator validator;
    private final ObjectMapper mapper = new ObjectMapper();
    private final ExecutorService executor = Executors.newFixedThreadPool(2);
    private final Map<String, RunHandle> running = new ConcurrentHashMap<>();

    public AnalysisService(JdbcTemplate jdbc, ChapterService chapters, TextStore texts,
                           ModelSettingsService settings, DeepSeekClient client, Validator validator) {
        this.jdbc = jdbc;
        this.chapters = chapters;
        this.texts = texts;
        this.settings = settings;
        this.client = client;
        this.validator = validator;
    }

    @EventListener(ApplicationReadyEvent.class)
    public void recoverInterrupted() {
        jdbc.update("UPDATE analysis_tasks SET status = 'interrupted', updated_at = ? WHERE status = 'running'",
                Instant.now().toString());
    }

    @PreDestroy
    void shutdown() {
        executor.shutdownNow();
    }

    public Estimate estimate(String bookId) {
        ModelSettingsService.SettingsView config = settings.view(bookOwner(bookId));
        List<ChapterService.Chapter> all = chapters.list(bookId);
        if (all.isEmpty()) {
            throw new ApiException(HttpStatus.BAD_REQUEST, "NO_CHAPTERS", "请先完成切章");
        }
        String text = texts.readWorking(bookId);
        long input = 0;
        for (ChapterService.Chapter chapter : all) {
            input += chapter.endOffset() - chapter.startOffset() + PROMPT_OVERHEAD_TOKENS;
        }
        long output = (long) all.size() * OUTPUT_TOKENS_ESTIMATE;
        double cost = (input * config.inputPrice() + output * config.outputPrice()) / 1_000_000;
        return new Estimate(all.size(), input, output, round(cost), config.model(), text.length());
    }

    @Transactional
    public TaskView start(String ownerId, String bookId, Double budget) {
        if (budget != null && (budget <= 0 || budget > 10000)) {
            throw new ApiException(HttpStatus.BAD_REQUEST, "INVALID_BUDGET", "预算需为 0–10000 元");
        }
        var existing = jdbc.query("SELECT id FROM analysis_tasks WHERE book_id = ? AND status = 'running'",
                (row, index) -> row.getString("id"), bookId);
        if (!existing.isEmpty()) {
            return task(bookId, existing.get(0));
        }
        ModelSettingsService.Stored stored = settings.require(ownerId);
        List<ChapterService.Chapter> all = chapters.list(bookId);
        if (all.isEmpty()) {
            throw new ApiException(HttpStatus.BAD_REQUEST, "NO_CHAPTERS", "请先完成切章");
        }
        String text = texts.readWorking(bookId);
        long input = 0;
        for (ChapterService.Chapter chapter : all) {
            input += chapter.endOffset() - chapter.startOffset() + PROMPT_OVERHEAD_TOKENS;
        }
        long output = (long) all.size() * OUTPUT_TOKENS_ESTIMATE;
        double estimate = round((input * stored.inputPrice() + output * stored.outputPrice()) / 1_000_000);
        String taskId = UUID.randomUUID().toString();
        String now = Instant.now().toString();
        jdbc.update("INSERT INTO analysis_tasks(id, book_id, owner_id, status, model, prompt_version, budget, "
                        + "estimate, total_chapters, created_at, updated_at) VALUES (?, ?, ?, 'running', ?, ?, ?, ?, ?, ?, ?)",
                taskId, bookId, ownerId, stored.model(), AnalysisPrompts.CHAPTER_VERSION, budget, estimate,
                all.size(), now, now);
        for (ChapterService.Chapter chapter : all) {
            String content = text.substring(chapter.startOffset(), chapter.endOffset());
            jdbc.update("INSERT INTO chapter_analyses(id, task_id, book_id, chapter_id, position, title, status, "
                            + "cache_key, updated_at) VALUES (?, ?, ?, ?, ?, ?, 'pending', ?, ?)",
                    UUID.randomUUID().toString(), taskId, bookId, chapter.id(), chapter.position(), chapter.title(),
                    cacheKey(content, stored.model()), now);
        }
        enqueue(taskId);
        return task(bookId, taskId);
    }

    public TaskView latest(String bookId) {
        var ids = jdbc.query("SELECT id FROM analysis_tasks WHERE book_id = ? ORDER BY created_at DESC, id LIMIT 1",
                (row, index) -> row.getString("id"), bookId);
        return ids.isEmpty() ? null : task(bookId, ids.get(0));
    }

    public List<ChapterRow> chapterRows(String bookId, String taskId) {
        return jdbc.query("SELECT * FROM chapter_analyses WHERE task_id = ? AND book_id = ? ORDER BY position",
                AnalysisService::mapRow, taskId, bookId);
    }

    public ChapterView chapterView(String bookId, String chapterId) {
        String content = chapterContent(bookId, chapterId);
        if (content == null) {
            throw new ApiException(HttpStatus.NOT_FOUND, "CHAPTER_NOT_FOUND", "章节不存在");
        }
        ChapterView view = buildView(bookId, chapterId, content);
        if (view == null) {
            throw new ApiException(HttpStatus.NOT_FOUND, "ANALYSIS_NOT_FOUND", "该章节暂无分析结果");
        }
        return view;
    }

    public List<ChapterView> chapterViews(String bookId) {
        String text = texts.readWorking(bookId);
        List<ChapterView> views = new java.util.ArrayList<>();
        for (ChapterService.Chapter chapter : chapters.list(bookId)) {
            if (chapter.endOffset() > text.length()) continue;
            ChapterView view = buildView(bookId, chapter.id(), text.substring(chapter.startOffset(), chapter.endOffset()));
            if (view != null) views.add(view);
        }
        return views;
    }

    private ChapterView buildView(String bookId, String chapterId, String content) {
        String currentSha = sha(content);
        AiResult ai = latestAi(bookId, chapterId);
        if (ai != null && ai.contentSha().isEmpty()) {
            jdbc.update("UPDATE chapter_analyses SET content_sha = ? WHERE id = ?", currentSha, ai.id());
            ai = new AiResult(ai.id(), ai.taskId(), ai.resultJson(), ai.updatedAt(), currentSha);
        }
        var edits = jdbc.query("SELECT result_json, base_content_sha, edited_at FROM chapter_analysis_edits "
                        + "WHERE book_id = ? AND chapter_id = ?",
                (row, index) -> new EditRow(row.getString("result_json"), row.getString("base_content_sha"),
                        row.getString("edited_at")), bookId, chapterId);
        if (ai == null && edits.isEmpty()) return null;
        JsonNode aiResult = ai == null ? null : readTree(ai.resultJson());
        if (!edits.isEmpty()) {
            EditRow edit = edits.get(0);
            return new ChapterView(chapterId, ai == null ? "" : ai.taskId(), AnalysisPrompts.CHAPTER_VERSION,
                    readTree(enrich(edit.resultJson(), content)), "user",
                    !edit.baseContentSha().equals(currentSha), ai == null ? null : ai.updatedAt(),
                    edit.editedAt(), aiResult, currentSha);
        }
        return new ChapterView(chapterId, ai.taskId(), AnalysisPrompts.CHAPTER_VERSION, aiResult, "ai",
                !ai.contentSha().equals(currentSha), ai.updatedAt(), null, null, currentSha);
    }

    @Transactional
    public ChapterView saveEdit(String bookId, String chapterId, JsonNode result) {
        String content = chapterContent(bookId, chapterId);
        if (content == null) {
            throw new ApiException(HttpStatus.NOT_FOUND, "CHAPTER_NOT_FOUND", "章节不存在");
        }
        String raw;
        try {
            raw = mapper.writeValueAsString(stripDerived(result));
        } catch (Exception exception) {
            throw new ApiException(HttpStatus.BAD_REQUEST, "INVALID_ANALYSIS", "校正内容不是有效 JSON");
        }
        String errors = validate(raw, content);
        if (errors != null) {
            throw new ApiException(HttpStatus.BAD_REQUEST, "INVALID_ANALYSIS", errors);
        }
        AiResult ai = latestAi(bookId, chapterId);
        String now = Instant.now().toString();
        jdbc.update("INSERT INTO chapter_analysis_edits(chapter_id, book_id, result_json, base_content_sha, "
                        + "base_updated_at, edited_at) VALUES (?, ?, ?, ?, ?, ?) "
                        + "ON CONFLICT(chapter_id) DO UPDATE SET result_json = excluded.result_json, "
                        + "base_content_sha = excluded.base_content_sha, base_updated_at = excluded.base_updated_at, "
                        + "edited_at = excluded.edited_at",
                chapterId, bookId, enrich(raw, content), sha(content), ai == null ? "" : ai.updatedAt(), now);
        return chapterView(bookId, chapterId);
    }

    @Transactional
    public void deleteEdit(String bookId, String chapterId) {
        jdbc.update("DELETE FROM chapter_analysis_edits WHERE book_id = ? AND chapter_id = ?", bookId, chapterId);
    }

    public String chapterContent(String bookId, String chapterId) {
        var rows = jdbc.query("SELECT start_offset, end_offset FROM chapters WHERE id = ? AND book_id = ?",
                (rs, index) -> new int[] {rs.getInt("start_offset"), rs.getInt("end_offset")}, chapterId, bookId);
        if (rows.isEmpty()) return null;
        String text = texts.readWorking(bookId);
        if (rows.get(0)[1] > text.length()) return null;
        return text.substring(rows.get(0)[0], rows.get(0)[1]);
    }

    private AiResult latestAi(String bookId, String chapterId) {
        var rows = jdbc.query("SELECT id, task_id, result_json, updated_at, content_sha FROM chapter_analyses "
                        + "WHERE book_id = ? AND chapter_id = ? AND status = 'done' "
                        + "ORDER BY updated_at DESC LIMIT 1",
                (row, index) -> new AiResult(row.getString("id"), row.getString("task_id"),
                        row.getString("result_json"), row.getString("updated_at"), row.getString("content_sha")),
                bookId, chapterId);
        return rows.isEmpty() ? null : rows.get(0);
    }

    private JsonNode stripDerived(JsonNode node) {
        if (node.isObject()) {
            ObjectNode object = (ObjectNode) node;
            object.remove("evidence");
            object.remove("unsupported");
            object.forEach(this::stripDerived);
        } else if (node.isArray()) {
            node.forEach(this::stripDerived);
        }
        return node;
    }

    private JsonNode readTree(String raw) {
        try {
            return mapper.readTree(raw);
        } catch (Exception exception) {
            throw new ApiException(HttpStatus.INTERNAL_SERVER_ERROR, "INTERNAL_ERROR", "分析结果读取失败");
        }
    }

    public TaskView cancel(String bookId, String taskId) {
        requireTask(bookId, taskId);
        RunHandle handle = running.get(taskId);
        if (handle != null) {
            handle.cancelled = true;
            Thread worker = handle.worker;
            if (worker != null) worker.interrupt();
        }
        jdbc.update("UPDATE analysis_tasks SET status = 'cancelled', updated_at = ? "
                + "WHERE id = ? AND status = 'running'", Instant.now().toString(), taskId);
        return task(bookId, taskId);
    }

    @Transactional
    public TaskView retry(String bookId, String taskId) {
        TaskView view = requireTask(bookId, taskId);
        if (!List.of("partial_failed", "interrupted", "cancelled").contains(view.status())) {
            throw new ApiException(HttpStatus.BAD_REQUEST, "INVALID_STATE", "当前任务状态不支持重试");
        }
        if (running.containsKey(taskId)) {
            throw new ApiException(HttpStatus.CONFLICT, "TASK_RUNNING", "任务仍在运行");
        }
        String now = Instant.now().toString();
        jdbc.update("UPDATE chapter_analyses SET status = 'pending', error = '', updated_at = ? "
                + "WHERE task_id = ? AND status = 'failed'", now, taskId);
        jdbc.update("UPDATE analysis_tasks SET status = 'running', error = '', failed_chapters = 0, "
                + "updated_at = ? WHERE id = ?", now, taskId);
        enqueue(taskId);
        return task(bookId, taskId);
    }

    private void enqueue(String taskId) {
        RunHandle handle = new RunHandle();
        running.put(taskId, handle);
        executor.submit(() -> {
            handle.worker = Thread.currentThread();
            try {
                run(taskId, handle);
            } finally {
                running.remove(taskId);
                Thread.interrupted();
            }
        });
    }

    private void run(String taskId, RunHandle handle) {
        String bookId = jdbc.queryForObject("SELECT book_id FROM analysis_tasks WHERE id = ?", String.class, taskId);
        String ownerId = jdbc.queryForObject("SELECT owner_id FROM analysis_tasks WHERE id = ?", String.class, taskId);
        Double budget = jdbc.query("SELECT budget FROM analysis_tasks WHERE id = ?",
                (row, index) -> (Double) row.getObject("budget"), taskId).get(0);
        ModelSettingsService.Stored stored;
        String apiKey;
        try {
            stored = settings.require(ownerId);
            apiKey = settings.apiKey(stored);
        } catch (ApiException exception) {
            finish(taskId, "partial_failed", exception.getMessage());
            return;
        }
        String text = texts.readWorking(bookId);
        String status = "completed";
        String error = "";
        List<ChapterRow> pending = chapterRows(bookId, taskId).stream()
                .filter(row -> row.status().equals("pending")).toList();
        for (ChapterRow row : pending) {
            if (handle.cancelled) {
                status = "cancelled";
                break;
            }
            var chapterRows = jdbc.query("SELECT start_offset, end_offset FROM chapters WHERE id = ? AND book_id = ?",
                    (rs, index) -> new int[] {rs.getInt("start_offset"), rs.getInt("end_offset")},
                    row.chapterId(), bookId);
            if (chapterRows.isEmpty() || chapterRows.get(0)[1] > text.length()) {
                markFailed(row, "章节已删除或边界变更，请重新发起任务");
                continue;
            }
            String content = text.substring(chapterRows.get(0)[0], chapterRows.get(0)[1]);
            String cached = lookupCache(row.cacheKey());
            if (cached != null) {
                markDone(row, cached, null, 0, 0, 0, true, sha(content));
                continue;
            }
            if (budget != null) {
                double spent = jdbc.queryForObject("SELECT cost FROM analysis_tasks WHERE id = ?",
                        Double.class, taskId);
                double next = round(((content.length() + PROMPT_OVERHEAD_TOKENS) * stored.inputPrice()
                        + OUTPUT_TOKENS_ESTIMATE * stored.outputPrice()) / 1_000_000);
                if (spent + next > budget) {
                    status = "budget_stopped";
                    error = "已达预算上限，剩余章节未执行";
                    break;
                }
            }
            try {
                Outcome outcome = analyze(stored, apiKey, row.title(), content, handle);
                markDone(row, outcome.resultJson(), outcome.rawBody(), outcome.inputTokens(),
                        outcome.outputTokens(), outcome.elapsedMs(), false, sha(content));
                jdbc.update("UPDATE analysis_tasks SET input_tokens = input_tokens + ?, "
                                + "output_tokens = output_tokens + ?, cost = cost + ?, updated_at = ? WHERE id = ?",
                        outcome.inputTokens(), outcome.outputTokens(),
                        round((outcome.inputTokens() * stored.inputPrice()
                                + outcome.outputTokens() * stored.outputPrice()) / 1_000_000),
                        Instant.now().toString(), taskId);
            } catch (TaskAbort abort) {
                markFailed(row, abort.getMessage());
                status = "partial_failed";
                error = abort.getMessage();
                break;
            } catch (ApiException exception) {
                markFailed(row, exception.getMessage());
            }
        }
        if (status.equals("completed")) {
            Integer failed = jdbc.queryForObject("SELECT COUNT(*) FROM chapter_analyses "
                    + "WHERE task_id = ? AND status = 'failed'", Integer.class, taskId);
            if (failed != null && failed > 0) status = "partial_failed";
        }
        if (handle.cancelled) status = "cancelled";
        finish(taskId, status, error);
    }

    private Outcome analyze(ModelSettingsService.Stored stored, String apiKey, String title, String content,
                            RunHandle handle) {
        String system = AnalysisPrompts.CHAPTER_SYSTEM;
        String user = AnalysisPrompts.chapterUser(title, content);
        int inputTokens = 0;
        int outputTokens = 0;
        long elapsedMs = 0;
        String lastContent = null;
        String errors = null;
        for (int round = 0; round <= MAX_REPAIRS; round++) {
            if (handle.cancelled) throw new ApiException(HttpStatus.BAD_GATEWAY, "CANCELLED", "任务已取消");
            String prompt = round == 0 ? user : AnalysisPrompts.repair(lastContent, errors);
            DeepSeekClient.Reply reply = callWithRetry(stored, apiKey, system, prompt, handle);
            inputTokens += reply.inputTokens();
            outputTokens += reply.outputTokens();
            elapsedMs += reply.elapsedMs();
            lastContent = reply.content();
            errors = validate(lastContent, content);
            if (errors == null) {
                return new Outcome(enrich(lastContent, content), reply.rawBody(), inputTokens, outputTokens, elapsedMs);
            }
        }
        throw new ApiException(HttpStatus.BAD_GATEWAY, "MODEL_PARSE", "结构化校验失败（已修复 2 次）：" + errors);
    }

    private DeepSeekClient.Reply callWithRetry(ModelSettingsService.Stored stored, String apiKey,
                                               String system, String user, RunHandle handle) {
        ApiException last = null;
        for (int attempt = 0; attempt < NETWORK_ATTEMPTS; attempt++) {
            if (handle.cancelled) throw new ApiException(HttpStatus.BAD_GATEWAY, "CANCELLED", "任务已取消");
            try {
                return client.chat(stored, apiKey, system, user, MAX_OUTPUT_TOKENS, true);
            } catch (ApiException exception) {
                if (List.of("MODEL_AUTH", "MODEL_QUOTA").contains(exception.code())) {
                    throw new TaskAbort(exception.getMessage());
                }
                last = exception;
                try {
                    Thread.sleep(2000L * (1L << attempt));
                } catch (InterruptedException interrupted) {
                    Thread.currentThread().interrupt();
                    throw new ApiException(HttpStatus.BAD_GATEWAY, "CANCELLED", "任务已取消");
                }
            }
        }
        throw last;
    }

    private String validate(String raw, String chapterText) {
        JsonNode node;
        try {
            node = mapper.readTree(raw);
        } catch (Exception exception) {
            return "输出不是有效 JSON";
        }
        ChapterAnalysis analysis;
        try {
            analysis = mapper.treeToValue(node, ChapterAnalysis.class);
        } catch (Exception exception) {
            return "JSON 结构与要求不符：" + exception.getMessage();
        }
        Set<ConstraintViolation<ChapterAnalysis>> violations = validator.validate(analysis);
        if (!violations.isEmpty()) {
            return violations.stream().limit(10)
                    .map(violation -> violation.getPropertyPath() + " " + violation.getMessage())
                    .collect(Collectors.joining("；"));
        }
        return null;
    }

    private String enrich(String raw, String chapterText) {
        try {
            ObjectNode root = (ObjectNode) mapper.readTree(raw);
            enrichNode(root, chapterText);
            return mapper.writeValueAsString(root);
        } catch (Exception exception) {
            throw new ApiException(HttpStatus.BAD_GATEWAY, "MODEL_PARSE", "分析结果处理失败");
        }
    }

    private void enrichNode(JsonNode node, String chapterText) {
        if (node.isObject()) {
            ObjectNode object = (ObjectNode) node;
            if (object.has("quote")) {
                JsonNode quote = object.get("quote");
                int start = quote.isTextual() && !quote.asText().isEmpty()
                        ? chapterText.indexOf(quote.asText()) : -1;
                if (start >= 0) {
                    object.putObject("evidence").put("start", start).put("end", start + quote.asText().length());
                    object.remove("unsupported");
                } else {
                    object.put("unsupported", true);
                    object.remove("evidence");
                }
            }
            object.forEach(child -> enrichNode(child, chapterText));
        } else if (node.isArray()) {
            node.forEach(child -> enrichNode(child, chapterText));
        }
    }

    private void markDone(ChapterRow row, String resultJson, String rawBody, int inputTokens, int outputTokens,
                          long elapsedMs, boolean cached, String contentSha) {
        String now = Instant.now().toString();
        jdbc.update("UPDATE chapter_analyses SET status = 'done', result_json = ?, raw_response = ?, "
                        + "input_tokens = ?, output_tokens = ?, elapsed_ms = ?, cached = ?, error = '', "
                        + "content_sha = ?, updated_at = ? WHERE id = ?",
                resultJson, rawBody, inputTokens, outputTokens, elapsedMs, cached ? 1 : 0, contentSha, now, row.id());
        if (!cached) {
            jdbc.update("INSERT INTO analysis_cache(cache_key, result_json, created_at) VALUES (?, ?, ?) "
                    + "ON CONFLICT(cache_key) DO NOTHING", row.cacheKey(), resultJson, now);
        }
        jdbc.update("UPDATE analysis_tasks SET done_chapters = (SELECT COUNT(*) FROM chapter_analyses "
                + "WHERE task_id = ? AND status = 'done'), updated_at = ? WHERE id = ?", row.taskId(), now, row.taskId());
    }

    private void markFailed(ChapterRow row, String error) {
        String now = Instant.now().toString();
        jdbc.update("UPDATE chapter_analyses SET status = 'failed', attempts = attempts + 1, error = ?, "
                + "updated_at = ? WHERE id = ?", error, now, row.id());
        jdbc.update("UPDATE analysis_tasks SET failed_chapters = (SELECT COUNT(*) FROM chapter_analyses "
                + "WHERE task_id = ? AND status = 'failed'), updated_at = ? WHERE id = ?", row.taskId(), now, row.taskId());
    }

    private void finish(String taskId, String status, String error) {
        jdbc.update("UPDATE analysis_tasks SET status = ?, error = ?, updated_at = ? WHERE id = ?",
                status, error, Instant.now().toString(), taskId);
    }

    private String lookupCache(String cacheKey) {
        var rows = jdbc.query("SELECT result_json FROM analysis_cache WHERE cache_key = ?",
                (row, index) -> row.getString("result_json"), cacheKey);
        return rows.isEmpty() ? null : rows.get(0);
    }

    private TaskView requireTask(String bookId, String taskId) {
        var ids = jdbc.query("SELECT id FROM analysis_tasks WHERE id = ? AND book_id = ?",
                (row, index) -> row.getString("id"), taskId, bookId);
        if (ids.isEmpty()) {
            throw new ApiException(HttpStatus.NOT_FOUND, "TASK_NOT_FOUND", "任务不存在");
        }
        return task(bookId, taskId);
    }

    private TaskView task(String bookId, String taskId) {
        return jdbc.query("SELECT * FROM analysis_tasks WHERE id = ? AND book_id = ?",
                (row, index) -> new TaskView(row.getString("id"), row.getString("book_id"), row.getString("status"),
                        row.getString("model"), row.getString("prompt_version"),
                        (Double) row.getObject("budget"), row.getDouble("estimate"), row.getInt("total_chapters"),
                        row.getInt("done_chapters"), row.getInt("failed_chapters"), row.getInt("input_tokens"),
                        row.getInt("output_tokens"), row.getDouble("cost"), row.getString("error"),
                        row.getString("created_at"), row.getString("updated_at")), taskId, bookId).get(0);
    }

    private String bookOwner(String bookId) {
        return jdbc.queryForObject("SELECT owner_id FROM books WHERE id = ?", String.class, bookId);
    }

    public static String sha(String value) {
        try {
            return HexFormat.of().formatHex(MessageDigest.getInstance("SHA-256")
                    .digest(value.getBytes(StandardCharsets.UTF_8)));
        } catch (NoSuchAlgorithmException exception) {
            throw new IllegalStateException(exception);
        }
    }

    private static String cacheKey(String content, String model) {
        return sha(content + "|" + AnalysisPrompts.CHAPTER_VERSION + "|" + model + "|chapter-analysis");
    }

    private static double round(double value) {
        return Math.round(value * 1_000_000) / 1_000_000.0;
    }

    private static ChapterRow mapRow(java.sql.ResultSet row, int index) throws java.sql.SQLException {
        return new ChapterRow(row.getString("id"), row.getString("task_id"), row.getString("chapter_id"),
                row.getInt("position"), row.getString("title"), row.getString("status"), row.getInt("attempts"),
                row.getInt("cached") == 1, row.getString("cache_key"), row.getString("error"),
                row.getInt("input_tokens"), row.getInt("output_tokens"), row.getLong("elapsed_ms"),
                row.getString("result_json") != null);
    }

    private static final class RunHandle {
        volatile boolean cancelled;
        volatile Thread worker;
    }

    private static final class TaskAbort extends RuntimeException {
        TaskAbort(String message) {
            super(message);
        }
    }

    private record Outcome(String resultJson, String rawBody, int inputTokens, int outputTokens, long elapsedMs) { }

    public record Estimate(int chapters, long inputTokens, long outputTokens, double cost, String model,
                           int charCount) { }

    public record TaskView(String id, String bookId, String status, String model, String promptVersion,
                           Double budget, double estimate, int totalChapters, int doneChapters, int failedChapters,
                           int inputTokens, int outputTokens, double cost, String error,
                           String createdAt, String updatedAt) { }

    public record ChapterRow(String id, String taskId, String chapterId, int position, String title, String status,
                             int attempts, boolean cached, String cacheKey, String error, int inputTokens,
                             int outputTokens, long elapsedMs, boolean hasResult) { }

    private record AiResult(String id, String taskId, String resultJson, String updatedAt, String contentSha) { }

    private record EditRow(String resultJson, String baseContentSha, String editedAt) { }

    public record ChapterView(String chapterId, String taskId, String promptVersion, JsonNode result, String source,
                              boolean stale, String updatedAt, String editedAt, JsonNode aiResult,
                              String contentSha) { }
}