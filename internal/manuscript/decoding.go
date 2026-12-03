package manuscript

import (
	"bytes"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"

	"cliff/internal/httpx"
)

var supportedEncodings = map[string]bool{"UTF-8": true, "GBK": true, "GB18030": true}

func countCharacters(text string) int {
	count := 0
	for _, r := range text {
		if !unicode.IsSpace(r) {
			count++
		}
	}
	return count
}

func normalizeText(text string) string {
	stripped := strings.TrimPrefix(text, "\uFEFF")
	return strings.ReplaceAll(strings.ReplaceAll(stripped, "\r\n", "\n"), "\r", "\n")
}

func detectEncoding(data []byte, requested string) (string, error) {
	if strings.TrimSpace(requested) != "" {
		charset := normalizeCharsetName(requested)
		if charset == "" {
			return "", httpx.BadRequest("UNSUPPORTED_ENCODING", "仅支持 UTF-8、GBK、GB18030")
		}
		return charset, nil
	}
	if utf8.Valid(data) {
		return "UTF-8", nil
	}
	if _, err := decodeText(data, "GB18030"); err == nil {
		return "GB18030", nil
	}
	return "", httpx.BadRequest("ENCODING_UNKNOWN", "无法识别文件编码，请手动指定后重试")
}

func decodeText(data []byte, charset string) (string, error) {
	switch charset {
	case "UTF-8":
		if !utf8.Valid(data) {
			return "", httpx.BadRequest("ENCODING_MISMATCH", "文件内容与所选编码不符，请更换编码")
		}
		return string(data), nil
	case "GBK":
		return decodeSimplified(data, simplifiedchinese.GBK.NewDecoder())
	case "GB18030":
		return decodeSimplified(data, simplifiedchinese.GB18030.NewDecoder())
	}
	return "", httpx.BadRequest("UNSUPPORTED_ENCODING", "仅支持 UTF-8、GBK、GB18030")
}

func decodeSimplified(data []byte, decoder transform.Transformer) (string, error) {
	output, _, err := transform.Bytes(decoder, data)
	if err != nil || bytes.ContainsRune(output, utf8.RuneError) {
		return "", httpx.BadRequest("ENCODING_MISMATCH", "文件内容与所选编码不符，请更换编码")
	}
	return string(output), nil
}

// decodeLenient 用于 EPUB 内部声明编码的内容，与旧实现一样允许替换无法解码的字节。
func decodeLenient(data []byte, charset string) string {
	if charset == "GBK" || charset == "GB18030" {
		decoder := simplifiedchinese.GBK.NewDecoder()
		if charset == "GB18030" {
			decoder = simplifiedchinese.GB18030.NewDecoder()
		}
		if output, _, err := transform.Bytes(decoder, data); err == nil {
			return string(output)
		}
	}
	return string(data)
}

func normalizeCharsetName(name string) string {
	switch strings.ToUpper(strings.TrimSpace(name)) {
	case "UTF-8", "UTF8":
		return "UTF-8"
	case "GBK":
		return "GBK"
	case "GB18030":
		return "GB18030"
	}
	return ""
}
