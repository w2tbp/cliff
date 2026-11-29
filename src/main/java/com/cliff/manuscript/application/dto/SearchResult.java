package com.cliff.manuscript.application.dto;

import java.util.List;

public record SearchResult(String query, int total, List<SearchHit> hits) {
}
