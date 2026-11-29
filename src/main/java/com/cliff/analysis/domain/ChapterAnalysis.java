package com.cliff.analysis.domain;

import jakarta.validation.Valid;
import jakarta.validation.constraints.Max;
import jakarta.validation.constraints.Min;
import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.NotNull;
import jakarta.validation.constraints.Pattern;
import jakarta.validation.constraints.Size;
import java.util.List;

public record ChapterAnalysis(
        @NotBlank @Size(max = 300) String summary,
        @NotBlank @Pattern(regexp = "铺垫|推进|转折|高潮|收束|过渡") String function,
        @NotBlank @Size(max = 40) String viewpoint,
        @NotNull @Size(max = 20) List<@Valid Event> events,
        @NotNull @Size(max = 20) List<@Valid CharacterMention> characters,
        @Valid Conflict conflict,
        @NotNull @Valid Emotion emotion,
        @Valid Hook hook) {

    public record Event(
            @NotBlank @Size(max = 120) String content,
            @NotBlank @Pattern(regexp = "fact|inference|evaluation") String claimType,
            @Size(max = 50) String quote) { }

    public record CharacterMention(
            @NotBlank @Size(max = 30) String name,
            @Size(max = 80) String note,
            @Size(max = 50) String quote) { }

    public record Conflict(
            @NotBlank @Size(max = 120) String content,
            @NotBlank @Pattern(regexp = "fact|inference|evaluation") String claimType,
            @Size(max = 50) String quote) { }

    public record Emotion(
            @NotBlank @Size(max = 20) String from,
            @NotBlank @Size(max = 20) String to,
            @Size(max = 60) String trigger,
            @Size(max = 50) String quote) { }

    public record Hook(
            @NotBlank @Size(max = 100) String content,
            @Min(1) @Max(5) int strength,
            @Size(max = 50) String quote) { }
}