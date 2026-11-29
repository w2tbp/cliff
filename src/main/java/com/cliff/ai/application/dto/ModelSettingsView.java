package com.cliff.ai.application.dto;

public record ModelSettingsView(String baseUrl, String model, double inputPrice, double outputPrice,
                                boolean hasKey, String updatedAt) {
}
