package com.cliff.report.application.dto;

import java.util.List;

public record CharacterBrief(String name, List<String> aliases, String identity, int appearances,
                             String firstChapter, boolean userConfirmed) {
}
