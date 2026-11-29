package com.cliff.ai.application;

import com.cliff.ai.application.dto.ModelConnection;
import com.cliff.ai.application.dto.ModelSettingsView;
import com.cliff.ai.domain.ModelEndpoint;
import com.cliff.ai.domain.ModelEndpointGuard;
import com.cliff.ai.infrastructure.KeyVault;
import com.cliff.ai.infrastructure.ModelSettingsRepository;
import com.cliff.ai.infrastructure.ModelSettingsRepository.SettingsRow;
import com.cliff.common.api.ApiException;
import java.time.Instant;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

@Service
public class ModelSettingsService {
    public static final String DEFAULT_BASE_URL = "https://api.deepseek.com";
    public static final String DEFAULT_MODEL = "deepseek-chat";
    public static final double DEFAULT_INPUT_PRICE = 2.0;
    public static final double DEFAULT_OUTPUT_PRICE = 8.0;

    private final ModelSettingsRepository settings;
    private final KeyVault vault;
    private final ModelEndpointGuard guard;

    public ModelSettingsService(ModelSettingsRepository settings, KeyVault vault, ModelEndpointGuard guard) {
        this.settings = settings;
        this.vault = vault;
        this.guard = guard;
    }

    public ModelSettingsView view(String userId) {
        return settings.findByUser(userId).map(ModelSettingsService::toView)
                .orElseGet(() -> new ModelSettingsView(DEFAULT_BASE_URL, DEFAULT_MODEL, DEFAULT_INPUT_PRICE,
                        DEFAULT_OUTPUT_PRICE, false, null));
    }

    @Transactional
    public ModelSettingsView save(String userId, String baseUrl, String model, double inputPrice, double outputPrice,
                                  String apiKey) {
        String normalizedBaseUrl = guard.validate(baseUrl).toString();
        var existing = settings.findByUser(userId).orElse(null);
        KeyVault.Encrypted encrypted = apiKey != null && !apiKey.isBlank() ? vault.encrypt(apiKey.strip()) : null;
        byte[] cipher = encrypted != null ? encrypted.ciphertext() : existing == null ? null : existing.cipher();
        byte[] nonce = encrypted != null ? encrypted.nonce() : existing == null ? null : existing.nonce();
        settings.upsert(new SettingsRow(userId, normalizedBaseUrl, model.strip(), inputPrice, outputPrice,
                cipher, nonce, Instant.now().toString()));
        return view(userId);
    }

    @Transactional
    public ModelSettingsView clearKey(String userId) {
        settings.clearKey(userId, Instant.now().toString());
        return view(userId);
    }

    public ModelConnection require(String userId) {
        SettingsRow stored = settings.findByUser(userId).orElse(null);
        ModelEndpoint endpoint = stored == null
                ? new ModelEndpoint(DEFAULT_BASE_URL, DEFAULT_MODEL, DEFAULT_INPUT_PRICE, DEFAULT_OUTPUT_PRICE)
                : new ModelEndpoint(stored.baseUrl(), stored.model(), stored.inputPrice(), stored.outputPrice());
        if (stored == null || stored.cipher() == null) {
            throw new ApiException(HttpStatus.BAD_REQUEST, "NO_MODEL_KEY", "请先在模型设置中填写 API Key");
        }
        return new ModelConnection(endpoint, vault.decrypt(stored.cipher(), stored.nonce()));
    }

    private static ModelSettingsView toView(SettingsRow stored) {
        return new ModelSettingsView(stored.baseUrl(), stored.model(), stored.inputPrice(), stored.outputPrice(),
                stored.cipher() != null, stored.updatedAt());
    }
}
