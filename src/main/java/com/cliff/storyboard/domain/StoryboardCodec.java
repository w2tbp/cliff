package com.cliff.storyboard.domain;

import com.cliff.common.api.ApiException;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import jakarta.validation.ConstraintViolation;
import jakarta.validation.Valid;
import jakarta.validation.Validator;
import jakarta.validation.constraints.Min;
import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.NotNull;
import jakarta.validation.constraints.Size;
import java.util.ArrayList;
import java.util.HashSet;
import java.util.List;
import java.util.Set;
import java.util.stream.Collectors;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Component;

@Component
public class StoryboardCodec {
    public static final int MAX_LANES = 8;
    public static final int MAX_LANE_NAME = 12;

    private final ObjectMapper mapper;
    private final Validator validator;

    public StoryboardCodec(ObjectMapper mapper, Validator validator) {
        this.mapper = mapper;
        this.validator = validator;
    }

    public String validateScenes(String raw, int fromChapter, int toChapter) {
        ScenePlan plan;
        try {
            plan = mapper.treeToValue(mapper.readTree(raw), ScenePlan.class);
        } catch (Exception exception) {
            return "JSON 结构与要求不符：" + exception.getMessage();
        }
        Set<ConstraintViolation<ScenePlan>> violations = validator.validate(plan);
        if (!violations.isEmpty()) {
            return violations.stream().limit(10)
                    .map(violation -> violation.getPropertyPath() + " " + violation.getMessage())
                    .collect(Collectors.joining("；"));
        }
        List<SceneDraft> scenes = plan.scenes();
        if (scenes.get(0).fromChapter() != fromChapter) {
            return "第一个场景必须从第 " + fromChapter + " 章开始";
        }
        for (int index = 0; index < scenes.size(); index++) {
            SceneDraft scene = scenes.get(index);
            if (scene.fromChapter() < fromChapter || scene.toChapter() > toChapter) {
                return "场景章节范围超出本次范围（第 " + fromChapter + "–" + toChapter + " 章）";
            }
            if (scene.fromChapter() > scene.toChapter()) {
                return "场景 fromChapter 不能大于 toChapter";
            }
            if (index > 0) {
                SceneDraft previous = scenes.get(index - 1);
                if (scene.fromChapter() < previous.fromChapter()) {
                    return "场景顺序必须与故事顺序一致";
                }
                if (scene.fromChapter() > previous.toChapter() + 1) {
                    return "相邻场景之间不能留空章";
                }
            }
        }
        if (scenes.get(scenes.size() - 1).toChapter() != toChapter) {
            return "最后一个场景必须覆盖到第 " + toChapter + " 章";
        }
        return null;
    }

    public List<SceneDraft> parseScenes(String raw) {
        try {
            return mapper.treeToValue(mapper.readTree(raw), ScenePlan.class).scenes();
        } catch (Exception exception) {
            throw new ApiException(HttpStatus.BAD_GATEWAY, "MODEL_PARSE", "场景结果解析失败");
        }
    }

    public String validateThreads(String raw, int sceneCount) {
        JsonNode threads;
        try {
            threads = mapper.readTree(raw).path("threads");
        } catch (Exception exception) {
            return "输出不是有效 JSON";
        }
        if (!threads.isArray()) return "缺少 threads 数组";
        if (threads.size() != sceneCount) return "threads 数量必须为 " + sceneCount;
        Set<String> names = new HashSet<>();
        for (JsonNode thread : threads) {
            if (!thread.isTextual() || thread.asText().isBlank()) return "每个场景都必须有剧情线名称";
            String name = thread.asText().strip();
            if (name.length() > MAX_LANE_NAME) return "剧情线名称最多 " + MAX_LANE_NAME + " 个字";
            names.add(name);
        }
        if (names.size() > MAX_LANES) return "全书剧情线最多 " + MAX_LANES + " 条，请合并相近的线";
        return null;
    }

    public List<String> parseThreads(String raw) {
        try {
            List<String> threads = new ArrayList<>();
            mapper.readTree(raw).path("threads").forEach(node -> threads.add(node.asText().strip()));
            return threads;
        } catch (Exception exception) {
            throw new ApiException(HttpStatus.BAD_GATEWAY, "MODEL_PARSE", "线索结果解析失败");
        }
    }

    public record ScenePlan(@NotNull @Size(min = 1, max = 60) List<@Valid SceneDraft> scenes) {
    }

    public record SceneDraft(
            @NotBlank @Size(max = 40) String title,
            @NotBlank @Size(max = 160) String summary,
            @NotNull @Min(1) Integer fromChapter,
            @NotNull @Min(1) Integer toChapter,
            @NotBlank @Size(max = 120) String conflict,
            @NotNull @Valid EmotionDraft emotion,
            boolean continuesPrevious) {
    }
}
