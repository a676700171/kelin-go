package frontend

import (
	"errors"

	"github.com/gin-gonic/gin"
)

// Every registered page requires its real service; assets are registered once.
// NewMemberSessionFrontend also requires the native logout service.
type MemberFrontend struct {
	login  *LoginFrontend
	search *SearchFrontend
	myfile *MyFileFrontend
	logout *LogoutFrontend
}

// MemberAccountFrontend registers only the account pages. Search must be
// integrated separately; its absence must not be filled by a dummy service.
type MemberAccountFrontend struct {
	login  *LoginFrontend
	myfile *MyFileFrontend
	logout *LogoutFrontend
}

func NewMemberAccountFrontend(login LoginPageService, myfile MyFilePageService, logout LogoutPageService) (*MemberAccountFrontend, error) {
	l, err := NewLoginFrontend(login)
	if err != nil {
		return nil, err
	}
	m, err := NewMyFileFrontend(myfile)
	if err != nil {
		return nil, err
	}
	o, err := NewLogoutFrontend(logout)
	if err != nil {
		return nil, err
	}
	return &MemberAccountFrontend{login: l, myfile: m, logout: o}, nil
}

func (f *MemberAccountFrontend) RegisterNativeRoutes(r *gin.Engine) error {
	if f == nil || f.login == nil || f.myfile == nil || f.logout == nil ||
		nativeServiceMissing(f.login.service) || nativeServiceMissing(f.myfile.service) || nativeServiceMissing(f.logout.service) {
		return errors.New("native account frontend requires login, myfile and logout services")
	}
	routes := append(f.login.nativeRoutes(), f.myfile.nativeRoutes()...)
	routes = append(routes, f.logout.nativeRoutes()...)
	return registerNativeRoutes(r, routes)
}

func NewMemberFrontend(login LoginPageService, search SearchPageService, myfile MyFilePageService) (*MemberFrontend, error) {
	l, err := NewLoginFrontend(login)
	if err != nil {
		return nil, err
	}
	s, err := NewSearchFrontend(search)
	if err != nil {
		return nil, err
	}
	m, err := NewMyFileFrontend(myfile)
	if err != nil {
		return nil, err
	}
	return &MemberFrontend{login: l, search: s, myfile: m}, nil
}

func NewMemberSessionFrontend(login LoginPageService, search SearchPageService, myfile MyFilePageService, logout LogoutPageService) (*MemberFrontend, error) {
	f, err := NewMemberFrontend(login, search, myfile)
	if err != nil {
		return nil, err
	}
	l, err := NewLogoutFrontend(logout)
	if err != nil {
		return nil, err
	}
	f.logout = l
	return f, nil
}

func (f *MemberFrontend) RegisterNativeRoutes(r *gin.Engine) error {
	if f == nil || f.login == nil || f.search == nil || f.myfile == nil {
		return errors.New("native member frontend page services are required")
	}
	routes := append(f.login.nativeRoutes(), f.search.nativeRoutes()...)
	routes = append(routes, f.myfile.nativeRoutes()...)
	if f.logout != nil {
		routes = append(routes, f.logout.nativeRoutes()...)
	}
	return registerNativeRoutes(r, routes)
}
