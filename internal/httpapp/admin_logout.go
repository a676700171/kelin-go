package httpapp

import (
	"context"
	"net/http"
)

// The original desktop Logout only clears these nine BasePage properties on
// non-postback. In particular it does not clear SID or abandon the session.
func (f LegacyFlow) ServeAdminLogout(_ context.Context, r *http.Request) (Response, error) {
	page, err := f.openAdminPageCharset(r, "utf-8")
	if err != nil {
		return Response{}, err
	}
	defer page.session.LockRequest()()
	if r.Method == http.MethodPost {
		return page.htmlResponse(`<!doctype html><html><head><meta charset="utf-8"></head><body></body></html>`), nil
	}
	for _, name := range []string{"UserName", "NickName", "ManagerLvl", "UserID", "SiteId", "SiteSpace", "MySpace", "IsCheck", "ChangedSiteID"} {
		if !page.session.SetText("Cache:"+name, nil) {
			return Response{}, ErrCompatibilityPending
		}
	}
	return page.redirect("/"), nil
}
