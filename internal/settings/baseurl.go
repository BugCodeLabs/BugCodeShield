package settings

import (
	"fmt"
	"net"
	"net/url"
	"strings"
)

// internalHosts are Compose services that a user-supplied model URL must not
// reach through the server.
var internalHosts = map[string]struct{}{
	"postgres": {}, "redis": {}, "rabbitmq": {}, "minio": {}, "api": {}, "web": {},
	"worker": {}, "agent": {}, "sonarqube": {}, "metadata.google.internal": {},
}

// ValidateBaseURL checks a model endpoint. Loopback and LAN addresses stay
// allowed because a self-hosted Ollama is the normal case.
func ValidateBaseURL(raw string) error {
	if raw == "" {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return fmt.Errorf("must be a full http:// or https:// URL")
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return fmt.Errorf("must not contain credentials, a query, or a fragment")
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if _, ok := internalHosts[host]; ok {
		return fmt.Errorf("points at an internal service")
	}
	if ip := net.ParseIP(host); ip != nil && (ip.IsLinkLocalUnicast() || ip.IsMulticast() || ip.IsUnspecified()) {
		return fmt.Errorf("points at a reserved address")
	}
	return nil
}
