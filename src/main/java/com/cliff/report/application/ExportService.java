package com.cliff.report.application;

import com.cliff.analysis.application.AnalysisService;
import com.cliff.analysis.application.dto.ChapterView;
import com.cliff.book.domain.Book;
import com.cliff.knowledge.application.CharacterService;
import com.cliff.knowledge.application.ForeshadowService;
import com.cliff.manuscript.application.ChapterService;
import com.cliff.manuscript.domain.Chapter;
import com.cliff.manuscript.infrastructure.TextStore;
import com.cliff.report.application.dto.ChapterRow;
import com.cliff.report.application.dto.CharacterBrief;
import com.cliff.report.application.dto.Conclusion;
import com.cliff.report.application.dto.EventBrief;
import com.cliff.report.application.dto.ForeshadowBrief;
import com.cliff.report.application.dto.ReportView;
import com.cliff.report.application.dto.Stage;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.fasterxml.jackson.databind.node.ArrayNode;
import com.fasterxml.jackson.databind.node.ObjectNode;
import java.util.HashMap;
import java.util.Iterator;
import java.util.List;
import java.util.Map;
import org.springframework.stereotype.Service;

@Service
public class ExportService {
    private static final int EXCERPT_LENGTH = 60;

    private final ObjectMapper mapper;
    private final ReportService reports;
    private final AnalysisService analyses;
    private final CharacterService characters;
    private final ForeshadowService foreshadows;
    private final ChapterService chapters;
    private final TextStore texts;

    public ExportService(ObjectMapper mapper, ReportService reports, AnalysisService analyses,
                         CharacterService characters, ForeshadowService foreshadows, ChapterService chapters,
                         TextStore texts) {
        this.mapper = mapper;
        this.reports = reports;
        this.analyses = analyses;
        this.characters = characters;
        this.foreshadows = foreshadows;
        this.chapters = chapters;
        this.texts = texts;
    }

    public String markdown(Book book, boolean quotes, boolean excerpts) {
        ReportView view = reports.report(book);
        Map<String, String> excerptByChapter = excerpts ? excerpts(book.id()) : Map.of();
        StringBuilder md = new StringBuilder();
        md.append("# 《").append(book.title()).append("》拆书报告\n\n");
        md.append("- 作者：").append(book.author().isEmpty() ? "未填写" : book.author()).append('\n');
        md.append("- 生成时间：").append(view.generatedAt()).append('\n');
        md.append("- 章节：").append(view.chapterTable().size()).append("（已拆解 ").append(view.analyzedCount())
                .append("，待更新 ").append(view.staleCount()).append("）\n");
        md.append("- 导出选项：证据引用 ").append(quotes ? "含" : "不含").append("，短摘录 ")
                .append(excerpts ? "含" : "不含").append("\n\n");
        md.append("## 全书梗概\n\n").append(view.synopsis()).append("\n\n");
        md.append("## 阶段摘要\n\n");
        for (Stage stage : view.stages()) {
            md.append("### 阶段 ").append(stage.index() + 1).append("（第 ").append(stage.fromPosition() + 1)
                    .append("–").append(stage.toPosition() + 1).append(" 章）\n\n")
                    .append(stage.summary()).append("\n\n");
        }
        md.append("## 主要人物\n\n");
        if (view.characters().isEmpty()) md.append("暂无人物档案。\n\n");
        for (CharacterBrief character : view.characters()) {
            md.append("- ").append(character.name());
            if (!character.aliases().isEmpty()) md.append("（别名：").append(String.join("、", character.aliases())).append("）");
            md.append("：").append(character.identity().isEmpty() ? "身份待补充" : character.identity())
                    .append("；出场 ").append(character.appearances()).append(" 章");
            if (!character.firstChapter().isEmpty()) {
                md.append("，首次出场《").append(character.firstChapter()).append("》");
            }
            md.append("；").append(character.userConfirmed() ? "已确认" : "未确认").append('\n');
        }
        md.append("\n## 主线事件\n\n");
        if (view.mainEvents().isEmpty()) md.append("暂无事实类事件。\n\n");
        for (EventBrief event : view.mainEvents()) {
            md.append("- 《").append(event.chapterTitle()).append("》").append(event.content());
            if (quotes && !event.quote().isEmpty()) md.append("（引用：").append(event.quote()).append("）");
            md.append('\n');
        }
        md.append("\n## 伏笔清单（已确认）\n\n");
        if (view.foreshadows().isEmpty()) md.append("暂无已确认伏笔。\n\n");
        for (ForeshadowBrief shadow : view.foreshadows()) {
            String where = shadow.chapterTitle() == null || shadow.chapterTitle().isEmpty()
                    ? "未关联章节" : "《" + shadow.chapterTitle() + "》";
            md.append("- ").append(where).append(shadow.content())
                    .append("（强度 ").append(shadow.strength()).append("）");
            if (quotes && shadow.quote() != null && !shadow.quote().isEmpty()) {
                md.append("（引用：").append(shadow.quote()).append("）");
            }
            md.append('\n');
        }
        md.append("\n## 章节功能表\n\n");
        md.append("| 章 | 标题 | 字数 | 功能 | 钩子 | 来源 | 状态 |");
        if (excerpts) md.append(" 短摘录 |");
        md.append('\n');
        md.append("| --- | --- | --- | --- | --- | --- | --- |");
        if (excerpts) md.append(" --- |");
        md.append('\n');
        for (ChapterRow row : view.chapterTable()) {
            md.append("| ").append(row.position() + 1).append(" | ").append(row.title()).append(" | ")
                    .append(row.charCount()).append(" | ").append(row.function() == null ? "未拆解" : row.function())
                    .append(" | ").append(row.hookStrength() == null ? "-" : row.hookStrength())
                    .append(" | ").append(sourceLabel(row.source())).append(" | ").append(statusLabel(row)).append(" |");
            if (excerpts) {
                md.append(' ').append(excerptByChapter.getOrDefault(row.chapterId(), "").replace("|", "\\|")
                        .replace("\n", " ")).append(" |");
            }
            md.append('\n');
        }
        md.append("\n## 结论\n\n");
        int index = 1;
        for (Conclusion conclusion : view.conclusions()) {
            md.append(index++).append(". ").append(conclusion.text());
            if (!conclusion.refs().isEmpty()) {
                md.append("（依据：").append(String.join("、",
                        conclusion.refs().stream().map(ref -> "《" + ref.chapterTitle() + "》").toList()))
                        .append("）");
            }
            md.append('\n');
        }
        md.append("\n---\n本报告由章节分析与知识库结构化聚合生成，默认不含长段原文。\n");
        return md.toString();
    }

