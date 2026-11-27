package httpapp

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type NativeFindIDPage struct {
	Context       frontend.PageContext
	SiteID        int64
	Access        NativeMemberLoginAccess
	DenialMessage string
	SetCookies    []string
	CustomLayout  *frontend.NativePageLayout
}

type NativeFindIDPageSource interface {
	PrepareNativeFindIDPage(context.Context, *http.Request, legacy.RequestValues, *ASPNETSession) (NativeFindIDPage, error)
}

type NativeFindIDPages struct {
	Pages NativeMemberPages
}

// The accompanying path-local patch makes only FindID skip the two existing
// account/common write prefixes. Site, identity, policy and shell reads are real.
func (s NativeFindIDPages) PrepareNativeFindIDPage(ctx context.Context, r *http.Request, values legacy.RequestValues, session *ASPNETSession) (NativeFindIDPage, error) {
	if r == nil || r.URL == nil || r.URL.Path != frontend.FindIDPath {
		return NativeFindIDPage{}, ErrNativeFindIDDependencies
	}
	page, err := s.Pages.resolve(ctx, r, values, session, NativeMemberLayoutView)
	if err != nil {
		return NativeFindIDPage{}, err
	}
	public := frontend.ClonePageContext(page.context)
	if err := frontend.ValidatePageContextNavigation(public); err != nil {
		return NativeFindIDPage{}, err
	}
	// Public forms never carry an incoming credential SID. This does not change
	// the resolved identity or turn a real member into a fabricated guest.
	public.SID = ""
	if navigation := public.Navigation; navigation != nil {
		for _, target := range []*string{&navigation.LoginURL, &navigation.MyFileURL, &navigation.LogoutURL, &navigation.RegistrationURL} {
			if *target == "" {
				continue
			}
			u, err := url.Parse(*target)
			if err != nil {
				return NativeFindIDPage{}, err
			}
			query, err := url.ParseQuery(u.RawQuery)
			if err != nil {
				return NativeFindIDPage{}, err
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
	return NativeFindIDPage{Context: public, SiteID: page.envelope.Site.SiteID, Access: page.access,
		DenialMessage: page.message, SetCookies: page.cookies, CustomLayout: page.layout}, nil
}

func NewNativeFindIDService(pages NativeMemberPages, sessions *ASPNETSessionStore, users repository.Users) (*NativeFindIDService, error) {
	profiles, profileOK := pages.Profiles.(repository.Users)
	classes, classOK := pages.Classes.(repository.Users)
	sites, siteOK := pages.Requests.Sites.(repository.Users)
	if sessions == nil || pages.Settings == nil || pages.Matching.IndexOf == nil || pages.Matching.StartsWith == nil ||
		!profileOK || !classOK || !siteOK || profiles.DB != users.DB || classes.DB != users.DB || sites.DB != users.DB ||
		profiles.Timeout != users.Timeout || classes.Timeout != users.Timeout || sites.Timeout != users.Timeout {
		return nil, ErrNativeFindIDDependencies
	}
	store, err := repository.NewNativeFindIDRepository(users)
	if err != nil {
		return nil, err
	}
	return &NativeFindIDService{Pages: NativeFindIDPages{Pages: pages}, Sessions: sessions, Store: store}, nil
}
