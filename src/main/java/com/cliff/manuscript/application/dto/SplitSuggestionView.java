package com.cliff.manuscript.application.dto;

import java.util.List;

public record SplitSuggestionView(List<SplitProposal> proposals, int inputTokens, int outputTokens, double cost) {
}
