package com.cliff.storyboard.domain;

public record Scene(String title, String summary, int fromChapter, int toChapter, String conflict,
                    EmotionDraft emotion, String lane) {
}
