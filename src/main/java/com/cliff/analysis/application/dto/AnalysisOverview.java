package com.cliff.analysis.application.dto;

import java.util.List;

public record AnalysisOverview(AnalysisTaskView task, List<ChapterRow> chapters) {
}
