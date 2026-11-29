package com.cliff.manuscript.domain;

import java.util.ArrayList;
import java.util.List;
import java.util.regex.Pattern;

public final class CleaningRules {
    public record CleaningRule(String id, String description, Pattern pattern, int maxLineLength) {
    }

    public record Match(int line, int offset, String text, String ruleId) {
    }

    private static final List<CleaningRule> RULES = List.of(
            new CleaningRule("url", "网址行",
                    Pattern.compile("(?i).*(https?://|www\\.)\\S+.*"), 120),
            new CleaningRule("ad", "广告与推广行",
                    Pattern.compile(".*(笔趣阁|天才一秒|一秒记住|请记住本|本站域名|手机用户请浏览|最快更新|无弹窗|"
                            + "最新章节|加入书签|投推荐票|求月票|求订阅|求收藏|求推荐|起点中文|晋江文学|纵横中文).*"), 80),
            new CleaningRule("watermark", "翻页水印行",
                    Pattern.compile(".*(本章未完|点击下一页|继续阅读|下一页继续|加入书签方便阅读).*"), 60));

    private CleaningRules() {
    }

    public static List<CleaningRule> rules() {
        return RULES;
    }

    public static List<Match> findMatches(String text) {
        List<Match> matches = new ArrayList<>();
        int offset = 0;
        int line = 0;
        for (String content : text.split("\n", -1)) {
            line++;
            String trimmed = content.strip();
            if (!trimmed.isEmpty() && trimmed.length() <= 120) {
                for (CleaningRule rule : RULES) {
                    if (trimmed.length() <= rule.maxLineLength() && rule.pattern().matcher(trimmed).matches()) {
                        matches.add(new Match(line, offset, trimmed, rule.id()));
                        break;
                    }
                }
            }
            offset += content.length() + 1;
        }
        return matches;
    }
}
