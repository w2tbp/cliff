package com.cliff.storyboard.application.dto;

public record SceneView(int index, String title, String summary, int fromChapter, int toChapter,
                        String firstChapterId, String lane, String conflict, Emotion emotion) {
}
