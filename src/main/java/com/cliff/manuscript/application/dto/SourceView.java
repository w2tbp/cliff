package com.cliff.manuscript.application.dto;

public record SourceView(String id, String bookId, String filename, String encoding, long byteSize,
                         int charCount, boolean cleaned, boolean split, String createdAt, String preview) {
    public SourceView withPreview(String text) {
        return new SourceView(id, bookId, filename, encoding, byteSize, charCount, cleaned, split, createdAt, text);
    }
}