    public ObjectNode json(Book book, boolean quotes, boolean excerpts) {
        ReportView view = reports.report(book);
        Map<String, String> excerptByChapter = excerpts ? excerpts(book.id()) : Map.of();
        Map<String, ChapterView> views = new HashMap<>();
        for (ChapterView chapterView : analyses.chapterViews(book.id())) views.put(chapterView.chapterId(), chapterView);
        ObjectNode root = mapper.createObjectNode();
        root.putObject("book").put("id", book.id()).put("title", book.title()).put("author", book.author());
        root.put("exportedAt", java.time.Instant.now().toString());
        root.putObject("options").put("quotes", quotes).put("excerpts", excerpts);
        ArrayNode chapterNodes = root.putArray("chapterAnalyses");
        for (Chapter chapter : chapters.list(book.id())) {
            ObjectNode node = chapterNodes.addObject();
            node.put("chapterId", chapter.id()).put("position", chapter.position()).put("title", chapter.title())
                    .put("charCount", chapter.charCount());
            ChapterView chapterView = views.get(chapter.id());
            node.put("analyzed", chapterView != null);
            if (chapterView != null) {
                node.put("source", chapterView.source()).put("stale", chapterView.stale());
                node.set("result", chapterView.result());
            }
            if (excerpts) node.put("excerpt", excerptByChapter.getOrDefault(chapter.id(), ""));
        }
        root.set("characters", mapper.valueToTree(characters.characters(book.id())));
        root.set("foreshadows", mapper.valueToTree(foreshadows.foreshadows(book.id())));
        root.set("report", mapper.valueToTree(view));
        if (!quotes) strip(root, List.of("quote", "evidence"));
        return root;
    }

    private Map<String, String> excerpts(String bookId) {
        String text = texts.readWorking(bookId);
        Map<String, String> result = new HashMap<>();
        for (Chapter chapter : chapters.list(bookId)) {
            if (chapter.endOffset() > text.length()) continue;
            String content = text.substring(chapter.startOffset(), chapter.endOffset());
            result.put(chapter.id(), content.substring(0, Math.min(EXCERPT_LENGTH, content.length())));
        }
        return result;
    }

    private void strip(JsonNode node, List<String> fields) {
        if (node.isObject()) {
            ObjectNode object = (ObjectNode) node;
            for (String field : fields) object.remove(field);
            Iterator<JsonNode> children = object.elements();
            while (children.hasNext()) strip(children.next(), fields);
        } else if (node.isArray()) {
            for (JsonNode child : node) strip(child, fields);
        }
    }

    private String sourceLabel(String source) {
        if (source == null) return "-";
        return source.equals("user") ? "人工校正" : "AI 原版";
    }

    private String statusLabel(ChapterRow row) {
        if (!row.analyzed()) return "未拆解";
        return row.stale() ? "待更新" : "正常";
    }
}
