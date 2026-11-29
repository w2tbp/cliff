package com.cliff.analysis.domain;

public record AnalysisChapter(String id, String taskId, String chapterId, int position, String title, String status,
                              int attempts, boolean cached, String cacheKey, String error, int inputTokens,
                              int outputTokens, long elapsedMs, boolean hasResult) {
}
