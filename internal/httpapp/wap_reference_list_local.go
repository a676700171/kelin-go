package httpapp

import (
	"net"
	"net/http"
	"slices"

	"kelin-go/internal/legacy"
)

// Explicit local development adaptation approved for the root-list wrapper.
// Only its lookup argument changes; request Host, URLs and other domains do not.
func referenceLocalListLookupHost(r *http.Request, class int64, host legacy.Text) legacy.Text {
	if r == nil || class != 0 || !slices.Equal(host, legacy.TextFromString("127.0.0.1:8080")) {
		return host
	}
	local, ok := r.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr)
	if !ok || local == nil || local.Port != 8080 || local.Zone != "" || !local.IP.Equal(net.IPv4(127, 0, 0, 1)) {
		return host
	}
	return legacy.TextFromString("127.0.0.1")
}
