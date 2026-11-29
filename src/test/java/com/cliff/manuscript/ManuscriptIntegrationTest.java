package com.cliff.manuscript;

import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.net.CookieManager;
import java.net.CookiePolicy;
import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.charset.Charset;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.time.Duration;
import java.time.Instant;
import java.util.ArrayList;
import java.util.Collections;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.boot.test.web.server.LocalServerPort;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.test.context.ActiveProfiles;
import org.springframework.test.context.DynamicPropertyRegistry;
import org.springframework.test.context.DynamicPropertySource;

import static org.assertj.core.api.Assertions.assertThat;

@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT,
        properties = "cliff.auth-attempts-per-window=1000")
@ActiveProfiles("dev")
class ManuscriptIntegrationTest {
    static final String PASSWORD = "local-test-password-2026";
    static final Path DATA = temporaryDirectory();
    @LocalServerPort int port;
    @Autowired JdbcTemplate jdbc;
    @Autowired PasswordEncoder passwords;
    private final ObjectMapper mapper = new ObjectMapper();

    @DynamicPropertySource
    static void properties(DynamicPropertyRegistry registry) {
        registry.add("cliff.data-dir", DATA::toString);
    }

    @BeforeEach
    void clearDatabase() {
        jdbc.update("DELETE FROM SPRING_SESSION_ATTRIBUTES");
        jdbc.update("DELETE FROM SPRING_SESSION");
        jdbc.update("DELETE FROM chapters");
        jdbc.update("DELETE FROM sources");
        jdbc.update("DELETE FROM books");
        jdbc.update("DELETE FROM accounts");
    }

    @Test
    void reorderMovesTextSoMergeAndSplitStayConsistent() throws Exception {
        var client = bootstrap("cleaner");
        String bookId = json(client.post("/api/v1/books", Map.of("title", "调序后校正", "author", ""))).get("id").asText();
        client.upload(bookId, "sample.txt", sampleText().getBytes(StandardCharsets.UTF_8), null, false, true);
        var chapters = json(client.post("/api/v1/books/" + bookId + "/split", Map.of())).get("chapters");
        assertThat(chapters).hasSize(4);

        var applied = json(client.post("/api/v1/books/" + bookId + "/cleaning/apply", Map.of()));
        assertThat(applied.get("removed").asInt()).isEqualTo(6);
        assertThat(json(client.get("/api/v1/books/" + bookId + "/chapters"))).isEmpty();
        var after = json(client.post("/api/v1/books/" + bookId + "/split", Map.of())).get("chapters");
        String working = Files.readString(DATA.resolve("private/texts/" + bookId + "/working.txt"), StandardCharsets.UTF_8);
        int cursor = 0;
        for (JsonNode chapter : after) {
            assertThat(chapter.get("startOffset").asInt()).isEqualTo(cursor);
            cursor = chapter.get("endOffset").asInt();
        }
        assertThat(cursor).isEqualTo(working.length());
        String second = after.get(2).get("id").asText();
        var content = json(client.get("/api/v1/books/" + bookId + "/chapters/" + second + "/content"));
        assertThat(content.get("content").asText()).contains("翠翠在河边等船").doesNotContain("www.example.com");

        var merged = json(client.post("/api/v1/books/" + bookId + "/chapters/merge",
                Map.of("ids", List.of(second, after.get(3).get("id").asText()))));
        assertThat(merged).hasSize(3);
        var mergedContent = json(client.get("/api/v1/books/" + bookId + "/chapters/" + merged.get(2).get("id").asText() + "/content"));
        assertThat(mergedContent.get("content").asText()).contains("第二章 重逢").contains("第三章 告别");

        var ids = new ArrayList<String>();
        merged.forEach(chapter -> ids.add(chapter.get("id").asText()));
        Collections.reverse(ids);
        var reordered = json(client.post("/api/v1/books/" + bookId + "/chapters/reorder", Map.of("ids", ids)));
        String moved = Files.readString(DATA.resolve("private/texts/" + bookId + "/working.txt"), StandardCharsets.UTF_8);
        assertThat(moved).startsWith("第二章 重逢");
        cursor = 0;
        for (JsonNode chapter : reordered) {
            assertThat(chapter.get("startOffset").asInt()).isEqualTo(cursor);
            cursor = chapter.get("endOffset").asInt();
        }
        assertThat(cursor).isEqualTo(moved.length());
        var mergedAgain = json(client.post("/api/v1/books/" + bookId + "/chapters/merge",
                Map.of("ids", List.of(reordered.get(0).get("id").asText(), reordered.get(1).get("id").asText()))));
        assertThat(mergedAgain).hasSize(2);
        var finalContent = json(client.get("/api/v1/books/" + bookId + "/chapters/" + mergedAgain.get(0).get("id").asText() + "/content"));
        assertThat(finalContent.get("content").asText()).contains("第三章 告别").contains("第一章 初见");
        var splitLast = json(client.post("/api/v1/books/" + bookId + "/chapters/" + mergedAgain.get(1).get("id").asText()
                + "/split", Map.of("offset", 5)));
        assertThat(splitLast).hasSize(3);
    }

