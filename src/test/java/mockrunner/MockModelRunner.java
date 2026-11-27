package mockrunner;

import com.cliff.CliffApplication;
import com.cliff.model.ModelEndpointGuard;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.fasterxml.jackson.databind.node.ArrayNode;
import com.fasterxml.jackson.databind.node.ObjectNode;
import com.sun.net.httpserver.HttpServer;
import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.nio.charset.StandardCharsets;
import java.util.List;
import java.util.concurrent.Executors;
import org.springframework.boot.SpringApplication;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.context.annotation.Primary;

public final class MockModelRunner {
    private static final ObjectMapper MAPPER = new ObjectMapper();

    public static void main(String[] args) throws Exception {
        HttpServer mock = HttpServer.create(new InetSocketAddress("127.0.0.1", 9099), 0);
        mock.setExecutor(Executors.newCachedThreadPool());
        mock.createContext("/chat/completions", exchange -> {
            String body = new String(exchange.getRequestBody().readAllBytes(), StandardCharsets.UTF_8);
            var request = MAPPER.readTree(body);
            String system = request.path("messages").path(0).path("content").asText();
            String user = request.path("messages").path(1).path("content").asText();
            String content;
            try {
                content = system.contains("切章器") ? splitReply(user) : analysisReply(user);
            } catch (Exception exception) {
                exchange.sendResponseHeaders(500, 0);
                exchange.close();
                return;
            }
            var root = MAPPER.createObjectNode();
            root.putArray("choices").addObject().putObject("message").put("content", content);
            root.putObject("usage").put("prompt_tokens", 1000).put("completion_tokens", 800);
            byte[] bytes = MAPPER.writeValueAsBytes(root);
            exchange.getResponseHeaders().set("Content-Type", "application/json");
            exchange.sendResponseHeaders(200, bytes.length);
            exchange.getResponseBody().write(bytes);
            exchange.close();
        });
        mock.start();
        System.out.println("Mock model listening on " + mock.getAddress());
        new SpringApplication(CliffApplication.class, MockGuardConfig.class).run(args);
    }

    private static String splitReply(String user) throws Exception {
        var root = MAPPER.createObjectNode();
        ArrayNode chapters = root.putArray("chapters");
        for (String marker : List.of("壹 起风", "贰 落雨")) {
            if (user.contains(marker)) chapters.addObject().put("title", marker).put("quote", marker);
        }
        return MAPPER.writeValueAsString(root);
    }

    private static String analysisReply(String user) throws Exception {
        int index = user.indexOf("章节原文：\n");
        String text = index >= 0 ? user.substring(index + 6) : user;
        String quote = "";
        for (String line : text.split("\n")) {
            if (!line.isBlank()) {
                quote = line.strip();
                break;
            }
        }
        if (quote.length() > 40) quote = quote.substring(0, 40);
        ObjectNode root = MAPPER.createObjectNode();
        root.put("summary", "本章围绕主线推进，细节铺垫后文。");
        root.put("function", "推进");
        root.put("viewpoint", "第三人称");
        ArrayNode events = root.putArray("events");
        events.addObject().put("content", "情节推进").put("claimType", "fact").put("quote", quote);
        events.addObject().put("content", "氛围安宁").put("claimType", "inference").putNull("quote");
        ArrayNode characters = root.putArray("characters");
        characters.addObject().put("name", "出场人物").put("note", "本章出场").put("quote", quote);
        root.putNull("conflict");
        root.putObject("emotion").put("from", "平静").put("to", "期待").put("trigger", "事件").put("quote", quote);
        root.putObject("hook").put("content", "悬念留下").put("strength", 3).put("quote", quote);
        return MAPPER.writeValueAsString(root);
    }

    @Configuration
    public static class MockGuardConfig {
        @Bean
        @Primary
        ModelEndpointGuard mockGuard() {
            return new ModelEndpointGuard(host -> new InetAddress[] {
                    InetAddress.getByAddress(new byte[] {93, (byte) 184, (byte) 216, 34})}, true);
        }
    }
}