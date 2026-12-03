package manuscript

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"html"
	"io"
	"net/url"
	"path"
	"regexp"
	"strings"

	"cliff/internal/httpx"
)

const (
	maxEpubEntries      = 5000
	maxEpubUncompressed = 64 << 20
	minDocumentChars    = 50
)

var (
	chapterLabelPattern = regexp.MustCompile(`(?i)^chapter\s*\d+\s*[-–—:.、]?\s*`)
	xmlEncodingPattern  = regexp.MustCompile(`(?i)encoding=["']([\w-]+)["']`)
	metaCharsetPattern  = regexp.MustCompile(`(?i)charset=["']?([\w-]+)`)
	processingInstr     = regexp.MustCompile(`(?s)<\?.*?\?>`)
	blockTags           = map[string]bool{
		"p": true, "div": true, "br": true, "hr": true, "h1": true, "h2": true, "h3": true,
		"h4": true, "h5": true, "h6": true, "li": true, "ul": true, "ol": true, "tr": true,
		"table": true, "blockquote": true, "section": true, "article": true, "header": true,
		"footer": true, "title": true,
	}
)

type containerDocument struct {
	Rootfiles []struct {
		FullPath string `xml:"full-path,attr"`
	} `xml:"rootfiles>rootfile"`
}

type packageDocument struct {
	Items []struct {
		ID         string `xml:"id,attr"`
		Href       string `xml:"href,attr"`
		MediaType  string `xml:"media-type,attr"`
		Properties string `xml:"properties,attr"`
	} `xml:"manifest>item"`
	Refs []struct {
		IDRef  string `xml:"idref,attr"`
		Linear string `xml:"linear,attr"`
	} `xml:"spine>itemref"`
}

func extractEpub(data []byte) (string, error) {
	entries, err := readEpubEntries(data)
	if err != nil {
		return "", err
	}
	opfPath, err := locateOPF(entries)
	if err != nil {
		return "", err
	}
	documents, err := spineDocuments(entries, opfPath)
	if err != nil {
		return "", err
	}
	parts := make([]string, 0, len(documents))
	for _, name := range documents {
		raw, ok := entries[name]
		if !ok {
			continue
		}
		part := extractDocument(decodeLenient(raw, sniffCharset(raw)))
		if part != "" {
			parts = append(parts, part)
		}
	}
	text := strings.Join(parts, "\n\n")
	if strings.TrimSpace(text) == "" {
		return "", epubInvalid("EPUB 中没有可提取的正文")
	}
	return text, nil
}

func readEpubEntries(data []byte) (map[string][]byte, error) {
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, epubInvalid("EPUB 文件无法解析，请确认文件完整")
	}
	entries := make(map[string][]byte)
	total := 0
	for _, file := range reader.File {
		if file.FileInfo().IsDir() {
			continue
		}
		if len(entries) >= maxEpubEntries {
			return nil, epubInvalid("EPUB 内部文件数量异常")
		}
		remaining := maxEpubUncompressed - total
		if remaining <= 0 || file.UncompressedSize64 > uint64(remaining) {
			return nil, epubTooLarge()
		}
		stream, err := file.Open()
		if err != nil {
			return nil, epubInvalid("EPUB 文件无法解析，请确认文件完整")
		}
		content, readErr := io.ReadAll(io.LimitReader(stream, int64(remaining)+1))
		stream.Close()
		if readErr != nil {
			return nil, epubInvalid("EPUB 文件无法解析，请确认文件完整")
		}
		if len(content) > remaining {
			return nil, epubTooLarge()
		}
		total += len(content)
		entries[file.Name] = content
	}
	if len(entries) == 0 {
		return nil, epubInvalid("EPUB 文件无法解析，请确认文件完整")
	}
	return entries, nil
}

func locateOPF(entries map[string][]byte) (string, error) {
	container, ok := entries["META-INF/container.xml"]
	if !ok {
		return "", epubInvalid("EPUB 缺少 META-INF/container.xml")
	}
	var document containerDocument
	if err := parseXML(container, &document); err != nil {
		return "", epubInvalid("EPUB 内部 XML 无法解析")
	}
	for _, rootfile := range document.Rootfiles {
		if path := strings.TrimSpace(rootfile.FullPath); path != "" {
			if _, ok := entries[path]; ok {
				return path, nil
			}
		}
	}
	return "", epubInvalid("EPUB 缺少有效的 OPF 清单")
}

func spineDocuments(entries map[string][]byte, opfPath string) ([]string, error) {
	var document packageDocument
	if err := parseXML(entries[opfPath], &document); err != nil {
		return nil, epubInvalid("EPUB 内部 XML 无法解析")
	}
	type manifestItem struct {
		href       string
		mediaType  string
		properties string
	}
	manifest := make(map[string]manifestItem, len(document.Items))
	for _, item := range document.Items {
		manifest[item.ID] = manifestItem{item.Href, item.MediaType, item.Properties}
	}
	documents := make([]string, 0, len(document.Refs))
	for _, ref := range document.Refs {
		if strings.EqualFold(ref.Linear, "no") {
			continue
		}
		item, ok := manifest[ref.IDRef]
		if !ok || strings.TrimSpace(item.href) == "" {
			continue
		}
		if strings.Contains(item.properties, "nav") {
			continue
		}
		mediaType := strings.ToLower(item.mediaType)
		href := strings.ToLower(item.href)
		isHTML := strings.Contains(mediaType, "xhtml") || strings.Contains(mediaType, "html") ||
			strings.HasSuffix(href, ".xhtml") || strings.HasSuffix(href, ".html") || strings.HasSuffix(href, ".htm")
		if !isHTML {
			continue
		}
		documents = append(documents, resolveHref(opfPath, item.href))
	}
	if len(documents) == 0 {
		return nil, epubInvalid("EPUB spine 中没有正文章节")
	}
	return documents, nil
}

