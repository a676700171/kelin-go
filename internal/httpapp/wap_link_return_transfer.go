package httpapp

import (
	"errors"
	"net/url"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type wapLinkReturnTransfer struct{ target legacy.Text }

func (e *wapLinkReturnTransfer) Error() string { return "friend-link Server.Transfer" }
func (e *wapLinkReturnTransfer) Unwrap() error { return auth.ErrWAPLinkPending }

// This is only gourl's generated target, not a general transfer or redirect.
// Keep the raw query: a literal '+' retains ASP.NET query decoding semantics.
func linkReturnTransferURL(target legacy.Text, expectedPath ...string) (*url.URL, error) {
	if target == nil {
		return nil, legacy.ErrCLRNullString
	}
	path := "/wapindex.aspx"
	if len(expectedPath) != 0 {
		path = expectedPath[0]
	}
	prefix := path + "?siteid="
	raw := target.String()
	if !strings.HasPrefix(raw, prefix) {
		return nil, auth.ErrWAPLinkPending
	}
	site, class, hasClass := strings.Cut(raw[len(prefix):], "&classid=")
	integer := func(value string, nonnegative bool) bool {
		for _, unit := range value {
			if unit >= '0' && unit <= '9' || unit == '+' || unit == '-' || unit == ' ' || unit >= '\t' && unit <= '\r' {
				continue
			}
			return false
		}
		n, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(value))
		return err == nil && (!nonnegative || n >= 0)
	}
	if !integer(site, false) || hasClass && !integer(class, false) {
		return nil, auth.ErrWAPLinkPending
	}
	u, err := url.Parse(raw)
	if err != nil || u.Path != path || u.IsAbs() || u.Host != "" || u.RawPath != "" || u.Fragment != "" {
		return nil, auth.ErrWAPLinkPending
	}
	return u, nil
}

func newWAPLinkReturnTransfer(target legacy.Text, expectedPath ...string) error {
	if _, err := linkReturnTransferURL(target, expectedPath...); err != nil {
		return err
	}
	return &wapLinkReturnTransfer{target: append(legacy.Text{}, target...)}
}

func (f WAPHomepageRuntime) dispatchLinkReturnTransfer(h *WAPHomepageHTTP, result error) error {
	var transfer *wapLinkReturnTransfer
	if !errors.As(result, &transfer) {
		return result
	}
	homePath := f.WAPLinkPaths.URL(legacy.TextFromString("/"), f.WAPLinkPaths.HomePagePath()).String()
	return executeLinkReturnTransfer(h, transfer.target, func() error {
		// Do not call ServeWAPHomepage: that would discard gourl's cookies,
		// original Form collection and shared response transport.
		return f.dispatchHomepageLinkIndexTransfer(h, f.loadHomepageHTTP(h, auth.NewWAPHomepageState()))
	}, homePath)
}

func executeLinkReturnTransfer(h *WAPHomepageHTTP, target legacy.Text, serve func() error, expectedPath ...string) error {
	u, err := linkReturnTransferURL(target, expectedPath...)
	if err != nil {
		return err
	}
	if h == nil {
		return legacy.ErrCLRNullString
	}
	if h.ended {
		return ErrWAPHomepageResponseEnded
	}
	if h.committed || serve == nil {
		return auth.ErrWAPLinkPending
	}
	values, err := h.Values()
	if err != nil {
		return err
	}
	query, err := legacy.ParseRequestValues(u.RawQuery, nil, h.encoding)
	if err != nil {
		return err
	}
	key := "link-return:" + target.String()
	if h.referenceTransfers[key] {
		return auth.ErrWAPLinkPending
	}
	if h.referenceTransfers == nil {
		h.referenceTransfers = make(map[string]bool)
	}
	h.referenceTransfers[key] = true
	// Request.URL remains the public gourl URL; only the target QueryString
	// changes. Request.Form still wins in the target's GetRequestValue.
	h.values = legacy.RequestValues{Form: values.Form, Query: query.Query}
	return serve()
}
