package com.cliff.report.application;

import com.cliff.analysis.application.AnalysisService;
import com.cliff.analysis.application.dto.ChapterView;
import com.cliff.book.domain.Book;
import com.cliff.common.api.ApiException;
import com.cliff.knowledge.application.CharacterService;
import com.cliff.knowledge.application.ForeshadowService;
import com.cliff.knowledge.application.dto.CharacterCard;
import com.cliff.knowledge.application.dto.ForeshadowView;
import com.cliff.manuscript.application.ChapterService;
import com.cliff.manuscript.domain.Chapter;
import com.cliff.report.application.dto.ChapterRow;
import com.cliff.report.application.dto.CharacterBrief;
import com.cliff.report.application.dto.Conclusion;
import com.cliff.report.application.dto.EventBrief;
import com.cliff.report.application.dto.ForeshadowBrief;
import com.cliff.report.application.dto.Ref;
import com.cliff.report.application.dto.ReportView;
import com.cliff.report.application.dto.Stage;
import com.cliff.report.infrastructure.ReportRepository;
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
import org.springframework.stereotype.Service;

@Service
public class ReportService {
    private static final int STAGE_SIZE = 20;

    private final ReportRepository repository;
    private final ObjectMapper mapper;
    private final AnalysisService analyses;
    private final CharacterService characters;
    private final ForeshadowService foreshadows;
    private final ChapterService chapters;

    public ReportService(ReportRepository repository, ObjectMapper mapper, AnalysisService analyses,
                         CharacterService characters, ForeshadowService foreshadows, ChapterService chapters) {
        this.repository = repository;
        this.mapper = mapper;
        this.analyses = analyses;
        this.characters = characters;
        this.foreshadows = foreshadows;
        this.chapters = chapters;
    }

    public ReportView report(Book book) {
        List<Chapter> all = chapters.list(book.id());
        Map<String, ChapterView> views = new HashMap<>();
        for (ChapterView view : analyses.chapterViews(book.id())) views.put(view.chapterId(), view);
        List<CharacterCard> cards = characters.characters(book.id());
        List<ForeshadowView> confirmed = foreshadows.foreshadows(book.id()).stream()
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

        List<CharacterBrief> briefs = cards.stream()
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

        List<ForeshadowBrief> shadowBriefs = confirmed.stream()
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

        String synopsis = synopsis(book, all, stages, briefs, confirmed.size());
        List<Conclusion> conclusions = conclusions(all, views, cards, confirmed, table);

        ReportRepository.EditRow edit = repository.find(book.id()).orElse(null);
        String editedAt = edit == null ? null : edit.editedAt();
        if (edit != null) {
            JsonNode overlay = readTree(edit.resultJson());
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
                briefs, events, shadowBriefs, table, conclusions, analyzed, stale, editedAt);
    }

    public ReportView saveEdit(Book book, JsonNode patch) {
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
        repository.upsert(book.id(), overlay.toString(), Instant.now().toString());
        return report(book);
    }

    public ReportView deleteEdit(Book book) {
        repository.delete(book.id());
        return report(book);
    }

    private ObjectNode existingOverlay(String bookId) {
        return repository.find(bookId).map(row -> (ObjectNode) readTree(row.resultJson()))
                .orElseGet(mapper::createObjectNode);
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

    private String synopsis(Book book, List<Chapter> all, List<Stage> stages,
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