    static String sampleText() {
        StringBuilder text = new StringBuilder("测试小说\n作者：测试\n");
        String[] titles = {"第一章 初见", "第二章 重逢", "第三章 告别"};
        for (String title : titles) {
            text.append(title).append('\n');
            text.append("翠翠在河边等船。".repeat(15)).append('\n');
            text.append("请记住本站域名 www.example.com\n");
            text.append("天才一秒记住本站地址，最快更新无弹窗。\n");
        }
        return text.toString();
    }

    @Test
    void fullImportCleanSplitCorrectReadSearchFlow() throws Exception {
        var client = bootstrap("reader");
        String bookId = json(client.post("/api/v1/books", Map.of("title", "边城", "author", "沈从文"))).get("id").asText();

        var imported = client.upload(bookId, "sample.txt", sampleText().getBytes(StandardCharsets.UTF_8), null, false, true);
        assertThat(imported.statusCode()).isEqualTo(200);
        assertThat(json(imported).get("encoding").asText()).isEqualTo("UTF-8");
        assertThat(json(imported).get("preview").asText()).startsWith("测试小说");
        assertThat(json(imported).get("split").asBoolean()).isFalse();

        var preview = json(client.get("/api/v1/books/" + bookId + "/cleaning/preview"));
        assertThat(preview.get("matches")).hasSize(6);
        int firstLine = preview.get("matches").get(0).get("line").asInt();
        var applied = json(client.post("/api/v1/books/" + bookId + "/cleaning/apply", Map.of("lines", List.of(firstLine))));
        assertThat(applied.get("removed").asInt()).isEqualTo(1);
        assertThat(applied.get("source").get("cleaned").asBoolean()).isTrue();

        var split = json(client.post("/api/v1/books/" + bookId + "/split", Map.of()));
        assertThat(split.get("count").asInt()).isEqualTo(4);
        var chapters = split.get("chapters");
        assertThat(chapters.get(0).get("title").asText()).isEqualTo("开篇");
        assertThat(chapters.get(1).get("title").asText()).isEqualTo("第一章 初见");
        assertThat(chapters.get(1).get("confidence").asText()).isEqualTo("high");
        assertThat(chapters.get(0).get("abnormal").asText()).isEqualTo("TOO_SHORT");

        String second = chapters.get(2).get("id").asText();
        var content = json(client.get("/api/v1/books/" + bookId + "/chapters/" + second + "/content"));
        assertThat(content.get("content").asText()).contains("翠翠在河边等船");

        var found = json(client.get("/api/v1/books/" + bookId + "/search?q=" + "翠翠"));
        assertThat(found.get("total").asInt()).isEqualTo(45);
        var hit = found.get("hits").get(0);
        assertThat(hit.get("chapterTitle").asText()).isEqualTo("第一章 初见");
        assertThat(hit.get("snippet").asText()).contains("翠翠");
        assertThat(hit.get("snippet").asText().substring(hit.get("matchStart").asInt(), hit.get("matchEnd").asInt()))
                .isEqualTo("翠翠");

        String first = chapters.get(1).get("id").asText();
        var renamed = json(client.patch("/api/v1/books/" + bookId + "/chapters/" + first, Map.of("title", "初见·改")));
        assertThat(renamed.get("confidence").asText()).isEqualTo("manual");

        String third = chapters.get(3).get("id").asText();
        var merged = json(client.post("/api/v1/books/" + bookId + "/chapters/merge", Map.of("ids", List.of(second, third))));
        assertThat(merged).hasSize(3);
        String mergedId = merged.get(2).get("id").asText();
        assertThat(merged.get(2).get("title").asText()).isEqualTo("第二章 重逢");

        var splitAgain = json(client.post("/api/v1/books/" + bookId + "/chapters/" + mergedId + "/split", Map.of("offset", 10)));
        assertThat(splitAgain).hasSize(4);
        assertThat(splitAgain.get(3).get("title").asText()).isEqualTo("第二章 重逢（续）");

        String last = splitAgain.get(3).get("id").asText();
        int beforeCount = json(client.get("/api/v1/books/" + bookId + "/source")).get("charCount").asInt();
        var afterDelete = json(client.delete("/api/v1/books/" + bookId + "/chapters/" + last));
        assertThat(afterDelete).hasSize(3);
        assertThat(json(client.get("/api/v1/books/" + bookId + "/source")).get("charCount").asInt()).isLessThan(beforeCount);

        var ids = new ArrayList<String>();
        afterDelete.forEach(chapter -> ids.add(chapter.get("id").asText()));
        Collections.reverse(ids);
        var reordered = json(client.post("/api/v1/books/" + bookId + "/chapters/reorder", Map.of("ids", ids)));
        assertThat(reordered.get(0).get("id").asText()).isEqualTo(ids.get(0));
        assertThat(reordered.get(0).get("position").asInt()).isZero();

        assertThat(jdbc.queryForObject("SELECT COUNT(*) FROM chapters WHERE book_id = ?", Integer.class, bookId))
                .isEqualTo(3);
        assertThat(client.upload(bookId, "again.txt", sampleText().getBytes(StandardCharsets.UTF_8), null, false, true)
                .statusCode()).isEqualTo(409);
        var replaced = client.upload(bookId, "again.txt", sampleText().getBytes(StandardCharsets.UTF_8), null, true, true);
        assertThat(replaced.statusCode()).isEqualTo(200);
        assertThat(json(client.get("/api/v1/books/" + bookId + "/chapters"))).isEmpty();
    }

