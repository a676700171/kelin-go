package httpapp

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

type NativePasswordRecoveryPage struct {
	Context       frontend.PageContext
	SiteID        int64
	Filter        legacy.NativeMemberInputFilter
	Access        NativeMemberLoginAccess
	DenialMessage string
	SetCookies    []string
	CustomLayout  *frontend.NativePageLayout
}

type NativePasswordRecoveryPageSource interface {
	PrepareNativePasswordRecoveryPage(context.Context, *http.Request, legacy.RequestValues, *ASPNETSession) (NativePasswordRecoveryPage, error)
}

type NativePasswordRecoveryPages struct{ Pages NativeMemberPages }

var _ NativePasswordRecoveryPageSource = NativePasswordRecoveryPages{}

func (s NativePasswordRecoveryPages) PrepareNativePasswordRecoveryPage(ctx context.Context, r *http.Request, values legacy.RequestValues, session *ASPNETSession) (NativePasswordRecoveryPage, error) {
	if r == nil || r.URL == nil || r.URL.Path != frontend.PasswordRecoveryPath && r.URL.Path != frontend.PasswordRecoveryGeneralPath {
		return NativePasswordRecoveryPage{}, ErrNativeMemberPageSource
	}
	// Latest WapGetPW and both templates have no extra VisiteCount call. The
	// actual shared PageWap prelude/class tail runs in resolve exactly once.
	page, err := s.Pages.resolve(ctx, r, values, session, NativeMemberLayoutView)
	if err != nil {
		return NativePasswordRecoveryPage{}, err
	}
	public := frontend.ClonePageContext(page.context)
	if err := frontend.ValidatePageContextNavigation(public); err != nil {
		return NativePasswordRecoveryPage{}, err
	}
	public.SID = ""
	if navigation := public.Navigation; navigation != nil {
		for _, target := range []*string{&navigation.LoginURL, &navigation.MyFileURL, &navigation.LogoutURL, &navigation.RegistrationURL} {
			if *target == "" {
				continue
			}
			u, err := url.Parse(*target)
			if err != nil {
				return NativePasswordRecoveryPage{}, err
			}
			query, err := url.ParseQuery(u.RawQuery)
			if err != nil {
				return NativePasswordRecoveryPage{}, err
			}
			for name := range query {
				if strings.EqualFold(name, "sid") {
					delete(query, name)
				}
			}
			u.RawQuery = query.Encode()
			*target = u.String()
		}
	}
	return NativePasswordRecoveryPage{Context: public, SiteID: page.envelope.Site.SiteID, Filter: page.filter,
		Access: page.access, DenialMessage: page.message, SetCookies: page.cookies, CustomLayout: page.layout}, nil
}
