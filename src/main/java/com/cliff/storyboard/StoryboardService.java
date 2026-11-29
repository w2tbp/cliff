package com.cliff.storyboard;

import com.cliff.analysis.AnalysisService;
import com.cliff.manuscript.ChapterService;
import com.cliff.model.DeepSeekClient;
import com.cliff.model.ModelSettingsService;
import com.cliff.web.ApiException;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.fasterxml.jackson.databind.node.ArrayNode;
import com.fasterxml.jackson.databind.node.ObjectNode;
import jakarta.annotation.PreDestroy;
import jakarta.validation.ConstraintViolation;
import jakarta.validation.Valid;
import jakarta.validation.Validator;
import jakarta.validation.constraints.Max;
import jakarta.validation.constraints.Min;
import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.NotNull;
import jakarta.validation.constraints.Size;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.time.Instant;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.HashSet;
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
public class StoryboardService {
    private static final int CHUNK_SIZE = 20;
    private static final int PROMPT_OVERHEAD_TOKENS = 900;
    // 实测每块 20 章的推理 token 计入输出后约 1.6–1.9 万
    private static final int SCENE_OUTPUT_TOKENS = 18000;
    private static final int THREAD_OUTPUT_TOKENS_PER_CHAPTER = 500;
    private static final int MIN_THREAD_OUTPUT_TOKENS = 2000;
    private static final int MAX_LANES = 8;
    private static final int MAX_LANE_NAME = 12;
    private static final int MAX_OUTPUT_TOKENS = 16384;
    private static final int NETWORK_ATTEMPTS = 3;
    private static final int MAX_REPAIRS = 2;
    private static final List<LaneView> LEGACY_LANES = List.of(
            new LaneView("main", "主线"), new LaneView("hidden", "暗线"), new LaneView("sub", "次线"));

    private final JdbcTemplate jdbc;
    private final ChapterService chapters;
    private final AnalysisService analyses;
    private final ModelSettingsService settings;
    private final DeepSeekClient client;
    private final Validator validator;
    private final ObjectMapper mapper = new ObjectMapper();
    private final ExecutorService executor = Executors.newFixedThreadPool(2);
    private final Map<String, RunHandle> running = new ConcurrentHashMap<>();

    public StoryboardService(JdbcTemplate jdbc, ChapterService chapters, AnalysisService analyses,
                             ModelSettingsService settings, DeepSeekClient client, Validator validator) {
        this.jdbc = jdbc;
        this.chapters = chapters;
        this.analyses = analyses;
        this.settings = settings;
        this.client = client;
        this.validator = validator;
    }

    public record TaskView(String id, String bookId, String status, String model, String promptVersion,
                           Double budget, double estimate, int totalCalls, int doneCalls, int inputTokens,
                           int outputTokens, double cost, String error, String createdAt, String updatedAt) { }

    public record Emotion(String from, String to, String trigger) { }

    public record LaneView(String id, String name) { }

    public record SceneView(int index, String title, String summary, int fromChapter, int toChapter,
                            String firstChapterId, String lane, String conflict, Emotion emotion) { }

    public record BoardView(String taskId, String generatedAt, String model, boolean stale, String editedAt,
                            List<LaneView> lanes, List<SceneView> scenes) { }

    public record View(TaskView task, BoardView board, boolean ready, int totalChapters, int analyzedChapters,
                       int missingAnalyses, int staleAnalyses, String blockedReason) { }

    public record Estimate(int chapters, int analyzedChapters, int calls, long inputTokens, int outputTokens,
                           double cost, String model) { }

    public record LaneEdit(@NotBlank @Size(max = 40) String id, @NotBlank @Size(max = MAX_LANE_NAME) String name) { }

    public record SceneLaneEdit(@NotNull @Min(0) Integer index, @NotBlank @Size(max = 40) String lane) { }

    public record EditInput(
            @NotNull @Size(min = 1, max = MAX_LANES) List<@Valid LaneEdit> lanes,
            @NotNull @Size(min = 1, max = 500) List<@Valid SceneLaneEdit> scenes) { }

    @EventListener(ApplicationReadyEvent.class)
    public void recoverInterrupted() {
        jdbc.update("UPDATE storyboard_tasks SET status = 'interrupted', updated_at = ? WHERE status = 'running'",
                Instant.now().toString());
    }

    @PreDestroy
    void shutdown() {
        executor.shutdownNow();
    }

