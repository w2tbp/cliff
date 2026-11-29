package com.cliff.ai.domain;

import com.cliff.common.api.ApiException;
import java.net.InetAddress;
import java.net.URI;
import java.net.URISyntaxException;
import java.net.UnknownHostException;
import java.util.Locale;
import org.springframework.http.HttpStatus;

public class ModelEndpointGuard {
    @FunctionalInterface
    public interface Resolver {
        InetAddress[] resolve(String host) throws UnknownHostException;
    }

    private final Resolver resolver;
    private final boolean allowInsecure;

    public ModelEndpointGuard(Resolver resolver, boolean allowInsecure) {
        this.resolver = resolver;
        this.allowInsecure = allowInsecure;
    }

    public URI validate(String rawUrl) {
        URI uri;
        try {
            uri = new URI(rawUrl == null ? "" : rawUrl.strip());
        } catch (URISyntaxException exception) {
            throw invalid("Base URL 格式不正确");
        }
        String scheme = uri.getScheme() == null ? "" : uri.getScheme().toLowerCase(Locale.ROOT);
        boolean https = scheme.equals("https");
        if (!https && !(allowInsecure && scheme.equals("http"))) {
            throw invalid("Base URL 仅允许 HTTPS");
        }
        if (uri.getHost() == null || uri.getHost().isBlank()) {
            throw invalid("Base URL 缺少主机名");
        }
        if (uri.getUserInfo() != null) {
            throw invalid("Base URL 不允许内嵌账号凭据");
        }
        InetAddress[] addresses;
        try {
            addresses = resolver.resolve(uri.getHost());
        } catch (UnknownHostException exception) {
            throw invalid("Base URL 主机无法解析");
        }
        if (addresses.length == 0) {
            throw invalid("Base URL 主机无法解析");
        }
        for (InetAddress address : addresses) {
            if (blocked(address)) {
                throw new ApiException(HttpStatus.BAD_REQUEST, "SSRF_BLOCKED", "Base URL 指向被禁止的地址");
            }
        }
        return uri;
    }

    private boolean blocked(InetAddress address) {
        if (address.isAnyLocalAddress() || address.isLoopbackAddress() || address.isLinkLocalAddress()
                || address.isSiteLocalAddress() || address.isMulticastAddress()) {
            return true;
        }
        byte[] bytes = address.getAddress();
        if (bytes.length == 4) {
            int first = bytes[0] & 0xff;
            int second = bytes[1] & 0xff;
            return first == 100 && second >= 64 && second <= 127;
        }
        return (bytes[0] & 0xfe) == 0xfc;
    }

    private ApiException invalid(String message) {
        return new ApiException(HttpStatus.BAD_REQUEST, "INVALID_BASE_URL", message);
    }
}
