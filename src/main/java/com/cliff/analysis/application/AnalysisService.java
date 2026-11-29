package com.cliff.analysis.application;

import com.cliff.ai.application.ModelSettingsService;
import com.cliff.ai.application.dto.ModelConnection;
import com.cliff.ai.application.dto.ModelSettingsView;
import com.cliff.ai.infrastructure.DeepSeekClient;
import com.cliff.analysis.application.dto.AnalysisEstimate;
import com.cliff.analysis.application.dto.AnalysisOverview;
import com.cliff.analysis.application.dto.AnalysisTaskView;
import com.cliff.analysis.application.dto.ChapterRow;
import com.cliff.analysis.application.dto.ChapterView;
import com.cliff.analysis.domain.AnalysisAiResult;
import com.cliff.analysis.domain.AnalysisChapter;
import com.cliff.analysis.domain.AnalysisEdit;
import com.cliff.analysis.domain.AnalysisPrompts;
import com.cliff.analysis.domain.AnalysisResultCodec;
import com.cliff.analysis.domain.AnalysisTask;
import com.cliff.analysis.infrastructure.AnalysisRepository;
import com.cliff.common.api.ApiException;
import com.cliff.manuscript.application.ChapterService;
import com.cliff.manuscript.domain.Chapter;
import com.cliff.manuscript.infrastructure.ChapterRepository;
import com.cliff.manuscript.infrastructure.TextStore;
import com.fasterxml.jackson.databind.JsonNode;
import jakarta.annotation.PreDestroy;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.time.Instant;
import java.util.ArrayList;
import java.util.HexFormat;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import org.springframework.boot.context.event.ApplicationReadyEvent;
import org.springframework.context.event.EventListener;
import org.springframework.http.HttpStatus;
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

    private final AnalysisRepository repository;
    private final ChapterRepository chapterRepository;
    private final ChapterService chapters;
    private final TextStore texts;
    private final ModelSettingsService settings;
    private final DeepSeekClient client;
    private final AnalysisResultCodec codec;
    private final ExecutorService executor = Executors.newFixedThreadPool(2);
    private final Map<String, RunHandle> running = new ConcurrentHashMap<>();

    public AnalysisService(AnalysisRepository repository, ChapterRepository chapterRepository,
                           ChapterService chapters, TextStore texts, ModelSettingsService settings,
                           DeepSeekClient client, AnalysisResultCodec codec) {
        this.repository = repository;
        this.chapterRepository = chapterRepository;
        this.chapters = chapters;
        this.texts = texts;
        this.settings = settings;
        this.client = client;
        this.codec = codec;
    }

    @EventListener(ApplicationReadyEvent.class)
    public void recoverInterrupted() {
        repository.markRunningAsInterrupted(Instant.now().toString());
    }

    @PreDestroy
    void shutdown() {
        executor.shutdownNow();
    }

    public AnalysisEstimate estimate(String bookId) {
        ModelSettingsView config = settings.view(repository.bookOwner(bookId));
        List<Chapter> all = chapters.list(bookId);
        if (all.isEmpty()) {
            throw new ApiException(HttpStatus.BAD_REQUEST, "NO_CHAPTERS", "请先完成切章");
        }
        String text = texts.readWorking(bookId);
        long input = 0;
        for (Chapter chapter : all) {
            input += chapter.endOffset() - chapter.startOffset() + PROMPT_OVERHEAD_TOKENS;
        }
        long output = (long) all.size() * OUTPUT_TOKENS_ESTIMATE;
        double cost = (input * config.inputPrice() + output * config.outputPrice()) / 1_000_000;
        return new AnalysisEstimate(all.size(), input, output, round(cost), config.model(), text.length());
    }

    @Transactional
    public AnalysisTaskView start(String ownerId, String bookId, Double budget) {
        if (budget != null && (budget <= 0 || budget > 10000)) {
            throw new ApiException(HttpStatus.BAD_REQUEST, "INVALID_BUDGET", "预算需为 0–10000 元");
        }
        var existing = repository.runningTaskIds(bookId);
        if (!existing.isEmpty()) {
            return task(bookId, existing.get(0));
        }
        ModelConnection connection = settings.require(ownerId);
        List<Chapter> all = chapters.list(bookId);
        if (all.isEmpty()) {
            throw new ApiException(HttpStatus.BAD_REQUEST, "NO_CHAPTERS", "请先完成切章");
        }
        String text = texts.readWorking(bookId);
        long input = 0;
        for (Chapter chapter : all) {
            input += chapter.endOffset() - chapter.startOffset() + PROMPT_OVERHEAD_TOKENS;
        }
        long output = (long) all.size() * OUTPUT_TOKENS_ESTIMATE;
        double estimate = round((input * connection.endpoint().inputPrice()
                + output * connection.endpoint().outputPrice()) / 1_000_000);
        String taskId = UUID.randomUUID().toString();
        String now = Instant.now().toString();
        repository.insertTask(taskId, bookId, ownerId, connection.endpoint().model(),
                AnalysisPrompts.CHAPTER_VERSION, budget, estimate, all.size(), now);
        for (Chapter chapter : all) {
            String content = text.substring(chapter.startOffset(), chapter.endOffset());
            repository.insertChapter(taskId, bookId, chapter.id(), chapter.position(), chapter.title(),
                    cacheKey(content, connection.endpoint().model()), now);
        }
        enqueue(taskId);
        return task(bookId, taskId);
    }

    public AnalysisOverview latest(String bookId) {
        return repository.latestTaskId(bookId)
                .map(taskId -> new AnalysisOverview(task(bookId, taskId), chapterRows(bookId, taskId)))
                .orElseGet(() -> new AnalysisOverview(null, List.of()));
    }

    public List<ChapterRow> chapterRows(String bookId, String taskId) {
        return repository.chapters(taskId, bookId).stream().map(AnalysisService::toRow).toList();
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
        List<ChapterView> views = new ArrayList<>();
        for (Chapter chapter : chapters.list(bookId)) {
            if (chapter.endOffset() > text.length()) continue;
            ChapterView view = buildView(bookId, chapter.id(),
                    text.substring(chapter.startOffset(), chapter.endOffset()));
            if (view != null) views.add(view);
        }
        return views;
    }

    private ChapterView buildView(String bookId, String chapterId, String content) {
        String currentSha = sha(content);
        AnalysisAiResult ai = repository.latestAi(bookId, chapterId).orElse(null);
        if (ai != null && ai.contentSha().isEmpty()) {
            repository.updateContentSha(ai.id(), currentSha);
            ai = new AnalysisAiResult(ai.id(), ai.taskId(), ai.resultJson(), ai.updatedAt(), currentSha);
        }
        AnalysisEdit edit = repository.edit(bookId, chapterId).orElse(null);
        if (ai == null && edit == null) return null;
        JsonNode aiResult = ai == null ? null : codec.readTree(ai.resultJson());
        if (edit != null) {
            return new ChapterView(chapterId, ai == null ? "" : ai.taskId(), AnalysisPrompts.CHAPTER_VERSION,
                    codec.readTree(codec.enrich(edit.resultJson(), content)), "user",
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
        String raw = codec.write(codec.stripDerived(result));
        String errors = codec.validate(raw);
        if (errors != null) {
            throw new ApiException(HttpStatus.BAD_REQUEST, "INVALID_ANALYSIS", errors);
        }
        AnalysisAiResult ai = repository.latestAi(bookId, chapterId).orElse(null);
        repository.upsertEdit(chapterId, bookId, codec.enrich(raw, content), sha(content),
                ai == null ? "" : ai.updatedAt(), Instant.now().toString());
        return chapterView(bookId, chapterId);
    }

    @Transactional
    public void deleteEdit(String bookId, String chapterId) {
        repository.deleteEdit(bookId, chapterId);
    }

    public String chapterContent(String bookId, String chapterId) {
        Chapter chapter = chapterRepository.find(bookId, chapterId).orElse(null);
        if (chapter == null) return null;
        String text = texts.readWorking(bookId);
        if (chapter.endOffset() > text.length()) return null;
        return text.substring(chapter.startOffset(), chapter.endOffset());
    }

    public AnalysisTaskView cancel(String bookId, String taskId) {
        task(bookId, taskId);
        RunHandle handle = running.get(taskId);
        if (handle != null) {
            handle.cancelled = true;
            Thread worker = handle.worker;
            if (worker != null) worker.interrupt();
        }
        repository.cancel(taskId, Instant.now().toString());
        return task(bookId, taskId);
    }

    @Transactional
    public AnalysisTaskView retry(String bookId, String taskId) {
        AnalysisTaskView view = task(bookId, taskId);
        if (!List.of("partial_failed", "interrupted", "cancelled").contains(view.status())) {
            throw new ApiException(HttpStatus.BAD_REQUEST, "INVALID_STATE", "当前任务状态不支持重试");
        }
        if (running.containsKey(taskId)) {
            throw new ApiException(HttpStatus.CONFLICT, "TASK_RUNNING", "任务仍在运行");
        }
        repository.resetFailed(taskId, Instant.now().toString());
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
        AnalysisTask task = repository.findTaskByTaskId(taskId)
                .orElseThrow(() -> new IllegalStateException("分析任务不存在"));
        ModelConnection connection;
        try {
            connection = settings.require(taskOwner(taskId));
        } catch (ApiException exception) {
            repository.finish(taskId, "partial_failed", exception.getMessage(), Instant.now().toString());
            return;
        }
        String text = texts.readWorking(task.bookId());
        String status = "completed";
        String error = "";
        List<AnalysisChapter> pending = repository.chapters(taskId, task.bookId()).stream()
                .filter(row -> row.status().equals("pending")).toList();
        for (AnalysisChapter row : pending) {
            if (handle.cancelled) {
                status = "cancelled";
                break;
            }
            Chapter chapter = chapterRepository.find(task.bookId(), row.chapterId()).orElse(null);
            if (chapter == null || chapter.endOffset() > text.length()) {
                markFailed(row, "章节已删除或边界变更，请重新发起任务");
                continue;
            }
            String content = text.substring(chapter.startOffset(), chapter.endOffset());
            String cached = repository.cachedResult(row.cacheKey()).orElse(null);
            if (cached != null) {
                markDone(row, cached, null, 0, 0, 0, true, sha(content));
                continue;
            }
            if (task.budget() != null) {
                double spent = repository.cost(taskId);
                double next = round(((content.length() + PROMPT_OVERHEAD_TOKENS)
                        * connection.endpoint().inputPrice()
                        + OUTPUT_TOKENS_ESTIMATE * connection.endpoint().outputPrice()) / 1_000_000);
                if (spent + next > task.budget()) {
                    status = "budget_stopped";
                    error = "已达预算上限，剩余章节未执行";
                    break;
                }
            }
            try {
                Outcome outcome = analyze(connection, row.title(), content, handle);
                markDone(row, outcome.resultJson(), outcome.rawBody(), outcome.inputTokens(),
                        outcome.outputTokens(), outcome.elapsedMs(), false, sha(content));
                repository.addUsage(taskId, outcome.inputTokens(), outcome.outputTokens(),
                        round((outcome.inputTokens() * connection.endpoint().inputPrice()
                                + outcome.outputTokens() * connection.endpoint().outputPrice()) / 1_000_000),
                        Instant.now().toString());
            } catch (TaskAbort abort) {
                markFailed(row, abort.getMessage());
                status = "partial_failed";
                error = abort.getMessage();
                break;
            } catch (ApiException exception) {
                markFailed(row, exception.getMessage());
            }
        }
        if (status.equals("completed") && repository.failedCount(taskId) > 0) {
            status = "partial_failed";
        }
        if (handle.cancelled) status = "cancelled";
        repository.finish(taskId, status, error, Instant.now().toString());
    }

    private Outcome analyze(ModelConnection connection, String title, String content, RunHandle handle) {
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
            DeepSeekClient.Reply reply = callWithRetry(connection, system, prompt, handle);
            inputTokens += reply.inputTokens();
            outputTokens += reply.outputTokens();
            elapsedMs += reply.elapsedMs();
            lastContent = reply.content();
            errors = codec.validate(lastContent);
            if (errors == null) {
                return new Outcome(codec.enrich(lastContent, content), reply.rawBody(), inputTokens, outputTokens,
                        elapsedMs);
            }
        }
        throw new ApiException(HttpStatus.BAD_GATEWAY, "MODEL_PARSE", "结构化校验失败（已修复 2 次）：" + errors);
    }

    private DeepSeekClient.Reply callWithRetry(ModelConnection connection, String system, String user,
                                               RunHandle handle) {
        ApiException last = null;
        for (int attempt = 0; attempt < NETWORK_ATTEMPTS; attempt++) {
            if (handle.cancelled) throw new ApiException(HttpStatus.BAD_GATEWAY, "CANCELLED", "任务已取消");
            try {
                return client.chat(connection.endpoint(), connection.apiKey(), system, user, MAX_OUTPUT_TOKENS, true);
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

    private void markDone(AnalysisChapter row, String resultJson, String rawBody, int inputTokens, int outputTokens,
                          long elapsedMs, boolean cached, String contentSha) {
        repository.markDone(row, resultJson, rawBody, inputTokens, outputTokens, elapsedMs, cached, contentSha,
                Instant.now().toString());
    }

    private void markFailed(AnalysisChapter row, String error) {
        repository.markFailed(row, error, Instant.now().toString());
    }

    private AnalysisTaskView task(String bookId, String taskId) {
        return repository.findTask(bookId, taskId).map(AnalysisService::toView)
                .orElseThrow(() -> new ApiException(HttpStatus.NOT_FOUND, "TASK_NOT_FOUND", "任务不存在"));
    }

    private String taskOwner(String taskId) {
        return repository.taskOwner(taskId);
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

    private static AnalysisTaskView toView(AnalysisTask task) {
        return new AnalysisTaskView(task.id(), task.bookId(), task.status(), task.model(), task.promptVersion(),
                task.budget(), task.estimate(), task.totalChapters(), task.doneChapters(), task.failedChapters(),
                task.inputTokens(), task.outputTokens(), task.cost(), task.error(), task.createdAt(),
                task.updatedAt());
    }

    private static ChapterRow toRow(AnalysisChapter row) {
        return new ChapterRow(row.id(), row.taskId(), row.chapterId(), row.position(), row.title(), row.status(),
                row.attempts(), row.cached(), row.cacheKey(), row.error(), row.inputTokens(), row.outputTokens(),
                row.elapsedMs(), row.hasResult());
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

    private record Outcome(String resultJson, String rawBody, int inputTokens, int outputTokens, long elapsedMs) {
    }
}