    public View view(String bookId) {
        Prepared prepared = prepare(bookId);
        TaskRow latest = latestTask(bookId);
        TaskRow boardRow = latestBoardTask(bookId);
        BoardView board = null;
        if (boardRow != null) {
            JsonNode result = readTree(boardRow.resultJson());
            String editedAt = null;
            var edit = editRow(bookId);
            if (edit != null && edit.baseTaskId().equals(boardRow.id())) {
                result = readTree(edit.resultJson());
                editedAt = edit.editedAt();
            }
            List<SceneView> scenes = new ArrayList<>();
            JsonNode array = result.path("scenes");
            for (int index = 0; index < array.size(); index++) {
                JsonNode scene = array.get(index);
                int from = scene.path("fromChapter").asInt();
                String lane = scene.path("lane").asText("");
                if (lane.isBlank()) lane = scene.path("thread").asText("");
                scenes.add(new SceneView(index, scene.path("title").asText(), scene.path("summary").asText(),
                        from, scene.path("toChapter").asInt(), chapterIdAt(prepared.chapters(), from),
                        lane, scene.path("conflict").asText(),
                        new Emotion(scene.path("emotion").path("from").asText(),
                                scene.path("emotion").path("to").asText(),
                                scene.path("emotion").path("trigger").asText())));
            }
            boolean stale = boardRow.sourceSha().isEmpty() || !boardRow.sourceSha().equals(prepared.signature());
            board = new BoardView(boardRow.id(), result.path("generatedAt").asText(boardRow.updatedAt()),
                    boardRow.model(), stale, editedAt, lanes(result), scenes);
        }
        String blockedReason = prepared.chapters().isEmpty() ? "请先完成切章"
                : prepared.missing() > 0 ? "还有 " + prepared.missing() + " 章未完成拆解"
                : prepared.stale() > 0 ? "有 " + prepared.stale() + " 章拆解已失效，请重新拆解"
                : "";
        boolean ready = !prepared.chapters().isEmpty() && prepared.missing() == 0 && prepared.stale() == 0;
        return new View(latest == null ? null : taskView(latest), board, ready, prepared.chapters().size(),
                prepared.blocks().size(), prepared.missing(), prepared.stale(), blockedReason);
    }

    public Estimate estimate(String ownerId, String bookId) {
        Prepared prepared = prepare(bookId);
        if (prepared.blocks().isEmpty()) {
            throw new ApiException(HttpStatus.BAD_REQUEST, "NO_ANALYSES", "请先完成章节拆解");
        }
        ModelSettingsService.SettingsView config = settings.view(ownerId);
        int chunks = chunkCount(prepared.blocks().size());
        int calls = chunks + 1;
        long input = prepared.blocks().stream().mapToLong(block -> block.text().length()).sum()
                + (long) PROMPT_OVERHEAD_TOKENS * calls;
        int output = chunks * SCENE_OUTPUT_TOKENS + threadOutputTokens(prepared.blocks().size());
        double cost = (input * config.inputPrice() + output * config.outputPrice()) / 1_000_000;
        return new Estimate(prepared.chapters().size(), prepared.blocks().size(), calls, input, output,
                round(cost), config.model());
    }

    @Transactional
    public TaskView start(String ownerId, String bookId, Double budget) {
        if (budget != null && (budget <= 0 || budget > 10000)) {
            throw new ApiException(HttpStatus.BAD_REQUEST, "INVALID_BUDGET", "预算需为 0–10000 元");
        }
        var existing = jdbc.query("SELECT id FROM storyboard_tasks WHERE book_id = ? AND status = 'running' "
                        + "ORDER BY created_at DESC LIMIT 1",
                (row, index) -> row.getString("id"), bookId);
        if (!existing.isEmpty()) {
            return taskView(requireTask(bookId, existing.get(0)));
        }
        Prepared prepared = prepare(bookId);
        if (prepared.chapters().isEmpty()) {
            throw new ApiException(HttpStatus.BAD_REQUEST, "NO_CHAPTERS", "请先完成切章");
        }
        if (prepared.missing() > 0) {
            throw new ApiException(HttpStatus.BAD_REQUEST, "MISSING_ANALYSES",
                    "还有 " + prepared.missing() + " 章未完成拆解，请先完成全书拆解");
        }
        if (prepared.stale() > 0) {
            throw new ApiException(HttpStatus.BAD_REQUEST, "STALE_ANALYSES",
                    "有 " + prepared.stale() + " 章拆解已失效，请重新拆解后再生成故事板");
        }
        ModelSettingsService.Stored stored = settings.require(ownerId);
        int chunks = chunkCount(prepared.blocks().size());
        int calls = chunks + 1;
        long input = prepared.blocks().stream().mapToLong(block -> block.text().length()).sum()
                + (long) PROMPT_OVERHEAD_TOKENS * calls;
        int output = chunks * SCENE_OUTPUT_TOKENS + threadOutputTokens(prepared.blocks().size());
        double estimate = round((input * stored.inputPrice() + output * stored.outputPrice()) / 1_000_000);
        String taskId = UUID.randomUUID().toString();
        String now = Instant.now().toString();
        jdbc.update("INSERT INTO storyboard_tasks(id, book_id, owner_id, status, model, prompt_version, estimate, "
                        + "budget, total_calls, created_at, updated_at) "
                        + "VALUES (?, ?, ?, 'running', ?, ?, ?, ?, ?, ?, ?)",
                taskId, bookId, ownerId, stored.model(), StoryboardPrompts.PROMPT_VERSION, estimate, budget,
                calls, now, now);
        enqueue(taskId);
        return taskView(requireTask(bookId, taskId));
    }

