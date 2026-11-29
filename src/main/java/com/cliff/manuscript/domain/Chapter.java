package com.cliff.manuscript.domain;

public record Chapter(String id, String title, int position, int startOffset, int endOffset,
                      int charCount, String confidence, String abnormal, String updatedAt) {
}
