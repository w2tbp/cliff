package com.cliff.manuscript;

import java.time.Instant;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import java.util.regex.Matcher;
import java.util.regex.Pattern;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

@Service
public class SplitService {
    public static final int MIN_CHAPTER_CHARACTERS = 100;
    public static final int MAX_CHAPTER_CHARACTERS = 30000;

    private static final String NUMERAL = "[0-9零一二三四五六七八九十百千万两〇０-９]+";
    private static final Pattern NUMBERED = Pattern.compile(
            "^第\\s*(" + NUMERAL + ")\\s*([章回节卷集部篇])(.*)$");
    private static final Pattern NAMED = Pattern.compile(
            "^(序章|序言|楔子|引子|前言|尾声|终章|后记|番外篇?|卷首语)(.*)$");
    private static final Pattern ENGLISH = Pattern.compile(
            "^(?i)(chapter\\s+[0-9]+)(.*)$");
    private static final int MAX_HEADING_LENGTH = 40;
    private static final int MAX_TITLE_LENGTH = 30;

    private final JdbcTemplate jdbc;
    private final ImportService imports;
    private final TextStore texts;

    public SplitService(JdbcTemplate jdbc, ImportService imports, TextStore texts) {
        this.jdbc = jdbc;
        this.imports = imports;
        this.texts = texts;
    }

    record Heading(int offset, int end, String title, Integer number, boolean named) { }

    @Transactional
    public int split(String bookId) {
        imports.source(bookId);
        String text = texts.readWorking(bookId);
        List<Heading> headings = findHeadings(text);
        List<Draft> drafts = new ArrayList<>();
        if (headings.isEmpty()) {
            drafts.add(new Draft("全文", 0, text.length(), "low"));
        } else {
            int first = headings.get(0).offset();
            if (!text.substring(0, first).isBlank()) {
                drafts.add(new Draft("开篇", 0, first, "low"));
            }
            String previousConfidence = confidenceFor(headings);
            for (int index = 0; index < headings.size(); index++) {
                Heading heading = headings.get(index);
                int end = index + 1 < headings.size() ? headings.get(index + 1).offset() : text.length();
                String confidence = heading.named() ? "medium"
                        : previousConfidence.equals("high") && isSequential(headings, index) ? "high" : "medium";
                drafts.add(new Draft(heading.title(), heading.offset(), end, confidence));
            }
        }
        jdbc.update("DELETE FROM chapters WHERE book_id = ?", bookId);
        String now = Instant.now().toString();
        int position = 0;
        for (Draft draft : drafts) {
            String content = text.substring(draft.start(), draft.end());
            int count = ImportService.countCharacters(content);
            String abnormal = count < MIN_CHAPTER_CHARACTERS ? "TOO_SHORT"
                    : count > MAX_CHAPTER_CHARACTERS ? "TOO_LONG" : "";
            jdbc.update("INSERT INTO chapters(id, book_id, position, title, start_offset, end_offset, "
                            + "char_count, confidence, abnormal, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
                    UUID.randomUUID().toString(), bookId, position++, draft.title(), draft.start(), draft.end(),
                    count, draft.confidence(), abnormal, now);
        }
        imports.markSplit(bookId);
        return drafts.size();
    }

    private String confidenceFor(List<Heading> headings) {
        long numbered = headings.stream().filter(heading -> heading.number() != null).count();
        return numbered >= 3 && numbered >= headings.size() / 2 ? "high" : "medium";
    }

    private boolean isSequential(List<Heading> headings, int index) {
        Heading current = headings.get(index);
        if (current.number() == null) return false;
        for (int previous = index - 1; previous >= 0; previous--) {
            Integer number = headings.get(previous).number();
            if (number != null) return current.number() == number + 1;
        }
        return current.number() == 1 || current.number() == 0;
    }

    List<Heading> findHeadings(String text) {
        List<Heading> headings = new ArrayList<>();
        int offset = 0;
        for (String line : text.split("\n", -1)) {
            String trimmed = line.strip();
            if (!trimmed.isEmpty() && trimmed.length() <= MAX_HEADING_LENGTH) {
                Heading heading = matchHeading(trimmed, offset, offset + line.length());
                if (heading != null) headings.add(heading);
            }
            offset += line.length() + 1;
        }
        return headings;
    }

    private Heading matchHeading(String line, int offset, int end) {
        Matcher numbered = NUMBERED.matcher(line);
        if (numbered.matches()) {
            String rawSuffix = numbered.group(3);
            boolean separated = rawSuffix.isEmpty() || rawSuffix.matches("^[：:、.\\-—\\s].*");
            String suffix = rawSuffix.strip().replaceFirst("^[：:、.\\-—\\s]+", "").strip();
            if (separated && suffix.length() <= MAX_TITLE_LENGTH) {
                String label = "第" + numbered.group(1) + numbered.group(2);
                String title = suffix.isEmpty() ? label : label + " " + suffix;
                Integer number = parseNumeral(numbered.group(1));
                return new Heading(offset, end, title.strip(), number, false);
            }
        }
        Matcher named = NAMED.matcher(line);
        if (named.matches()) {
            String rawSuffix = named.group(2);
            boolean separated = rawSuffix.isEmpty() || rawSuffix.matches("^[：:、.\\-—\\s].*");
            String suffix = rawSuffix.strip().replaceFirst("^[：:、.\\-—\\s]+", "").strip();
            if (separated && suffix.length() <= MAX_TITLE_LENGTH) {
                String title = suffix.isEmpty() ? named.group(1) : named.group(1) + " " + suffix;
                return new Heading(offset, end, title, null, true);
            }
        }
        Matcher english = ENGLISH.matcher(line);
        if (english.matches()) {
            String suffix = english.group(2).strip();
            if (suffix.length() <= MAX_TITLE_LENGTH) {
                String title = (english.group(1) + " " + suffix).strip();
                return new Heading(offset, end, title, parseNumeral(english.group(1).replaceAll("[^0-9]", "")), false);
            }
        }
        return null;
    }

    static Integer parseNumeral(String raw) {
        String value = raw.strip();
        StringBuilder ascii = new StringBuilder();
        for (char c : value.toCharArray()) {
            ascii.append(c >= '０' && c <= '９' ? (char) ('0' + c - '０') : c);
        }
        value = ascii.toString();
        if (value.matches("[0-9]+")) {
            try {
                return Integer.parseInt(value);
            } catch (NumberFormatException exception) {
                return null;
            }
        }
        Map<Character, Integer> digits = Map.ofEntries(
                Map.entry('零', 0), Map.entry('〇', 0), Map.entry('一', 1), Map.entry('二', 2),
                Map.entry('两', 2), Map.entry('三', 3), Map.entry('四', 4), Map.entry('五', 5),
                Map.entry('六', 6), Map.entry('七', 7), Map.entry('八', 8), Map.entry('九', 9));
        Map<Character, Integer> units = Map.of('十', 10, '百', 100, '千', 1000, '万', 10000);
        int total = 0;
        int current = 0;
        for (char c : value.toCharArray()) {
            Integer digit = digits.get(c);
            if (digit != null) {
                current = digit;
                continue;
            }
            Integer unit = units.get(c);
            if (unit == null) return null;
            if (unit == 10000) {
                total = (total + Math.max(current, 1)) * unit;
                current = 0;
            } else {
                total += Math.max(current, 1) * unit;
                current = 0;
            }
        }
        return total + current;
    }

    record Draft(String title, int start, int end, String confidence) { }
}