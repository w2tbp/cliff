package com.cliff.config;

import com.cliff.common.api.ApiException;
import java.math.BigInteger;
import java.nio.charset.StandardCharsets;
import java.security.GeneralSecurityException;
import java.security.KeyFactory;
import java.security.KeyPair;
import java.security.KeyPairGenerator;
import java.security.PublicKey;
import java.security.interfaces.XECPublicKey;
import java.security.spec.NamedParameterSpec;
import java.security.spec.XECPublicKeySpec;
import java.util.Arrays;
import java.util.Base64;
import javax.crypto.Cipher;
import javax.crypto.KeyAgreement;
import javax.crypto.Mac;
import javax.crypto.spec.GCMParameterSpec;
import javax.crypto.spec.SecretKeySpec;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Component;

@Component
public class TransportCrypto {
    static final String ALGORITHM = "X25519-HKDF-SHA256-AES-256-GCM";
    static final int KEY_BYTES = 32;
    private static final int TAG_BITS = 128;
    private static final byte[] HKDF_SALT = new byte[KEY_BYTES];
    private static final byte[] HKDF_INFO = "cliff-transport-v2".getBytes(StandardCharsets.UTF_8);

    private final boolean enabled;
    private final KeyPair keyPair;
    private final String publicKeyBase64;

    public TransportCrypto(CliffProperties properties) {
        this.enabled = properties.transportEncryption();
        if (!enabled) {
            this.keyPair = null;
            this.publicKeyBase64 = null;
            return;
        }
        try {
            this.keyPair = KeyPairGenerator.getInstance("X25519").generateKeyPair();
            this.publicKeyBase64 = Base64.getEncoder()
                    .encodeToString(littleEndian(((XECPublicKey) keyPair.getPublic()).getU()));
        } catch (GeneralSecurityException cause) {
            throw new IllegalStateException("无法初始化传输加密", cause);
        }
    }

    public boolean enabled() {
        return enabled;
    }

    public CryptoParams params() {
        if (!enabled) return new CryptoParams(false, null, null);
        return new CryptoParams(true, ALGORITHM, publicKeyBase64);
    }

    public byte[] decrypt(String clientPublicBase64, String ivBase64, String cipherBase64, byte[] aad) {
        if (!enabled) throw invalid();
        try {
            PublicKey client = KeyFactory.getInstance("X25519").generatePublic(new XECPublicKeySpec(
                    NamedParameterSpec.X25519,
                    uFromLittleEndian(Base64.getDecoder().decode(clientPublicBase64))));
            KeyAgreement agreement = KeyAgreement.getInstance("X25519");
            agreement.init(keyPair.getPrivate());
            agreement.doPhase(client, true);
            byte[] shared = agreement.generateSecret();
            if (allZero(shared)) throw invalid();
            Cipher cipher = Cipher.getInstance("AES/GCM/NoPadding");
            cipher.init(Cipher.DECRYPT_MODE, new SecretKeySpec(hkdf(shared, HKDF_SALT, HKDF_INFO), "AES"),
                    new GCMParameterSpec(TAG_BITS, Base64.getDecoder().decode(ivBase64)));
            cipher.updateAAD(aad);
            return cipher.doFinal(Base64.getDecoder().decode(cipherBase64));
        } catch (GeneralSecurityException | IllegalArgumentException cause) {
            throw invalid();
        }
    }

    static byte[] hkdf(byte[] ikm, byte[] salt, byte[] info) throws GeneralSecurityException {
        Mac mac = Mac.getInstance("HmacSHA256");
        mac.init(new SecretKeySpec(salt, "HmacSHA256"));
        byte[] prk = mac.doFinal(ikm);
        mac.init(new SecretKeySpec(prk, "HmacSHA256"));
        mac.update(info);
        mac.update((byte) 1);
        return Arrays.copyOf(mac.doFinal(), KEY_BYTES);
    }

    private static byte[] littleEndian(BigInteger value) {
        byte[] bigEndian = value.toByteArray();
        int start = 0;
        while (start < bigEndian.length - 1 && bigEndian[start] == 0) start++;
        byte[] bytes = new byte[KEY_BYTES];
        for (int index = start; index < bigEndian.length; index++) {
            bytes[bigEndian.length - 1 - index] = bigEndian[index];
        }
        return bytes;
    }

    private static BigInteger uFromLittleEndian(byte[] raw) {
        if (raw.length != KEY_BYTES) throw new IllegalArgumentException("invalid public key");
        byte[] reversed = new byte[KEY_BYTES];
        for (int index = 0; index < KEY_BYTES; index++) reversed[index] = raw[KEY_BYTES - 1 - index];
        return new BigInteger(1, reversed);
    }

    private static boolean allZero(byte[] value) {
        for (byte item : value) {
            if (item != 0) return false;
        }
        return true;
    }

    private static ApiException invalid() {
        return new ApiException(HttpStatus.BAD_REQUEST, "CRYPTO_INVALID", "无法解密请求内容，请刷新页面后重试");
    }

    public record CryptoParams(boolean enabled, String algorithm, String publicKey) { }
}