func resolveHref(opfPath, href string) string {
	target := href
	if strings.Contains(target, "%") {
		escaped := strings.ReplaceAll(target, "+", "%2B")
		if decoded, err := url.PathUnescape(escaped); err == nil {
			target = decoded
		}
	}
	if fragment := strings.IndexByte(target, '#'); fragment >= 0 {
		target = target[:fragment]
	}
	directory := path.Dir(opfPath)
	if directory == "." {
		directory = ""
	}
	return strings.TrimPrefix(path.Clean(path.Join(directory, target)), "/")
}

// extractDocument 从 XHTML 中提取正文；目录页、装饰章节返回空串。
func extractDocument(document string) string {
	withoutPI := processingInstr.ReplaceAllString(document, "")
	var raw strings.Builder
	skipDepth := 0
	for index := 0; index < len(withoutPI); {
		if withoutPI[index] != '<' {
			if skipDepth == 0 {
				raw.WriteByte(withoutPI[index])
			}
			index++
			continue
		}
		if strings.HasPrefix(withoutPI[index:], "<!--") {
			end := strings.Index(withoutPI[index+4:], "-->")
			if end < 0 {
				break
			}
			index += 4 + end + 3
			continue
		}
		end := strings.IndexByte(withoutPI[index:], '>')
		if end < 0 {
			break
		}
		tag := withoutPI[index+1 : index+end]
		index += end + 1
		name := tagName(tag)
		closing := strings.HasPrefix(strings.TrimSpace(tag), "/")
		selfClosing := strings.HasSuffix(strings.TrimSpace(tag), "/")
		if name == "script" || name == "style" {
			if closing {
				if skipDepth > 0 {
					skipDepth--
				}
			} else if !selfClosing {
				skipDepth++
			}
			continue
		}
		if skipDepth > 0 {
			continue
		}
		if blockTags[name] {
			raw.WriteByte('\n')
		}
	}

	text := html.UnescapeString(strings.ReplaceAll(raw.String(), "\u00A0", " "))
	lines := make([]string, 0)
	for _, line := range strings.Split(text, "\n") {
		if stripped := strings.TrimSpace(line); stripped != "" {
			lines = append(lines, stripped)
		}
	}
	if len(lines) == 0 {
		return ""
	}
	first := lines[0]
	if strings.EqualFold(first, "Table Of Contents") || strings.EqualFold(first, "Contents") ||
		first == "目录" || first == "目 录" {
		return ""
	}
	if location := chapterLabelPattern.FindStringIndex(first); location != nil && location[0] == 0 {
		rest := strings.TrimSpace(first[location[1]:])
		if rest == "" {
			lines = lines[1:]
		} else {
			lines[0] = rest
		}
	}
	if len(lines) >= 2 && lines[0] == lines[1] {
		lines = append(lines[:1], lines[2:]...)
	}
	if len(lines) == 0 {
		return ""
	}
	text = strings.Join(lines, "\n")
	if countCharacters(text) < minDocumentChars {
		return ""
	}
	return text
}

func tagName(tag string) string {
	tag = strings.TrimPrefix(strings.TrimSpace(tag), "/")
	if end := strings.IndexAny(tag, " \t\r\n/>"); end >= 0 {
		tag = tag[:end]
	}
	return strings.ToLower(tag)
}

func sniffCharset(data []byte) string {
	head := string(data[:min(512, len(data))])
	match := xmlEncodingPattern.FindStringSubmatch(head)
	if match == nil {
		match = metaCharsetPattern.FindStringSubmatch(head)
	}
	if match == nil {
		return "UTF-8"
	}
	if charset := normalizeCharsetName(match[1]); charset != "" {
		return charset
	}
	return "UTF-8"
}

func parseXML(data []byte, target any) error {
	decoder := xml.NewDecoder(bytes.NewReader(data))
	decoder.CharsetReader = func(charset string, input io.Reader) (io.Reader, error) {
		raw, err := io.ReadAll(input)
		if err != nil {
			return nil, err
		}
		decoded := "UTF-8"
		if normalized := normalizeCharsetName(charset); normalized != "" {
			decoded = normalized
		}
		return strings.NewReader(decodeLenient(raw, decoded)), nil
	}
	return decoder.Decode(target)
}

func epubInvalid(message string) error {
	return httpx.BadRequest("EPUB_INVALID", message)
}

func epubTooLarge() error {
	return httpx.New(413, "FILE_TOO_LARGE", "EPUB 解压后内容超过上限")
}
