package com.cliff.knowledge.interfaces.dto;

import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.Size;
import java.util.List;

public record CharacterInput(@NotBlank @Size(max = 30) String name,
                             @Size(max = 20) List<@Size(max = 30) String> aliases,
                             @Size(max = 200) String identity) {
}
