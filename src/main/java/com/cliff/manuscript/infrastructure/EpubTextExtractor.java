package com.cliff.manuscript.infrastructure;

import com.cliff.common.api.ApiException;
import com.cliff.manuscript.domain.TextDecoding;
import java.io.ByteArrayInputStream;
import java.io.IOException;
import java.io.StringReader;
import java.net.URLDecoder;
import java.nio.charset.Charset;
import java.nio.charset.StandardCharsets;
import java.util.ArrayDeque;
import java.util.ArrayList;
import java.util.Deque;
import java.util.HashMap;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Set;
import java.util.regex.Matcher;
import java.util.regex.Pattern;
import java.util.zip.ZipEntry;
import java.util.zip.ZipInputStream;
import javax.swing.text.MutableAttributeSet;
import javax.swing.text.html.HTML;
import javax.swing.text.html.HTMLEditorKit;
import javax.swing.text.html.parser.ParserDelegator;
import javax.xml.parsers.DocumentBuilderFactory;
import org.springframework.http.HttpStatus;
import org.w3c.dom.Element;
import org.w3c.dom.NodeList;
import org.xml.sax.InputSource;

public final class EpubTextExtractor {
    private static final long MAX_UNCOMPRESSED_BYTES = 64L * 1024 * 1024;
    private static final int MAX_ENTRIES = 5000;
    private static final int MIN_DOCUMENT_CHARS = 50;
    private static final Pattern CHAPTER_LABEL = Pattern.compile("^chapter\\s*\\d+\\s*[-–—:.、]?\\s*",
            Pattern.CASE_INSENSITIVE);
    private static final Pattern XML_ENCODING = Pattern.compile("encoding=[\"']([\\w-]+)[\"']",
            Pattern.CASE_INSENSITIVE);
    private static final Pattern META_CHARSET = Pattern.compile("charset=[\"']?([\\w-]+)",
            Pattern.CASE_INSENSITIVE);
    private static final Set<String> BLOCK_TAGS = Set.of("p", "div", "br", "hr", "h1", "h2", "h3", "h4", "h5",
            "h6", "li", "ul", "ol", "tr", "table", "blockquote", "section", "article", "header", "footer", "title");

    private EpubTextExtractor() { }

    public static String extract(byte[] bytes) {
        Map<String, byte[]> entries = readEntries(bytes);
        String opfPath = locateOpf(entries);
        List<String> documents = spineDocuments(entries, opfPath);
        List<String> parts = new ArrayList<>();
        for (String path : documents) {
            byte[] raw = entries.get(path);
            if (raw == null) continue;
            String part = extractDocument(new String(raw, sniffCharset(raw)));
            if (part != null) parts.add(part);
        }
        String text = String.join("\n\n", parts);
        if (text.isBlank()) {
            throw invalid("EPUB 中没有可提取的正文");
        }
        return text;
    }

    private static Map<String, byte[]> readEntries(byte[] bytes) {
        Map<String, byte[]> entries = new HashMap<>();
        long total = 0;
        try (ZipInputStream zip = new ZipInputStream(new ByteArrayInputStream(bytes), StandardCharsets.UTF_8)) {
            ZipEntry entry;
            while ((entry = zip.getNextEntry()) != null) {
                if (entry.isDirectory()) continue;
                if (entries.size() >= MAX_ENTRIES) throw invalid("EPUB 内部文件数量异常");
                byte[] data = zip.readAllBytes();
                total += data.length;
                if (total > MAX_UNCOMPRESSED_BYTES) {
                    throw new ApiException(HttpStatus.PAYLOAD_TOO_LARGE, "FILE_TOO_LARGE", "EPUB 解压后内容超过上限");
                }
                entries.put(entry.getName(), data);
            }
        } catch (IOException exception) {
            throw invalid("EPUB 文件无法解析，请确认文件完整");
        }
        if (entries.isEmpty()) throw invalid("EPUB 文件无法解析，请确认文件完整");
        return entries;
    }

    private static String locateOpf(Map<String, byte[]> entries) {
        byte[] container = entries.get("META-INF/container.xml");
        if (container == null) throw invalid("EPUB 缺少 META-INF/container.xml");
        Element root = parseXml(container);
        NodeList rootfiles = root.getElementsByTagNameNS("*", "rootfile");
        for (int i = 0; i < rootfiles.getLength(); i++) {
            String path = ((Element) rootfiles.item(i)).getAttribute("full-path");
            if (!path.isBlank() && entries.containsKey(path)) return path;
        }
        throw invalid("EPUB 缺少有效的 OPF 清单");
    }

    private static List<String> spineDocuments(Map<String, byte[]> entries, String opfPath) {
        Element root = parseXml(entries.get(opfPath));
        Map<String, String[]> manifest = new LinkedHashMap<>();
        NodeList items = root.getElementsByTagNameNS("*", "item");
        for (int i = 0; i < items.getLength(); i++) {
            Element item = (Element) items.item(i);
            manifest.put(item.getAttribute("id"), new String[]{
                    item.getAttribute("href"), item.getAttribute("media-type"), item.getAttribute("properties")});
        }
        List<String> documents = new ArrayList<>();
        NodeList refs = root.getElementsByTagNameNS("*", "itemref");
        for (int i = 0; i < refs.getLength(); i++) {
            Element ref = (Element) refs.item(i);
            if ("no".equalsIgnoreCase(ref.getAttribute("linear"))) continue;
            String[] item = manifest.get(ref.getAttribute("idref"));
            if (item == null || item[0].isBlank()) continue;
            if (item[2].contains("nav")) continue;
            String type = item[1].toLowerCase(Locale.ROOT);
            String href = item[0].toLowerCase(Locale.ROOT);
            boolean html = type.contains("xhtml") || type.contains("html")
                    || href.endsWith(".xhtml") || href.endsWith(".html") || href.endsWith(".htm");
            if (!html) continue;
            documents.add(resolveHref(opfPath, item[0]));
        }
        if (documents.isEmpty()) throw invalid("EPUB spine 中没有正文章节");
        return documents;
    }

