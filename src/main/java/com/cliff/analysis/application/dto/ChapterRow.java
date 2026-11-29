package com.cliff.analysis.application.dto;

public record ChapterRow(String id, String taskId, String chapterId, int position, String title, String status,
                         int attempts, boolean cached, String cacheKey, String error, int inputTokens,
                         int outputTokens, long elapsedMs, boolean hasResult) {
}
