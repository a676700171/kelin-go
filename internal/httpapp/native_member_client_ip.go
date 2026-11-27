package httpapp

import (
	"context"
	"net"
	"net/http"
	"regexp"
	"strings"

	"kelin-go/internal/legacy"
)

type NativeMemberClientIPSource struct{ Settings *legacy.AppSettings }

var nativeMemberIPv4 = regexp.MustCompile(`^((2[0-4]\d|25[0-5]|[01]?\d\d?)\.){3}(2[0-4]\d|25[0-5]|[01]?\d\d?)$`)

// The source's CDN selection is data policy, not a new authentication grant.
// Preserve its last-public-IPv4 and literal private-prefix rules; do not swap
// in a generic proxy/CIDR parser or overwrite Request.RemoteAddr.
func (s NativeMemberClientIPSource) Resolve(ctx context.Context, r *http.Request) (string, error) {
	if ctx == nil || r == nil || s.Settings == nil {
		return "", ErrNativeMemberEnvelopeDependencies
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	cdn, err := s.Settings.GetAppString(legacy.TextFromString("KL_GetIP_FromCDN"))
	if err != nil {
		return "", err
	}
	remote := ""
	if address, ok := originalIISClientIP(r); ok {
		remote = address
	} else if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		remote = host
	} else {
		remote = r.RemoteAddr
	}
	forwarded := r.Header.Get("X-Forwarded-For")
	if cdn.String() != "1" {
		if remote != "" {
			return remote, nil
		}
		if forwarded != "" {
			return forwarded, nil
		}
		return "0.0.0.0", nil
	}
	address := forwarded
	if address != "" {
		if !strings.Contains(address, ".") {
			address = ""
		} else if strings.Contains(address, ",") {
			address = strings.NewReplacer("  ", "", "'", "").Replace(address)
			for _, candidate := range strings.FieldsFunc(address, func(r rune) bool { return r == ',' || r == ';' }) {
				if nativeMemberIPv4.MatchString(candidate) && !strings.HasPrefix(candidate, "10.") &&
					!strings.HasPrefix(candidate, "192.168") && !strings.HasPrefix(candidate, "172.16.") {
					address = candidate
				}
			}
			address = strings.TrimSpace(strings.SplitN(address, ",", 2)[0])
		} else if nativeMemberIPv4.MatchString(address) {
			return address, nil
		}
	}
	if address == "" {
		address = remote
	}
	if address == "" {
		address = "127.0.0.1"
	}
	return address, nil
}
