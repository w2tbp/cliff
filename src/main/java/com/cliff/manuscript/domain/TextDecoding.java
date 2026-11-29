package com.cliff.manuscript.domain;

import com.cliff.common.api.ApiException;
import java.nio.ByteBuffer;
import java.nio.charset.CharacterCodingException;
import java.nio.charset.Charset;
import java.nio.charset.CharsetDecoder;
import java.nio.charset.CodingErrorAction;
import java.nio.charset.StandardCharsets;
import java.util.List;
import java.util.Locale;
import org.springframework.http.HttpStatus;

public final class TextDecoding {
    private static final List<String> SUPPORTED_ENCODINGS = List.of("UTF-8", "GB18030", "GBK");

    private TextDecoding() {
    }

    public static int countCharacters(String text) {
        return (int) text.chars().filter(c -> !Character.isWhitespace(c)).count();
    }

    public static String detectEncoding(byte[] bytes, String requested) {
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

    public static String decode(byte[] bytes, String charset) {
        CharsetDecoder decoder = Charset.forName(charset).newDecoder()
                .onMalformedInput(CodingErrorAction.REPORT)
                .onUnmappableCharacter(CodingErrorAction.REPORT);
        try {
            return decoder.decode(ByteBuffer.wrap(bytes)).toString();
        } catch (CharacterCodingException exception) {
            throw new ApiException(HttpStatus.BAD_REQUEST, "ENCODING_MISMATCH", "文件内容与所选编码不符，请更换编码");
        }
    }

    public static String normalize(String text) {
        String stripped = text.startsWith("\uFEFF") ? text.substring(1) : text;
        return stripped.replace("\r\n", "\n").replace('\r', '\n');
    }

    private static boolean decodable(byte[] bytes, Charset charset) {
        try {
            decode(bytes, charset.name());
            return true;
        } catch (ApiException exception) {
            return false;
        }
    }
}
