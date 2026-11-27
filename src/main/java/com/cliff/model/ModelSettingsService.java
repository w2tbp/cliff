package com.cliff.model;

import com.cliff.web.ApiException;
import jakarta.validation.constraints.DecimalMax;
import jakarta.validation.constraints.DecimalMin;
import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.Size;
import java.time.Instant;
import java.util.List;
import org.springframework.http.HttpStatus;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

@Service
public class ModelSettingsService {
    public static final String DEFAULT_BASE_URL = "https://api.deepseek.com";
    public static final String DEFAULT_MODEL = "deepseek-chat";
    public static final double DEFAULT_INPUT_PRICE = 2.0;
    public static final double DEFAULT_OUTPUT_PRICE = 8.0;

    private final JdbcTemplate jdbc;
    private final KeyVault vault;
    private final ModelEndpointGuard guard;

    public ModelSettingsService(JdbcTemplate jdbc, KeyVault vault, ModelEndpointGuard guard) {
        this.jdbc = jdbc;
        this.vault = vault;
        this.guard = guard;
    }

    public SettingsView view(String userId) {
        Stored stored = find(userId);
        if (stored == null) {
            return new SettingsView(DEFAULT_BASE_URL, DEFAULT_MODEL, DEFAULT_INPUT_PRICE, DEFAULT_OUTPUT_PRICE,
                    false, null);
        }
        return new SettingsView(stored.baseUrl(), stored.model(), stored.inputPrice(), stored.outputPrice(),
                stored.cipher() != null, stored.updatedAt());
    }

    @Transactional
    public SettingsView save(String userId, SaveInput input) {
        String baseUrl = guard.validate(input.baseUrl()).toString();
        Stored existing = find(userId);
        KeyVault.Encrypted encrypted = null;
        if (input.apiKey() != null && !input.apiKey().isBlank()) {
            encrypted = vault.encrypt(input.apiKey().strip());
        }
        byte[] cipher = encrypted != null ? encrypted.ciphertext() : existing == null ? null : existing.cipher();
        byte[] nonce = encrypted != null ? encrypted.nonce() : existing == null ? null : existing.nonce();
        String now = Instant.now().toString();
        jdbc.update("INSERT INTO model_settings(user_id, base_url, model, input_price, output_price, "
                        + "key_cipher, key_nonce, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?) "
                        + "ON CONFLICT(user_id) DO UPDATE SET base_url = excluded.base_url, model = excluded.model, "
                        + "input_price = excluded.input_price, output_price = excluded.output_price, "
                        + "key_cipher = excluded.key_cipher, key_nonce = excluded.key_nonce, "
                        + "updated_at = excluded.updated_at",
                userId, baseUrl, input.model().strip(), input.inputPrice(), input.outputPrice(), cipher, nonce, now);
        return view(userId);
    }

    @Transactional
    public SettingsView clearKey(String userId) {
        jdbc.update("UPDATE model_settings SET key_cipher = NULL, key_nonce = NULL, updated_at = ? WHERE user_id = ?",
                Instant.now().toString(), userId);
        return view(userId);
    }

    public Stored require(String userId) {
        Stored stored = find(userId);
        if (stored == null) {
            stored = new Stored(userId, DEFAULT_BASE_URL, DEFAULT_MODEL, DEFAULT_INPUT_PRICE, DEFAULT_OUTPUT_PRICE,
                    null, null, null);
        }
        if (stored.cipher() == null) {
            throw new ApiException(HttpStatus.BAD_REQUEST, "NO_MODEL_KEY", "请先在模型设置中填写 API Key");
        }
        return stored;
    }

    public String apiKey(Stored stored) {
        return vault.decrypt(stored.cipher(), stored.nonce());
    }

    private Stored find(String userId) {
        List<Stored> rows = jdbc.query("SELECT * FROM model_settings WHERE user_id = ?",
                (row, index) -> new Stored(row.getString("user_id"), row.getString("base_url"),
                        row.getString("model"), row.getDouble("input_price"), row.getDouble("output_price"),
                        row.getBytes("key_cipher"), row.getBytes("key_nonce"), row.getString("updated_at")),
                userId);
        return rows.isEmpty() ? null : rows.get(0);
    }

    public record SettingsView(String baseUrl, String model, double inputPrice, double outputPrice,
                               boolean hasKey, String updatedAt) { }

    public record Stored(String userId, String baseUrl, String model, double inputPrice, double outputPrice,
                         byte[] cipher, byte[] nonce, String updatedAt) { }

    public record SaveInput(
            @NotBlank @Size(max = 300) String baseUrl,
            @NotBlank @Size(max = 64) String model,
            @DecimalMin("0.0") @DecimalMax("10000.0") double inputPrice,
            @DecimalMin("0.0") @DecimalMax("10000.0") double outputPrice,
            @Size(max = 200) String apiKey) { }
}