package com.cliff.storyboard.application.dto;

public record TaskView(String id, String bookId, String status, String model, String promptVersion,
                       Double budget, double estimate, int totalCalls, int doneCalls, int inputTokens,
                       int outputTokens, double cost, String error, String createdAt, String updatedAt) {
}
