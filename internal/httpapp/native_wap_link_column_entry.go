package httpapp

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const NativeWAPLinkColumnPath = "/link/column.html"

// ServeWAPLinkColumnEntry owns the public Link column wrapper, independently
// of the Link index dispatcher. The latest list is loaded in the same request.
func (f WAPHomepageRuntime) ServeWAPLinkColumnEntry(c *gin.Context, o WAPLinkListLatestHTTPOptions) error {
	if f.WAPSettings == nil || f.WAPCache == nil || f.WAPBLL == nil || f.Culture == nil ||
		f.WAPLinkPaths.ListPagePath().String() != NativeWAPLinkListPath {
		return auth.ErrWAPLinkPending
	}
	for i, route := range []legacy.Text{f.WAPLinkPaths.ViewPagePath(), f.WAPLinkPaths.AddPagePath(), f.WAPLinkPaths.SearchPagePath(), f.WAPLinkPaths.HomePagePath()} {
		if !linkListLatestNativePath(route, i == 3) {
			return auth.ErrWAPLinkPending
		}
	}
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	r, err := h.incoming()
	if err != nil {
		return err
	}
	return transferNativeWAPLinkColumnEntry(h, func(class int64, host legacy.Text) (legacy.Text, error) {
		if err := f.WAPCache.Ensure(); err != nil {
			return nil, err
		}
		p := f.WAPBLL.ReferenceClassSiteLookups(r.Context(), f.WAPCache.InstanceName)
		p.Lower = legacy.CLRLowerZhCN
		p.IndexOf = auth.NewWAPCultureSteps(f.Culture).IndexOf
		p.IsNumeric = auth.WAPAlbumListReferenceIsNumeric
		return auth.GetWAPReferenceClassToSiteID(class, host, p)
	}, func() error {
		instance, err := f.WAPSettings.GetAppString(legacy.TextFromString("InstanceName"))
		if err != nil {
			return err
		}
		s := &auth.WAPLinkListLatestState{WAPLinkListState: auth.NewWAPLinkListState(instance)}
		s.LinkPaths = f.WAPLinkPaths
		return f.dispatchReferenceLayoutTransfer(h, f.loadLinkListLatestHTTP(h, s, o))
	})
}

func transferNativeWAPLinkColumnEntry(h *WAPHomepageHTTP, classSite func(int64, legacy.Text) (legacy.Text, error), serve func() error) error {
	r, err := h.incoming()
	if err != nil {
		return err
	}
	if h.ended {
		return ErrWAPHomepageResponseEnded
	}
	if h.committed || serve == nil || r.Method != http.MethodGet || r.URL == nil ||
		r.URL.Path != NativeWAPLinkColumnPath || r.URL.RawPath != "" || h.referenceTransfers[NativeWAPLinkColumnPath] {
		return auth.ErrWAPLinkPending
	}
	values, err := h.Values()
	if err != nil {
		return err
	}
	query, err := resolveNativeWAPLinkColumnQuery(values.Query, func() (legacy.Text, error) {
		return h.ServerVariable(legacy.TextFromString("HTTP_HOST"))
	}, classSite)
	if err != nil {
		return err
	}
	if h.referenceTransfers == nil {
		h.referenceTransfers = make(map[string]bool)
	}
	h.referenceTransfers[NativeWAPLinkColumnPath] = true
	h.values = legacy.RequestValues{Form: values.Form, Query: query}
	return serve()
}

func resolveNativeWAPLinkColumnQuery(input legacy.Values, host func() (legacy.Text, error), classSite func(int64, legacy.Text) (legacy.Text, error)) (legacy.Values, error) {
	x := legacy.TextFromString
	for _, parameter := range input {
		for _, unit := range parameter.Name {
			if unit > 127 {
				return nil, auth.ErrWAPLinkPending
			}
		}
	}
	class := input.Get("classid")
	numeric, err := auth.WAPAlbumListReferenceIsNumeric(class)
	if err != nil {
		return nil, err
	}
	if !numeric {
		class = x("0")
	}
	page, action, goFirst := input.Get("page"), input.Get("action"), input.Get("go")
	siteURL, siteName, total := input.Get("siteurl"), input.Get("sitename"), input.Get("getTotal")
	kind, keyword := input.Get("type"), input.Get("key")
	if host == nil || classSite == nil {
		return nil, auth.ErrWAPLinkPending
	}
	domain, err := host()
	if err != nil {
		return nil, err
	}
	if domain == nil {
		return nil, legacy.ErrCLRNullString
	}
	classNumber, err := legacy.ParseCLRInt64ZhCN(class)
	if err != nil {
		return nil, err
	}
	site, err := classSite(classNumber, domain)
	if err != nil {
		return nil, err
	}
	// This is the fixed transfer query, not a second interpretation of user
	// text as URL delimiters. Preserve values for the target's normal filters.
	query := legacy.Values{{Name: x("siteid"), Value: append(legacy.Text{}, site...)}, {Name: x("classid"), Value: class}}
	for _, item := range []struct {
		name  string
		value legacy.Text
	}{
		{"page", page}, {"action", action}, {"go", goFirst}, {"siteurl", siteURL},
		{"sitename", siteName}, {"getTotal", total}, {"key", keyword}, {"type", kind},
	} {
		if len(item.value) != 0 {
			query = append(query, legacy.Parameter{Name: x(item.name), Value: item.value})
		}
	}
	return query, nil
}
