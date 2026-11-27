package frontend

import (
	"context"
	"net/http"
)

type AdminLayoutClassPageKind string

const (
	AdminLayoutClassLayout AdminLayoutClassPageKind = "layout"
	AdminLayoutClassAdd    AdminLayoutClassPageKind = "add"
	AdminLayoutClassModify AdminLayoutClassPageKind = "modify"
)

// Resolve owns the real gate, cache, selected models and commands. Conversion
// is pure and receives the complete source-ordered native 07 body exactly once.
type AdminLayoutClassPageService interface {
	ResolveAdminLayoutClassPage(context.Context, *http.Request, AdminLayoutClassPageKind) (AdminLayoutClassPageResult, error)
	ConvertAdminLayoutBody(context.Context, PageContext, string) (*HomepageContent, error)
}

type AdminLayoutClassPageResult struct {
	Status            int
	SetCookies        []string
	RedirectURL       string
	View              AdminLayoutClassPageView
	ModuleUnavailable *AdminLayoutClassModuleUnavailable
	Gate              *AdminLayoutClassGateView
}

type AdminLayoutClassModuleUnavailable struct {
	TypeID    string
	Confirmed bool
}

type AdminLayoutClassPageView struct {
	PageContext
	CustomLayout                                                 *NativePageLayout
	Kind                                                         AdminLayoutClassPageKind
	SiteID, ClassID, UserID, SID                                 string
	SourceVersion, Lang, Random                                  string
	AdmissionConfirmed, DisplayConfirmed, VersionSwitchConfirmed bool
	VersionSwitch, Error                                         *HomepageContent
	Layout                                                       *AdminLayoutClassLayoutView
	Add                                                          *AdminLayoutClassAddView
	Modify                                                       *AdminLayoutClassModifyView
}

// A link is an original native descriptor, not an assertion that a route is
// installed. Required targets stay active; their real owners integrate later.
type AdminLayoutClassLink struct{ URL string }

type AdminLayoutClassSelected struct {
	ClassID, ParentID, ClassName, Position string
	SiteList                               int
	SiteImage, Introduce, SiteDownTip      *string
}

type AdminLayoutClassChild struct {
	ClassID, TypePath, ClassName string
	SiteRowRemark                *string
	Insert, Modify, Layout       AdminLayoutClassLink
}

type AdminLayoutClassLayoutView struct {
	CacheFreshReadConfirmed                                                               bool
	SelectedConfirmed, ChildrenConfirmed, CacheClearedConfirmed, WholeConversionConfirmed bool
	Selected                                                                              AdminLayoutClassSelected
	Children                                                                              []AdminLayoutClassChild
	Management, CSS, Browse                                                               AdminLayoutClassLink
	PositionLeft, PositionCenter, PositionRight                                           AdminLayoutClassLink
	AddClass, Cache, GlobalTop, Logo                                                      AdminLayoutClassLink
	ShowHide, MyFile, Skin, Language, MobileAgent                                         AdminLayoutClassLink
	Top, Bottom, GlobalBottom, Parent, Root                                               AdminLayoutClassLink
	LogoURL                                                                               string
}

type AdminLayoutClassOutcome struct {
	Info             string
	SuccessConfirmed bool
}

type AdminLayoutClassFields struct {
	ClassName, TypeID, IsModel, AdminUsername, Rank    string
	NeedMoney, SubMoney, AllowUser, Password, IsHidden string
}

type AdminLayoutClassCategory struct{ TypeID, TypeName string }

type AdminLayoutClassEditorCommon struct {
	AdminLayoutClassOutcome
	Fields                                                       AdminLayoutClassFields
	Categories                                                   []AdminLayoutClassCategory
	ValuesConfirmed, CategoriesConfirmed, FormOperationConfirmed bool
	MemberIdentity, Return                                       AdminLayoutClassLink
}

type AdminLayoutClassAddView struct {
	AdminLayoutClassEditorCommon
	ParentClassName, SiteRowRemark string
}

type AdminLayoutClassModifyView struct {
	AdminLayoutClassEditorCommon
	SelectedClassID, ParentID, CompactIsHidden string
	Delete                                     AdminLayoutClassLink
}

// Gate is standalone and mutually exclusive with every normal/private view.
type AdminLayoutClassGateState string

const (
	AdminLayoutClassPasswordRequired AdminLayoutClassGateState = "password-required"
	AdminLayoutClassPasswordRejected AdminLayoutClassGateState = "password-rejected"
	AdminLayoutClassAccessDenied     AdminLayoutClassGateState = "access-denied"
)

type AdminLayoutClassGateView struct {
	PageContext
	CustomLayout  *NativePageLayout
	State         AdminLayoutClassGateState
	SourceVersion string
	Confirmed     bool
	Message       *HomepageContent
	Password      *MemberPasswordPrompt
	Home, Return  AdminLayoutClassLink
}
