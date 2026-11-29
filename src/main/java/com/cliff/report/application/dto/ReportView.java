package com.cliff.report.application.dto;

import java.util.List;

public record ReportView(String bookId, String title, String author, String generatedAt, String synopsis,
                         List<Stage> stages, List<CharacterBrief> characters, List<EventBrief> mainEvents,
                         List<ForeshadowBrief> foreshadows, List<ChapterRow> chapterTable,
                         List<Conclusion> conclusions, int analyzedCount, int staleCount, String editedAt) {
}
