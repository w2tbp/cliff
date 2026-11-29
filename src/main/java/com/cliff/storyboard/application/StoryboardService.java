package com.cliff.storyboard.application;

import com.cliff.ai.application.ModelSettingsService;
import com.cliff.ai.application.dto.ModelConnection;
import com.cliff.ai.application.dto.ModelSettingsView;
import com.cliff.ai.infrastructure.DeepSeekClient;
import com.cliff.analysis.application.AnalysisService;
import com.cliff.analysis.application.dto.ChapterView;
import com.cliff.book.application.BookService;
import com.cliff.common.api.ApiException;
import com.cliff.manuscript.application.ChapterService;
import com.cliff.manuscript.domain.Chapter;
import com.cliff.storyboard.application.dto.BoardView;
import com.cliff.storyboard.application.dto.Emotion;
import com.cliff.storyboard.application.dto.Estimate;
import com.cliff.storyboard.application.dto.LaneEdit;
import com.cliff.storyboard.application.dto.LaneView;
import com.cliff.storyboard.application.dto.SceneLaneEdit;
import com.cliff.storyboard.application.dto.SceneView;
import com.cliff.storyboard.application.dto.TaskView;
import com.cliff.storyboard.application.dto.View;
import com.cliff.storyboard.domain.EmotionDraft;
import com.cliff.storyboard.domain.Scene;
import com.cliff.storyboard.domain.StoryboardCodec;
import com.cliff.storyboard.domain.StoryboardCodec.SceneDraft;
import com.cliff.storyboard.domain.StoryboardPrompts;
import com.cliff.storyboard.domain.StoryboardTask;
import com.cliff.storyboard.infrastructure.StoryboardRepository;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.fasterxml.jackson.databind.node.ArrayNode;
import com.fasterxml.jackson.databind.node.ObjectNode;
import jakarta.annotation.PreDestroy;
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
import org.springframework.boot.context.event.ApplicationReadyEvent;
import org.springframework.context.event.EventListener;
import org.springframework.http.HttpStatus;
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
    private static final int MAX_LANE_NAME = StoryboardCodec.MAX_LANE_NAME;
    private static final int MAX_OUTPUT_TOKENS = 16384;
    private static final int NETWORK_ATTEMPTS = 3;
    private static final int MAX_REPAIRS = 2;
    private static final List<LaneView> LEGACY_LANES = List.of(
            new LaneView("main", "主线"), new LaneView("hidden", "暗线"), new LaneView("sub", "次线"));

    private final StoryboardRepository repository;
    private final ChapterService chapters;
    private final AnalysisService analyses;
    private final BookService books;
    private final ModelSettingsService settings;
    private final DeepSeekClient client;
    private final StoryboardCodec codec;
    private final ObjectMapper mapper;
    private final ExecutorService executor = Executors.newFixedThreadPool(2);
    private final Map<String, RunHandle> running = new ConcurrentHashMap<>();

    public StoryboardService(StoryboardRepository repository, ChapterService chapters, AnalysisService analyses,
                             BookService books, ModelSettingsService settings,
                             DeepSeekClient client, StoryboardCodec codec,
                             ObjectMapper mapper) {
        this.repository = repository;
        this.chapters = chapters;
        this.analyses = analyses;
        this.books = books;
        this.settings = settings;
        this.client = client;
        this.codec = codec;
        this.mapper = mapper;
    }

    @EventListener(ApplicationReadyEvent.class)
    public void recoverInterrupted() {
        repository.markRunningAsInterrupted(Instant.now().toString());
    }

    @PreDestroy
    void shutdown() {
        executor.shutdownNow();
    }

    public View view(String bookId) {
        Prepared prepared = prepare(bookId);
        StoryboardTask latest = repository.latest(bookId).orElse(null);
        StoryboardTask boardRow = repository.latestBoard(bookId).orElse(null);
        BoardView board = null;
        if (boardRow != null) {
            JsonNode result = readTree(boardRow.resultJson());
            String editedAt = null;
            var edit = repository.edit(bookId).orElse(null);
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
        ModelSettingsView config = settings.view(ownerId);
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
        var existing = repository.runningTaskId(bookId);
        if (existing.isPresent()) {
            return taskView(requireTask(bookId, existing.get()));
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
        ModelConnection connection = settings.require(ownerId);
        int chunks = chunkCount(prepared.blocks().size());
        int calls = chunks + 1;
        long input = prepared.blocks().stream().mapToLong(block -> block.text().length()).sum()
                + (long) PROMPT_OVERHEAD_TOKENS * calls;
        int output = chunks * SCENE_OUTPUT_TOKENS + threadOutputTokens(prepared.blocks().size());
        double estimate = round((input * connection.endpoint().inputPrice()
                + output * connection.endpoint().outputPrice()) / 1_000_000);
        String taskId = UUID.randomUUID().toString();
        repository.insert(taskId, bookId, ownerId, connection.endpoint().model(), StoryboardPrompts.PROMPT_VERSION,
                estimate, budget, calls, Instant.now().toString());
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
        repository.cancel(taskId, Instant.now().toString());
        return taskView(requireTask(bookId, taskId));
    }

    @Transactional
    public View edit(String bookId, List<LaneEdit> laneEdits, List<SceneLaneEdit> sceneEdits) {
        StoryboardTask boardRow = repository.latestBoard(bookId).orElse(null);
        if (boardRow == null) {
            throw new ApiException(HttpStatus.NOT_FOUND, "NO_STORYBOARD", "尚未生成故事板");
        }
        JsonNode result = readTree(boardRow.resultJson());
        var edit = repository.edit(bookId).orElse(null);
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
        repository.upsertEdit(bookId, boardRow.id(), json, Instant.now().toString());
        return view(bookId);
    }

    @Transactional
    public View deleteEdit(String bookId) {
        repository.deleteEdit(bookId);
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
        StoryboardTask task = repository.findById(taskId).orElse(null);
        if (task == null) return;
        try {
            Prepared prepared = prepare(task.bookId());
            if (!prepared.ready()) {
                finish(taskId, "failed", "章节或拆解已变化，请重新生成故事板");
                return;
            }
            ModelConnection connection = settings.require(task.ownerId());
            String bookTitle = books.get(task.ownerId(), UUID.fromString(task.bookId())).title();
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
                if (overBudget(task.budget(), spent, prompt.length(), SCENE_OUTPUT_TOKENS, connection)) {
                    finish(taskId, "budget_stopped", "已达预算上限，故事板未生成");
                    return;
                }
                CallResult<List<SceneDraft>> call = segment(connection, prompt, fromChapter, toChapter, handle,
                        rawBodies);
                merge(scenes, call.value());
                spent += call.cost(connection);
                progress(taskId, call, spent);
            }
            List<String> sceneBlocks = new ArrayList<>();
            for (int index = 0; index < scenes.size(); index++) {
                sceneBlocks.add(sceneBlock(index, scenes.get(index)));
            }
            String threadPrompt = StoryboardPrompts.threadUser(bookTitle, scenes.size(), sceneBlocks);
            if (overBudget(task.budget(), spent, threadPrompt.length(), threadOutputTokens(blocks.size()),
                    connection)) {
                finish(taskId, "budget_stopped", "已达预算上限，故事板未生成");
                return;
            }
            CallResult<List<String>> threads = assignThreads(connection, threadPrompt, scenes.size(), handle,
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
            spent += threads.cost(connection);
            progress(taskId, threads, spent);
            String resultJson = resultJson(finished, lanes);
            String rawJson;
            try {
                rawJson = mapper.writeValueAsString(rawBodies);
            } catch (Exception exception) {
                rawJson = "";
            }
            repository.complete(taskId, resultJson, rawJson, prepared.signature(), Instant.now().toString());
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
                repository.cancel(taskId, Instant.now().toString());
            }
        }
    }

    private Prepared prepare(String bookId) {
        List<Chapter> all = chapters.list(bookId);
        Map<String, ChapterView> views = new HashMap<>();
        for (ChapterView view : analyses.chapterViews(bookId)) {
            views.put(view.chapterId(), view);
        }
        List<ChapterBlock> blocks = new ArrayList<>();
        StringBuilder signature = new StringBuilder();
        int missing = 0;
        int stale = 0;
        for (Chapter chapter : all) {
            ChapterView view = views.get(chapter.id());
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

    private String chapterBlock(Chapter chapter, JsonNode result) {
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

    private CallResult<List<SceneDraft>> segment(ModelConnection connection, String user,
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
            DeepSeekClient.Reply reply = callWithRetry(connection,
                    StoryboardPrompts.SCENE_SYSTEM, prompt, handle);
            inputTokens += reply.inputTokens();
            outputTokens += reply.outputTokens();
            elapsedMs += reply.elapsedMs();
            rawBodies.add(reply.rawBody());
            last = reply.content();
            errors = codec.validateScenes(last, fromChapter, toChapter);
            if (errors == null) {
                return new CallResult<>(codec.parseScenes(last), inputTokens, outputTokens, elapsedMs);
            }
        }
        throw new ApiException(HttpStatus.BAD_GATEWAY, "MODEL_PARSE",
                "场景切分校验失败（已修复 2 次）：" + errors);
    }

    private CallResult<List<String>> assignThreads(ModelConnection connection, String user,
                                                   int sceneCount, RunHandle handle, List<String> rawBodies) {
        int inputTokens = 0;
        int outputTokens = 0;
        long elapsedMs = 0;
        String last = null;
        String errors = null;
        for (int round = 0; round <= MAX_REPAIRS; round++) {
            if (handle.cancelled) throw new TaskCancelled();
            String prompt = round == 0 ? user : StoryboardPrompts.repair(last, errors);
            DeepSeekClient.Reply reply = callWithRetry(connection,
                    StoryboardPrompts.THREAD_SYSTEM, prompt, handle);
            inputTokens += reply.inputTokens();
            outputTokens += reply.outputTokens();
            elapsedMs += reply.elapsedMs();
            rawBodies.add(reply.rawBody());
            last = reply.content();
            errors = codec.validateThreads(last, sceneCount);
            if (errors == null) {
                return new CallResult<>(codec.parseThreads(last), inputTokens, outputTokens, elapsedMs);
            }
        }
        throw new ApiException(HttpStatus.BAD_GATEWAY, "MODEL_PARSE",
                "线索标注校验失败（已修复 2 次）：" + errors);
    }

    private DeepSeekClient.Reply callWithRetry(ModelConnection connection,
                                                                          String system, String user,
                                                                          RunHandle handle) {
        ApiException last = null;
        for (int attempt = 0; attempt < NETWORK_ATTEMPTS; attempt++) {
            if (handle.cancelled) throw new TaskCancelled();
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
                    throw new TaskCancelled();
                }
            }
        }
        throw last;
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
        repository.progress(taskId, call.inputTokens(), call.outputTokens(), round(spent),
                Instant.now().toString());
    }

    private boolean overBudget(Double budget, double spent, int inputChars, int outputTokens,
                               ModelConnection connection) {
        if (budget == null) return false;
        double next = ((inputChars + PROMPT_OVERHEAD_TOKENS) * connection.endpoint().inputPrice()
                + outputTokens * connection.endpoint().outputPrice()) / 1_000_000;
        return spent + next > budget;
    }

    private void finish(String taskId, String status, String error) {
        repository.finish(taskId, status, error, Instant.now().toString());
    }

    private StoryboardTask requireTask(String bookId, String taskId) {
        return repository.find(bookId, taskId)
                .orElseThrow(() -> new ApiException(HttpStatus.NOT_FOUND, "TASK_NOT_FOUND", "任务不存在"));
    }

    private TaskView taskView(StoryboardTask row) {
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

    private static String chapterIdAt(List<Chapter> chapters, int position) {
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

    private record ChapterBlock(int position, String chapterId, String title, String text) {
    }

    private record Prepared(List<Chapter> chapters, int missing, int stale, String signature,
                            List<ChapterBlock> blocks) {
        boolean ready() {
            return !chapters.isEmpty() && missing == 0 && stale == 0;
        }
    }

    private record CallResult<T>(T value, int inputTokens, int outputTokens, long elapsedMs) {
        double cost(ModelConnection connection) {
            return (inputTokens * connection.endpoint().inputPrice()
                    + outputTokens * connection.endpoint().outputPrice()) / 1_000_000;
        }
    }

    private static final class TaskCancelled extends RuntimeException {
    }

    private static final class TaskAbort extends RuntimeException {
        TaskAbort(String message) {
            super(message);
        }
    }
}
