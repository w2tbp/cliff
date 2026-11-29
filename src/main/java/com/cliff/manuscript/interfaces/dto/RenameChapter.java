package com.cliff.manuscript.interfaces.dto;

import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.Size;

public record RenameChapter(@NotBlank @Size(max = 120) String title) {
}
