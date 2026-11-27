package com.cliff.model;

import com.cliff.auth.AccountService;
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
@RequestMapping("/api/model")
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
    ModelSettingsService.SettingsView view(Principal principal) {
        return settings.view(accounts.byUsername(principal.getName()).id());
    }

    @PutMapping("/settings")
    ModelSettingsService.SettingsView save(Principal principal,
                                           @Valid @RequestBody ModelSettingsService.SaveInput input) {
        return settings.save(accounts.byUsername(principal.getName()).id(), input);
    }

    @DeleteMapping("/key")
    ModelSettingsService.SettingsView clearKey(Principal principal) {
        return settings.clearKey(accounts.byUsername(principal.getName()).id());
    }

    @PostMapping("/test")
    Map<String, Object> test(Principal principal) {
        String userId = accounts.byUsername(principal.getName()).id();
        ModelSettingsService.Stored stored = settings.require(userId);
        DeepSeekClient.Reply reply = client.chat(stored, settings.apiKey(stored),
                "你是连接测试助手。", "请回复：ok", 8, false);
        return Map.of("ok", true, "elapsedMs", reply.elapsedMs(), "model", stored.model());
    }
}