package httpapp

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPDomainLocalAddrUsesAcceptedContextOnly(t *testing.T) {
	for _, raw := range []string{"192.0.2.17", "::1", "::ffff:192.0.2.17"} {
		ip := net.ParseIP(raw)
		r := httptest.NewRequest("GET", "http://spoof.test/bbs/ModifyDomain.aspx", nil)
		r.RemoteAddr = "198.51.100.8:40000"
		r.Header.Set("X-Forwarded-For", "203.0.113.9")
		r = r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey, &net.TCPAddr{IP: ip, Port: 8080}))
		h, _ := homepageHTTPForTest(r, WAPHomepageHTTPOptions{})
		got, err := h.ServerVariable(legacy.TextFromString("LoCaL_aDdR"))
		if err != nil || got.String() != ip.String() {
			t.Fatal(got, err)
		}
		peer, err := h.ServerVariable(legacy.TextFromString("REMOTE_ADDR"))
		if err != nil || peer.String() != "198.51.100.8" {
			t.Fatal("LOCAL_ADDR changed existing peer semantics", peer, err)
		}
	}
}

func TestWAPDomainLocalAddrMissingOrUnsupportedIsNotFabricated(t *testing.T) {
	for _, v := range []any{nil, "127.0.0.1:8080", &net.UnixAddr{Name: "socket", Net: "unix"}, (*net.TCPAddr)(nil), &net.TCPAddr{}, &net.TCPAddr{IP: net.IP{1, 2, 3}}, &net.TCPAddr{IP: net.ParseIP("fe80::1"), Zone: "unknown"}} {
		r := httptest.NewRequest("GET", "http://127.0.0.1:8080/bbs/ModifyDomain.aspx", nil)
		if v != nil {
			r = r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey, v))
		}
		h, _ := homepageHTTPForTest(r, WAPHomepageHTTPOptions{})
		if got, err := h.ServerVariable(legacy.TextFromString("LOCAL_ADDR")); got != nil || !errors.Is(err, ErrWAPHomepageHTTPPending) {
			t.Fatal(v, got, err)
		}
	}
}

func TestWAPDomainLocalAddrRealAcceptedLoopback(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h, _ := homepageHTTPForTest(r, WAPHomepageHTTPOptions{})
		value, err := h.ServerVariable(legacy.TextFromString("LOCAL_ADDR"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		_, _ = io.WriteString(w, value.String())
	}))
	defer server.Close()
	req, err := http.NewRequest("GET", server.URL+"/", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = "spoofed-host.test"
	req.Header.Set("X-Forwarded-For", "203.0.113.9")
	reply, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer reply.Body.Close()
	body, err := io.ReadAll(reply.Body)
	expected := server.Listener.Addr().(*net.TCPAddr).IP.String()
	if err != nil || reply.StatusCode != 200 || string(body) != expected {
		t.Fatal(reply.StatusCode, string(body), expected, err)
	}
}
