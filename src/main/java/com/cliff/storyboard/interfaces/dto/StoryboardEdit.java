package com.cliff.storyboard.interfaces.dto;

import com.cliff.storyboard.application.dto.LaneEdit;
import com.cliff.storyboard.application.dto.SceneLaneEdit;
import com.cliff.storyboard.domain.StoryboardCodec;
import jakarta.validation.Valid;
import jakarta.validation.constraints.NotNull;
import jakarta.validation.constraints.Size;
import java.util.List;

public record StoryboardEdit(
        @NotNull @Size(min = 1, max = StoryboardCodec.MAX_LANES) List<@Valid LaneEdit> lanes,
        @NotNull @Size(min = 1, max = 500) List<@Valid SceneLaneEdit> scenes) {
}