    public TaskView cancel(String bookId, String taskId) {
        requireTask(bookId, taskId);
        RunHandle handle = running.get(taskId);
        if (handle != null) {
            handle.cancelled = true;
            Thread worker = handle.worker;
            if (worker != null) worker.interrupt();
        }
        jdbc.update("UPDATE storyboard_tasks SET status = 'cancelled', updated_at = ? "
                + "WHERE id = ? AND status = 'running'", Instant.now().toString(), taskId);
        return taskView(requireTask(bookId, taskId));
    }

    @Transactional
    public View edit(String bookId, List<LaneEdit> laneEdits, List<SceneLaneEdit> sceneEdits) {
        TaskRow boardRow = latestBoardTask(bookId);
        if (boardRow == null) {
            throw new ApiException(HttpStatus.NOT_FOUND, "NO_STORYBOARD", "尚未生成故事板");
        }
        JsonNode result = readTree(boardRow.resultJson());
        var edit = editRow(bookId);
        if (edit != null && edit.baseTaskId().equals(boardRow.id())) {
            result = readTree(edit.resultJson());
        }
        ObjectNode root;
        try {
            root = (ObjectNode) result.deepCopy();
        } catch (Exception exception) {
            throw new ApiException(HttpStatus.INTERNAL_SERVER_ERROR, "INTERNAL_ERROR", "故事板结果读取失败");
        }
        List<LaneView> lanes = normalizeLanes(laneEdits);
        ArrayNode scenes = (ArrayNode) root.path("scenes");
        if (sceneEdits.size() != scenes.size()) {
            throw new ApiException(HttpStatus.BAD_REQUEST, "INVALID_SCENE", "请为每个场景指定剧情线");
        }
        Map<String, LaneView> byId = new HashMap<>();
        for (LaneView lane : lanes) byId.put(lane.id(), lane);
        Set<Integer> seen = new HashSet<>();
        for (SceneLaneEdit change : sceneEdits) {
            if (change.index() >= scenes.size() || !seen.add(change.index())) {
                throw new ApiException(HttpStatus.BAD_REQUEST, "INVALID_SCENE", "场景序号不存在或重复");
            }
            if (!byId.containsKey(change.lane())) {
                throw new ApiException(HttpStatus.BAD_REQUEST, "INVALID_LANE", "剧情线不存在");
            }
        }
        ArrayNode laneArray = root.putArray("lanes");
        for (LaneView lane : lanes) {
            laneArray.addObject().put("id", lane.id()).put("name", lane.name());
        }
        for (SceneLaneEdit change : sceneEdits) {
            ObjectNode scene = (ObjectNode) scenes.get(change.index());
            scene.put("lane", change.lane());
            scene.remove("thread");
        }
        String json;
        try {
            json = mapper.writeValueAsString(root);
        } catch (Exception exception) {
            throw new ApiException(HttpStatus.INTERNAL_SERVER_ERROR, "INTERNAL_ERROR", "故事板结果保存失败");
        }
        jdbc.update("INSERT INTO storyboard_edits(book_id, base_task_id, result_json, edited_at) "
                        + "VALUES (?, ?, ?, ?) ON CONFLICT(book_id) DO UPDATE SET base_task_id = excluded.base_task_id, "
                        + "result_json = excluded.result_json, edited_at = excluded.edited_at",
                bookId, boardRow.id(), json, Instant.now().toString());
        return view(bookId);
    }