    private static String resolveHref(String opfPath, String href) {
        String path = href.contains("%") ? URLDecoder.decode(href.replace("+", "%2B"), StandardCharsets.UTF_8) : href;
        int fragment = path.indexOf('#');
        if (fragment >= 0) path = path.substring(0, fragment);
        int slash = opfPath.lastIndexOf('/');
        String directory = slash < 0 ? "" : opfPath.substring(0, slash + 1);
        Deque<String> parts = new ArrayDeque<>();
        for (String segment : (directory + path).split("/")) {
            if (segment.isEmpty() || segment.equals(".")) continue;
            if (segment.equals("..")) {
                if (!parts.isEmpty()) parts.removeLast();
            } else {
                parts.addLast(segment);
            }
        }
        return String.join("/", parts);
    }

    private static Element parseXml(byte[] bytes) {
        try {
            DocumentBuilderFactory factory = DocumentBuilderFactory.newInstance();
            factory.setNamespaceAware(true);
            factory.setFeature("http://apache.org/xml/features/disallow-doctype-decl", true);
            factory.setFeature("http://xml.org/sax/features/external-general-entities", false);
            factory.setFeature("http://xml.org/sax/features/external-parameter-entities", false);
            factory.setXIncludeAware(false);
            factory.setExpandEntityReferences(false);
            return factory.newDocumentBuilder().parse(new InputSource(new ByteArrayInputStream(bytes)))
                    .getDocumentElement();
        } catch (Exception exception) {
            throw invalid("EPUB 内部 XML 无法解析");
        }
    }

    private static Charset sniffCharset(byte[] bytes) {
        String head = new String(bytes, 0, Math.min(bytes.length, 512), StandardCharsets.ISO_8859_1);
        Matcher matcher = XML_ENCODING.matcher(head);
        if (!matcher.find()) {
            matcher = META_CHARSET.matcher(head);
            if (!matcher.find()) return StandardCharsets.UTF_8;
        }
        try {
            Charset charset = Charset.forName(matcher.group(1));
            String name = charset.name();
            if (name.equals("UTF-8") || name.equals("GBK") || name.equals("GB18030")) return charset;
        } catch (IllegalArgumentException ignored) {
            // 未识别的声明按 UTF-8 处理
        }
        return StandardCharsets.UTF_8;
    }

    private static String extractDocument(String html) {
        String cleaned = html.replaceAll("<\\?[\\s\\S]*?\\?>", "");
        StringBuilder raw = new StringBuilder();
        try {
            new ParserDelegator().parse(new StringReader(cleaned), new HTMLEditorKit.ParserCallback() {
                private int skipped;

                @Override
                public void handleText(char[] data, int pos) {
                    if (skipped == 0) raw.append(data);
                }

                @Override
                public void handleStartTag(HTML.Tag tag, MutableAttributeSet attributes, int pos) {
                    String name = tag.toString();
                    if (name.equals("script") || name.equals("style")) skipped++;
                    else if (BLOCK_TAGS.contains(name)) raw.append('\n');
                }

                @Override
                public void handleEndTag(HTML.Tag tag, int pos) {
                    String name = tag.toString();
                    if (name.equals("script") || name.equals("style")) skipped = Math.max(0, skipped - 1);
                    else if (BLOCK_TAGS.contains(name)) raw.append('\n');
                }

                @Override
                public void handleSimpleTag(HTML.Tag tag, MutableAttributeSet attributes, int pos) {
                    if (BLOCK_TAGS.contains(tag.toString())) raw.append('\n');
                }
            }, true);
        } catch (IOException exception) {
            throw invalid("EPUB 章节内容无法解析");
        }
        List<String> lines = new ArrayList<>(raw.toString().replace('\u00A0', ' ').lines()
                .map(String::strip).filter(line -> !line.isEmpty()).toList());
        if (lines.isEmpty()) return null;
        String first = lines.get(0);
        if (first.equalsIgnoreCase("Table Of Contents") || first.equalsIgnoreCase("Contents")
                || first.equals("目录") || first.equals("目 录")) {
            return null;
        }
        Matcher label = CHAPTER_LABEL.matcher(first);
        if (label.find()) {
            String rest = first.substring(label.end()).strip();
            if (rest.isEmpty()) lines.remove(0);
            else lines.set(0, rest);
        }
        if (lines.size() >= 2 && lines.get(0).equals(lines.get(1))) lines.remove(1);
        if (lines.isEmpty()) return null;
        String text = String.join("\n", lines);
        if (TextDecoding.countCharacters(text) < MIN_DOCUMENT_CHARS) return null;
        return text;
    }

    private static ApiException invalid(String message) {
        return new ApiException(HttpStatus.BAD_REQUEST, "EPUB_INVALID", message);
    }
}