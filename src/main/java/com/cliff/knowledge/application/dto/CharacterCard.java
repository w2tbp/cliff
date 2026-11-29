package com.cliff.knowledge.application.dto;

import java.util.List;

public record CharacterCard(String id, String name, List<String> aliases, String identity, boolean userConfirmed,
                            Appearance firstAppearance, Appearance lastAppearance, List<Appearance> appearances,
                            boolean stale, String createdAt, String updatedAt) {
}
