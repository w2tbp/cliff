package com.cliff.storyboard.interfaces.dto;

import jakarta.validation.constraints.DecimalMax;
import jakarta.validation.constraints.DecimalMin;

public record StartStoryboard(
        @DecimalMin(value = "0.0", inclusive = false) @DecimalMax("10000.0") Double budget) {
}
