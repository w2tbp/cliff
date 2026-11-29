package com.cliff.manuscript.application;

import com.cliff.common.api.ApiException;
import com.cliff.manuscript.application.dto.SourceView;
import com.cliff.manuscript.domain.TextDecoding;
import com.cliff.manuscript.infrastructure.EpubTextExtractor;
import com.cliff.manuscript.infrastructure.SourceRepository;
import com.cliff.manuscript.infrastructure.SourceRepository.SourceRow;
import com.cliff.manuscript.infrastructure.TextStore;
import java.time.Instant;
import java.util.Locale;
import java.util.UUID;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

@Service
public class ImportService {
    public static final int MAX_FILE_BYTES = 20 * 1024 * 1024;

    private final SourceRepository sources;
    private final TextStore texts;

    public ImportService(SourceRepository sources, TextStore texts) {
        this.sources = sources;
        this.texts = texts;
    }

    public SourceView source(String bookId) {
        SourceRow row = sources.findByBook(bookId)
                .orElseThrow(() -> new ApiException(HttpStatus.NOT_FOUND, "NO_SOURCE", "这本书还没有导入原文"));
        String text = texts.readWorking(bookId);
        return toView(row).withPreview(text.substring(0, Math.min(500, text.length())));
    }

    public boolean hasSource(String bookId) {
        return sources.existsByBook(bookId);
    }

    @Transactional
    public SourceView importFile(String bookId, String filename, byte[] bytes, String encoding, boolean replace) {
        String name = filename == null ? "" : filename.toLowerCase(Locale.ROOT);
        boolean epub = name.endsWith(".epub");
        if (!epub && !name.endsWith(".txt") && !name.endsWith(".md")) {
            throw new ApiException(HttpStatus.BAD_REQUEST, "UNSUPPORTED_FILE", "仅支持 .txt、.md 或 .epub 文件");
        }
        if (bytes.length == 0) {
            throw new ApiException(HttpStatus.BAD_REQUEST, "EMPTY_FILE", "文件内容为空");
        }
        if (bytes.length > MAX_FILE_BYTES) {
            throw new ApiException(HttpStatus.PAYLOAD_TOO_LARGE, "FILE_TOO_LARGE", "文件超过 20 MiB 上限");
        }
        String charset = epub ? "UTF-8" : TextDecoding.detectEncoding(bytes, encoding);
        String text = TextDecoding.normalize(epub ? EpubTextExtractor.extract(bytes)
                : TextDecoding.decode(bytes, charset));
        if (text.isBlank()) {
            throw new ApiException(HttpStatus.BAD_REQUEST, "EMPTY_FILE", "文件没有有效文本");
        }
        if (hasSource(bookId)) {
            if (!replace) {
                throw new ApiException(HttpStatus.CONFLICT, "IMPORT_EXISTS", "已导入过原文，确认替换后才能重新导入");
            }
            sources.markCleaned(bookId);
            sources.deleteByBook(bookId);
        }
        texts.writeOriginal(bookId, bytes);
        texts.writeWorking(bookId, text);
        sources.insert(new SourceRow(UUID.randomUUID().toString(), bookId, filename, charset, bytes.length,
                TextDecoding.countCharacters(text), false, false, Instant.now().toString()));
        return source(bookId);
    }

    public void markCleaned(String bookId) {
        sources.markCleaned(bookId);
    }

    public void markSplit(String bookId) {
        sources.markSplit(bookId, Instant.now().toString());
    }

    private static SourceView toView(SourceRow row) {
        return new SourceView(row.id(), row.bookId(), row.filename(), row.encoding(), row.byteSize(),
                row.charCount(), row.cleaned(), row.split(), row.createdAt(), "");
    }
}