    @Transactional
    public View deleteEdit(String bookId) {
        jdbc.update("DELETE FROM storyboard_edits WHERE book_id = ?", bookId);
        return view(bookId);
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
        TaskRow task = taskById(taskId);
        if (task == null) return;
        try {
            Prepared prepared = prepare(task.bookId());
            if (!prepared.ready()) {
                finish(taskId, "failed", "章节或拆解已变化，请重新生成故事板");
                return;
            }
            ModelSettingsService.Stored stored = settings.require(task.ownerId());
            String apiKey = settings.apiKey(stored);
            String bookTitle = jdbc.queryForObject("SELECT title FROM books WHERE id = ?", String.class, task.bookId());
            List<Scene> scenes = new ArrayList<>();
            List<String> rawBodies = new ArrayList<>();
            List<ChapterBlock> blocks = prepared.blocks();
            int chunks = chunkCount(blocks.size());
            double spent = task.cost();
            for (int chunkIndex = 0; chunkIndex < chunks; chunkIndex++) {
                if (handle.cancelled) {
                    finish(taskId, "cancelled", "");
                    return;
                }
                int from = chunkIndex * CHUNK_SIZE;
                int to = Math.min(from + CHUNK_SIZE, blocks.size());
                List<ChapterBlock> part = blocks.subList(from, to);
                String previous = scenes.isEmpty() ? null : previousScene(scenes.get(scenes.size() - 1));
                String prompt = StoryboardPrompts.sceneUser(bookTitle, blocks.size(),
                        part.get(0).position(), part.get(part.size() - 1).position(), previous,
                        part.stream().map(ChapterBlock::text).toList());
                int fromChapter = part.get(0).position();
                int toChapter = part.get(part.size() - 1).position();
                if (overBudget(task.budget(), spent, prompt.length(), SCENE_OUTPUT_TOKENS, stored)) {
                    finish(taskId, "budget_stopped", "已达预算上限，故事板未生成");
                    return;
                }
                CallResult<List<SceneDraft>> call = segment(stored, apiKey, prompt, fromChapter, toChapter, handle,
                        rawBodies);
                merge(scenes, call.value());
                spent += call.cost(stored);
                progress(taskId, call, spent);
            }
            List<String> sceneBlocks = new ArrayList<>();
            for (int index = 0; index < scenes.size(); index++) {
                sceneBlocks.add(sceneBlock(index, scenes.get(index)));
            }
            String threadPrompt = StoryboardPrompts.threadUser(bookTitle, scenes.size(), sceneBlocks);
            if (overBudget(task.budget(), spent, threadPrompt.length(), threadOutputTokens(blocks.size()), stored)) {
                finish(taskId, "budget_stopped", "已达预算上限，故事板未生成");
                return;
            }
            CallResult<List<String>> threads = assignThreads(stored, apiKey, threadPrompt, scenes.size(), handle,
                    rawBodies);
            List<String> laneNames = new ArrayList<>();
            for (String name : threads.value()) {
                if (!laneNames.contains(name)) laneNames.add(name);
            }
            List<LaneView> lanes = new ArrayList<>();
            Map<String, String> laneIds = new HashMap<>();
            for (int index = 0; index < laneNames.size(); index++) {
                LaneView lane = new LaneView("l" + (index + 1), laneNames.get(index));
                lanes.add(lane);
                laneIds.put(lane.name(), lane.id());
            }
            List<Scene> finished = new ArrayList<>();
            for (int index = 0; index < scenes.size(); index++) {
                Scene scene = scenes.get(index);
                finished.add(new Scene(scene.title(), scene.summary(), scene.fromChapter(), scene.toChapter(),
                        scene.conflict(), scene.emotion(), laneIds.get(threads.value().get(index))));
            }
            spent += threads.cost(stored);
            progress(taskId, threads, spent);
            String resultJson = resultJson(finished, lanes);
            String rawJson;
            try {
                rawJson = mapper.writeValueAsString(rawBodies);
            } catch (Exception exception) {
                rawJson = "";
            }
            jdbc.update("UPDATE storyboard_tasks SET status = 'completed', result_json = ?, raw_response = ?, "
                            + "source_sha = ?, error = '', updated_at = ? WHERE id = ?",
                    resultJson, rawJson, prepared.signature(), Instant.now().toString(), taskId);
        } catch (TaskCancelled exception) {
            finish(taskId, "cancelled", "");
        } catch (TaskAbort exception) {
            finish(taskId, "failed", exception.getMessage());
        } catch (ApiException exception) {
            finish(taskId, "failed", exception.getMessage());
        } catch (RuntimeException exception) {
            finish(taskId, "failed", "故事板生成失败，请重试");
        } finally {
            if (handle.cancelled) {
                jdbc.update("UPDATE storyboard_tasks SET status = 'cancelled', updated_at = ? "
                        + "WHERE id = ? AND status = 'running'", Instant.now().toString(), taskId);
            }
        }
    }

    private Prepared prepare(String bookId) {
        List<ChapterService.Chapter> all = chapters.list(bookId);
        Map<String, AnalysisService.ChapterView> views = new HashMap<>();
        for (AnalysisService.ChapterView view : analyses.chapterViews(bookId)) {
            views.put(view.chapterId(), view);
        }
        List<ChapterBlock> blocks = new ArrayList<>();
        StringBuilder signature = new StringBuilder();
        int missing = 0;
        int stale = 0;
        for (ChapterService.Chapter chapter : all) {
            AnalysisService.ChapterView view = views.get(chapter.id());
            if (view == null) {
                missing++;
                continue;
            }
            if (view.stale()) stale++;
            signature.append(chapter.id()).append(':').append(sha(view.result().toString())).append(';');
            blocks.add(new ChapterBlock(chapter.position() + 1, chapter.id(), chapter.title(),
                    chapterBlock(chapter, view.result())));
        }
        return new Prepared(all, missing, stale, sha(signature.toString()), blocks);
    }

