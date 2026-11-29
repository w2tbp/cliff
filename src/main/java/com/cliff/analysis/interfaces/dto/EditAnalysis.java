package com.cliff.analysis.interfaces.dto;

import com.fasterxml.jackson.databind.JsonNode;
import jakarta.validation.constraints.NotNull;

public record EditAnalysis(@NotNull JsonNode result) {
}
