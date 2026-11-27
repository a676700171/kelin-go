package frontend

import (
	"errors"

	"github.com/gin-gonic/gin"
)

type ForumFrontend struct {
	search  *SearchFrontend
	list    *BookListFrontend
	view    *BookViewFrontend
	replies *BookRepliesFrontend
}

func NewForumFrontend(search SearchPageService, list BookListPageService) (*ForumFrontend, error) {
	s, err := NewSearchFrontend(search)
	if err != nil {
		return nil, err
	}
	l, err := NewBookListFrontend(list)
	if err != nil {
		return nil, err
	}
	return &ForumFrontend{search: s, list: l}, nil
}

// P1 adds the real detail provider without changing P0's two-service registrar.
func NewForumDetailFrontend(search SearchPageService, list BookListPageService, view BookViewPageService) (*ForumFrontend, error) {
	f, err := NewForumFrontend(search, list)
	if err != nil {
		return nil, err
	}
	v, err := NewBookViewFrontend(view)
	if err != nil {
		return nil, err
	}
	f.view = v
	return f, nil
}

// Replies are an explicit real read capability; older constructors stay unchanged.
func NewForumRepliesFrontend(search SearchPageService, list BookListPageService, view BookViewPageService, replies BookRepliesPageService) (*ForumFrontend, error) {
	f, err := NewForumDetailFrontend(search, list, view)
	if err != nil {
		return nil, err
	}
	b, err := NewBookRepliesFrontend(replies)
	if err != nil {
		return nil, err
	}
	f.replies = b
	return f, nil
}

func (f *ForumFrontend) validate() error {
	if f == nil || f.search == nil || f.list == nil || nativeServiceMissing(f.search.service) || nativeServiceMissing(f.list.service) {
		return errors.New("native forum frontend requires search and book list services")
	}
	if f.view != nil && nativeServiceMissing(f.view.service) {
		return errors.New("native forum detail service is incomplete")
	}
	if f.replies != nil && (f.view == nil || nativeServiceMissing(f.replies.service)) {
		return errors.New("native forum replies requires complete detail and replies services")
	}
	return nil
}

func (f *ForumFrontend) nativeRoutes() []nativeRoute {
	routes := append(f.search.nativeRoutes(), f.list.nativeRoutes()...)
	if f.view != nil {
		routes = append(routes, f.view.nativeRoutes()...)
	}
	if f.replies != nil {
		routes = append(routes, f.replies.nativeRoutes()...)
	}
	return routes
}

func (f *ForumFrontend) RegisterNativeRoutes(r *gin.Engine) error {
	if err := f.validate(); err != nil {
		return err
	}
	return registerNativeRoutes(r, f.nativeRoutes())
}

// This combined registrar avoids duplicate shared assets when both the real
// account and forum services are available. The account-only batch is unchanged.
type MemberForumFrontend struct {
	member *MemberFrontend
	list   *BookListFrontend
}

func NewMemberForumFrontend(login LoginPageService, search SearchPageService, myfile MyFilePageService, logout LogoutPageService, list BookListPageService) (*MemberForumFrontend, error) {
	m, err := NewMemberSessionFrontend(login, search, myfile, logout)
	if err != nil {
		return nil, err
	}
	l, err := NewBookListFrontend(list)
	if err != nil {
		return nil, err
	}
	return &MemberForumFrontend{member: m, list: l}, nil
}

func (f *MemberForumFrontend) RegisterNativeRoutes(r *gin.Engine) error {
	if f == nil || f.member == nil || f.list == nil {
		return errors.New("native member/forum page services are required")
	}
	m := f.member
	if m.login == nil || m.search == nil || m.myfile == nil || m.logout == nil || nativeServiceMissing(m.login.service) || nativeServiceMissing(m.search.service) || nativeServiceMissing(m.myfile.service) || nativeServiceMissing(m.logout.service) || nativeServiceMissing(f.list.service) {
		return errors.New("native member/forum requires all five real page services")
	}
	routes := append(m.login.nativeRoutes(), m.search.nativeRoutes()...)
	routes = append(routes, m.myfile.nativeRoutes()...)
	routes = append(routes, m.logout.nativeRoutes()...)
	routes = append(routes, f.list.nativeRoutes()...)
	return registerNativeRoutes(r, routes)
}
