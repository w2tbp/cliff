package com.cliff.storyboard.application.dto;

import java.util.List;

public record BoardView(String taskId, String generatedAt, String model, boolean stale, String editedAt,
                        List<LaneView> lanes, List<SceneView> scenes) {
}
