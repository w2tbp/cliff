package com.cliff.storyboard.application.dto;

import jakarta.validation.constraints.Min;
import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.NotNull;
import jakarta.validation.constraints.Size;

public record SceneLaneEdit(@NotNull @Min(0) Integer index, @NotBlank @Size(max = 40) String lane) {
}
