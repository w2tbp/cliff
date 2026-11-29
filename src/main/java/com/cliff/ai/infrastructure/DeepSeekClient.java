package com.cliff.ai.infrastructure;

import com.cliff.ai.domain.ModelEndpoint;
import com.cliff.ai.domain.ModelEndpointGuard;
import com.cliff.common.api.ApiException;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import java.io.IOException;
import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.charset.StandardCharsets;
import java.time.Duration;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Component;

@Component
public class DeepSeekClient {
    private final HttpClient client = HttpClient.newBuilder()
            .connectTimeout(Duration.ofSeconds(10))
            .followRedirects(HttpClient.Redirect.NEVER)
            .build();
    private final ObjectMapper mapper = new ObjectMapper();
    private final ModelEndpointGuard guard;

    public DeepSeekClient(ModelEndpointGuard guard) {
        this.guard = guard;
    }

    public Reply chat(ModelEndpoint endpoint, String apiKey, String system, String user,
                      int maxTokens, boolean jsonOutput) {
        URI base = guard.validate(endpoint.baseUrl());
        URI requestUri = URI.create(base.toString().replaceAll("/+$", "") + "/chat/completions");
        String body;
        try {
            var payload = new HashMap<String, Object>();
            payload.put("model", endpoint.model());
            payload.put("messages", List.of(Map.of("role", "system", "content", system),
                    Map.of("role", "user", "content", user)));
            payload.put("max_tokens", maxTokens);
            payload.put("temperature", 0.3);
            payload.put("stream", false);
            if (jsonOutput) payload.put("response_format", Map.of("type", "json_object"));
            body = mapper.writeValueAsString(payload);
        } catch (IOException exception) {
            throw new ApiException(HttpStatus.INTERNAL_SERVER_ERROR, "INTERNAL_ERROR", "请求构造失败");
        }
        HttpRequest request = HttpRequest.newBuilder(requestUri)
                .timeout(Duration.ofSeconds(120))
                .header("Content-Type", "application/json")
                .header("Authorization", "Bearer " + apiKey)
                .POST(HttpRequest.BodyPublishers.ofString(body, StandardCharsets.UTF_8))
                .build();
        long started = System.nanoTime();
        HttpResponse<String> response;
        try {
            response = client.send(request, HttpResponse.BodyHandlers.ofString(StandardCharsets.UTF_8));
        } catch (IOException exception) {
            throw new ApiException(HttpStatus.BAD_GATEWAY, "MODEL_UNAVAILABLE", "模型服务连接失败，请稍后重试");
        } catch (InterruptedException exception) {
            Thread.currentThread().interrupt();
            throw new ApiException(HttpStatus.BAD_GATEWAY, "MODEL_UNAVAILABLE", "模型调用已中断");
        }
        long elapsedMs = (System.nanoTime() - started) / 1_000_000;
        int status = response.statusCode();
        if (status == 401 || status == 403) {
            throw new ApiException(HttpStatus.BAD_GATEWAY, "MODEL_AUTH", "模型 Key 无效或无权限，请检查模型设置");
        }
        if (status == 429) {
            throw new ApiException(HttpStatus.BAD_GATEWAY, "MODEL_RATE_LIMIT", "模型服务限流，请稍后重试");
        }
        if (status == 402) {
            throw new ApiException(HttpStatus.BAD_GATEWAY, "MODEL_QUOTA", "模型账户余额不足，请充值后重试");
        }
        if (status != 200) {
            throw new ApiException(HttpStatus.BAD_GATEWAY, "MODEL_UNAVAILABLE",
                    "模型服务返回异常（HTTP " + status + "）");
        }
        JsonNode root;
        try {
            root = mapper.readTree(response.body());
        } catch (IOException exception) {
            throw new ApiException(HttpStatus.BAD_GATEWAY, "MODEL_PARSE", "模型响应不是有效 JSON");
        }
        JsonNode content = root.path("choices").path(0).path("message").path("content");
        if (!content.isTextual() || content.asText().isBlank()) {
            String finish = root.path("choices").path(0).path("finish_reason").asText("");
            throw new ApiException(HttpStatus.BAD_GATEWAY, "MODEL_PARSE",
                    finish.equals("length") ? "模型输出预算耗尽（推理过长），请重试" : "模型响应缺少内容");
        }
        int inputTokens = root.path("usage").path("prompt_tokens").asInt(0);
        int outputTokens = root.path("usage").path("completion_tokens").asInt(0);
        return new Reply(content.asText(), inputTokens, outputTokens, elapsedMs, response.body());
    }

    public record Reply(String content, int inputTokens, int outputTokens, long elapsedMs, String rawBody) {
    }
}
