package com.cliff.manuscript;

import com.cliff.web.ApiException;
import java.util.ArrayList;
import java.util.List;
import java.util.TreeSet;
import java.util.regex.Pattern;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

@Service
public class CleaningService {
    public record CleaningRule(String id, String description, Pattern pattern, int maxLineLength) { }

    public record Match(int line, int offset, String text, String ruleId) { }

    private static final List<CleaningRule> RULES = List.of(
            new CleaningRule("url", "网址行",
                    Pattern.compile("(?i).*(https?://|www\\.)\\S+.*"), 120),
            new CleaningRule("ad", "广告与推广行",
                    Pattern.compile(".*(笔趣阁|天才一秒|一秒记住|请记住本|本站域名|手机用户请浏览|最快更新|无弹窗|"
                            + "最新章节|加入书签|投推荐票|求月票|求订阅|求收藏|求推荐|起点中文|晋江文学|纵横中文).*"), 80),
            new CleaningRule("watermark", "翻页水印行",
                    Pattern.compile(".*(本章未完|点击下一页|继续阅读|下一页继续|加入书签方便阅读).*"), 60));

    private final ImportService imports;
    private final TextStore texts;

    public CleaningService(ImportService imports, TextStore texts) {
        this.imports = imports;
        this.texts = texts;
    }

    public List<CleaningRule> rules() {
        return RULES;
    }

    public List<Match> preview(String bookId) {
        imports.source(bookId);
        String text = texts.readWorking(bookId);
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

    @Transactional
    public int apply(String bookId, List<Integer> lineNumbers) {
        imports.source(bookId);
        List<Match> matches = preview(bookId);
        TreeSet<Integer> selected = new TreeSet<>();
        if (lineNumbers == null || lineNumbers.isEmpty()) {
            matches.forEach(match -> selected.add(match.line()));
        } else {
            var valid = new TreeSet<Integer>();
            matches.forEach(match -> valid.add(match.line()));
            for (Integer number : lineNumbers) {
                if (number == null || !valid.contains(number)) {
                    throw new ApiException(HttpStatus.BAD_REQUEST, "INVALID_LINE", "只能删除清洗预览中命中的行");
                }
                selected.add(number);
            }
        }
        if (selected.isEmpty()) return 0;
        String text = texts.readWorking(bookId);
        String[] lines = text.split("\n", -1);
        StringBuilder cleaned = new StringBuilder(text.length());
        boolean first = true;
        for (int index = 0; index < lines.length; index++) {
            if (selected.contains(index + 1)) continue;
            if (!first) cleaned.append('\n');
            cleaned.append(lines[index]);
            first = false;
        }
        texts.writeWorking(bookId, cleaned.toString());
        imports.markCleaned(bookId);
        return selected.size();
    }
}