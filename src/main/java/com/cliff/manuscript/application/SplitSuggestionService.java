package com.cliff.manuscript.application;

import com.cliff.ai.application.ModelSettingsService;
import com.cliff.ai.application.dto.ModelConnection;
import com.cliff.ai.infrastructure.DeepSeekClient;
import com.cliff.common.api.ApiException;
import com.cliff.manuscript.application.dto.SplitBoundary;
import com.cliff.manuscript.application.dto.SplitProposal;
import com.cliff.manuscript.application.dto.SplitSuggestionView;
import com.cliff.manuscript.domain.Chapter;
import com.cliff.manuscript.domain.SplitRules;
import com.cliff.manuscript.domain.SplitRules.Heading;
import com.cliff.manuscript.domain.TextDecoding;
import com.cliff.manuscript.infrastructure.ChapterRepository;
import com.cliff.manuscript.infrastructure.TextStore;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import java.time.Instant;
import java.util.ArrayList;
import java.util.List;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

@Service
public class SplitSuggestionService {
    private static final int MAX_TEXT_LENGTH = 24000;
    private static final int MAX_PROPOSALS = 300;

    private static final String SYSTEM = """
            你是小说切章器。阅读用户给出的文本，找出全部章节标题行，只输出一个 JSON 对象：
            {"chapters": [{"title": "章节标题", "quote": "原文中作为章节开头的完整一行，逐字一致"}]}
            规则：
            1. quote 必须是原文中独立成行的标题行，逐字复制，不得改写。
            2. 按章节在原文中出现的顺序输出，不要虚构不存在的标题。
            3. 正文中的普通句子不是标题；只有明确标识章节开始的行才是。
            """;

    private final ChapterRepository chapterRepository;
    private final ImportService imports;
    private final TextStore texts;
    private final ChapterService chapters;
    private final ModelSettingsService settings;
    private final DeepSeekClient client;
    private final ObjectMapper mapper = new ObjectMapper();

    public SplitSuggestionService(ChapterRepository chapterRepository, ImportService imports, TextStore texts,
                                  ChapterService chapters, ModelSettingsService settings, DeepSeekClient client) {
        this.chapterRepository = chapterRepository;
        this.imports = imports;
        this.texts = texts;
        this.chapters = chapters;
        this.settings = settings;
        this.client = client;
    }

    public SplitSuggestionView suggest(String ownerId, String bookId) {
        imports.source(bookId);
        String text = texts.readWorking(bookId);
        List<Heading> headings = SplitRules.findHeadings(text);
        if (!headings.isEmpty() && SplitRules.confidenceFor(headings).equals("high")) {
            throw new ApiException(HttpStatus.BAD_REQUEST, "SPLIT_CONFIDENT",
                    "规则切章置信度正常，无需模型兜底");
        }
        if (text.length() > MAX_TEXT_LENGTH) {
            throw new ApiException(HttpStatus.BAD_REQUEST, "TEXT_TOO_LONG",
                    "模型兜底仅支持 2.4 万字以内的文本，更长请人工切分");
        }
        ModelConnection connection = settings.require(ownerId);
        DeepSeekClient.Reply reply = client.chat(connection.endpoint(), connection.apiKey(), SYSTEM, text, 4096, true);
        List<SplitProposal> proposals = parseProposals(reply.content(), text);
        if (proposals.isEmpty()) {
            throw new ApiException(HttpStatus.BAD_GATEWAY, "MODEL_PARSE", "模型未给出可用章节边界，请人工切分");
        }
        double cost = (reply.inputTokens() * connection.endpoint().inputPrice()
                + reply.outputTokens() * connection.endpoint().outputPrice()) / 1_000_000;
        return new SplitSuggestionView(proposals, reply.inputTokens(), reply.outputTokens(),
                Math.round(cost * 1_000_000) / 1_000_000.0);
    }

    @Transactional
    public List<Chapter> apply(String bookId, List<SplitBoundary> boundaries) {
        imports.source(bookId);
        String text = texts.readWorking(bookId);
        if (boundaries == null || boundaries.isEmpty() || boundaries.size() > MAX_PROPOSALS) {
            throw new ApiException(HttpStatus.BAD_REQUEST, "INVALID_BOUNDARIES", "边界列表无效");
        }
        List<Draft> drafts = new ArrayList<>();
        int previous = -1;
        for (SplitBoundary boundary : boundaries) {
            String title = boundary.title() == null ? "" : boundary.title().strip();
            int start = boundary.start();
            if (title.isEmpty() || title.length() > 120 || start <= previous || start < 0 || start >= text.length()
                    || (start > 0 && text.charAt(start - 1) != '\n')) {
                throw new ApiException(HttpStatus.BAD_REQUEST, "INVALID_BOUNDARIES", "边界必须位于行首且严格递增");
            }
            previous = start;
            drafts.add(new Draft(title, start));
        }
        if (drafts.get(0).start() > 0 && !text.substring(0, drafts.get(0).start()).isBlank()) {
            drafts.add(0, new Draft("开篇", 0));
        }
        chapterRepository.deleteAll(bookId);
        String now = Instant.now().toString();
        for (int index = 0; index < drafts.size(); index++) {
            Draft draft = drafts.get(index);
            int end = index + 1 < drafts.size() ? drafts.get(index + 1).start() : text.length();
            int count = TextDecoding.countCharacters(text.substring(draft.start(), end));
            chapterRepository.insert(bookId, index, draft.title(), draft.start(), end, count, "model",
                    SplitRules.abnormalFor(count), now);
        }
        imports.markSplit(bookId);
        return chapters.list(bookId);
    }

    private List<SplitProposal> parseProposals(String raw, String text) {
        JsonNode root;
        try {
            root = mapper.readTree(raw);
        } catch (Exception exception) {
            throw new ApiException(HttpStatus.BAD_GATEWAY, "MODEL_PARSE", "模型输出不是有效 JSON");
        }
        JsonNode items = root.path("chapters");
        if (!items.isArray() || items.isEmpty() || items.size() > MAX_PROPOSALS) {
            throw new ApiException(HttpStatus.BAD_GATEWAY, "MODEL_PARSE", "模型输出缺少章节列表");
        }
        List<SplitProposal> proposals = new ArrayList<>();
        int previous = -1;
        for (JsonNode item : items) {
            String title = item.path("title").asText("").strip();
            String quote = item.path("quote").asText("");
            if (title.isEmpty() || title.length() > 120 || quote.isEmpty()) continue;
            int start = text.indexOf(quote);
            if (start < 0 || start <= previous) continue;
            boolean lineStart = start == 0 || text.charAt(start - 1) == '\n';
            int lineEnd = start + quote.length();
            boolean lineWhole = lineEnd == text.length() || text.charAt(lineEnd) == '\n';
            if (!lineStart || !lineWhole) continue;
            previous = start;
            proposals.add(new SplitProposal(title, start));
        }
        List<SplitProposal> withEnds = new ArrayList<>();
        if (!proposals.isEmpty() && proposals.get(0).start() > 0
                && !text.substring(0, proposals.get(0).start()).isBlank()) {
            withEnds.add(new SplitProposal("开篇", 0));
        }
        withEnds.addAll(proposals);
        return withEnds;
    }

    private record Draft(String title, int start) {
    }
}
