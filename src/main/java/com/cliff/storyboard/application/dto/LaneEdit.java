package com.cliff.storyboard.application.dto;

import com.cliff.storyboard.domain.StoryboardCodec;
import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.Size;

public record LaneEdit(@NotBlank @Size(max = 40) String id,
                       @NotBlank @Size(max = StoryboardCodec.MAX_LANE_NAME) String name) {
}
