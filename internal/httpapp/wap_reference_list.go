package httpapp

import (
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func (f WAPHomepageRuntime) ServeWAPReferenceList(c *gin.Context) error {
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	r, err := h.incoming()
	if err != nil {
		return err
	}
	p := auth.WAPReferenceListSteps{
		Collection: func() (legacy.Values, error) {
			values, err := h.Values()
			if r.Method == "POST" {
				return values.Form, err
			}
			return values.Query, err
		},
		Host: func() (legacy.Text, error) { return h.ServerVariable(legacy.TextFromString("HTTP_HOST")) },
		ClassSite: func(class int64, domain legacy.Text) (legacy.Text, error) {
			if err := f.WAPCache.Ensure(); err != nil {
				return nil, err
			}
			p := f.WAPBLL.ReferenceClassSiteLookups(r.Context(), f.WAPCache.InstanceName)
			p.Lower, p.IndexOf, p.IsNumeric = legacy.CLRLowerZhCN, auth.NewWAPCultureSteps(f.Culture).IndexOf, legacy.CLRIsNumericZhCN
			if f.ReferencePostTemplate {
				domain = referenceLocalListLookupHost(r, class, domain)
			}
			return auth.GetWAPReferenceClassToSiteID(class, domain, p)
		},
		IsNumeric: func(value legacy.Text) (bool, error) {
			if err := f.WAPCache.Ensure(); err != nil {
				return false, err
			}
			return legacy.CLRIsNumericZhCN(value)
		},
		ApplicationGet: func(key legacy.Text) (any, error) { value, _, err := f.WAPApplication.Get(key); return value, err },
		ApplicationSet: func(key legacy.Text, value any) error { return f.WAPApplication.Set(key, value) },
		NewPageModels: func() (any, error) {
			instance, err := f.WAPCache.InstanceName()
			if err != nil {
				return nil, err
			}
			return f.WAPBLL.NewReferencePageModelBLL(instance)
		},
		GetPageModels: func(owner any, site int64) ([]*auth.WAPReferencePageModel, error) {
			b, ok := owner.(*repository.WAPReferencePageModelBLL)
			if !ok || b == nil {
				return nil, auth.ErrWAPReferenceListPending
			}
			return b.GetListVo(r.Context(), site)
		},
		AutoVersion: func() (legacy.Text, error) { return f.referenceWrapperVersion(h) },
	}
	target, err := auth.ResolveWAPReferenceList(r.Method, p)
	if err != nil {
		return err
	}
	return transferWAPReferenceList(h, target, func(h *WAPHomepageHTTP) error {
		s, err := auth.NewWAPBookListState(func() (legacy.Text, error) { return f.WAPSettings.GetAppString(legacy.TextFromString("InstanceName")) })
		if err != nil {
			return err
		}
		if f.ReferencePostTemplate {
			return f.dispatchReferenceLayoutTransfer(h, f.loadBookListHTTPProfile(h, s, auth.NewWAPReferenceBookListPresentation(s), nil))
		}
		return f.loadBookListHTTP(h, s)
	})
}

// Second-package wrappers map the retained auto leaf's three WML outcomes to
// version 2, without applying the later PageWap latest-only display policy.
func (f LegacyFlow) referenceWrapperVersion(h *WAPHomepageHTTP) (legacy.Text, error) {
	ua, err := h.ServerVariable(legacy.TextFromString("HTTP_USER_AGENT"))
	if err != nil {
		return nil, err
	}
	version, err := f.bindHomepageVersion(auth.WAPHomepageSteps{}).Defaults.AutoVersion(ua)
	if err != nil {
		return nil, err
	}
	if version.String() == "1" {
		return legacy.TextFromString("2"), nil
	}
	return version, nil
}

// Server.Transfer keeps the transport, RawUrl, original Form and Session.
// Unknown custom targets remain explicit Pending rather than a fabricated 302.
func transferWAPReferenceList(h *WAPHomepageHTTP, target legacy.Text, serve func(*WAPHomepageHTTP) error) error {
	u, err := url.Parse(target.String())
	if err != nil || u.IsAbs() || u.Host != "" || u.RawPath != "" || u.Fragment != "" || !strings.EqualFold(u.Path, "/bbs/book_list.aspx") {
		return auth.ErrWAPReferenceListPending
	}
	values, err := h.Values()
	if err != nil {
		return err
	}
	query, err := parseReferenceTransferQuery(legacy.TextFromString(u.RawQuery), h.encoding)
	if err != nil {
		return err
	}
	h.values = legacy.RequestValues{Form: values.Form, Query: query}
	if serve == nil {
		return auth.ErrWAPReferenceListPending
	}
	return serve(h)
}

// Transfer's query is already a CLR string, not incoming wire bytes. Project
// literal non-ASCII UTF-16 units to the decoder's AddChar path; percent bytes
// still use the request encoding. Do not encode separators or literal '+'.
func parseReferenceTransferQuery(raw legacy.Text, charset string) (legacy.Values, error) {
	if _, err := legacy.DecodeBytes(nil, charset); err != nil {
		return nil, err
	}
	if len(raw) == 0 {
		return nil, nil
	}
	const hex = "0123456789abcdef"
	projected := make([]byte, 0, len(raw))
	for _, unit := range raw {
		if unit < 0x80 {
			projected = append(projected, byte(unit))
		} else {
			projected = append(projected, '%', 'u', hex[unit>>12], hex[unit>>8&15], hex[unit>>4&15], hex[unit&15])
		}
	}
	var values legacy.Values
	for _, part := range strings.Split(string(projected), "&") {
		key, value, named := strings.Cut(part, "=")
		var name legacy.Text
		var err error
		if named {
			name, err = legacy.URLDecode([]byte(key), charset)
			if err != nil {
				return nil, err
			}
		} else {
			value = key
		}
		decoded, err := legacy.URLDecode([]byte(value), charset)
		if err != nil {
			return nil, err
		}
		values = append(values, legacy.Parameter{Name: name, Value: decoded})
	}
	return values, nil
}