    @Test
    void gbkAndGb18030AreDetectedAndManualMismatchIsRejected() throws Exception {
        var client = bootstrap("reader");
        String bookId = json(client.post("/api/v1/books", Map.of("title", "编码", "author", ""))).get("id").asText();
        String text = sampleText();
        var gbk = client.upload(bookId, "gbk.txt", text.getBytes(Charset.forName("GBK")), null, false, true);
        assertThat(gbk.statusCode()).isEqualTo(200);
        assertThat(json(gbk).get("encoding").asText()).isEqualTo("GB18030");
        assertThat(json(gbk).get("preview").asText()).startsWith("测试小说");

        var mismatch = client.upload(bookId, "gbk.txt", text.getBytes(Charset.forName("GBK")), "UTF-8", true, true);
        assertThat(mismatch.statusCode()).isEqualTo(400);
        assertThat(error(mismatch).get("errorCode").asText()).isEqualTo("ENCODING_MISMATCH");

        String extended = "第一章 生僻字\n𠀀𠀁𠀂" + "正文".repeat(60);
        var gb18030 = client.upload(bookId, "ext.txt", extended.getBytes(Charset.forName("GB18030")), null, true, true);
        assertThat(gb18030.statusCode()).isEqualTo(200);
        assertThat(json(gb18030).get("encoding").asText()).isEqualTo("GB18030");
        assertThat(json(gb18030).get("preview").asText()).contains("𠀀");
    }

    @Test
    void invalidUploadsAreRejected() throws Exception {
        var client = bootstrap("reader");
        String bookId = json(client.post("/api/v1/books", Map.of("title", "限制", "author", ""))).get("id").asText();
        assertThat(client.upload(bookId, "book.pdf", "x".getBytes(StandardCharsets.UTF_8), null, false, true)
                .statusCode()).isEqualTo(400);
        assertThat(client.upload(bookId, "empty.txt", new byte[0], null, false, true).statusCode()).isEqualTo(400);
        assertThat(client.upload(bookId, "big.txt", new byte[20 * 1024 * 1024 + 1], null, false, true).statusCode())
                .isEqualTo(413);
        assertThat(client.upload(bookId, "enc.txt", sampleText().getBytes(StandardCharsets.UTF_8), "BIG5", false, true)
                .statusCode()).isEqualTo(400);
        assertThat(client.upload(bookId, "ok.txt", sampleText().getBytes(StandardCharsets.UTF_8), null, false, false)
                .statusCode()).isEqualTo(403);
    }

