package com.cliff.knowledge.application;

import com.cliff.analysis.application.AnalysisService;
import com.cliff.analysis.application.dto.ChapterView;
import com.cliff.common.api.ApiException;
import com.cliff.knowledge.application.dto.ForeshadowView;
import com.cliff.knowledge.domain.ForeshadowRecord;
import com.cliff.knowledge.infrastructure.KnowledgeRepository;
import com.cliff.manuscript.application.ChapterService;
import com.cliff.manuscript.domain.Chapter;
import com.cliff.manuscript.infrastructure.ChapterRepository;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import java.time.Instant;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import java.util.function.Function;
import java.util.stream.Collectors;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

@Service
public class ForeshadowService {
    private final KnowledgeRepository repository;
    private final AnalysisService analysis;
    private final ChapterService chapters;
    private final ChapterRepository chapterRepository;
    private final ObjectMapper mapper;

    public ForeshadowService(KnowledgeRepository repository, AnalysisService analysis, ChapterService chapters,
                             ChapterRepository chapterRepository, ObjectMapper mapper) {
        this.repository = repository;
        this.analysis = analysis;
        this.chapters = chapters;
        this.chapterRepository = chapterRepository;
        this.mapper = mapper;
    }

    @Transactional
    public List<ForeshadowView> foreshadows(String bookId) {
        List<ChapterView> views = analysis.chapterViews(bookId);
        Map<String, Chapter> chapterMap = chapters.list(bookId).stream()
                .collect(Collectors.toMap(Chapter::id, Function.identity()));
        List<ForeshadowRecord> modelRows = repository.modelForeshadows(bookId);
        String now = Instant.now().toString();
        for (ChapterView view : views) {
            JsonNode hook = view.result().get("hook");
            if (hook == null || hook.isNull()) continue;
            String content = hook.path("content").asText("");
            if (content.isEmpty()) continue;
            String quote = hook.path("quote").asText("");
            int strength = hook.path("strength").asInt(3);
            var match = modelRows.stream().filter(row -> row.chapterId() != null
                    && row.chapterId().equals(view.chapterId()) && row.content().equals(content)).findFirst();
            if (match.isPresent()) {
                ForeshadowRecord row = match.get();
                if (!view.stale() && !row.baseContentSha().equals(view.contentSha())) {
                    repository.updateBaseSha(row.id(), view.contentSha(), now);
                }
            } else {
                repository.insertForeshadow(UUID.randomUUID().toString(), bookId, view.chapterId(), content, quote,
                        strength, "suspected", "model", view.contentSha(), now);
            }
        }
        List<ForeshadowView> result = new ArrayList<>();
        for (ForeshadowRecord row : repository.foreshadows(bookId)) {
            Chapter chapter = row.chapterId() == null ? null : chapterMap.get(row.chapterId());
            String content = row.chapterId() == null ? null : analysis.chapterContent(bookId, row.chapterId());
            JsonNode evidence = null;
            boolean unsupported = false;
            boolean stale = false;
            if (row.chapterId() != null) {
                if (content == null) {
                    stale = true;
                    unsupported = !row.quote().isEmpty();
                } else {
                    stale = !row.baseContentSha().equals(AnalysisService.sha(content));
                    int start = row.quote().isEmpty() ? -1 : content.indexOf(row.quote());
                    if (start >= 0) {
                        evidence = mapper.createObjectNode().put("start", start)
                                .put("end", start + row.quote().length());
                    } else {
                        unsupported = !row.quote().isEmpty();
                    }
                }
            }
            result.add(new ForeshadowView(row.id(), row.chapterId(), chapter == null ? "" : chapter.title(),
                    chapter == null ? 0 : chapter.position(), row.content(), row.quote(), evidence, unsupported,
                    row.strength(), row.status(), row.origin(), stale, row.createdAt(), row.updatedAt()));
        }
        result.sort(Comparator.comparingInt(ForeshadowView::position).thenComparing(ForeshadowView::createdAt));
        return result;
    }

    @Transactional
    public ForeshadowView create(String bookId, String content, String chapterId, String quote, Integer strength) {
        String clean = content.trim();
        if (clean.isEmpty()) {
            throw new ApiException(HttpStatus.BAD_REQUEST, "INVALID_FORESHADOW", "伏笔内容不能为空");
        }
        String chapter = resolveChapter(bookId, chapterId);
        String baseSha = chapter == null ? "" : AnalysisService.sha(analysis.chapterContent(bookId, chapter));
        String id = UUID.randomUUID().toString();
        repository.insertForeshadow(id, bookId, chapter, clean, quote == null ? "" : quote,
                strength == null ? 3 : strength, "confirmed", "user", baseSha, Instant.now().toString());
        return foreshadow(bookId, id);
    }

    @Transactional
    public ForeshadowView decide(String bookId, String foreshadowId, String decision) {
        require(bookId, foreshadowId);
        repository.updateForeshadowStatus(foreshadowId, decision, Instant.now().toString());
        return foreshadow(bookId, foreshadowId);
    }

    @Transactional
    public ForeshadowView update(String bookId, String foreshadowId, String content, String chapterId,
                                 String quote, Integer strength, String status) {
        ForeshadowRecord row = require(bookId, foreshadowId);
        String clean = content == null ? row.content() : content.trim();
        if (clean.isEmpty()) {
            throw new ApiException(HttpStatus.BAD_REQUEST, "INVALID_FORESHADOW", "伏笔内容不能为空");
        }
        String chapter = chapterId == null ? row.chapterId() : resolveChapter(bookId, chapterId);
        String baseSha = row.baseContentSha();
        if (chapterId != null) {
            baseSha = chapter == null ? "" : AnalysisService.sha(analysis.chapterContent(bookId, chapter));
        }
        repository.updateForeshadow(foreshadowId, clean, chapter, quote == null ? row.quote() : quote,
                strength == null ? row.strength() : strength, status == null ? row.status() : status, baseSha,
                Instant.now().toString());
        return foreshadow(bookId, foreshadowId);
    }

    @Transactional
    public void delete(String bookId, String foreshadowId) {
        require(bookId, foreshadowId);
        repository.deleteForeshadow(foreshadowId);
    }

    private ForeshadowView foreshadow(String bookId, String id) {
        return foreshadows(bookId).stream().filter(view -> view.id().equals(id)).findFirst()
                .orElseThrow(() -> new ApiException(HttpStatus.NOT_FOUND, "FORESHADOW_NOT_FOUND", "伏笔不存在"));
    }

    private ForeshadowRecord require(String bookId, String id) {
        return repository.findForeshadow(bookId, id)
                .orElseThrow(() -> new ApiException(HttpStatus.NOT_FOUND, "FORESHADOW_NOT_FOUND", "伏笔不存在"));
    }

    private String resolveChapter(String bookId, String chapterId) {
        if (chapterId == null || chapterId.isBlank()) return null;
        if (chapterRepository.find(bookId, chapterId).isEmpty()) {
            throw new ApiException(HttpStatus.BAD_REQUEST, "CHAPTER_NOT_FOUND", "归属章节不存在");
        }
        return chapterId;
    }
}