    private String chapterBlock(ChapterService.Chapter chapter, JsonNode result) {
        StringBuilder block = new StringBuilder();
        block.append("【第").append(chapter.position() + 1).append("章】").append(chapter.title()).append('\n');
        append(block, "摘要：", result.path("summary").asText(""));
        JsonNode events = result.path("events");
        List<String> contents = new ArrayList<>();
        for (int index = 0; index < events.size() && index < 8; index++) {
            String content = events.get(index).path("content").asText("");
            if (!content.isBlank()) contents.add(content);
        }
        if (!contents.isEmpty()) block.append("事件：").append(String.join("；", contents)).append('\n');
        append(block, "冲突：", result.path("conflict").path("content").asText(""));
        JsonNode emotion = result.path("emotion");
        if (!emotion.path("from").asText("").isBlank()) {
            block.append("情绪：").append(emotion.path("from").asText()).append("→")
                    .append(emotion.path("to").asText());
            String trigger = emotion.path("trigger").asText("");
            if (!trigger.isBlank()) block.append("（触发：").append(trigger).append('）');
            block.append('\n');
        }
        String hook = result.path("hook").path("content").asText("");
        if (!hook.isBlank()) {
            block.append("钩子：").append(hook).append("（强度")
                    .append(result.path("hook").path("strength").asInt()).append("）\n");
        }
        return block.toString();
    }

    private static void append(StringBuilder block, String label, String value) {
        if (!value.isBlank()) block.append(label).append(value).append('\n');
    }

    private CallResult<List<SceneDraft>> segment(ModelSettingsService.Stored stored, String apiKey, String user,
                                                 int fromChapter, int toChapter, RunHandle handle,
                                                 List<String> rawBodies) {
        int inputTokens = 0;
        int outputTokens = 0;
        long elapsedMs = 0;
        String last = null;
        String errors = null;
        for (int round = 0; round <= MAX_REPAIRS; round++) {
            if (handle.cancelled) throw new TaskCancelled();
            String prompt = round == 0 ? user : StoryboardPrompts.repair(last, errors);
            DeepSeekClient.Reply reply = callWithRetry(stored, apiKey, StoryboardPrompts.SCENE_SYSTEM, prompt, handle);
            inputTokens += reply.inputTokens();
            outputTokens += reply.outputTokens();
            elapsedMs += reply.elapsedMs();
            rawBodies.add(reply.rawBody());
            last = reply.content();
            errors = validateScenes(last, fromChapter, toChapter);
            if (errors == null) {
                return new CallResult<>(parseScenes(last), inputTokens, outputTokens, elapsedMs);
            }
        }
        throw new ApiException(HttpStatus.BAD_GATEWAY, "MODEL_PARSE",
                "场景切分校验失败（已修复 2 次）：" + errors);
    }

    private CallResult<List<String>> assignThreads(ModelSettingsService.Stored stored, String apiKey, String user,
                                                   int sceneCount, RunHandle handle, List<String> rawBodies) {
        int inputTokens = 0;
        int outputTokens = 0;
        long elapsedMs = 0;
        String last = null;
        String errors = null;
        for (int round = 0; round <= MAX_REPAIRS; round++) {
            if (handle.cancelled) throw new TaskCancelled();
            String prompt = round == 0 ? user : StoryboardPrompts.repair(last, errors);
            DeepSeekClient.Reply reply = callWithRetry(stored, apiKey, StoryboardPrompts.THREAD_SYSTEM, prompt, handle);
            inputTokens += reply.inputTokens();
            outputTokens += reply.outputTokens();
            elapsedMs += reply.elapsedMs();
            rawBodies.add(reply.rawBody());
            last = reply.content();
            errors = validateThreads(last, sceneCount);
            if (errors == null) {
                return new CallResult<>(parseThreads(last), inputTokens, outputTokens, elapsedMs);
            }
        }
        throw new ApiException(HttpStatus.BAD_GATEWAY, "MODEL_PARSE",
                "线索标注校验失败（已修复 2 次）：" + errors);
    }

