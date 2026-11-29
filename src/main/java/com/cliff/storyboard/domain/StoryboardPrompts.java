package com.cliff.storyboard.domain;

import java.util.List;

public final class StoryboardPrompts {
    public static final String SCENE_VERSION = "storyboard-scene-v1";
    public static final String THREAD_VERSION = "storyboard-thread-v2";
    public static final String PROMPT_VERSION = SCENE_VERSION + "+" + THREAD_VERSION;

    public static final String SCENE_SYSTEM = """
            你是小说结构分析器，负责把小说拆成“场景”（一幕）。场景是戏剧单元，不等于章节：一章可能包含多个场景，一个场景也可能跨越连续多章。
            输入是若干章的既有拆解结果（摘要、事件、冲突、情绪、钩子）。只输出一个 JSON 对象，不要输出任何其他文字。
            JSON 结构（字段名必须完全一致）：
            {
              "scenes": [
                {
                  "title": "场景标题≤20字",
                  "summary": "场景摘要≤100字",
                  "fromChapter": 起始章序号,
                  "toChapter": 结束章序号,
                  "conflict": "核心冲突≤80字",
                  "emotion": {"from": "起始情绪", "to": "结束情绪", "trigger": "情感触发点≤40字"},
                  "continuesPrevious": false
                }
              ]
            }
            规则：
            1. fromChapter/toChapter 使用输入中的“第N章”序号，必须落在本次范围内，且 fromChapter ≤ toChapter。
            2. 场景按故事顺序连续覆盖本次全部章节，相邻场景之间不得留空；同一章可以有多个场景；第一个场景必须从本次起始章开始，最后一个场景必须覆盖到本次结束章。
            3. 场景边界以戏剧单元为准：目标变化、冲突升级、地点或时间跳转、视角切换等。
            4. 如果本次第一个场景是上一段最后一个场景的延续，continuesPrevious 置为 true，否则为 false。
            5. 所有描述用中文；不虚构输入中不存在的事件、人物或地点。
            """;

    public static final String THREAD_SYSTEM = """
            你是小说结构分析器。下面是一部小说的场景清单，请为每个场景标注所属剧情线，并给全书剧情线命名。
            规则：
            1. 剧情线一般 2–6 条，必须覆盖全部场景；可以使用主线、暗线、次线，也可以按本书实际情节命名（如“查案线”“宫廷线”），每条名称不超过 8 个字。
            2. 名称要简洁、彼此区分明显，同一部书内保持稳定；不要把每条支线都单独拆成一条线。
            只输出一个 JSON 对象，不要输出任何其他文字：
            {"threads": ["剧情线名称", ...]}
            threads 数组长度必须与场景数量一致，按场景顺序排列，每个元素是该场景的剧情线名称。
            必须从全书视角判断，保持同一剧情线前后一致，不要逐场景随机切换。
            """;

    private StoryboardPrompts() { }

    public static String sceneUser(String bookTitle, int totalChapters, int fromChapter, int toChapter,
                                   String previousScene, List<String> chapterBlocks) {
        StringBuilder prompt = new StringBuilder();
        prompt.append("书名：《").append(bookTitle).append("》\n")
                .append("本次范围：第").append(fromChapter).append("–").append(toChapter)
                .append("章（全书共").append(totalChapters).append("章）\n");
        if (previousScene != null && !previousScene.isBlank()) {
            prompt.append("上一段最后一个场景：").append(previousScene).append('\n');
        }
        prompt.append("\n各章拆解：\n");
        for (String block : chapterBlocks) {
            prompt.append(block).append('\n');
        }
        return prompt.toString();
    }

    public static String threadUser(String bookTitle, int sceneCount, List<String> sceneBlocks) {
        StringBuilder prompt = new StringBuilder();
        prompt.append("书名：《").append(bookTitle).append("》\n")
                .append("共 ").append(sceneCount).append(" 个场景：\n");
        for (String block : sceneBlocks) {
            prompt.append(block).append('\n');
        }
        prompt.append("\n请按场景顺序输出 threads 数组，长度 ").append(sceneCount).append("。");
        return prompt.toString();
    }

    public static String repair(String previous, String errors) {
        return "你上一次的输出未通过校验。错误：\n" + errors
                + "\n\n上一次输出：\n" + previous
                + "\n\n请只输出修正后的完整 JSON 对象，保持原有结构，不要输出其他文字。";
    }
}
