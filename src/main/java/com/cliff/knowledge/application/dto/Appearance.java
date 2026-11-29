package com.cliff.knowledge.application.dto;

import com.fasterxml.jackson.databind.JsonNode;

public record Appearance(String chapterId, int position, String title, String note, String quote,
                         JsonNode evidence, boolean unsupported, boolean stale) {
}
