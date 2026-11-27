package com.cliff.report;

import com.cliff.analysis.AnalysisService;
import com.cliff.analysis.AnalysisService.ChapterView;
import com.cliff.book.BookService;
import com.cliff.knowledge.KnowledgeService;
import com.cliff.knowledge.KnowledgeService.CharacterCard;
import com.cliff.knowledge.KnowledgeService.ForeshadowView;
import com.cliff.manuscript.ChapterService;
import com.cliff.manuscript.ChapterService.Chapter;
import com.cliff.web.ApiException;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.fasterxml.jackson.databind.node.ArrayNode;
import com.fasterxml.jackson.databind.node.ObjectNode;
import java.time.Instant;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.HashMap;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import org.springframework.http.HttpStatus;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.stereotype.Service;

@Service
public class ReportService {
    public record Ref(String chapterId, String chapterTitle) { }

    public record Conclusion(String text, List<Ref> refs) { }

    public record Stage(int index, int fromPosition, int toPosition, List<String> chapterIds, String summary) { }

    public record CharacterBrief(String name, List<String> aliases, String identity, int appearances,
                                 String firstChapter, boolean userConfirmed) { }

    public record EventBrief(String chapterId, String chapterTitle, int position, String content, String quote) { }

    public record ForeshadowBrief(String id, String chapterId, String chapterTitle, String content, int strength,
                                  String quote) { }

    public record ChapterRow(String chapterId, int position, String title, int charCount, String function,
                             Integer hookStrength, String source, boolean stale, boolean analyzed) { }

    public record ReportView(String bookId, String title, String author, String generatedAt, String synopsis,
                             List<Stage> stages, List<CharacterBrief> characters, List<EventBrief> mainEvents,
                             List<ForeshadowBrief> foreshadows, List<ChapterRow> chapterTable,
                             List<Conclusion> conclusions, int analyzedCount, int staleCount, String editedAt) { }

    private static final int STAGE_SIZE = 20;

    private final JdbcTemplate jdbc;
    private final ObjectMapper mapper;
    private final AnalysisService analyses;
    private final KnowledgeService knowledge;
    private final ChapterService chapters;

    public ReportService(JdbcTemplate jdbc, ObjectMapper mapper, AnalysisService analyses,
                         KnowledgeService knowledge, ChapterService chapters) {
        this.jdbc = jdbc;
        this.mapper = mapper;
        this.analyses = analyses;
        this.knowledge = knowledge;
        this.chapters = chapters;
    }

    public ReportView report(BookService.Book book) {
        List<Chapter> all = chapters.list(book.id());
        Map<String, ChapterView> views = new HashMap<>();
        for (ChapterView view : analyses.chapterViews(book.id())) views.put(view.chapterId(), view);
        List<CharacterCard> cards = knowledge.characters(book.id());
        List<ForeshadowView> confirmed = knowledge.foreshadows(book.id()).stream()
                .filter(shadow -> shadow.status().equals("confirmed")).toList();

        List<Stage> stages = new ArrayList<>();
        for (int start = 0; start < all.size(); start += STAGE_SIZE) {
            List<Chapter> part = all.subList(start, Math.min(start + STAGE_SIZE, all.size()));
            StringBuilder summary = new StringBuilder();
            for (Chapter chapter : part) {
                ChapterView view = views.get(chapter.id());
                if (view == null) continue;
                if (summary.length() > 0) summary.append(' ');
                summary.append(view.result().path("summary").asText());
            }
            stages.add(new Stage(stages.size(), part.get(0).position(), part.get(part.size() - 1).position(),
                    part.stream().map(Chapter::id).toList(),
                    summary.length() == 0 ? "本阶段章节尚未拆解。" : summary.toString()));
        }

        List<CharacterBrief> characters = cards.stream()
                .map(card -> new CharacterBrief(card.name(), card.aliases(), card.identity(),
                        card.appearances().size(),
                        card.firstAppearance() == null ? "" : card.firstAppearance().title(),
                        card.userConfirmed()))
                .toList();

        List<EventBrief> events = new ArrayList<>();
        for (Chapter chapter : all) {
            ChapterView view = views.get(chapter.id());
            if (view == null) continue;
            for (JsonNode event : view.result().path("events")) {
                if (!"fact".equals(event.path("claimType").asText())) continue;
                events.add(new EventBrief(chapter.id(), chapter.title(), chapter.position(),
                        event.path("content").asText(), event.path("quote").asText("")));
                if (events.size() >= 20) break;
            }
            if (events.size() >= 20) break;
        }

        List<ForeshadowBrief> foreshadows = confirmed.stream()
                .map(shadow -> new ForeshadowBrief(shadow.id(), shadow.chapterId(), shadow.chapterTitle(),
                        shadow.content(), shadow.strength(), shadow.quote()))
                .toList();

        List<ChapterRow> table = new ArrayList<>();
        int analyzed = 0;
        int stale = 0;
        for (Chapter chapter : all) {
            ChapterView view = views.get(chapter.id());
            if (view != null) {
                analyzed++;
                if (view.stale()) stale++;
            }
            JsonNode hook = view == null ? null : view.result().path("hook");
            table.add(new ChapterRow(chapter.id(), chapter.position(), chapter.title(), chapter.charCount(),
                    view == null ? null : view.result().path("function").asText(null),
                    hook == null || hook.isMissingNode() || hook.isNull() ? null : hook.path("strength").asInt(),
                    view == null ? null : view.source(), view != null && view.stale(), view != null));
        }

        String synopsis = synopsis(book, all, stages, characters, confirmed.size());
        List<Conclusion> conclusions = conclusions(all, views, cards, confirmed, table);

        var edits = jdbc.query("SELECT result_json, edited_at FROM report_edits WHERE book_id = ?",
                (row, index) -> Map.entry(row.getString("result_json"), row.getString("edited_at")), book.id());
        String editedAt = edits.isEmpty() ? null : edits.get(0).getValue();
        if (!edits.isEmpty()) {
            JsonNode overlay = readTree(edits.get(0).getKey());
            if (overlay.hasNonNull("synopsis")) synopsis = overlay.get("synopsis").asText();
            for (JsonNode stage : overlay.path("stages")) {
                int index = stage.path("index").asInt(-1);
                if (index >= 0 && index < stages.size()) {
                    Stage base = stages.get(index);
                    stages.set(index, new Stage(base.index(), base.fromPosition(), base.toPosition(),
                            base.chapterIds(), stage.path("summary").asText()));
                }
            }
            for (JsonNode conclusion : overlay.path("conclusions")) {
                int index = conclusion.path("index").asInt(-1);
                if (index >= 0 && index < conclusions.size()) {
                    Conclusion base = conclusions.get(index);
                    conclusions.set(index, new Conclusion(conclusion.path("text").asText(), base.refs()));
                }
            }
        }
        return new ReportView(book.id(), book.title(), book.author(), Instant.now().toString(), synopsis, stages,
                characters, events, foreshadows, table, conclusions, analyzed, stale, editedAt);
    }

