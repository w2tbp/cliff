package com.cliff.manuscript.infrastructure;

import com.cliff.common.api.ApiException;
import com.cliff.infrastructure.storage.PrivateStorage;
import java.io.IOException;
import java.io.UncheckedIOException;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.nio.file.StandardCopyOption;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Component;

@Component
public class TextStore {
    private final PrivateStorage storage;

    public TextStore(PrivateStorage storage) {
        this.storage = storage;
    }

    public void writeOriginal(String bookId, byte[] bytes) {
        write(bookDirectory(bookId).resolve("original.bin"), bytes);
    }

    public void writeWorking(String bookId, String text) {
        write(bookDirectory(bookId).resolve("working.txt"), text.getBytes(StandardCharsets.UTF_8));
    }

    public String readWorking(String bookId) {
        try {
            return Files.readString(bookDirectory(bookId).resolve("working.txt"), StandardCharsets.UTF_8);
        } catch (IOException exception) {
            throw new ApiException(HttpStatus.INTERNAL_SERVER_ERROR, "TEXT_UNREADABLE", "原文文件读取失败");
        }
    }

    private Path bookDirectory(String bookId) {
        Path directory = storage.originalsDirectory().resolve("texts").resolve(bookId);
        try {
            Files.createDirectories(directory);
        } catch (IOException exception) {
            throw new UncheckedIOException(exception);
        }
        return directory;
    }

    private void write(Path target, byte[] bytes) {
        try {
            Path temporary = Files.createTempFile(target.getParent(), "write-", ".tmp");
            Files.write(temporary, bytes);
            Files.move(temporary, target, StandardCopyOption.REPLACE_EXISTING, StandardCopyOption.ATOMIC_MOVE);
        } catch (IOException exception) {
            throw new ApiException(HttpStatus.INTERNAL_SERVER_ERROR, "TEXT_WRITE_FAILED", "原文文件写入失败");
        }
    }
}
