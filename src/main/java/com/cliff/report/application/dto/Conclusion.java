package com.cliff.report.application.dto;

import java.util.List;

public record Conclusion(String text, List<Ref> refs) {
}
