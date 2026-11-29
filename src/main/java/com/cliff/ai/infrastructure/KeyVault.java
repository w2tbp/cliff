package com.cliff.ai.infrastructure;

import com.cliff.infrastructure.storage.PrivateStorage;
import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.nio.file.attribute.PosixFileAttributeView;
import java.nio.file.attribute.PosixFilePermissions;
import java.security.GeneralSecurityException;
import java.security.SecureRandom;
import javax.crypto.Cipher;
import javax.crypto.spec.GCMParameterSpec;
import javax.crypto.spec.SecretKeySpec;
import org.springframework.stereotype.Component;

@Component
public class KeyVault {
    private static final int NONCE_BYTES = 12;
    private static final int TAG_BITS = 128;

    private final SecretKeySpec masterKey;
    private final SecureRandom random = new SecureRandom();

    public KeyVault(PrivateStorage storage) throws IOException {
        Path path = storage.modelKeyPath();
        if (!Files.exists(path)) {
            byte[] key = new byte[32];
            random.nextBytes(key);
            Files.createDirectories(path.getParent());
            Files.write(path, key);
            if (Files.getFileAttributeView(path, PosixFileAttributeView.class) != null) {
                Files.setPosixFilePermissions(path, PosixFilePermissions.fromString("rw-------"));
            }
        }
        byte[] material = Files.readAllBytes(path);
        if (material.length != 32) {
            throw new IllegalStateException("模型主密钥文件损坏，请从备份恢复");
        }
        masterKey = new SecretKeySpec(material, "AES");
    }

    public Encrypted encrypt(String plaintext) {
        try {
            byte[] nonce = new byte[NONCE_BYTES];
            random.nextBytes(nonce);
            Cipher cipher = Cipher.getInstance("AES/GCM/NoPadding");
            cipher.init(Cipher.ENCRYPT_MODE, masterKey, new GCMParameterSpec(TAG_BITS, nonce));
            byte[] ciphertext = cipher.doFinal(plaintext.getBytes(StandardCharsets.UTF_8));
            return new Encrypted(ciphertext, nonce);
        } catch (GeneralSecurityException exception) {
            throw new IllegalStateException("加密失败", exception);
        }
    }

    public String decrypt(byte[] ciphertext, byte[] nonce) {
        try {
            Cipher cipher = Cipher.getInstance("AES/GCM/NoPadding");
            cipher.init(Cipher.DECRYPT_MODE, masterKey, new GCMParameterSpec(TAG_BITS, nonce));
            return new String(cipher.doFinal(ciphertext), StandardCharsets.UTF_8);
        } catch (GeneralSecurityException exception) {
            throw new IllegalStateException("解密失败，请重新填写模型 Key", exception);
        }
    }

    public record Encrypted(byte[] ciphertext, byte[] nonce) {
    }
}
