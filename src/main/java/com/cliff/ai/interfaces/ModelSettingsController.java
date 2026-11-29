package com.cliff.ai.interfaces;

import com.cliff.ai.application.ModelSettingsService;
import com.cliff.ai.application.dto.ModelConnection;
import com.cliff.ai.application.dto.ModelSettingsView;
import com.cliff.ai.infrastructure.DeepSeekClient;
import com.cliff.ai.interfaces.dto.SaveModelSettings;
import com.cliff.auth.application.AccountService;
import jakarta.validation.Valid;
import java.security.Principal;
import java.util.Map;
import org.springframework.web.bind.annotation.DeleteMapping;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.PutMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

@RestController
@RequestMapping("/api/v1/ai")
public class ModelSettingsController {
    private final AccountService accounts;
    private final ModelSettingsService settings;
    private final DeepSeekClient client;

    public ModelSettingsController(AccountService accounts, ModelSettingsService settings, DeepSeekClient client) {
        this.accounts = accounts;
        this.settings = settings;
        this.client = client;
    }

    @GetMapping("/settings")
    ModelSettingsView view(Principal principal) {
        return settings.view(accounts.byUsername(principal.getName()).id());
    }

    @PutMapping("/settings")
    ModelSettingsView save(Principal principal, @Valid @RequestBody SaveModelSettings input) {
        return settings.save(accounts.byUsername(principal.getName()).id(), input.baseUrl(), input.model(),
                input.inputPrice(), input.outputPrice(), input.apiKey());
    }

    @DeleteMapping("/key")
    ModelSettingsView clearKey(Principal principal) {
        return settings.clearKey(accounts.byUsername(principal.getName()).id());
    }

    @PostMapping("/test")
    Map<String, Object> test(Principal principal) {
        ModelConnection connection = settings.require(accounts.byUsername(principal.getName()).id());
        DeepSeekClient.Reply reply = client.chat(connection.endpoint(), connection.apiKey(),
                "你是连接测试助手。", "请回复：ok", 8, false);
        return Map.of("ok", true, "elapsedMs", reply.elapsedMs(), "model", connection.endpoint().model());
    }
}
