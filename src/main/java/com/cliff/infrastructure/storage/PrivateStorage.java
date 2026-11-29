package com.cliff.infrastructure.storage;

import com.cliff.config.CliffProperties;
import java.io.IOException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.nio.file.attribute.PosixFileAttributeView;
import java.nio.file.attribute.PosixFilePermissions;
import org.springframework.stereotype.Component;

@Component
public class PrivateStorage {
    private final Path dataDirectory;
    private final Path originalsDirectory;

    public PrivateStorage(CliffProperties properties) throws IOException {
        dataDirectory = properties.dataDir().toAbsolutePath().normalize();
        createPrivateDirectory(dataDirectory);
        originalsDirectory = dataDirectory.resolve("private");
        createPrivateDirectory(originalsDirectory);
    }

    public Path databasePath() {
        return dataDirectory.resolve("cliff.db");
    }

    public Path originalsDirectory() {
        return originalsDirectory;
    }

    public Path modelKeyPath() {
        return originalsDirectory.resolve("model.key");
    }

    private void createPrivateDirectory(Path path) throws IOException {
        Files.createDirectories(path);
        if (Files.getFileAttributeView(path, PosixFileAttributeView.class) != null) {
            Files.setPosixFilePermissions(path, PosixFilePermissions.fromString("rwx------"));
        }
    }
}