    @Test
    void manuscriptEndpointsEnforceOwnership() throws Exception {
        var owner = bootstrap("reader");
        String bookId = json(owner.post("/api/v1/books", Map.of("title", "私有", "author", ""))).get("id").asText();
        owner.upload(bookId, "s.txt", sampleText().getBytes(StandardCharsets.UTF_8), null, false, true);
        owner.post("/api/v1/books/" + bookId + "/split", Map.of());
        jdbc.update("INSERT INTO accounts(id, username, password_hash, created_at) VALUES (?, ?, ?, ?)",
                UUID.randomUUID().toString(), "stranger", passwords.encode(PASSWORD), Instant.now().toString());
        var stranger = new Client();
        stranger.post("/api/v1/auth/login", Map.of("username", "stranger", "password", PASSWORD));
        assertThat(stranger.get("/api/v1/books/" + bookId + "/source").statusCode()).isEqualTo(403);
        assertThat(stranger.get("/api/v1/books/" + bookId + "/chapters").statusCode()).isEqualTo(403);
        assertThat(stranger.get("/api/v1/books/" + bookId + "/search?q=翠翠").statusCode()).isEqualTo(403);
        assertThat(stranger.upload(bookId, "x.txt", sampleText().getBytes(StandardCharsets.UTF_8), null, true, true)
                .statusCode()).isEqualTo(403);
        assertThat(stranger.post("/api/v1/books/" + bookId + "/split", Map.of()).statusCode()).isEqualTo(403);
    }

    @Test
    void invalidCorrectionsAreRejected() throws Exception {
        var client = bootstrap("reader");
        String bookId = json(client.post("/api/v1/books", Map.of("title", "校正", "author", ""))).get("id").asText();
        client.upload(bookId, "s.txt", sampleText().getBytes(StandardCharsets.UTF_8), null, false, true);
        var chapters = json(client.post("/api/v1/books/" + bookId + "/split", Map.of())).get("chapters");
        String first = chapters.get(1).get("id").asText();
        String third = chapters.get(3).get("id").asText();
        assertThat(client.post("/api/v1/books/" + bookId + "/chapters/merge", Map.of("ids", List.of(first, third)))
                .statusCode()).isEqualTo(400);
        assertThat(client.post("/api/v1/books/" + bookId + "/chapters/" + first + "/split", Map.of("offset", 0))
                .statusCode()).isEqualTo(400);
        assertThat(client.post("/api/v1/books/" + bookId + "/chapters/reorder", Map.of("ids", List.of(first)))
                .statusCode()).isEqualTo(400);
        assertThat(client.post("/api/v1/books/" + bookId + "/cleaning/apply", Map.of("lines", List.of(99999)))
                .statusCode()).isEqualTo(400);
        assertThat(client.get("/api/v1/books/" + bookId + "/search?q=").statusCode()).isEqualTo(400);
    }

    @Test
    void millionCharacterBookSearchesUnderHalfSecond() throws Exception {
        var client = bootstrap("reader");
        String bookId = json(client.post("/api/v1/books", Map.of("title", "长篇", "author", ""))).get("id").asText();
        StringBuilder text = new StringBuilder(1_100_000);
        for (int chapter = 1; chapter <= 1000; chapter++) {
            text.append("第").append(chapter).append("章 标题\n");
            text.append("寻常段落文字。".repeat(145)).append('\n');
            if (chapter == 777) text.append("独一无二的密钥词。\n");
        }
        assertThat(text.length()).isGreaterThan(1_000_000);
        var imported = client.upload(bookId, "long.txt", text.toString().getBytes(StandardCharsets.UTF_8), null, false, true);
        assertThat(imported.statusCode()).isEqualTo(200);
        var split = json(client.post("/api/v1/books/" + bookId + "/split", Map.of()));
        assertThat(split.get("count").asInt()).isEqualTo(1000);
        long start = System.nanoTime();
        var found = json(client.get("/api/v1/books/" + bookId + "/search?q=密钥词"));
        long elapsedMillis = (System.nanoTime() - start) / 1_000_000;
        assertThat(found.get("total").asInt()).isEqualTo(1);
        assertThat(found.get("hits").get(0).get("chapterTitle").asText()).isEqualTo("第777章 标题");
        assertThat(elapsedMillis).isLessThan(500);
    }

