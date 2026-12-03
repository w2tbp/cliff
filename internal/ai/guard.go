package ai

import (
	"context"
	"net"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"cliff/internal/httpx"
)

type resolver func(ctx context.Context, host string) ([]netip.Addr, error)

// EndpointGuard 是模型 baseUrl 的 SSRF 防线：仅 HTTPS、禁止凭据/重定向目标，
// 并在保存与每次调用前解析主机，拒绝回环、内网、链路本地等地址。
// 测试通过显式主机白名单注入豁免，不提供生产降级开关。
type EndpointGuard struct {
	resolve resolver
	allow   map[string]struct{}
}

func NewEndpointGuard() *EndpointGuard {
	return &EndpointGuard{
		resolve: func(ctx context.Context, host string) ([]netip.Addr, error) {
			return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		},
	}
}

func newTestEndpointGuard(resolve resolver, allowHosts ...string) *EndpointGuard {
	allow := make(map[string]struct{}, len(allowHosts))
	for _, host := range allowHosts {
		allow[strings.ToLower(strings.TrimSpace(host))] = struct{}{}
	}
	return &EndpointGuard{resolve: resolve, allow: allow}
}

func (g *EndpointGuard) Validate(ctx context.Context, rawURL string) (*url.URL, error) {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return nil, invalidBaseURL("Base URL 格式不正确")
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, invalidBaseURL("Base URL 仅允许 HTTPS")
	}
	hostname := strings.ToLower(parsed.Hostname())
	if hostname == "" {
		return nil, invalidBaseURL("Base URL 缺少主机名")
	}
	if parsed.User != nil {
		return nil, invalidBaseURL("Base URL 不允许内嵌账号凭据")
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, invalidBaseURL("Base URL 不允许查询参数或锚点")
	}

	hostKey := strings.ToLower(parsed.Host)
	if _, allowed := g.allow[hostKey]; !allowed {
		if _, allowed := g.allow[hostname]; !allowed {
			if scheme != "https" {
				return nil, invalidBaseURL("Base URL 仅允许 HTTPS")
			}
			if err := g.ensurePublic(ctx, hostname); err != nil {
				return nil, err
			}
			return parsed, nil
		}
	}
	if scheme != "http" && scheme != "https" {
		return nil, invalidBaseURL("Base URL 仅允许 HTTPS")
	}
	return parsed, nil
}

func (g *EndpointGuard) ensurePublic(ctx context.Context, hostname string) error {
	addresses := make([]netip.Addr, 0, 1)
	if literal, err := netip.ParseAddr(hostname); err == nil {
		addresses = append(addresses, literal)
	} else {
		lookupCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		resolved, err := g.resolve(lookupCtx, hostname)
		if err != nil || len(resolved) == 0 {
			return invalidBaseURL("Base URL 主机无法解析")
		}
		addresses = append(addresses, resolved...)
	}
	for _, address := range addresses {
		if blockedAddress(address) {
			return httpx.BadRequest("SSRF_BLOCKED", "Base URL 指向被禁止的地址")
		}
	}
	return nil
}

func blockedAddress(address netip.Addr) bool {
	address = address.Unmap()
	if address.IsLoopback() || address.IsPrivate() || address.IsLinkLocalUnicast() ||
		address.IsLinkLocalMulticast() || address.IsMulticast() || address.IsUnspecified() ||
		address.IsInterfaceLocalMulticast() {
		return true
	}
	if address.Is4() {
		bytes := address.As4()
		if bytes[0] == 0 {
			return true
		}
		// 100.64.0.0/10（CGNAT）
		if bytes[0] == 100 && bytes[1] >= 64 && bytes[1] <= 127 {
			return true
		}
	}
	return false
}

func invalidBaseURL(message string) error {
	return httpx.BadRequest("INVALID_BASE_URL", message)
}
