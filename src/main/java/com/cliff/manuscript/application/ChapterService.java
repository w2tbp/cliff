package com.cliff.manuscript.application;

import com.cliff.common.api.ApiException;
import com.cliff.manuscript.application.dto.ChapterContent;
import com.cliff.manuscript.application.dto.SearchHit;
import com.cliff.manuscript.application.dto.SearchResult;
import com.cliff.manuscript.domain.Chapter;
import com.cliff.manuscript.domain.SplitRules;
import com.cliff.manuscript.domain.TextDecoding;
import com.cliff.manuscript.infrastructure.ChapterRepository;
import com.cliff.manuscript.infrastructure.SourceRepository;
import com.cliff.manuscript.infrastructure.TextStore;
import java.time.Instant;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.HashSet;
import java.util.List;
import java.util.Locale;
import java.util.stream.Collectors;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

@Service
public class ChapterService {
    private static final int MAX_HITS = 50;
    private static final int SNIPPET_RADIUS = 30;

    private final ChapterRepository chapterRepository;
    private final SourceRepository sources;
    private final TextStore texts;

    public ChapterService(ChapterRepository chapterRepository, SourceRepository sources, TextStore texts) {
        this.chapterRepository = chapterRepository;
        this.sources = sources;
        this.texts = texts;
    }

    public List<Chapter> list(String bookId) {
        return chapterRepository.list(bookId);
    }

    public ChapterContent content(String bookId, String chapterId) {
        Chapter chapter = require(bookId, chapterId);
        String text = texts.readWorking(bookId);
        validateRange(chapter, text);
        return new ChapterContent(chapter, text.substring(chapter.startOffset(), chapter.endOffset()));
    }

    @Transactional
    public Chapter rename(String bookId, String chapterId, String title) {
        Chapter chapter = require(bookId, chapterId);
        String trimmed = title == null ? "" : title.strip();
        if (trimmed.isEmpty() || trimmed.length() > 120) {
            throw new ApiException(HttpStatus.BAD_REQUEST, "INVALID_TITLE", "标题需为 1–120 个字符");
        }
        chapterRepository.updateTitle(chapter.id(), trimmed, Instant.now().toString());
        return require(bookId, chapterId);
    }

    @Transactional
    public List<Chapter> merge(String bookId, List<String> ids) {
        if (ids == null || ids.size() < 2 || ids.size() != new HashSet<>(ids).size()) {
            throw new ApiException(HttpStatus.BAD_REQUEST, "INVALID_MERGE", "合并需要至少两个不重复的章节");
        }
        List<Chapter> all = list(bookId);
        List<Chapter> selected = new ArrayList<>();
        for (Chapter chapter : all) {
            if (ids.contains(chapter.id())) selected.add(chapter);
        }
        if (selected.size() != ids.size()) {
            throw new ApiException(HttpStatus.NOT_FOUND, "CHAPTER_NOT_FOUND", "章节不存在");
        }
        for (int index = 1; index < selected.size(); index++) {
            if (selected.get(index).position() != selected.get(index - 1).position() + 1) {
                throw new ApiException(HttpStatus.BAD_REQUEST, "NOT_ADJACENT", "只能合并顺序相邻的章节");
            }
        }
        String text = texts.readWorking(bookId);
        Chapter first = selected.get(0);
        Chapter last = selected.get(selected.size() - 1);
        validateRange(first, text);
        validateRange(last, text);
        int count = TextDecoding.countCharacters(text.substring(first.startOffset(), last.endOffset()));
        chapterRepository.updateEnd(first.id(), last.endOffset(), count, SplitRules.abnormalFor(count),
                Instant.now().toString());
        for (int index = 1; index < selected.size(); index++) {
            chapterRepository.delete(selected.get(index).id());
        }
        renumber(bookId);
        return list(bookId);
    }

    @Transactional
    public List<Chapter> splitAt(String bookId, String chapterId, int offset) {
        Chapter chapter = require(bookId, chapterId);
        String text = texts.readWorking(bookId);
        validateRange(chapter, text);
        int length = chapter.endOffset() - chapter.startOffset();
        if (offset < 1 || offset >= length) {
            throw new ApiException(HttpStatus.BAD_REQUEST, "INVALID_OFFSET", "拆分位置需在章节内容内部");
        }
        int boundary = chapter.startOffset() + offset;
        if (Character.isHighSurrogate(text.charAt(boundary - 1))) {
            throw new ApiException(HttpStatus.BAD_REQUEST, "INVALID_OFFSET", "拆分位置不能落在字符中间");
        }
        String now = Instant.now().toString();
        int firstCount = TextDecoding.countCharacters(text.substring(chapter.startOffset(), boundary));
        int secondCount = TextDecoding.countCharacters(text.substring(boundary, chapter.endOffset()));
        chapterRepository.updateEnd(chapter.id(), boundary, firstCount, SplitRules.abnormalFor(firstCount), now);
        chapterRepository.insert(bookId, chapter.position() + 1, chapter.title() + "（续）", boundary,
                chapter.endOffset(), secondCount, "manual", SplitRules.abnormalFor(secondCount), now);
        renumber(bookId);
        return list(bookId);
    }

