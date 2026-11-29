package com.cliff.analysis.domain;

import com.cliff.common.api.ApiException;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.fasterxml.jackson.databind.node.ObjectNode;
import jakarta.validation.ConstraintViolation;
import jakarta.validation.Validator;
import java.util.Set;
import java.util.stream.Collectors;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Component;

@Component
public class AnalysisResultCodec {
    private final ObjectMapper mapper;
    private final Validator validator;

    public AnalysisResultCodec(ObjectMapper mapper, Validator validator) {
        this.mapper = mapper;
        this.validator = validator;
    }

    public String validate(String raw) {
        JsonNode node;
        try {
            node = mapper.readTree(raw);
        } catch (Exception exception) {
            return "输出不是有效 JSON";
        }
        ChapterAnalysis analysis;
        try {
            analysis = mapper.treeToValue(node, ChapterAnalysis.class);
        } catch (Exception exception) {
            return "JSON 结构与要求不符：" + exception.getMessage();
        }
        Set<ConstraintViolation<ChapterAnalysis>> violations = validator.validate(analysis);
        if (!violations.isEmpty()) {
            return violations.stream().limit(10)
                    .map(violation -> violation.getPropertyPath() + " " + violation.getMessage())
                    .collect(Collectors.joining("；"));
        }
        return null;
    }

    public String enrich(String raw, String chapterText) {
        try {
            ObjectNode root = (ObjectNode) mapper.readTree(raw);
            enrichNode(root, chapterText);
            return mapper.writeValueAsString(root);
        } catch (Exception exception) {
            throw new ApiException(HttpStatus.BAD_GATEWAY, "MODEL_PARSE", "分析结果处理失败");
        }
    }

    public JsonNode stripDerived(JsonNode node) {
        if (node.isObject()) {
            ObjectNode object = (ObjectNode) node;
            object.remove("evidence");
            object.remove("unsupported");
            object.forEach(this::stripDerived);
        } else if (node.isArray()) {
            node.forEach(this::stripDerived);
        }
        return node;
    }

    public JsonNode readTree(String raw) {
        try {
            return mapper.readTree(raw);
        } catch (Exception exception) {
            throw new ApiException(HttpStatus.INTERNAL_SERVER_ERROR, "INTERNAL_ERROR", "分析结果读取失败");
        }
    }

    public String write(JsonNode node) {
        try {
            return mapper.writeValueAsString(node);
        } catch (Exception exception) {
            throw new ApiException(HttpStatus.BAD_REQUEST, "INVALID_ANALYSIS", "校正内容不是有效 JSON");
        }
    }

    private void enrichNode(JsonNode node, String chapterText) {
        if (node.isObject()) {
            ObjectNode object = (ObjectNode) node;
            if (object.has("quote")) {
                JsonNode quote = object.get("quote");
                int start = quote.isTextual() && !quote.asText().isEmpty()
                        ? chapterText.indexOf(quote.asText()) : -1;
                if (start >= 0) {
                    object.putObject("evidence").put("start", start).put("end", start + quote.asText().length());
                    object.remove("unsupported");
                } else {
                    object.put("unsupported", true);
                    object.remove("evidence");
                }
            }
            object.forEach(child -> enrichNode(child, chapterText));
        } else if (node.isArray()) {
            node.forEach(child -> enrichNode(child, chapterText));
        }
    }
}
