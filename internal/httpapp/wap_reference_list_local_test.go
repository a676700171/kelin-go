package httpapp

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPReferenceBookListLocalLookupScope(t *testing.T) {
	x := legacy.TextFromString
	local := &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 8080}
	for _, tc := range []struct {
		name, host string
		class      int64
		address    any
		adapt      bool
	}{
		{"approved-root", "127.0.0.1:8080", 0, local, true},
		{"nonzero-class", "127.0.0.1:8080", 879, local, false},
		{"no-listener-evidence", "127.0.0.1:8080", 0, nil, false},
		{"string-address", "127.0.0.1:8080", 0, "127.0.0.1:8080", false},
		{"different-listener", "127.0.0.1:8080", 0, &net.TCPAddr{IP: net.IPv4zero, Port: 8080}, false},
		{"different-port", "127.0.0.1:8080", 0, &net.TCPAddr{IP: local.IP, Port: 80}, false},
		{"ipv6-listener", "127.0.0.1:8080", 0, &net.TCPAddr{IP: net.IPv6loopback, Port: 8080}, false},
		{"original-domain", "site.example.invalid", 0, local, false},
		{"other-loopback-name", "localhost:8080", 0, local, false},
		{"other-host-port", "127.0.0.1:8081", 0, local, false},
		{"bare-local", "127.0.0.1", 0, local, false},
		{"host-suffix", "127.0.0.1:8080.example", 0, local, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080/bbslist-0-1.html?action=re", nil)
			if tc.address != nil {
				r = r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey, tc.address))
			}
			beforeHost, beforeURL := r.Host, r.URL.String()
			input := x(tc.host)
			got := referenceLocalListLookupHost(r, tc.class, input)
			want := tc.host
			if tc.adapt {
				want = "127.0.0.1"
			}
			if got.String() != want || !slices.Equal(input, x(tc.host)) || r.Host != beforeHost || r.URL.String() != beforeURL {
				t.Fatal("lookup adaptation escaped its exact scope", got, r.Host, r.URL)
			}
			if tc.adapt {
				p := auth.WAPReferenceClassSiteSteps{Lower: legacy.CLRLowerZhCN}
				site, err := auth.GetWAPReferenceClassToSiteID(0, got, p)
				if err != nil || site.String() != "1000" {
					t.Fatal("did not reach the existing literal loopback branch", site, err)
				}
			}
		})
	}
	if got := referenceLocalListLookupHost(nil, 0, nil); got != nil {
		t.Fatal("nil input changed")
	}
}
