package com.cliff.knowledge.interfaces.dto;

import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.Pattern;

public record DecideForeshadow(@NotBlank @Pattern(regexp = "confirmed|rejected") String decision) {
}
