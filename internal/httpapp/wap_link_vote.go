package httpapp

import (
	"errors"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type wapLinkVoteTransfer struct{ target legacy.Text }

func (*wapLinkVoteTransfer) Error() string { return "Link Vote Server.Transfer" }
func (*wapLinkVoteTransfer) Unwrap() error { return auth.ErrWAPLinkPending }

func linkVoteTransferURL(target legacy.Text, expectedPath ...string) (*url.URL, error) {
	if target == nil {
		return nil, legacy.ErrCLRNullString
	}
	path := "/link/book_view.aspx"
	if len(expectedPath) != 0 {
		path = expectedPath[0]
	}
	prefix := path + "?action=smalltype&siteid="
	raw := target.String()
	if !strings.HasPrefix(raw, prefix) {
		return nil, auth.ErrWAPLinkPending
	}
	site, tail, ok := strings.Cut(raw[len(prefix):], "&classid=")
	if !ok {
		return nil, auth.ErrWAPLinkPending
	}
	class, id, ok := strings.Cut(tail, "&id=")
	if !ok {
		return nil, auth.ErrWAPLinkPending
	}
	for _, value := range []string{site, class, id} {
		for _, unit := range value {
			if unit > 127 || !(unit >= '0' && unit <= '9' || unit == '+' || unit == '-' || unit == ' ' || unit >= '\t' && unit <= '\r') {
				return nil, auth.ErrWAPLinkPending
			}
		}
		if _, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(value)); err != nil {
			return nil, auth.ErrWAPLinkPending
		}
	}
	u, err := url.Parse(raw)
	if err != nil || u.IsAbs() || u.Host != "" || u.RawPath != "" || u.Fragment != "" || u.Path != path {
		return nil, auth.ErrWAPLinkPending
	}
	return u, nil
}

func (f WAPHomepageRuntime) ServeWAPLinkVote(c *gin.Context) error {
	return f.serveWAPLinkVote(c, f.loadLinkViewHTTP)
}

// The explicit endpoint chooses a loader without changing Form, Session or
// response ownership during the original Vote Server.Transfer flow.
func (f WAPHomepageRuntime) serveWAPLinkVote(c *gin.Context, loadView func(*WAPHomepageHTTP, *auth.WAPLinkViewState) error) error {
	if loadView == nil {
		return auth.ErrWAPLinkPending
	}
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	viewPath := f.WAPLinkPaths.ViewPagePath().String()
	if !strings.HasPrefix(viewPath, "/") {
		viewPath = "/" + viewPath
	}
	return f.withLinkReturnSession(h, func() error {
		result := auth.LoadWAPLinkVote(auth.WAPLinkVoteSteps{QueryGet: linkReturnQueryGet(h), Trim: auth.TrimWAPLinkListText, IsNumeric: legacy.CLRIsNumericZhCN, ViewPath: legacy.TextFromString(viewPath),
			Transfer: func(target legacy.Text) error {
				if _, err := linkVoteTransferURL(target, viewPath); err != nil {
					return err
				}
				return &wapLinkVoteTransfer{target: append(legacy.Text{}, target...)}
			}})
		var transfer *wapLinkVoteTransfer
		if !errors.As(result, &transfer) {
			return result
		}
		u, err := linkVoteTransferURL(transfer.target, viewPath)
		if err != nil {
			return err
		}
		if h.ended {
			return ErrWAPHomepageResponseEnded
		}
		if h.committed {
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
		key := "link-vote:" + transfer.target.String()
		if h.referenceTransfers[key] {
			return auth.ErrWAPLinkPending
		}
		if h.referenceTransfers == nil {
			h.referenceTransfers = map[string]bool{}
		}
		h.referenceTransfers[key] = true
		// Replace target Query only. Form, source URL, Session, response and
		// request lock are retained, including a posted vote=yes.
		h.values = legacy.RequestValues{Form: values.Form, Query: query.Query}
		if f.WAPSettings == nil {
			return auth.ErrWAPLinkPending
		}
		instance, err := f.WAPSettings.GetAppString(legacy.TextFromString("InstanceName"))
		if err != nil {
			return err
		}
		s := auth.NewWAPLinkViewState(instance)
		s.LinkPaths = f.WAPLinkPaths
		return f.dispatchReferenceLayoutTransfer(h, loadView(h, s))
	})
}
