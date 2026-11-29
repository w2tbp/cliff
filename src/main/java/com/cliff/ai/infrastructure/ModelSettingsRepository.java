package com.cliff.ai.infrastructure;

import java.util.Optional;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.stereotype.Repository;

@Repository
public class ModelSettingsRepository {
    private final JdbcTemplate jdbc;

    public ModelSettingsRepository(JdbcTemplate jdbc) {
        this.jdbc = jdbc;
    }

    public Optional<SettingsRow> findByUser(String userId) {
        return jdbc.query("SELECT * FROM model_settings WHERE user_id = ?",
                        (row, index) -> new SettingsRow(row.getString("user_id"), row.getString("base_url"),
                                row.getString("model"), row.getDouble("input_price"), row.getDouble("output_price"),
                                row.getBytes("key_cipher"), row.getBytes("key_nonce"), row.getString("updated_at")),
                        userId)
                .stream().findFirst();
    }

    public void upsert(SettingsRow row) {
        jdbc.update("INSERT INTO model_settings(user_id, base_url, model, input_price, output_price, "
                        + "key_cipher, key_nonce, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?) "
                        + "ON CONFLICT(user_id) DO UPDATE SET base_url = excluded.base_url, model = excluded.model, "
                        + "input_price = excluded.input_price, output_price = excluded.output_price, "
                        + "key_cipher = excluded.key_cipher, key_nonce = excluded.key_nonce, "
                        + "updated_at = excluded.updated_at",
                row.userId(), row.baseUrl(), row.model(), row.inputPrice(), row.outputPrice(),
                row.cipher(), row.nonce(), row.updatedAt());
    }

    public void clearKey(String userId, String updatedAt) {
        jdbc.update("UPDATE model_settings SET key_cipher = NULL, key_nonce = NULL, updated_at = ? WHERE user_id = ?",
                updatedAt, userId);
    }

    public record SettingsRow(String userId, String baseUrl, String model, double inputPrice, double outputPrice,
                              byte[] cipher, byte[] nonce, String updatedAt) {
    }
}
