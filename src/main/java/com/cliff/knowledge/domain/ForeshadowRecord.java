package com.cliff.knowledge.domain;

public record ForeshadowRecord(String id, String chapterId, String content, String quote, int strength,
                               String status, String origin, String baseContentSha, String createdAt,
                               String updatedAt) {
}
