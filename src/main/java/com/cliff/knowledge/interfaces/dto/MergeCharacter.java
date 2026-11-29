package com.cliff.knowledge.interfaces.dto;

import jakarta.validation.constraints.NotBlank;

public record MergeCharacter(@NotBlank String targetId) {
}