    @Test
    void epubImportExtractsSpineTextAndSkipsNavigation() throws Exception {
        var client = bootstrap("reader");
        String bookId = json(client.post("/api/v1/books", Map.of("title", "EPUB书", "author", ""))).get("id").asText();
        byte[] epub = sampleEpub();
        var imported = client.upload(bookId, "book.epub", epub, null, false, true);
        assertThat(imported.statusCode()).isEqualTo(200);
        assertThat(json(imported).get("encoding").asText()).isEqualTo("UTF-8");
        assertThat(json(imported).get("filename").asText()).isEqualTo("book.epub");
        String working = Files.readString(DATA.resolve("private/texts/" + bookId + "/working.txt"), StandardCharsets.UTF_8);
        assertThat(working).startsWith("第一章 初见")
                .contains("第二章 重逢").contains("第三章 渡口").contains("第四章 告别")
                .doesNotContain("Table Of Contents").doesNotContain("color:red").doesNotContain("导航目录");
        assertThat(working.indexOf("第二章 重逢")).isGreaterThan(working.indexOf("第一章 初见"));
        assertThat(working.indexOf("第三章 渡口")).isGreaterThan(working.indexOf("第二章 重逢"));
        assertThat(working.indexOf("第四章 告别")).isGreaterThan(working.indexOf("第三章 渡口"));
        assertThat(working.split("第一章 初见", -1).length - 1).isEqualTo(1);
        assertThat(Files.readAllBytes(DATA.resolve("private/texts/" + bookId + "/original.bin"))).isEqualTo(epub);
        var split = json(client.post("/api/v1/books/" + bookId + "/split", Map.of()));
        assertThat(split.get("count").asInt()).isEqualTo(4);
        assertThat(client.upload(bookId, "again.txt", sampleText().getBytes(StandardCharsets.UTF_8), null, true, true)
                .statusCode()).isEqualTo(200);
    }

    @Test
    void brokenEpubIsRejected() throws Exception {
        var client = bootstrap("reader");
        String bookId = json(client.post("/api/v1/books", Map.of("title", "坏EPUB", "author", ""))).get("id").asText();
        var notZip = client.upload(bookId, "bad.epub", "not a zip".getBytes(StandardCharsets.UTF_8), null, false, true);
        assertThat(notZip.statusCode()).isEqualTo(400);
        assertThat(error(notZip).get("errorCode").asText()).isEqualTo("EPUB_INVALID");
        byte[] noContainer = zip(Map.of("mimetype", "application/epub+zip".getBytes(StandardCharsets.UTF_8)));
        var missing = client.upload(bookId, "bad.epub", noContainer, null, false, true);
        assertThat(missing.statusCode()).isEqualTo(400);
        assertThat(error(missing).get("errorCode").asText()).isEqualTo("EPUB_INVALID");
    }

