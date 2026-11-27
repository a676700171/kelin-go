package httpapp

import (
	"context"
	"net/http"
)

func (s *NativeAdminSite) logoutLatest(_ context.Context, r *http.Request) (Response, error) {
	if response, ok := nativeAdminMethod(r, http.MethodGet); !ok {
		return response, nil
	}
	page, err := s.open(r)
	if err != nil {
		return Response{}, err
	}
	defer page.session.LockRequest()()
	nativeAdminClearLoginProof(page.session)
	for _, name := range []string{"UserName", "NickName", "ManagerLvl", "UserID", "SiteId", "SiteSpace", "MySpace", "IsCheck", "ChangedSiteID"} {
		if !page.session.SetText("Cache:"+name, nil) {
			return Response{}, ErrNativeAdminSiteDependencies
		}
	}
	if !page.session.Abandon() {
		return Response{}, ErrNativeAdminSiteDependencies
	}
	// The latest source clears outgoing cookies, then sends only this empty
	// role cookie. Clearing Request.Cookies does not expire GET{userid} or SID
	// cookies in the browser, and this desktop action does not change the DB SID.
	return Response{Status: http.StatusFound, Header: http.Header{
		"Location":   {"/admin/login.html"},
		"Set-Cookie": {"Cache:ManagerLvl=; path=/"},
	}}, nil
}