    private DeepSeekClient.Reply callWithRetry(ModelSettingsService.Stored stored, String apiKey,
                                               String system, String user, RunHandle handle) {
        ApiException last = null;
        for (int attempt = 0; attempt < NETWORK_ATTEMPTS; attempt++) {
            if (handle.cancelled) throw new TaskCancelled();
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
                    throw new TaskCancelled();
                }
            }
        }
        throw last;
    }

    private String validateScenes(String raw, int fromChapter, int toChapter) {
        ScenePlan plan;
        try {
            plan = mapper.treeToValue(mapper.readTree(raw), ScenePlan.class);
        } catch (Exception exception) {
            return "JSON 结构与要求不符：" + exception.getMessage();
        }
        Set<ConstraintViolation<ScenePlan>> violations = validator.validate(plan);
        if (!violations.isEmpty()) {
            return violations.stream().limit(10)
                    .map(violation -> violation.getPropertyPath() + " " + violation.getMessage())
                    .collect(Collectors.joining("；"));
        }
        List<SceneDraft> scenes = plan.scenes();
        if (scenes.get(0).fromChapter() != fromChapter) {
            return "第一个场景必须从第 " + fromChapter + " 章开始";
        }
        for (int index = 0; index < scenes.size(); index++) {
            SceneDraft scene = scenes.get(index);
            if (scene.fromChapter() < fromChapter || scene.toChapter() > toChapter) {
                return "场景章节范围超出本次范围（第 " + fromChapter + "–" + toChapter + " 章）";
            }
            if (scene.fromChapter() > scene.toChapter()) {
                return "场景 fromChapter 不能大于 toChapter";
            }
            if (index > 0) {
                SceneDraft previous = scenes.get(index - 1);
                if (scene.fromChapter() < previous.fromChapter()) {
                    return "场景顺序必须与故事顺序一致";
                }
                if (scene.fromChapter() > previous.toChapter() + 1) {
                    return "相邻场景之间不能留空章";
                }
            }
        }
        if (scenes.get(scenes.size() - 1).toChapter() != toChapter) {
            return "最后一个场景必须覆盖到第 " + toChapter + " 章";
        }
        return null;
    }

    private List<SceneDraft> parseScenes(String raw) {
        try {
            return mapper.treeToValue(mapper.readTree(raw), ScenePlan.class).scenes();
        } catch (Exception exception) {
            throw new ApiException(HttpStatus.BAD_GATEWAY, "MODEL_PARSE", "场景结果解析失败");
        }
    }

    private String validateThreads(String raw, int sceneCount) {
        JsonNode threads;
        try {
            threads = mapper.readTree(raw).path("threads");
        } catch (Exception exception) {
            return "输出不是有效 JSON";
        }
        if (!threads.isArray()) return "缺少 threads 数组";
        if (threads.size() != sceneCount) return "threads 数量必须为 " + sceneCount;
        Set<String> names = new HashSet<>();
        for (JsonNode thread : threads) {
            if (!thread.isTextual() || thread.asText().isBlank()) return "每个场景都必须有剧情线名称";
            String name = thread.asText().strip();
            if (name.length() > MAX_LANE_NAME) return "剧情线名称最多 " + MAX_LANE_NAME + " 个字";
            names.add(name);
        }
        if (names.size() > MAX_LANES) return "全书剧情线最多 " + MAX_LANES + " 条，请合并相近的线";
        return null;
    }

    private List<String> parseThreads(String raw) {
        try {
            List<String> threads = new ArrayList<>();
            mapper.readTree(raw).path("threads").forEach(node -> threads.add(node.asText().strip()));
            return threads;
        } catch (Exception exception) {
            throw new ApiException(HttpStatus.BAD_GATEWAY, "MODEL_PARSE", "线索结果解析失败");
        }
    }

    private List<LaneView> normalizeLanes(List<LaneEdit> input) {
        List<LaneView> lanes = new ArrayList<>();
        Set<String> ids = new HashSet<>();
        Set<String> names = new HashSet<>();
        for (LaneEdit edit : input) {
            String id = edit.id().strip();
            String name = edit.name().strip();
            if (id.isEmpty() || name.isEmpty()) {
                throw new ApiException(HttpStatus.BAD_REQUEST, "INVALID_LANE", "剧情线名称不能为空");
            }
            if (name.length() > MAX_LANE_NAME) {
                throw new ApiException(HttpStatus.BAD_REQUEST, "INVALID_LANE",
                        "剧情线名称最多 " + MAX_LANE_NAME + " 个字");
            }
            if (!ids.add(id)) {
                throw new ApiException(HttpStatus.BAD_REQUEST, "INVALID_LANE", "剧情线 id 重复");
            }
            if (!names.add(name)) {
                throw new ApiException(HttpStatus.BAD_REQUEST, "INVALID_LANE", "剧情线名称不能重复");
            }
            lanes.add(new LaneView(id, name));
        }
        return lanes;
    }

    private static List<LaneView> lanes(JsonNode result) {
        List<LaneView> lanes = new ArrayList<>();
        JsonNode array = result.path("lanes");
        if (array.isArray()) {
            for (JsonNode node : array) {
                String id = node.path("id").asText("");
                String name = node.path("name").asText("");
                if (!id.isBlank() && !name.isBlank()) lanes.add(new LaneView(id, name));
            }
        }
        return lanes.isEmpty() ? LEGACY_LANES : lanes;
    }

    private static int threadOutputTokens(int chapters) {
        return Math.max(MIN_THREAD_OUTPUT_TOKENS, chapters * THREAD_OUTPUT_TOKENS_PER_CHAPTER);
    }

    private void merge(List<Scene> scenes, List<SceneDraft> drafts) {
        int start = 0;
        if (!scenes.isEmpty() && drafts.get(0).continuesPrevious()) {
            Scene previous = scenes.get(scenes.size() - 1);
            SceneDraft first = drafts.get(0);
            if (previous.toChapter() + 1 == first.fromChapter()) {
                scenes.set(scenes.size() - 1, new Scene(previous.title(),
                        truncate(previous.summary() + " " + first.summary(), 160), previous.fromChapter(),
                        first.toChapter(), previous.conflict(),
                        new EmotionDraft(previous.emotion().from(), first.emotion().to(), first.emotion().trigger()),
                        ""));
                start = 1;
            }
        }
        for (int index = start; index < drafts.size(); index++) {
            SceneDraft draft = drafts.get(index);
            scenes.add(new Scene(draft.title(), draft.summary(), draft.fromChapter(), draft.toChapter(),
                    draft.conflict(), draft.emotion(), ""));
        }
    }

    private String previousScene(Scene scene) {
        return scene.title() + "（第" + scene.fromChapter() + "–" + scene.toChapter() + "章）："
                + truncate(scene.summary(), 80);
    }

    private String sceneBlock(int index, Scene scene) {
        return "S" + (index + 1) + "（第" + scene.fromChapter() + "–" + scene.toChapter() + "章）"
                + scene.title() + "：" + scene.conflict() + "；情绪 " + scene.emotion().from() + "→"
                + scene.emotion().to();
    }

    private String resultJson(List<Scene> scenes, List<LaneView> lanes) {
        ObjectNode root = mapper.createObjectNode();
        root.put("generatedAt", Instant.now().toString());
        ArrayNode laneArray = root.putArray("lanes");
        for (LaneView lane : lanes) {
            laneArray.addObject().put("id", lane.id()).put("name", lane.name());
        }
        ArrayNode array = root.putArray("scenes");
        for (Scene scene : scenes) {
            ObjectNode node = array.addObject();
            node.put("title", scene.title());
            node.put("summary", scene.summary());
            node.put("fromChapter", scene.fromChapter());
            node.put("toChapter", scene.toChapter());
            node.put("lane", scene.lane());
            node.put("conflict", scene.conflict());
            node.putObject("emotion").put("from", scene.emotion().from()).put("to", scene.emotion().to())
                    .put("trigger", scene.emotion().trigger());
        }
        try {
            return mapper.writeValueAsString(root);
        } catch (Exception exception) {
            throw new ApiException(HttpStatus.INTERNAL_SERVER_ERROR, "INTERNAL_ERROR", "故事板结果保存失败");
        }
    }

    private void progress(String taskId, CallResult<?> call, double spent) {
        jdbc.update("UPDATE storyboard_tasks SET done_calls = done_calls + 1, input_tokens = input_tokens + ?, "
                        + "output_tokens = output_tokens + ?, cost = ?, updated_at = ? WHERE id = ?",
                call.inputTokens(), call.outputTokens(), round(spent), Instant.now().toString(), taskId);
    }

    private boolean overBudget(Double budget, double spent, int inputChars, int outputTokens,
                               ModelSettingsService.Stored stored) {
        if (budget == null) return false;
        double next = ((inputChars + PROMPT_OVERHEAD_TOKENS) * stored.inputPrice()
                + outputTokens * stored.outputPrice()) / 1_000_000;
        return spent + next > budget;
    }

    private void finish(String taskId, String status, String error) {
        jdbc.update("UPDATE storyboard_tasks SET status = ?, error = ?, updated_at = ? WHERE id = ?",
                status, error, Instant.now().toString(), taskId);
    }

    private TaskRow latestTask(String bookId) {
        var rows = jdbc.query("SELECT * FROM storyboard_tasks WHERE book_id = ? "
                        + "ORDER BY created_at DESC, id DESC LIMIT 1",
                StoryboardService::mapTask, bookId);
        return rows.isEmpty() ? null : rows.get(0);
    }

    private TaskRow latestBoardTask(String bookId) {
        var rows = jdbc.query("SELECT * FROM storyboard_tasks WHERE book_id = ? AND status = 'completed' "
                        + "AND result_json IS NOT NULL ORDER BY created_at DESC, id DESC LIMIT 1",
                StoryboardService::mapTask, bookId);
        return rows.isEmpty() ? null : rows.get(0);
    }

    private TaskRow requireTask(String bookId, String taskId) {
        var rows = jdbc.query("SELECT * FROM storyboard_tasks WHERE id = ? AND book_id = ?",
                StoryboardService::mapTask, taskId, bookId);
        if (rows.isEmpty()) {
            throw new ApiException(HttpStatus.NOT_FOUND, "TASK_NOT_FOUND", "任务不存在");
        }
        return rows.get(0);
    }

    private TaskRow taskById(String taskId) {
        var rows = jdbc.query("SELECT * FROM storyboard_tasks WHERE id = ?", StoryboardService::mapTask, taskId);
        return rows.isEmpty() ? null : rows.get(0);
    }

    private EditRow editRow(String bookId) {
        var rows = jdbc.query("SELECT base_task_id, result_json, edited_at FROM storyboard_edits WHERE book_id = ?",
                (row, index) -> new EditRow(row.getString("base_task_id"), row.getString("result_json"),
                        row.getString("edited_at")), bookId);
        return rows.isEmpty() ? null : rows.get(0);
    }

    private static TaskRow mapTask(java.sql.ResultSet row, int index) throws java.sql.SQLException {
        return new TaskRow(row.getString("id"), row.getString("book_id"), row.getString("owner_id"),
                row.getString("status"), row.getString("model"), row.getString("prompt_version"),
                row.getDouble("estimate"), (Double) row.getObject("budget"), row.getInt("total_calls"),
                row.getInt("done_calls"), row.getInt("input_tokens"), row.getInt("output_tokens"),
                row.getDouble("cost"), row.getString("source_sha"), row.getString("result_json"),
                row.getString("error"), row.getString("created_at"), row.getString("updated_at"));
    }

    private TaskView taskView(TaskRow row) {
        return new TaskView(row.id(), row.bookId(), row.status(), row.model(), row.promptVersion(), row.budget(),
                row.estimate(), row.totalCalls(), row.doneCalls(), row.inputTokens(), row.outputTokens(), row.cost(),
                row.error(), row.createdAt(), row.updatedAt());
    }

    private JsonNode readTree(String raw) {
        try {
            return mapper.readTree(raw);
        } catch (Exception exception) {
            throw new ApiException(HttpStatus.INTERNAL_SERVER_ERROR, "INTERNAL_ERROR", "故事板结果读取失败");
        }
    }

    private static String chapterIdAt(List<ChapterService.Chapter> chapters, int position) {
        if (position < 1 || position > chapters.size()) return null;
        return chapters.get(position - 1).id();
    }

    private static int chunkCount(int chapterCount) {
        return Math.max(1, (chapterCount + CHUNK_SIZE - 1) / CHUNK_SIZE);
    }

    private static String truncate(String text, int max) {
        return text.length() <= max ? text : text.substring(0, max);
    }

    private static double round(double value) {
        return Math.round(value * 1_000_000) / 1_000_000.0;
    }

    private static String sha(String text) {
        try {
            MessageDigest digest = MessageDigest.getInstance("SHA-256");
            return HexFormat.of().formatHex(digest.digest(text.getBytes(StandardCharsets.UTF_8)));
        } catch (Exception exception) {
            throw new IllegalStateException("SHA-256 unavailable", exception);
        }
    }

    private static final class RunHandle {
        volatile boolean cancelled;
        volatile Thread worker;
    }

    private record TaskRow(String id, String bookId, String ownerId, String status, String model,
                           String promptVersion, double estimate, Double budget, int totalCalls, int doneCalls,
                           int inputTokens, int outputTokens, double cost, String sourceSha, String resultJson,
                           String error, String createdAt, String updatedAt) { }

    private record EditRow(String baseTaskId, String resultJson, String editedAt) { }

    private record ChapterBlock(int position, String chapterId, String title, String text) { }

    private record Prepared(List<ChapterService.Chapter> chapters, int missing, int stale, String signature,
                            List<ChapterBlock> blocks) {
        boolean ready() {
            return !chapters.isEmpty() && missing == 0 && stale == 0;
        }
    }

    private record Scene(String title, String summary, int fromChapter, int toChapter, String conflict,
                         EmotionDraft emotion, String lane) { }

    private record ScenePlan(@NotNull @Size(min = 1, max = 60) List<@Valid SceneDraft> scenes) { }

    private record SceneDraft(
            @NotBlank @Size(max = 40) String title,
            @NotBlank @Size(max = 160) String summary,
            @NotNull @Min(1) Integer fromChapter,
            @NotNull @Min(1) Integer toChapter,
            @NotBlank @Size(max = 120) String conflict,
            @NotNull @Valid EmotionDraft emotion,
            boolean continuesPrevious) { }

    private record EmotionDraft(
            @NotBlank @Size(max = 20) String from,
            @NotBlank @Size(max = 20) String to,
            @NotBlank @Size(max = 60) String trigger) { }

    private record CallResult<T>(T value, int inputTokens, int outputTokens, long elapsedMs) {
        double cost(ModelSettingsService.Stored stored) {
            return (inputTokens * stored.inputPrice() + outputTokens * stored.outputPrice()) / 1_000_000;
        }
    }

    private static final class TaskCancelled extends RuntimeException { }

    private static final class TaskAbort extends RuntimeException {
        TaskAbort(String message) {
            super(message);
        }
    }
}
