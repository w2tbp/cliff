package com.cliff.analysis.application.dto;

public record AnalysisEstimate(int chapters, long inputTokens, long outputTokens, double cost, String model,
                               int charCount) {
}
