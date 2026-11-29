package com.cliff.manuscript.application;

import com.cliff.manuscript.domain.SplitRules;
import com.cliff.manuscript.domain.SplitRules.Heading;
import com.cliff.manuscript.domain.TextDecoding;
import com.cliff.manuscript.infrastructure.ChapterRepository;
import com.cliff.manuscript.infrastructure.TextStore;
import java.time.Instant;
import java.util.ArrayList;
import java.util.List;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

@Service
public class SplitService {
    private final ChapterRepository chapters;
    private final ImportService imports;
    private final TextStore texts;

    public SplitService(ChapterRepository chapters, ImportService imports, TextStore texts) {
        this.chapters = chapters;
        this.imports = imports;
        this.texts = texts;
    }

    @Transactional
    public int split(String bookId) {
        imports.source(bookId);
        String text = texts.readWorking(bookId);
        List<Heading> headings = SplitRules.findHeadings(text);
        List<Draft> drafts = new ArrayList<>();
        if (headings.isEmpty()) {
            drafts.add(new Draft("全文", 0, text.length(), "low"));
        } else {
            int first = headings.get(0).offset();
            if (!text.substring(0, first).isBlank()) {
                drafts.add(new Draft("开篇", 0, first, "low"));
            }
            String previousConfidence = SplitRules.confidenceFor(headings);
            for (int index = 0; index < headings.size(); index++) {
                Heading heading = headings.get(index);
                int end = index + 1 < headings.size() ? headings.get(index + 1).offset() : text.length();
                String confidence = heading.named() ? "medium"
                        : previousConfidence.equals("high") && SplitRules.isSequential(headings, index)
                        ? "high" : "medium";
                drafts.add(new Draft(heading.title(), heading.offset(), end, confidence));
            }
        }
        chapters.deleteAll(bookId);
        String now = Instant.now().toString();
        int position = 0;
        for (Draft draft : drafts) {
            String content = text.substring(draft.start(), draft.end());
            int count = TextDecoding.countCharacters(content);
            chapters.insert(bookId, position++, draft.title(), draft.start(), draft.end(), count,
                    draft.confidence(), SplitRules.abnormalFor(count), now);
        }
        imports.markSplit(bookId);
        return drafts.size();
    }

    private record Draft(String title, int start, int end, String confidence) {
    }
}
