package com.cliff.knowledge.domain;

import java.util.List;

public record CharacterRecord(String id, String name, List<String> aliases, String identity, boolean userConfirmed,
                              String status, String createdAt, String updatedAt) {
}
