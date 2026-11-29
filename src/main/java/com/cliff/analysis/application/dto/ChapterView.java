package com.cliff.analysis.application.dto;

import com.fasterxml.jackson.databind.JsonNode;

public record ChapterView(String chapterId, String taskId, String promptVersion, JsonNode result, String source,
                          boolean stale, String updatedAt, String editedAt, JsonNode aiResult,
                          String contentSha) {
}
