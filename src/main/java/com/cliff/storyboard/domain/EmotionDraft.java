package com.cliff.storyboard.domain;

import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.NotNull;
import jakarta.validation.constraints.Size;

public record EmotionDraft(
        @NotBlank @Size(max = 20) String from,
        @NotBlank @Size(max = 20) String to,
        @NotBlank @Size(max = 60) String trigger) {
}
