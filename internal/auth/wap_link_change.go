package auth

import (
	"errors"
	"slices"

	"kelin-go/internal/legacy"
)

type WAPLinkChangeState struct {
	*WAPLoadBodyState
	InstanceName, Action, ID, ToClassID, Page, INFO, ERROR legacy.Text
	Book                                                   *WAPLinkModel
	Classes                                                *WAPClassList
	BLL                                                    any
}

func NewWAPLinkChangeState(instance legacy.Text) *WAPLinkChangeState {
	x := legacy.TextFromString
	return &WAPLinkChangeState{WAPLoadBodyState: newWAPBaseState(), InstanceName: instance,
		Action: x(""), ID: x(""), ToClassID: x(""), Page: x(""), INFO: x(""), ERROR: x(""),
		Book: &WAPLinkModel{}, Classes: WAPClassListFromRows([]*WAPClassModel{})}
}

type WAPLinkChangeSteps struct {
	RequestValue          func(legacy.Text) (legacy.Text, error)
	Query                 func() (legacy.Text, error)
	Manager               func(legacy.Text, legacy.Text, legacy.Text) error
	NewLink               func(legacy.Text) (any, error)
	GetModel              func(any, int64) (*WAPLinkModel, error)
	NewClasses            func(legacy.Text) (any, error)
	Classes               func(any, int64, legacy.Text) (*WAPClassList, error)
	ParseInt64            func(legacy.Text) (int64, error)
	Int64Text             func(int64) (legacy.Text, error)
	End                   func() error
	Update                func(any, *WAPLinkModel) (int64, error)
	ExceptionString       func(error) (legacy.Text, error)
	IsPending, IsTerminal func(error) bool
}

func LoadWAPLinkChange(s *WAPLinkChangeState, base WAPHomepageSteps, p WAPLinkChangeSteps) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPLinkChangePage(s, p)
}

// Reads, manager, model/class queries and the site guard precede the only
// original try. BLL is observational; Update uses the saved local receiver.
func LoadWAPLinkChangePage(s *WAPLinkChangeState, p WAPLinkChangeSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	x := legacy.TextFromString
	s.Action = wapLinkChangeRequest(p, "action")
	s.ID = wapLinkChangeRequest(p, "id")
	s.Page = wapLinkChangeRequest(p, "page")
	s.ToClassID = s.ClassID
	if s.Class == nil {
		return legacy.ErrCLRNullString
	}
	admin := s.Class.Admin
	wapLinkNeed(p.Query != nil, "admin_WAPchange GetUrlQueryString")
	back := wapBookActionMust(p.Query())
	wapLinkNeed(p.Manager != nil, "admin_WAPchange CheckManagerLvl(03)")
	wapBookActionMustError(p.Manager(x("03"), admin, back))
	wapLinkNeed(p.NewLink != nil, "admin_WAPchange new wap_link_BLL")
	owner := wapBookActionMust(p.NewLink(s.InstanceName))
	s.BLL = owner
	receiver := owner
	id := wapLinkChangeParse(p, s.ID)
	if wapNullModelReference(receiver) {
		return legacy.ErrCLRNullString
	}
	wapLinkNeed(p.GetModel != nil, "admin_WAPchange GetModel")
	s.Book = wapBookActionMust(p.GetModel(receiver, id))
	wapLinkNeed(p.NewClasses != nil, "admin_WAPchange new class_BLL")
	classesOwner := wapBookActionMust(p.NewClasses(s.InstanceName))
	receiver = classesOwner
	site := wapLinkChangeParse(p, s.SiteID)
	if wapNullModelReference(receiver) {
		return legacy.ErrCLRNullString
	}
	wapLinkNeed(p.Classes != nil, "admin_WAPchange GetFromPathList")
	s.Classes = wapBookActionMust(p.Classes(receiver, site, x("link/index.aspx")))
	model := s.Book
	if model == nil {
		return legacy.ErrCLRNullString
	}
	format := p.Int64Text
	if format == nil {
		format = legacy.FormatCLRMembershipInt64ZhCN
	}
	user := wapBookActionMust(format(model.UserID))
	inherited := s.SiteID
	if (user == nil) != (inherited == nil) || !slices.Equal(user, inherited) {
		wapLinkNeed(p.End != nil, "admin_WAPchange Response.End")
		wapBookActionMustError(p.End())
	}
	if !textEqual(s.Action, "gomod") {
		return nil
	}
	inner := loadWAPLinkChangeWrite(s, p, owner)
	if inner == nil || errors.Is(inner, ErrWAPLinkPending) || wapBookListUnfinished(inner, p.IsPending) ||
		p.IsTerminal != nil && p.IsTerminal(inner) {
		return inner
	}
	wapLinkNeed(p.ExceptionString != nil, "admin_WAPchange Exception.ToString")
	s.ERROR = wapBookActionMust(p.ExceptionString(inner))
	return nil
}

func wapLinkChangeRequest(p WAPLinkChangeSteps, name string) legacy.Text {
	wapLinkNeed(p.RequestValue != nil, "admin_WAPchange GetRequestValue("+name+")")
	return wapBookActionMust(p.RequestValue(legacy.TextFromString(name)))
}

func wapLinkChangeParse(p WAPLinkChangeSteps, value legacy.Text) int64 {
	parse := p.ParseInt64
	if parse == nil {
		parse = legacy.ParseCLRInt64ZhCN
	}
	return wapBookActionMust(parse(value))
}

func loadWAPLinkChangeWrite(s *WAPLinkChangeState, p WAPLinkChangeSteps, owner any) (err error) {
	defer wapBookActionRecover(&err)
	s.ToClassID = wapLinkChangeRequest(p, "toclassid")
	model := s.Book
	classID := wapLinkChangeParse(p, s.ToClassID)
	if model == nil {
		return legacy.ErrCLRNullString
	}
	model.ClassID = classID
	model = s.Book
	makerID := wapLinkChangeParse(p, s.UserID)
	if model == nil {
		return legacy.ErrCLRNullString
	}
	model.MakerID = makerID
	// Preserve the original empty comparison after both Parse/setter calls.
	if textEqual(s.ToClassID, "") {
		s.INFO = legacy.TextFromString("NULL")
		return nil
	}
	receiver, book := owner, s.Book
	if wapNullModelReference(receiver) {
		return legacy.ErrCLRNullString
	}
	wapLinkNeed(p.Update != nil, "admin_WAPchange wap_link_BLL.Update")
	wapBookActionMust(p.Update(receiver, book))
	s.INFO = legacy.TextFromString("OK")
	return nil
}
