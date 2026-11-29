package com.cliff.knowledge.application.dto;

import com.fasterxml.jackson.databind.JsonNode;

public record ForeshadowView(String id, String chapterId, String chapterTitle, int position, String content,
                             String quote, JsonNode evidence, boolean unsupported, int strength, String status,
                             String origin, boolean stale, String createdAt, String updatedAt) {
}
