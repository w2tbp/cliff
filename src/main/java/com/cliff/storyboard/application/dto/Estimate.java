package com.cliff.storyboard.application.dto;

public record Estimate(int chapters, int analyzedChapters, int calls, long inputTokens, int outputTokens,
                       double cost, String model) {
}
