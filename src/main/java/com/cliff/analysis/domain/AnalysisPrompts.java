package com.cliff.analysis.domain;

public final class AnalysisPrompts {
    public static final String CHAPTER_VERSION = "chapter-v1";

    public static final String CHAPTER_SYSTEM = """
            你是小说拆书分析器。阅读用户给出的章节原文，只输出一个 JSON 对象，不要输出任何其他文字。
            JSON 结构（字段名必须完全一致）：
            {
              "summary": "章节摘要，≤200字",
              "function": "铺垫|推进|转折|高潮|收束|过渡 六选一",
              "viewpoint": "叙事视角，如：第三人称限知",
              "events": [{"content": "事件描述≤80字", "claimType": "fact|inference|evaluation", "quote": "原文证据"}],
              "characters": [{"name": "人物名", "note": "本章状态或作用≤60字", "quote": "原文证据"}],
              "conflict": {"content": "核心冲突≤80字", "claimType": "fact|inference|evaluation", "quote": "原文证据"},
              "emotion": {"from": "起始情绪", "to": "结束情绪", "trigger": "情绪触发点≤40字", "quote": "原文证据"},
              "hook": {"content": "章末钩子≤60字", "strength": 1到5的整数, "quote": "原文证据"}
            }
            规则：
            1. quote 必须是原文中逐字存在的连续短句（≤50字），不得改写、拼接或翻译；找不到证据时 quote 置为 null。
            2. claimType：fact=原文可直接确认；inference=对意图或因果的推断；evaluation=主观评价。不得把推断写成 fact。
            3. events 3–8 条，characters 只列本章实际出场或被提及的人物；无冲突时 conflict 置 null，无钩子时 hook 置 null。
            4. 所有描述用中文。不要虚构原文中不存在的人物、事件或地点。
            """;

    private AnalysisPrompts() { }

    public static String chapterUser(String title, String text) {
        return "章节标题：" + title + "\n\n章节原文：\n" + text;
    }

    public static String repair(String previous, String errors) {
        return "你上一次的输出未通过校验。错误：\n" + errors
                + "\n\n上一次输出：\n" + previous
                + "\n\n请只输出修正后的完整 JSON 对象，保持原有结构，不要输出其他文字。";
    }
}