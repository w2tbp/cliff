package com.cliff.ai.interfaces.dto;

import jakarta.validation.constraints.DecimalMax;
import jakarta.validation.constraints.DecimalMin;
import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.Size;

public record SaveModelSettings(
        @NotBlank @Size(max = 300) String baseUrl,
        @NotBlank @Size(max = 64) String model,
        @DecimalMin("0.0") @DecimalMax("10000.0") double inputPrice,
        @DecimalMin("0.0") @DecimalMax("10000.0") double outputPrice,
        @Size(max = 200) String apiKey) {
}
