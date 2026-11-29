package com.cliff.manuscript.interfaces.dto;

import com.cliff.manuscript.application.dto.SplitBoundary;
import java.util.List;

public record ApplySplit(List<SplitBoundary> boundaries) {
}
