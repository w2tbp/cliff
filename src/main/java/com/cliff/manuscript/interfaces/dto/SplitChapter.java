package com.cliff.manuscript.interfaces.dto;

import jakarta.validation.constraints.NotNull;

public record SplitChapter(@NotNull Integer offset) {
}
