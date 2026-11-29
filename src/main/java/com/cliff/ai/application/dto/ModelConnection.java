package com.cliff.ai.application.dto;

import com.cliff.ai.domain.ModelEndpoint;

public record ModelConnection(ModelEndpoint endpoint, String apiKey) {
}
