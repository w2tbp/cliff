package com.cliff.manuscript;

import com.cliff.web.ApiException;
import java.nio.ByteBuffer;
import java.nio.charset.CharacterCodingException;
import java.nio.charset.Charset;
import java.nio.charset.CharsetDecoder;
import java.nio.charset.CodingErrorAction;
import java.nio.charset.StandardCharsets;
import java.sql.ResultSet;
import java.sql.SQLException;
import java.time.Instant;
import java.util.List;
import java.util.Locale;
import java.util.UUID;
import org.springframework.http.HttpStatus;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

@Service
public class ImportService {
    public static final int MAX_FILE_BYTES = 20 * 1024 * 1024;
    private static final List<String> SUPPORTED_ENCODINGS = List.of("UTF-8", "GB18030", "GBK");
    private final JdbcTemplate jdbc;
    private final TextStore texts;

    public ImportService(JdbcTemplate jdbc, TextStore texts) {
        this.jdbc = jdbc;
        this.texts = texts;
    }

    public SourceView source(String bookId) {
        var sources = jdbc.query("SELECT * FROM sources WHERE book_id = ?", ImportService::mapSource, bookId);
        if (sources.isEmpty()) {
            throw new ApiException(HttpStatus.NOT_FOUND, "NO_SOURCE", "这本书还没有导入原文");
        }
        SourceView view = sources.get(0);
        String text = texts.readWorking(bookId);
        return view.withPreview(text.substring(0, Math.min(500, text.length())));
    }

    public boolean hasSource(String bookId) {
        return jdbc.queryForObject("SELECT COUNT(*) FROM sources WHERE book_id = ?", Integer.class, bookId) > 0;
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
        String charset = epub ? "UTF-8" : detectEncoding(bytes, encoding);
        String text = normalize(epub ? EpubTextExtractor.extract(bytes) : decode(bytes, charset));
        if (text.isBlank()) {
            throw new ApiException(HttpStatus.BAD_REQUEST, "EMPTY_FILE", "文件没有有效文本");
        }
        if (hasSource(bookId)) {
            if (!replace) {
                throw new ApiException(HttpStatus.CONFLICT, "IMPORT_EXISTS", "已导入过原文，确认替换后才能重新导入");
            }
            jdbc.update("DELETE FROM chapters WHERE book_id = ?", bookId);
            jdbc.update("DELETE FROM sources WHERE book_id = ?", bookId);
        }
        texts.writeOriginal(bookId, bytes);
        texts.writeWorking(bookId, text);
        String id = UUID.randomUUID().toString();
        jdbc.update("INSERT INTO sources(id, book_id, filename, encoding, byte_size, char_count, created_at) "
                        + "VALUES (?, ?, ?, ?, ?, ?, ?)",
                id, bookId, filename, charset, bytes.length, countCharacters(text), Instant.now().toString());
        return source(bookId);
    }

    public void markCleaned(String bookId) {
        jdbc.update("UPDATE sources SET cleaned = 1, split_at = NULL WHERE book_id = ?", bookId);
        jdbc.update("DELETE FROM chapters WHERE book_id = ?", bookId);
    }

    public void markSplit(String bookId) {
        jdbc.update("UPDATE sources SET split_at = ? WHERE book_id = ?", Instant.now().toString(), bookId);
    }

    public static int countCharacters(String text) {
        return (int) text.chars().filter(c -> !Character.isWhitespace(c)).count();
    }

    private String detectEncoding(byte[] bytes, String requested) {
        if (requested != null && !requested.isBlank()) {
            String charset = requested.trim().toUpperCase(Locale.ROOT);
            if (!SUPPORTED_ENCODINGS.contains(charset)) {
                throw new ApiException(HttpStatus.BAD_REQUEST, "UNSUPPORTED_ENCODING", "仅支持 UTF-8、GBK、GB18030");
            }
            return charset;
        }
        if (decodable(bytes, StandardCharsets.UTF_8)) return "UTF-8";
        if (decodable(bytes, Charset.forName("GB18030"))) return "GB18030";
        throw new ApiException(HttpStatus.BAD_REQUEST, "ENCODING_UNKNOWN", "无法识别文件编码，请手动指定后重试");
    }

    private boolean decodable(byte[] bytes, Charset charset) {
        try {
            decode(bytes, charset.name());
            return true;
        } catch (ApiException exception) {
            return false;
        }
    }

    private String decode(byte[] bytes, String charset) {
        CharsetDecoder decoder = Charset.forName(charset).newDecoder()
                .onMalformedInput(CodingErrorAction.REPORT)
                .onUnmappableCharacter(CodingErrorAction.REPORT);
        try {
            return decoder.decode(ByteBuffer.wrap(bytes)).toString();
        } catch (CharacterCodingException exception) {
            throw new ApiException(HttpStatus.BAD_REQUEST, "ENCODING_MISMATCH", "文件内容与所选编码不符，请更换编码");
        }
    }

    private String normalize(String text) {
        String stripped = text.startsWith("\uFEFF") ? text.substring(1) : text;
        return stripped.replace("\r\n", "\n").replace('\r', '\n');
    }

    private static SourceView mapSource(ResultSet row, int index) throws SQLException {
        String bookId = row.getString("book_id");
        return new SourceView(row.getString("id"), bookId, row.getString("filename"), row.getString("encoding"),
                row.getLong("byte_size"), row.getInt("char_count"), row.getInt("cleaned") == 1,
                row.getString("split_at") != null, row.getString("created_at"), "");
    }

    public record SourceView(String id, String bookId, String filename, String encoding, long byteSize,
                             int charCount, boolean cleaned, boolean split, String createdAt, String preview) {
        SourceView withPreview(String text) {
            return new SourceView(id, bookId, filename, encoding, byteSize, charCount, cleaned, split, createdAt, text);
        }
    }
}