package com.cliff.storyboard.application.dto;

public record View(TaskView task, BoardView board, boolean ready, int totalChapters, int analyzedChapters,
                   int missingAnalyses, int staleAnalyses, String blockedReason) {
}
