package com.cliff.report.application.dto;

public record ChapterRow(String chapterId, int position, String title, int charCount, String function,
                         Integer hookStrength, String source, boolean stale, boolean analyzed) {
}
