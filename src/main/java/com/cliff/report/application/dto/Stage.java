package com.cliff.report.application.dto;

import java.util.List;

public record Stage(int index, int fromPosition, int toPosition, List<String> chapterIds, String summary) {
}
