package com.cliff.knowledge.interfaces.dto;

import jakarta.validation.constraints.Max;
import jakarta.validation.constraints.Min;
import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.Size;

public record ForeshadowInput(@NotBlank @Size(max = 200) String content, String chapterId,
                              @Size(max = 50) String quote, @Min(1) @Max(5) Integer strength) {
}
