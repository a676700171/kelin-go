package httpapp

import (
	"errors"
	"net/url"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type wapLinkIndexTransfer struct{ target legacy.Text }

func (e *wapLinkIndexTransfer) Error() string { return "homepage Link index Server.Transfer" }
func (e *wapLinkIndexTransfer) Unwrap() error { return auth.ErrWAPLinkPending }

func linkIndexTransferURL(target legacy.Text) (*url.URL, error) {
	if target == nil {
		return nil, legacy.ErrCLRNullString
	}
	u, err := url.Parse(target.String())
	if err != nil || u.Path != "/link/index.aspx" || u.IsAbs() || u.Host != "" || u.RawPath != "" || u.Fragment != "" || !strings.HasPrefix(u.RawQuery, "siteid=") || !strings.Contains(u.RawQuery, "&classid=") {
		return nil, auth.ErrWAPLinkPending
	}
	return u, nil
}

func newWAPLinkIndexTransfer(target legacy.Text) error {
	if _, err := linkIndexTransferURL(target); err != nil {
		return err
	}
	return &wapLinkIndexTransfer{target: append(legacy.Text{}, target...)}
}

func (f LegacyFlow) bindHomepageLinkIndexPath(p auth.WAPHomepageSteps, s *auth.WAPLoadBodyState, h *WAPHomepageHTTP) auth.WAPHomepageSteps {
	if p.Page.Path == nil {
		p.Page.Path = func(path legacy.Text) error {
			if s == nil || s.SIDReadState == nil {
				return legacy.ErrCLRNullString
			}
			culture := auth.NewWAPCultureSteps(f.Culture)
			return auth.NavigateWAPLinkIndexPath(auth.WAPIndexPathState{Path: path, SiteID: s.SiteID, ClassID: s.ClassID, SID: s.SID, HTTPStart: s.HTTPStart}, auth.WAPIndexPathSteps{
				Trim: func(value legacy.Text) (legacy.Text, error) {
					if value == nil {
						return nil, legacy.ErrCLRNullString
					}
					// Only ASCII padding is qualified here. Shared Text.Trim uses
					// Go's Unicode table, not the selected CLR whitespace profile.
					start, end := 0, len(value)
					space := func(u uint16) bool { return u == 32 || u >= 9 && u <= 13 }
					for start < end && space(value[start]) {
						start++
					}
					for end > start && space(value[end-1]) {
						end--
					}
					if start < end && (value[start] > 127 || value[end-1] > 127) {
						return nil, wapHomepageHTTPPending("Link getPath non-ASCII padding")
					}
					return value[start:end], nil
				},
				Lower: legacy.CLRLowerZhCN, StartsWith: culture.StartsWith, EndsWith: culture.EndsWith,
				Server: func() (*auth.WAPIndexTransfer, error) {
					return &auth.WAPIndexTransfer{Transfer: newWAPLinkIndexTransfer}, nil
				},
			}, f.ReferencePostTemplate)
		}
	}
	if p.Page.WebTemplate != nil && p.Page.WebTemplate.Path == nil {
		web := *p.Page.WebTemplate
		web.Path = p.Page.Path
		p.Page.WebTemplate = &web
	}
	return p
}

func (f WAPHomepageRuntime) dispatchHomepageLinkIndexTransfer(h *WAPHomepageHTTP, result error) error {
	var transfer *wapLinkIndexTransfer
	if !errors.As(result, &transfer) {
		return f.dispatchReferenceLayoutTransfer(h, result)
	}
	return executeHomepageLinkIndexTransfer(h, transfer.target, func() error { return f.loadLinkIndexHTTP(h) })
}

func executeHomepageLinkIndexTransfer(h *WAPHomepageHTTP, target legacy.Text, serve func() error) error {
	u, err := linkIndexTransferURL(target)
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
	key := "link-index:" + target.String()
	if h.referenceTransfers[key] {
		return auth.ErrWAPLinkPending
	}
	if h.referenceTransfers == nil {
		h.referenceTransfers = make(map[string]bool)
	}
	h.referenceTransfers[key] = true
	h.values = legacy.RequestValues{Form: values.Form, Query: query.Query}
	h.linkIndexTargetQuery = true
	return serve()
}