    private static byte[] sampleEpub() throws IOException {
        String body = "翠翠在河边等船。".repeat(10);
        String container = """
                <?xml version="1.0" encoding="UTF-8"?>
                <container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
                  <rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles>
                </container>
                """;
        String opf = """
                <?xml version="1.0" encoding="UTF-8"?>
                <package xmlns="http://www.idpf.org/2007/opf" version="3.0">
                  <manifest>
                    <item id="nav" href="nav.xhtml" media-type="application/xhtml+xml" properties="nav"/>
                    <item id="cover" href="cover.xhtml" media-type="application/xhtml+xml"/>
                    <item id="toc" href="toc.xhtml" media-type="application/xhtml+xml"/>
                    <item id="c1" href="ch1.xhtml" media-type="application/xhtml+xml"/>
                    <item id="c2" href="ch2.xhtml" media-type="application/xhtml+xml"/>
                    <item id="c3" href="text/ch3.xhtml" media-type="application/xhtml+xml"/>
                    <item id="c4" href="%E7%AC%AC%E5%9B%9B%E7%AB%A0.xhtml" media-type="application/xhtml+xml"/>
                  </manifest>
                  <spine>
                    <itemref idref="cover" linear="no"/>
                    <itemref idref="toc"/>
                    <itemref idref="c1"/>
                    <itemref idref="c2"/>
                    <itemref idref="c3"/>
                    <itemref idref="c4"/>
                  </spine>
                </package>
                """;
        String ch1 = "<?xml version=\"1.0\" encoding=\"UTF-8\"?>"
                + "<html xmlns=\"http://www.w3.org/1999/xhtml\"><head><title>第一章 初见</title>"
                + "<style>p{color:red}</style></head><body><h1>第一章 初见</h1><p>" + body + "</p>"
                + "<p>渡船来了。</p></body></html>";
        String ch2 = "<?xml version=\"1.0\" encoding=\"GBK\"?>"
                + "<html xmlns=\"http://www.w3.org/1999/xhtml\"><head><title>第二章 重逢</title></head>"
                + "<body><h1>第二章 重逢</h1><p>" + body + "</p></body></html>";
        String ch3 = "<?xml version=\"1.0\" encoding=\"UTF-8\"?>"
                + "<html xmlns=\"http://www.w3.org/1999/xhtml\"><body><h1>Chapter 3</h1>"
                + "<h1>第三章 渡口</h1><p>" + body + "</p></body></html>";
        String ch4 = "<?xml version=\"1.0\" encoding=\"UTF-8\"?>"
                + "<html xmlns=\"http://www.w3.org/1999/xhtml\"><body><h1>第四章 告别</h1><p>" + body
                + "</p></body></html>";
        String toc = "<?xml version=\"1.0\" encoding=\"UTF-8\"?>"
                + "<html xmlns=\"http://www.w3.org/1999/xhtml\"><body><p>Table Of Contents</p>"
                + "<ul><li>第一章 初见</li><li>第二章 重逢</li><li>第三章 渡口</li><li>第四章 告别</li></ul></body></html>";
        String nav = "<?xml version=\"1.0\" encoding=\"UTF-8\"?>"
                + "<html xmlns=\"http://www.w3.org/1999/xhtml\"><body><nav><p>导航目录</p>"
                + "<ol><li>第一章 初见</li><li>第二章 重逢</li><li>第三章 渡口</li><li>第四章 告别</li></ol></nav></body></html>";
        String cover = "<?xml version=\"1.0\" encoding=\"UTF-8\"?>"
                + "<html xmlns=\"http://www.w3.org/1999/xhtml\"><body><p>封面</p></body></html>";
        Map<String, byte[]> files = new LinkedHashMap<>();
        files.put("mimetype", "application/epub+zip".getBytes(StandardCharsets.UTF_8));
        files.put("META-INF/container.xml", container.getBytes(StandardCharsets.UTF_8));
        files.put("OEBPS/content.opf", opf.getBytes(StandardCharsets.UTF_8));
        files.put("OEBPS/nav.xhtml", nav.getBytes(StandardCharsets.UTF_8));
        files.put("OEBPS/cover.xhtml", cover.getBytes(StandardCharsets.UTF_8));
        files.put("OEBPS/toc.xhtml", toc.getBytes(StandardCharsets.UTF_8));
        files.put("OEBPS/ch1.xhtml", ch1.getBytes(StandardCharsets.UTF_8));
        files.put("OEBPS/ch2.xhtml", ch2.getBytes(Charset.forName("GBK")));
        files.put("OEBPS/text/ch3.xhtml", ch3.getBytes(StandardCharsets.UTF_8));
        files.put("OEBPS/第四章.xhtml", ch4.getBytes(StandardCharsets.UTF_8));
        return zip(files);
    }

    private static byte[] zip(Map<String, byte[]> files) throws IOException {
        var out = new ByteArrayOutputStream();
        try (var zip = new java.util.zip.ZipOutputStream(out, StandardCharsets.UTF_8)) {
            for (var entry : files.entrySet()) {
                zip.putNextEntry(new java.util.zip.ZipEntry(entry.getKey()));
                zip.write(entry.getValue());
                zip.closeEntry();
            }
        }
        return out.toByteArray();
    }

