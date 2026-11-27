package frontend

import (
	"errors"

	"github.com/gin-gonic/gin"
)

// All four P0 services are required. An optional, already constructed forum
// supplies its real public routes; absence never fabricates a provider.
type SiteFrontend struct {
	home          *HomepageFrontend
	account       *MemberAccountFrontend
	forum         *ForumFrontend
	guestLanguage *GuestLanguageFrontend
	guestSkin     *GuestSkinFrontend
	registered    bool
}

func NewSiteFrontend(home HomepagePageService, login LoginPageService, myfile MyFilePageService, logout LogoutPageService, forum *ForumFrontend) (*SiteFrontend, error) {
	h, err := NewHomepageFrontend(home)
	if err != nil {
		return nil, err
	}
	a, err := NewMemberAccountFrontend(login, myfile, logout)
	if err != nil {
		return nil, err
	}
	if forum != nil {
		if err := forum.validate(); err != nil {
			return nil, err
		}
	}
	return &SiteFrontend{home: h, account: a, forum: forum}, nil
}

func (f *SiteFrontend) RegisterNativeRoutes(r *gin.Engine) error {
	if f == nil || f.home == nil || nativeServiceMissing(f.home.service) || f.account == nil {
		return errors.New("native site requires homepage and account services")
	}
	a := f.account
	if a.login == nil || a.myfile == nil || a.logout == nil || nativeServiceMissing(a.login.service) || nativeServiceMissing(a.myfile.service) || nativeServiceMissing(a.logout.service) {
		return errors.New("native site account is incomplete")
	}
	routes := f.home.nativeRoutes()
	routes = append(routes, a.login.nativeRoutes()...)
	routes = append(routes, a.myfile.nativeRoutes()...)
	routes = append(routes, a.logout.nativeRoutes()...)
	if f.forum != nil {
		if err := f.forum.validate(); err != nil {
			return err
		}
		routes = append(routes, f.forum.nativeRoutes()...)
	}
	if f.guestLanguage != nil {
		routes = append(routes, f.guestLanguage.nativeRoutes()...)
	}
	if f.guestSkin != nil {
		routes = append(routes, f.guestSkin.nativeRoutes()...)
	}
	if err := registerNativeRoutes(r, routes); err != nil {
		return err
	}
	f.registered = true
	return nil
}

func (f *SiteFrontend) InstallGuestLanguage(service GuestLanguagePageService) error {
	if f == nil || f.registered || f.guestLanguage != nil {
		return errors.New("native guest language owner must be installed once before route registration")
	}
	page, err := NewGuestLanguageFrontend(service)
	if err != nil {
		return err
	}
	f.guestLanguage = page
	return nil
}

func (f *SiteFrontend) InstallGuestSkin(service GuestSkinPageService) error {
	if f == nil || f.registered || f.guestSkin != nil {
		return errors.New("native guest skin owner must be installed once before route registration")
	}
	page, err := NewGuestSkinFrontend(service)
	if err != nil {
		return err
	}
	f.guestSkin = page
	return nil
}
