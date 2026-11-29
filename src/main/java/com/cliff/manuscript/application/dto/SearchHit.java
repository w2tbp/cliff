package com.cliff.manuscript.application.dto;

public record SearchHit(String chapterId, String chapterTitle, int offset, String snippet,
                        int matchStart, int matchEnd) {
}