    public ReportView saveEdit(BookService.Book book, JsonNode patch) {
        if (patch == null || !patch.isObject()) {
            throw new ApiException(HttpStatus.BAD_REQUEST, "INVALID_REPORT_EDIT", "报告编辑内容格式不正确");
        }
        ObjectNode overlay = existingOverlay(book.id());
        if (patch.has("synopsis")) {
            String synopsis = patch.get("synopsis").asText("");
            if (synopsis.isBlank() || synopsis.length() > 2000) {
                throw new ApiException(HttpStatus.BAD_REQUEST, "INVALID_REPORT_EDIT", "梗概需为 1–2000 个字符");
            }
            overlay.put("synopsis", synopsis);
        }
        for (JsonNode stage : patch.path("stages")) {
            int index = stage.path("index").asInt(-1);
            String summary = stage.path("summary").asText("");
            if (index < 0 || summary.isBlank() || summary.length() > 6000) {
                throw new ApiException(HttpStatus.BAD_REQUEST, "INVALID_REPORT_EDIT", "阶段摘要需为 1–6000 个字符");
            }
            putIndexed(arrayNode(overlay, "stages"), index, "summary", summary);
        }
        for (JsonNode conclusion : patch.path("conclusions")) {
            int index = conclusion.path("index").asInt(-1);
            String text = conclusion.path("text").asText("");
            if (index < 0 || text.isBlank() || text.length() > 300) {
                throw new ApiException(HttpStatus.BAD_REQUEST, "INVALID_REPORT_EDIT", "结论需为 1–300 个字符");
            }
            putIndexed(arrayNode(overlay, "conclusions"), index, "text", text);
        }
        jdbc.update("INSERT INTO report_edits(book_id, result_json, edited_at) VALUES (?, ?, ?) "
                        + "ON CONFLICT(book_id) DO UPDATE SET result_json = excluded.result_json, "
                        + "edited_at = excluded.edited_at",
                book.id(), overlay.toString(), Instant.now().toString());
        return report(book);
    }

    public ReportView deleteEdit(BookService.Book book) {
        jdbc.update("DELETE FROM report_edits WHERE book_id = ?", book.id());
        return report(book);
    }

    private ObjectNode existingOverlay(String bookId) {
        var rows = jdbc.query("SELECT result_json FROM report_edits WHERE book_id = ?",
                (row, index) -> row.getString("result_json"), bookId);
        return rows.isEmpty() ? mapper.createObjectNode() : (ObjectNode) readTree(rows.get(0));
    }

    private ArrayNode arrayNode(ObjectNode overlay, String name) {
        JsonNode existing = overlay.get(name);
        if (existing != null && existing.isArray()) {
            return (ArrayNode) existing;
        }
        return overlay.putArray(name);
    }

    private void putIndexed(ArrayNode array, int index, String field, String value) {
        for (JsonNode item : array) {
            if (item.path("index").asInt() == index) {
                ((ObjectNode) item).put(field, value);
                return;
            }
        }
        array.addObject().put("index", index).put(field, value);
    }

