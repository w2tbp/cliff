package com.cliff.analysis.application.dto;

public record AnalysisTaskView(String id, String bookId, String status, String model, String promptVersion,
                               Double budget, double estimate, int totalChapters, int doneChapters,
                               int failedChapters, int inputTokens, int outputTokens, double cost, String error,
                               String createdAt, String updatedAt) {
}
