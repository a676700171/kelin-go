package auth

import (
	"errors"
	"slices"

	"kelin-go/internal/legacy"
)

type WAPLinkModifyState struct {
	*WAPLoadBodyState
	InstanceName, Action, ID, Page, INFO, ERROR legacy.Text
	Book                                        *WAPLinkModel
	BLL                                         any
}

func NewWAPLinkModifyState(instance legacy.Text) *WAPLinkModifyState {
	x := legacy.TextFromString
	return &WAPLinkModifyState{WAPLoadBodyState: newWAPBaseState(), InstanceName: instance,
		Action: x(""), ID: x(""), Page: x(""), INFO: x(""), ERROR: x(""), Book: &WAPLinkModel{}}
}

type WAPLinkModifySteps struct {
	RequestValue          func(legacy.Text) (legacy.Text, error)
	Query                 func() (legacy.Text, error)
	Manager               func(legacy.Text, legacy.Text, legacy.Text) error
	NewLink               func(legacy.Text) (any, error)
	GetModel              func(any, int64) (*WAPLinkModel, error)
	ParseInt64            func(legacy.Text) (int64, error)
	Int64Text             func(int64) (legacy.Text, error)
	Trim                  func(legacy.Text) (legacy.Text, error)
	ShowTip               func(legacy.Text, legacy.Text) error
	End                   func() error
	Update                func(any, *WAPLinkModel) (int64, error)
	ExceptionString       func(error) (legacy.Text, error)
	IsPending, IsTerminal func(error) bool
}

func LoadWAPLinkModify(s *WAPLinkModifyState, base WAPHomepageSteps, p WAPLinkModifySteps) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPLinkModifyPage(s, p)
}

func LoadWAPLinkModifyPage(s *WAPLinkModifyState, p WAPLinkModifySteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	// These reads precede both original catch blocks. The BLL is a local;
	// the exported BLL field only exposes its last assignment for inspection.
	s.Action = wapLinkModifyRequest(p, "action")
	s.ID = wapLinkModifyRequest(p, "id")
	s.Page = wapLinkModifyRequest(p, "page")
	var owner any
	s.BLL = nil
	catch := func(inner error) error {
		if inner == nil || errors.Is(inner, ErrWAPLinkPending) || wapBookListUnfinished(inner, p.IsPending) ||
			(p.IsTerminal != nil && p.IsTerminal(inner)) {
			return inner
		}
		wapLinkNeed(p.ExceptionString != nil, "admin_WAPmodify Exception.ToString")
		s.ERROR = wapBookActionMust(p.ExceptionString(inner))
		return nil
	}
	if err := catch(loadWAPLinkModifyRead(s, p, &owner)); err != nil {
		return err
	}
	// A caught ordinary first-stage exception does not skip the write stage.
	if textEqual(s.Action, "gomod") {
		return catch(loadWAPLinkModifyWrite(s, p, owner))
	}
	return nil
}

func wapLinkModifyRequest(p WAPLinkModifySteps, key string) legacy.Text {
	wapLinkNeed(p.RequestValue != nil, "GetRequestValue("+key+")")
	return wapBookActionMust(p.RequestValue(legacy.TextFromString(key)))
}

func wapLinkModifyParse(p WAPLinkModifySteps, value legacy.Text) int64 {
	if p.ParseInt64 != nil {
		return wapBookActionMust(p.ParseInt64(value))
	}
	return wapBookActionMust(legacy.ParseCLRInt64ZhCN(value))
}

func loadWAPLinkModifyRead(s *WAPLinkModifyState, p WAPLinkModifySteps, owner *any) (err error) {
	defer wapBookActionRecover(&err)
	x := legacy.TextFromString
	if s.Class == nil {
		return legacy.ErrCLRNullString
	}
	admin := s.Class.Admin
	wapLinkNeed(p.Query != nil, "GetUrlQueryString")
	back := wapBookActionMust(p.Query())
	wapLinkNeed(p.Manager != nil, "CheckManagerLvl(03)")
	wapBookActionMustError(p.Manager(x("03"), admin, back))
	wapLinkNeed(p.NewLink != nil, "new link BLL")
	*owner = wapBookActionMust(p.NewLink(s.InstanceName))
	s.BLL = *owner
	receiver := *owner
	id := wapLinkModifyParse(p, s.ID)
	if wapNullModelReference(receiver) {
		return legacy.ErrCLRNullString
	}
	wapLinkNeed(p.GetModel != nil, "link.GetModel")
	s.Book = wapBookActionMust(p.GetModel(receiver, id))
	if s.Book == nil {
		wapLinkNeed(p.Query != nil, "GetUrlQueryString(missing)")
		back = wapBookActionMust(p.Query())
		wapLinkNeed(p.ShowTip != nil, "ShowTipInfo(missing)")
		wapBookActionMustError(p.ShowTip(x("\u4e0d\u5b58\u5728\uff0c\u6216\u5df2\u5220\u9664\uff01"), back))
	}
	guard := func(class bool) {
		model := s.Book
		if model == nil {
			panic(wapBookActionFailure{legacy.ErrCLRNullString})
		}
		number := model.UserID
		if class {
			number = model.ClassID
		}
		wapLinkNeed(p.Int64Text != nil, "link identity.ToString")
		value := wapBookActionMust(p.Int64Text(number))
		inherited := s.SiteID
		if class {
			inherited = s.ClassID
		}
		if (value == nil) != (inherited == nil) || !slices.Equal(value, inherited) {
			wapLinkNeed(p.End != nil, "Response.End")
			wapBookActionMustError(p.End())
		}
	}
	guard(false)
	guard(true)
	return nil
}

func loadWAPLinkModifyWrite(s *WAPLinkModifyState, p WAPLinkModifySteps, owner any) (err error) {
	defer wapBookActionRecover(&err)
	for _, key := range []string{"book_title", "book_author", "book_pub", "book_content"} {
		// CLR captures the setter receiver before evaluating the request reader.
		model := s.Book
		value := wapLinkModifyRequest(p, key)
		if model == nil {
			return legacy.ErrCLRNullString
		}
		switch key {
		case "book_title":
			model.Title = value
		case "book_author":
			model.Author = value
		case "book_pub":
			model.Pub = value
		case "book_content":
			model.Content = value
		}
	}
	model := s.Book
	maker := wapLinkModifyParse(p, s.UserID)
	if model == nil {
		return legacy.ErrCLRNullString
	}
	model.MakerID = maker
	trim := func(content bool) legacy.Text {
		model := s.Book
		if model == nil {
			panic(wapBookActionFailure{legacy.ErrCLRNullString})
		}
		value := model.Title
		if content {
			value = model.Content
		}
		if value == nil {
			panic(wapBookActionFailure{legacy.ErrCLRNullString})
		}
		wapLinkNeed(p.Trim != nil, "link text.Trim")
		return wapBookActionMust(p.Trim(value))
	}
	if !textEqual(trim(false), "") && !textEqual(trim(true), "") {
		receiver, model := owner, s.Book
		if wapNullModelReference(receiver) {
			return legacy.ErrCLRNullString
		}
		wapLinkNeed(p.Update != nil, "link.Update")
		wapBookActionMust(p.Update(receiver, model))
		s.INFO = legacy.TextFromString("OK")
	} else {
		s.INFO = legacy.TextFromString("NULL")
	}
	return nil
}
