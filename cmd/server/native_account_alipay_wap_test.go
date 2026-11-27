package main

import (
	"context"
	"net/http"
	"testing"
	"time"

	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
	"kelin-go/internal/repository"
)

func TestNativeAccountAlipayWAPOptionsAreExplicit(t *testing.T) {
	for _, tc := range []struct {
		base, flag     string
		enabled, valid bool
	}{
		{"", "", false, true}, {"", "0", false, true}, {"", "1", false, false},
		{"https://site.example/", "0", false, true}, {"http://127.0.0.1:8080/", "1", true, true},
		{"https://site.example", "1", false, false}, {"https://site.example/?redirect=1", "1", false, false},
		{"https://user@site.example/", "1", false, false}, {"https://site.example/", "true", false, false},
	} {
		base, enabled, err := nativeAccountAlipayWAPOptions(tc.base, tc.flag)
		if (err == nil) != tc.valid || err == nil && (base != tc.base || enabled != tc.enabled) {
			t.Fatalf("payment configuration admission changed: %+v %q %v %v", tc, base, enabled, err)
		}
	}
}

func TestNativeAccountAlipayWAPProviderIsBoundedAndReal(t *testing.T) {
	p := nativeAccountAlipayWAPProvider(repository.NativeAlipayWAPRepository{})
	if p.Credentials == nil || p.Client == nil || p.Client.Timeout != 15*time.Second ||
		p.GatewayURL != "https://mapi.alipay.com/gateway.do" || p.NotifyVerifyURL != p.GatewayURL {
		t.Fatal("payment provider became a nil, unbounded or invented endpoint")
	}
	transport, ok := p.Client.Transport.(*http.Transport)
	if !ok || transport.DialContext == nil || transport.TLSHandshakeTimeout != 5*time.Second || transport.ResponseHeaderTimeout != 10*time.Second ||
		transport.MaxConnsPerHost != 2 || transport.MaxResponseHeaderBytes != 16*1024 || transport.TLSClientConfig != nil {
		t.Fatal("provider transport lost its bounds or default certificate validation")
	}
	if err := p.Client.CheckRedirect(nil, nil); err != http.ErrUseLastResponse {
		t.Fatal("provider verification redirects became admitted")
	}
	if _, err := p.Credentials(context.Background(), 1000); err == nil {
		t.Fatal("real merchant loader accepted an absent verified pool")
	}
}

func TestNativeAccountAlipayWAPMissingDependenciesFailBeforeProvider(t *testing.T) {
	if routes, err := nativeAccountAlipayWAPRoutes(httpapp.NativeMemberPages{}, nil, repository.NativeAdminDirectPool{}, nil); err == nil || routes != nil {
		t.Fatal("empty pages/session/repository became a payment registrar")
	}
}

func TestNativeAccountAlipayWAPHomepageRequiresActualFamily(t *testing.T) {
	targets := nativeAccountAlipayWAPHomepageTargets{}
	for _, raw := range []string{"/chinabank_WAP/alipay_WAP_web.aspx?siteid=1000", "/chinabank_wap/alipay_wap_web.html?siteid=1000"} {
		if target, err := targets.ResolveNativeHomepageModuleTarget(context.Background(), raw, frontend.PageContext{SiteID: "1000"}); err == nil || target != "" {
			t.Fatal("unregistered recharge control became clickable", target, err)
		}
	}
}