    @Transactional
    public List<Chapter> delete(String bookId, String chapterId) {
        Chapter chapter = require(bookId, chapterId);
        String text = texts.readWorking(bookId);
        validateRange(chapter, text);
        String updated = text.substring(0, chapter.startOffset()) + text.substring(chapter.endOffset());
        texts.writeWorking(bookId, updated);
        int removed = chapter.endOffset() - chapter.startOffset();
        chapterRepository.delete(chapter.id());
        chapterRepository.shiftOffsets(bookId, removed, chapter.endOffset());
        sources.updateCharCount(bookId, TextDecoding.countCharacters(updated));
        renumber(bookId);
        return list(bookId);
    }

    @Transactional
    public List<Chapter> reorder(String bookId, List<String> ids) {
        List<Chapter> all = list(bookId);
        if (ids == null || ids.size() != all.size() || !new HashSet<>(ids).equals(
                all.stream().map(Chapter::id).collect(Collectors.toSet()))) {
            throw new ApiException(HttpStatus.BAD_REQUEST, "INVALID_ORDER", "排序必须包含全部章节且不重复");
        }
        int position = 0;
        for (String id : ids) {
            chapterRepository.updatePosition(id, position++, Instant.now().toString());
        }
        List<Chapter> ordered = list(bookId);
        String text = texts.readWorking(bookId);
        List<Chapter> byOffset = new ArrayList<>(ordered);
        byOffset.sort(Comparator.comparingInt(Chapter::startOffset));
        int cursor = 0;
        for (Chapter chapter : byOffset) {
            if (chapter.startOffset() != cursor) {
                throw new ApiException(HttpStatus.INTERNAL_SERVER_ERROR, "TEXT_OUT_OF_SYNC",
                        "章节边界与原文不一致，请重新切分");
            }
            cursor = chapter.endOffset();
        }
        if (cursor != text.length()) {
            throw new ApiException(HttpStatus.INTERNAL_SERVER_ERROR, "TEXT_OUT_OF_SYNC",
                    "章节边界与原文不一致，请重新切分");
        }
        StringBuilder moved = new StringBuilder(text.length());
        int offset = 0;
        String now = Instant.now().toString();
        for (Chapter chapter : ordered) {
            String span = text.substring(chapter.startOffset(), chapter.endOffset());
            moved.append(span);
            chapterRepository.updateOffsets(chapter.id(), offset, offset + span.length(), now);
            offset += span.length();
        }
        texts.writeWorking(bookId, moved.toString());
        return list(bookId);
    }

    public SearchResult search(String bookId, String query) {
        String needle = query == null ? "" : query.strip();
        if (needle.isEmpty() || needle.length() > 100) {
            throw new ApiException(HttpStatus.BAD_REQUEST, "INVALID_QUERY", "搜索词需为 1–100 个字符");
        }
        String text = texts.readWorking(bookId);
        String haystack = text.toLowerCase(Locale.ROOT);
        String lower = needle.toLowerCase(Locale.ROOT);
        if (haystack.length() != text.length() || lower.length() != needle.length()) {
            haystack = text;
            lower = needle;
        }
        List<Chapter> chapters = list(bookId).stream()
                .sorted(Comparator.comparingInt(Chapter::startOffset)).toList();
        List<SearchHit> hits = new ArrayList<>();
        int total = 0;
        int from = 0;
        while (total < 1000) {
            int found = haystack.indexOf(lower, from);
            if (found < 0) break;
            total++;
            if (hits.size() < MAX_HITS) {
                Chapter chapter = chapterAt(chapters, found);
                if (chapter != null) {
                    int start = Math.max(chapter.startOffset(), found - SNIPPET_RADIUS);
                    int end = Math.min(chapter.endOffset(), found + needle.length() + SNIPPET_RADIUS);
                    String snippet = text.substring(start, end).replace('\n', ' ');
                    hits.add(new SearchHit(chapter.id(), chapter.title(), found - chapter.startOffset(),
                            snippet, found - start, found - start + needle.length()));
                }
            }
            from = found + lower.length();
        }
        return new SearchResult(needle, total, hits);
    }

    private Chapter chapterAt(List<Chapter> chapters, int offset) {
        int low = 0;
        int high = chapters.size() - 1;
        while (low <= high) {
            int middle = (low + high) >>> 1;
            Chapter chapter = chapters.get(middle);
            if (offset < chapter.startOffset()) high = middle - 1;
            else if (offset >= chapter.endOffset()) low = middle + 1;
            else return chapter;
        }
        return null;
    }

    private void validateRange(Chapter chapter, String text) {
        if (chapter.startOffset() < 0 || chapter.endOffset() > text.length()
                || chapter.startOffset() > chapter.endOffset()) {
            throw new ApiException(HttpStatus.INTERNAL_SERVER_ERROR, "TEXT_OUT_OF_SYNC",
                    "章节边界与原文不一致，请重新切分");
        }
    }

    private Chapter require(String bookId, String chapterId) {
        return chapterRepository.find(bookId, chapterId)
                .orElseThrow(() -> new ApiException(HttpStatus.NOT_FOUND, "CHAPTER_NOT_FOUND", "章节不存在"));
    }

    private void renumber(String bookId) {
        List<Chapter> chapters = list(bookId);
        for (int index = 0; index < chapters.size(); index++) {
            if (chapters.get(index).position() != index) {
                chapterRepository.updatePositionOnly(chapters.get(index).id(), index);
            }
        }
    }
}