    private String synopsis(BookService.Book book, List<Chapter> all, List<Stage> stages,
                            List<CharacterBrief> characters, int confirmedForeshadows) {
        StringBuilder text = new StringBuilder("《").append(book.title()).append("》共 ")
                .append(all.size()).append(" 章，划分为 ").append(stages.size()).append(" 个阶段。");
        if (!characters.isEmpty()) {
            text.append("主要人物：").append(String.join("、",
                    characters.stream().limit(5).map(CharacterBrief::name).toList())).append("。");
        }
        for (Stage stage : stages) {
            String summary = stage.summary();
            text.append("第 ").append(stage.fromPosition() + 1).append("–").append(stage.toPosition() + 1)
                    .append(" 章：").append(summary.length() > 60 ? summary.substring(0, 60) + "…" : summary)
                    .append(' ');
        }
        if (confirmedForeshadows > 0) {
            text.append("已确认伏笔 ").append(confirmedForeshadows).append(" 条。");
        }
        return text.toString().strip();
    }

    private List<Conclusion> conclusions(List<Chapter> all, Map<String, ChapterView> views,
                                         List<CharacterCard> cards, List<ForeshadowView> confirmed,
                                         List<ChapterRow> table) {
        List<Conclusion> conclusions = new ArrayList<>();
        if (views.isEmpty()) {
            int chars = all.stream().mapToInt(Chapter::charCount).sum();
            List<Chapter> abnormal = all.stream().filter(chapter -> !chapter.abnormal().isEmpty()).toList();
            conclusions.add(new Conclusion("全书共 " + all.size() + " 章、" + chars + " 字，尚未生成章节拆解。",
                    all.isEmpty() ? List.of() : List.of(new Ref(all.get(0).id(), all.get(0).title()))));
            conclusions.add(new Conclusion("异常章节 " + abnormal.size() + " 个，建议先人工校正边界。",
                    abnormal.stream().limit(3).map(chapter -> new Ref(chapter.id(), chapter.title())).toList()));
            conclusions.add(new Conclusion("报告将在完成章节拆解后补充功能分布、钩子与人物结论。",
                    all.isEmpty() ? List.of() : List.of(new Ref(all.get(all.size() - 1).id(),
                            all.get(all.size() - 1).title()))));
            return conclusions;
        }
        Map<String, List<ChapterRow>> byFunction = new LinkedHashMap<>();
        for (ChapterRow row : table) {
            if (row.function() != null) byFunction.computeIfAbsent(row.function(), key -> new ArrayList<>()).add(row);
        }
        var top = byFunction.entrySet().stream()
                .max(Comparator.comparingInt(entry -> entry.getValue().size())).orElseThrow();
        conclusions.add(new Conclusion("全书以「" + top.getKey() + "」功能章节最多（"
                + top.getValue().size() + "/" + views.size() + " 章），构成叙事主体。",
                top.getValue().stream().limit(3).map(row -> new Ref(row.chapterId(), row.title())).toList()));
        ChapterRow peak = table.stream().filter(row -> row.hookStrength() != null)
                .max(Comparator.comparingInt(ChapterRow::hookStrength)).orElse(null);
        if (peak != null) {
            conclusions.add(new Conclusion("钩子强度峰值出现在《" + peak.title() + "》（强度 "
                    + peak.hookStrength() + "），是全书悬念最强的章节。",
                    List.of(new Ref(peak.chapterId(), peak.title()))));
        }
        cards.stream().max(Comparator.comparingInt(card -> card.appearances().size())).ifPresent(card ->
                conclusions.add(new Conclusion("出场最多的人物为 " + card.name() + "（"
                        + card.appearances().size() + " 章），可作为主线视角参考。",
                        card.appearances().stream().limit(2)
                                .map(appearance -> new Ref(appearance.chapterId(), appearance.title())).toList())));
        List<ChapterRow> conflicts = table.stream().filter(row -> {
            ChapterView view = views.get(row.chapterId());
            return view != null && view.result().hasNonNull("conflict");
        }).toList();
        if (!conflicts.isEmpty()) {
            conclusions.add(new Conclusion(conflicts.size() + " 章存在明确冲突，冲突密度可作为节奏参考。",
                    conflicts.stream().limit(2).map(row -> new Ref(row.chapterId(), row.title())).toList()));
        }
        if (!confirmed.isEmpty()) {
            ForeshadowView first = confirmed.get(0);
            boolean linked = first.chapterId() != null && !first.chapterTitle().isEmpty();
            conclusions.add(new Conclusion("已确认伏笔 " + confirmed.size() + " 条，最早埋设于"
                    + (linked ? "《" + first.chapterTitle() + "》" : "未关联章节的手工条目") + "。",
                    linked ? List.of(new Ref(first.chapterId(), first.chapterTitle())) : List.of()));
        }
        return conclusions;
    }

    private JsonNode readTree(String json) {
        try {
            return mapper.readTree(json);
        } catch (Exception exception) {
            throw new ApiException(HttpStatus.INTERNAL_SERVER_ERROR, "REPORT_READ_FAILED", "报告数据读取失败");
        }
    }
}