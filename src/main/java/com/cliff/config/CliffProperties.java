package com.cliff.config;

import jakarta.validation.constraints.Max;
import jakarta.validation.constraints.Min;
import jakarta.validation.constraints.NotNull;
import java.nio.file.Path;
import org.springframework.boot.context.properties.ConfigurationProperties;
import org.springframework.validation.annotation.Validated;

@Validated
@ConfigurationProperties("cliff")
public record CliffProperties(
        @NotNull Path dataDir,
        boolean registrationOpen,
        @Min(1) @Max(1000) int authAttemptsPerWindow,
        boolean transportEncryption) {
}
