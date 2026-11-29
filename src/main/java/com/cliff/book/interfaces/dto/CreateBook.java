package com.cliff.book.interfaces.dto;

import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.NotNull;
import jakarta.validation.constraints.Size;

public record CreateBook(@NotBlank @Size(max = 120) String title,
                         @NotNull @Size(max = 80) String author) {
}