    private Client bootstrap(String username) throws Exception {
        var client = new Client();
        assertThat(client.post("/api/v1/auth/register", Map.of("username", username, "password", PASSWORD)).statusCode())
                .isEqualTo(201);
        return client;
    }

    private JsonNode json(HttpResponse<String> response) throws Exception {
        return mapper.readTree(response.body()).path("data");
    }

    private JsonNode error(HttpResponse<String> response) throws Exception {
        return mapper.readTree(response.body());
    }

    private static Path temporaryDirectory() {
        try {
            return Files.createTempDirectory("cliff-manuscript-test-");
        } catch (IOException exception) {
            throw new ExceptionInInitializerError(exception);
        }
    }

    private class Client {
        final CookieManager cookies = new CookieManager(null, CookiePolicy.ACCEPT_ALL);
        final HttpClient http = HttpClient.newBuilder()
                .cookieHandler(cookies).connectTimeout(Duration.ofSeconds(10)).build();

        HttpResponse<String> get(String path) throws Exception {
            return http.send(HttpRequest.newBuilder(uri(path)).timeout(Duration.ofSeconds(30)).GET().build(),
                    HttpResponse.BodyHandlers.ofString());
        }

        HttpResponse<String> post(String path, Object body) throws Exception {
            return send(withCsrf(HttpRequest.newBuilder(uri(path)))
                    .header("Content-Type", "application/json")
                    .POST(HttpRequest.BodyPublishers.ofString(mapper.writeValueAsString(body))).build());
        }

        HttpResponse<String> patch(String path, Object body) throws Exception {
            return send(withCsrf(HttpRequest.newBuilder(uri(path)))
                    .header("Content-Type", "application/json")
                    .method("PATCH", HttpRequest.BodyPublishers.ofString(mapper.writeValueAsString(body))).build());
        }

        HttpResponse<String> delete(String path) throws Exception {
            return send(withCsrf(HttpRequest.newBuilder(uri(path))).DELETE().build());
        }

        HttpResponse<String> upload(String bookId, String filename, byte[] bytes, String encoding,
                                    boolean replace, boolean withCsrf) throws Exception {
            String boundary = "----cliff-test-boundary";
            var body = new ByteArrayOutputStream();
            if (encoding != null) {
                body.write(("--" + boundary + "\r\nContent-Disposition: form-data; name=\"encoding\"\r\n\r\n"
                        + encoding + "\r\n").getBytes(StandardCharsets.UTF_8));
            }
            if (replace) {
                body.write(("--" + boundary + "\r\nContent-Disposition: form-data; name=\"replace\"\r\n\r\ntrue\r\n")
                        .getBytes(StandardCharsets.UTF_8));
            }
            body.write(("--" + boundary + "\r\nContent-Disposition: form-data; name=\"file\"; filename=\""
                    + filename + "\"\r\nContent-Type: application/octet-stream\r\n\r\n")
                    .getBytes(StandardCharsets.UTF_8));
            body.write(bytes);
            body.write(("\r\n--" + boundary + "--\r\n").getBytes(StandardCharsets.UTF_8));
            var builder = HttpRequest.newBuilder(uri("/api/v1/books/" + bookId + "/import"))
                    .timeout(Duration.ofSeconds(60))
                    .header("Content-Type", "multipart/form-data; boundary=" + boundary);
            if (withCsrf) builder.header("X-CSRF-TOKEN", csrf());
            return send(builder.POST(HttpRequest.BodyPublishers.ofByteArray(body.toByteArray())).build());
        }

        private HttpRequest.Builder withCsrf(HttpRequest.Builder builder) throws Exception {
            return builder.header("X-CSRF-TOKEN", csrf());
        }

        private String csrf() throws Exception {
            return json(get("/api/v1/auth/csrf")).get("token").asText();
        }

        private HttpResponse<String> send(HttpRequest request) {
            try {
                return http.send(request, HttpResponse.BodyHandlers.ofString());
            } catch (Exception exception) {
                throw new RuntimeException(exception);
            }
        }

        URI uri(String path) {
            return URI.create("http://127.0.0.1:" + port + path);
        }
    }
}