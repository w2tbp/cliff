package com.cliff.ai.domain;

import com.cliff.common.api.ApiException;
import java.net.InetAddress;
import java.net.UnknownHostException;
import java.util.Map;
import org.junit.jupiter.api.Test;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

class ModelEndpointGuardTest {
    private static final Map<String, String[]> HOSTS = Map.ofEntries(
            Map.entry("public.test", new String[] {"93.184.216.34"}),
            Map.entry("loopback4.test", new String[] {"127.0.0.1"}),
            Map.entry("loopback6.test", new String[] {"::1"}),
            Map.entry("private10.test", new String[] {"10.0.0.1"}),
            Map.entry("private172.test", new String[] {"172.16.0.1"}),
            Map.entry("private192.test", new String[] {"192.168.1.1"}),
            Map.entry("metadata.test", new String[] {"169.254.169.254"}),
            Map.entry("anylocal.test", new String[] {"0.0.0.0"}),
            Map.entry("multicast.test", new String[] {"224.0.0.1"}),
            Map.entry("cgnat.test", new String[] {"100.64.0.1"}),
            Map.entry("cgnatEdge.test", new String[] {"100.127.255.255"}),
            Map.entry("ula.test", new String[] {"fc00::1"}),
            Map.entry("ulaFd.test", new String[] {"fd12:3456::1"}),
            Map.entry("mixed.test", new String[] {"93.184.216.34", "127.0.0.1"}),
            Map.entry("belowCgnat.test", new String[] {"100.63.255.255"}),
            Map.entry("aboveCgnat.test", new String[] {"100.128.0.1"}));

    private final ModelEndpointGuard guard = new ModelEndpointGuard(ModelEndpointGuardTest::resolve, false);

    private static InetAddress[] resolve(String host) throws UnknownHostException {
        String[] addresses = HOSTS.get(host);
        if (addresses == null) throw new UnknownHostException(host);
        InetAddress[] resolved = new InetAddress[addresses.length];
        for (int index = 0; index < addresses.length; index++) {
            try {
                resolved[index] = InetAddress.getByName(addresses[index]);
            } catch (UnknownHostException exception) {
                throw new IllegalStateException(exception);
            }
        }
        return resolved;
    }

    @Test
    void allowsPublicHttps() {
        assertThat(guard.validate("https://public.test/v1").getHost()).isEqualTo("public.test");
        assertThat(guard.validate("https://belowCgnat.test").getHost()).isEqualTo("belowCgnat.test");
        assertThat(guard.validate("https://aboveCgnat.test").getHost()).isEqualTo("aboveCgnat.test");
    }

    @Test
    void rejectsNonHttpsSchemes() {
        for (String url : new String[] {"http://public.test", "ftp://public.test", "public.test", ""}) {
            assertThatThrownBy(() -> guard.validate(url))
                    .isInstanceOfSatisfying(ApiException.class,
                            exception -> assertThat(exception.code()).isEqualTo("INVALID_BASE_URL"));
        }
    }

    @Test
    void rejectsMalformedMissingHostAndUserinfo() {
        for (String url : new String[] {"https://exa mple.com", "https:///path", "https://user:pass@public.test"}) {
            assertThatThrownBy(() -> guard.validate(url))
                    .isInstanceOfSatisfying(ApiException.class,
                            exception -> assertThat(exception.code()).isEqualTo("INVALID_BASE_URL"));
        }
    }

    @Test
    void rejectsUnresolvableHost() {
        assertThatThrownBy(() -> guard.validate("https://unknown.test"))
                .isInstanceOfSatisfying(ApiException.class,
                        exception -> assertThat(exception.code()).isEqualTo("INVALID_BASE_URL"));
    }

    @Test
    void blocksInternalAndReservedAddresses() {
        for (String host : new String[] {"loopback4.test", "loopback6.test", "private10.test", "private172.test",
                "private192.test", "metadata.test", "anylocal.test", "multicast.test", "cgnat.test", "cgnatEdge.test",
                "ula.test", "ulaFd.test", "mixed.test"}) {
            assertThatThrownBy(() -> guard.validate("https://" + host))
                    .isInstanceOfSatisfying(ApiException.class,
                            exception -> assertThat(exception.code()).isEqualTo("SSRF_BLOCKED"));
        }
    }

    @Test
    void allowInsecureOnlyRelaxesSchemeNotAddressRules() {
        var relaxed = new ModelEndpointGuard(ModelEndpointGuardTest::resolve, true);
        assertThat(relaxed.validate("http://public.test").getScheme()).isEqualTo("http");
        assertThatThrownBy(() -> relaxed.validate("http://loopback4.test"))
                .isInstanceOfSatisfying(ApiException.class,
                        exception -> assertThat(exception.code()).isEqualTo("SSRF_BLOCKED"));
    }
}