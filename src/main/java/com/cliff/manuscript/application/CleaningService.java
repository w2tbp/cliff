package com.cliff.manuscript.application;

import com.cliff.common.api.ApiException;
import com.cliff.manuscript.domain.CleaningRules;
import com.cliff.manuscript.domain.CleaningRules.CleaningRule;
import com.cliff.manuscript.domain.CleaningRules.Match;
import com.cliff.manuscript.infrastructure.TextStore;
import java.util.List;
import java.util.TreeSet;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

@Service
public class CleaningService {
    private final ImportService imports;
    private final TextStore texts;

    public CleaningService(ImportService imports, TextStore texts) {
        this.imports = imports;
        this.texts = texts;
    }

    public List<CleaningRule> rules() {
        return CleaningRules.rules();
    }

    public List<Match> preview(String bookId) {
        imports.source(bookId);
        return CleaningRules.findMatches(texts.readWorking(bookId));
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
