package frontend

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
)

const (
	NativeAlipayWAPEntryPath              = "/chinabank_wap/alipay_wap_web.html"
	NativeAlipayWAPProcessingPath         = "/chinabank_wap/alipay_wap_web_default.html"
	NativeAlipayWAPReturnPath             = "/chinabank_wap/alipay_wap.html"
	NativeAlipayWAPParentPath             = "/chinabank_wap/selbank_wap.html"
	NativeAlipayWAPEntryStylesheetPath    = "/Template/unified/kelin-native-alipay-wap-entry.css"
	NativeAlipayWAPEntryStylesheetVersion = "20261119-original-alipay-wap-entry-v1"
)

// The endpoint is trusted merchant configuration, never a request toURL/r value.
// Keep the original showTop timer conversion in the real backend owner: the
// ASPX sets timer="1", but does not specify its HTML seconds conversion here.
type NativeAlipayWAPTargetPolicy struct {
	endpoint       string
	refreshSeconds int
}

func NewNativeAlipayWAPTargetPolicy(endpoint string, originalTimerHTMLSeconds int) (NativeAlipayWAPTargetPolicy, error) {
	u, err := url.Parse(endpoint)
	if err != nil || !alipayWAPHTTPURL(endpoint, u) || u.RawQuery != "" || u.ForceQuery || originalTimerHTMLSeconds < 0 {
		return NativeAlipayWAPTargetPolicy{}, errors.New("native alipay trusted endpoint or timer conversion unavailable")
	}
	return NativeAlipayWAPTargetPolicy{endpoint: endpoint, refreshSeconds: originalTimerHTMLSeconds}, nil
}

// Private fields prevent a raw user URL or a boolean "verified" flag from
// becoming a payment target. The service creates this only from its actual
// merchant/order result and the separately configured endpoint policy.
type NativeAlipayWAPPaymentTarget struct {
	url, endpoint, siteID, userID string
	refreshSeconds                int
}

func NewNativeAlipayWAPPaymentTarget(value, siteID, userID string, policy NativeAlipayWAPTargetPolicy) (*NativeAlipayWAPPaymentTarget, error) {
	configured, e1 := url.Parse(policy.endpoint)
	u, e2 := url.Parse(value)
	if e1 != nil || e2 != nil || !alipayWAPHTTPURL(policy.endpoint, configured) ||
		!alipayWAPHTTPURL(value, u) || configured.RawQuery != "" || configured.ForceQuery ||
		u.Scheme != configured.Scheme || u.Host != configured.Host || u.EscapedPath() != configured.EscapedPath() ||
		policy.refreshSeconds < 0 || !alipayWAPNumber(siteID, false) || !alipayWAPNumber(userID, true) {
		return nil, errors.New("native alipay payment target differs from trusted endpoint or actor")
	}
	return &NativeAlipayWAPPaymentTarget{url: value, endpoint: policy.endpoint, siteID: siteID, userID: userID, refreshSeconds: policy.refreshSeconds}, nil
}

func alipayWAPHTTPURL(value string, u *url.URL) bool {
	return u != nil && (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != "" &&
		u.User == nil && u.Opaque == "" && u.Fragment == "" &&
		!strings.ContainsAny(value, "\\\r\n\t\x00") && !layoutURLHasLegacyTarget(value)
}

type NativeAlipayWAPEntry struct {
	PageContext
	// Exact source comparisons: IsClose=="0", Action=="", Action=="go",
	// INFO=="OK". These are independent; the renderer must not merge them.
	IsClose, Action, INFO, ERROR, Token string
	UserID, RMB, R                      string
	// RMB is the real user's original f2-formatted value, not frontend math.
	Remark        *HomepageContent
	CustomLayout  *NativePageLayout
	PaymentTarget *NativeAlipayWAPPaymentTarget
}

type NativeAlipayWAPEntryResult struct {
	Status      int
	SetCookies  []string
	RedirectURL string
	View        NativeAlipayWAPEntry
}

// Resolve the actual request once. The backend owns PageWap/login/permissions,
// interface switch, user/RMB, order creation, error/token, ToWML projection,
// selected ShowWEB layout and the validated merchant URL. No demo service is
// supplied; an INFO=OK page is not a claim of payment settlement.
type NativeAlipayWAPEntryService interface {
	ResolveNativeAlipayWAPEntry(context.Context, *http.Request) (NativeAlipayWAPEntryResult, error)
}
