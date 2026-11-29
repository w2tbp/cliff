package com.cliff.storyboard.domain;

public record StoryboardTask(String id, String bookId, String ownerId, String status, String model,
                             String promptVersion, double estimate, Double budget, int totalCalls, int doneCalls,
                             int inputTokens, int outputTokens, double cost, String sourceSha, String resultJson,
                             String error, String createdAt, String updatedAt) {
}
