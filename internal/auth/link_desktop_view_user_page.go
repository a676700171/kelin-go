package auth

import (
	"errors"
	"fmt"
	"reflect"
	"sync/atomic"

	"kelin-go/internal/legacy"
)

var (
	ErrLinkDesktopViewUserPending       = errors.New("original link/viewUser dependency pending")
	ErrLinkDesktopViewUserNullReference = errors.New("original link/viewUser CLR null reference")
)

type LinkDesktopViewUserState struct {
	*BasePageState
	InstanceName, CommandType, CommandResult, HangBiaoShi legacy.Text
	Domain, LoadPageTime                                  legacy.Text
}

type LinkDesktopViewUserConstructorSteps struct {
	Config func(legacy.Text) (legacy.Text, error)
	Base   BasePageInitSteps
}

func NewLinkDesktopViewUserState(p LinkDesktopViewUserConstructorSteps) (*LinkDesktopViewUserState, error) {
	s := &LinkDesktopViewUserState{BasePageState: &BasePageState{}}
	if p.Config == nil {
		return s, linkDesktopViewUserPending("derived GetAppString")
	}
	instance, err := p.Config(legacy.TextFromString("InstanceName"))
	if err != nil {
		return s, err
	}
	s.InstanceName = instance
	s.CommandType = legacy.Text{}
	s.CommandResult = legacy.Text{}
	s.HangBiaoShi = legacy.Text{}
	s.Domain = legacy.Text{}
	s.LoadPageTime = legacy.Text{}
	// Base initialization has its own fresh configuration lookup and Load hook.
	return s, InitBasePage(s.BasePageState, p.Base)
}

// The owner shares one instance per original type/application lifetime, not
// per request or Session. Only individual immutable string references are
// atomic; there is deliberately no whole-page or multi-read lock.
type LinkDesktopViewUserStatics struct {
	bookID atomic.Pointer[legacy.Text]
	ready  atomic.Bool
}

func NewLinkDesktopViewUserStatics() *LinkDesktopViewUserStatics {
	s := &LinkDesktopViewUserStatics{}
	empty := legacy.Text{}
	s.bookID.Store(&empty)
	s.ready.Store(true)
	return s
}

func (s *LinkDesktopViewUserStatics) ReadBookID() (legacy.Text, error) {
	if s == nil || !s.ready.Load() {
		return nil, linkDesktopViewUserPending("viewUser type-static lifetime")
	}
	return linkDesktopViewUserCopy(*s.bookID.Load()), nil
}

func (s *LinkDesktopViewUserStatics) WriteBookID(value legacy.Text) error {
	if s == nil || !s.ready.Load() {
		return linkDesktopViewUserPending("viewUser type-static lifetime")
	}
	immutable := linkDesktopViewUserCopy(value)
	s.bookID.Store(&immutable)
	return nil
}

type LinkDesktopViewUserStaticSteps struct {
	Read  func() (legacy.Text, error)
	Write func(legacy.Text) error
}

func (s *LinkDesktopViewUserStatics) Steps() LinkDesktopViewUserStaticSteps {
	return LinkDesktopViewUserStaticSteps{Read: s.ReadBookID, Write: s.WriteBookID}
}

type LinkDesktopViewUserBindSteps struct {
	ManagerLvl    func() (legacy.Text, error)
	SiteID        func() (legacy.Text, error)
	NewBLL        func(legacy.Text) (any, error)
	Repeater      func() (any, error)
	GetList       func(any, int32, legacy.Text, legacy.Text) (any, error)
	SetDataSource func(any, any) error
	DataBind      func(any) error
}

type LinkDesktopViewUserPageSteps struct {
	Now               func() (any, error)
	Page              func() (any, error)
	IsPostBack        func(any) (bool, error)
	CheckManager      func(legacy.Text) error
	RequestValue      func(legacy.Text) (legacy.Text, error)
	Lower             func(legacy.Text) (legacy.Text, error)
	Check, Uncheck    func(*LinkDesktopViewUserState) (legacy.Text, error)
	Delete            func(*LinkDesktopViewUserState) (legacy.Text, error)
	Static            LinkDesktopViewUserStaticSteps
	Binding           LinkDesktopViewUserBindSteps
	Domain            func() (legacy.Text, error)
	SubtractDateTime  func(any, any) (any, error)
	TotalMilliseconds func(any) (float64, error)
	DoubleToString    func(float64) (legacy.Text, error)
}

// The caller must run the actual BasePage/control lifecycle first. Request,
// permission, culture, commands, storage, and formatting remain distinct seams.
func LoadLinkDesktopViewUserPage(s *LinkDesktopViewUserState, p LinkDesktopViewUserPageSteps) error {
	if s == nil || s.BasePageState == nil {
		return linkDesktopViewUserPending("constructed viewUser page")
	}
	if p.Now == nil {
		return linkDesktopViewUserPending("DateTime.Now")
	}
	first, err := p.Now()
	if err != nil {
		return err
	}
	if p.Page == nil {
		return linkDesktopViewUserPending("Control.Page")
	}
	page, err := p.Page()
	if err != nil {
		return err
	}
	if linkDesktopViewUserNull(page) {
		return ErrLinkDesktopViewUserNullReference
	}
	if p.IsPostBack == nil {
		return linkDesktopViewUserPending("Page.IsPostBack")
	}
	postback, err := p.IsPostBack(page)
	if err != nil {
		return err
	}
	if !postback {
		if p.CheckManager == nil {
			return linkDesktopViewUserPending("BasePage.CheckManagerLvl")
		}
		if err := p.CheckManager(legacy.TextFromString("03")); err != nil {
			return err
		}
	}
	if p.RequestValue == nil {
		return linkDesktopViewUserPending("BasePage.GetRequestValue")
	}
	command, err := p.RequestValue(legacy.TextFromString("CommandType"))
	if err != nil {
		return err
	}
	s.CommandType = command
	if command == nil {
		return ErrLinkDesktopViewUserNullReference
	}
	if p.Lower == nil {
		return linkDesktopViewUserPending("CommandType.ToLower current culture")
	}
	lower, err := p.Lower(command)
	if err != nil {
		return err
	}
	var action func(*LinkDesktopViewUserState) (legacy.Text, error)
	matchedAction := false
	switch {
	case lower == nil:
	case textEqual(lower, "edit"):
		s.CommandResult = legacy.Text{}
	case textEqual(lower, "check"):
		action = p.Check
		matchedAction = true
	case textEqual(lower, "uncheck"):
		action = p.Uncheck
		matchedAction = true
	case textEqual(lower, "del"):
		action = p.Delete
		matchedAction = true
	}
	if matchedAction {
		if action == nil {
			return linkDesktopViewUserPending("original viewUser command method")
		}
		result, err := action(s)
		if err != nil {
			return err
		}
		s.CommandResult = result
	}
	id, err := p.RequestValue(legacy.TextFromString("bookid"))
	if err != nil {
		return err
	}
	if p.Static.Write == nil {
		return linkDesktopViewUserPending("static bookid assignment")
	}
	if err := p.Static.Write(id); err != nil {
		return err
	}
	if err := BindLinkDesktopViewUser(s, p.Static, p.Binding); err != nil {
		return err
	}
	if p.Domain == nil {
		return linkDesktopViewUserPending("BasePage.Domain")
	}
	domain, err := p.Domain()
	if err != nil {
		return err
	}
	s.Domain = domain
	second, err := p.Now()
	if err != nil {
		return err
	}
	if p.SubtractDateTime == nil {
		return linkDesktopViewUserPending("DateTime subtraction")
	}
	span, err := p.SubtractDateTime(second, first)
	if err != nil {
		return err
	}
	if p.TotalMilliseconds == nil {
		return linkDesktopViewUserPending("TimeSpan.TotalMilliseconds")
	}
	ms, err := p.TotalMilliseconds(span)
	if err != nil {
		return err
	}
	if p.DoubleToString == nil {
		return linkDesktopViewUserPending("Double.ToString current culture")
	}
	formatted, err := p.DoubleToString(ms)
	if err != nil {
		return err
	}
	s.LoadPageTime = formatted
	return nil
}

func BindLinkDesktopViewUser(s *LinkDesktopViewUserState, static LinkDesktopViewUserStaticSteps, p LinkDesktopViewUserBindSteps) error {
	if s == nil {
		return linkDesktopViewUserPending("viewUser bind state")
	}
	if static.Read == nil {
		return linkDesktopViewUserPending("static bookid read")
	}
	x, cat := legacy.TextFromString, linkDesktopViewUserConcat
	firstID, err := static.Read()
	if err != nil {
		return err
	}
	where := cat(x(" id="), firstID)
	secondID, err := static.Read()
	if err != nil {
		return err
	}
	unused := cat(x(" book_id="), secondID)
	if p.ManagerLvl == nil {
		return linkDesktopViewUserPending("BasePage.ManagerLvl")
	}
	level, err := p.ManagerLvl()
	if err != nil {
		return err
	}
	if !textEqual(level, "00") {
		if p.SiteID == nil {
			return linkDesktopViewUserPending("BasePage.SiteId")
		}
		site, err := p.SiteID()
		if err != nil {
			return err
		}
		where = cat(where, x(" and userid="), site)
		otherSite, err := p.SiteID()
		if err != nil {
			return err
		}
		unused = cat(unused, x(" and siteid="), otherSite)
	}
	_ = unused
	if p.NewBLL == nil {
		return linkDesktopViewUserPending("wap_link_BLL constructor")
	}
	bll, err := p.NewBLL(s.InstanceName)
	if err != nil {
		return err
	}
	if p.Repeater == nil {
		return linkDesktopViewUserPending("TopRepeater field")
	}
	setterReceiver, err := p.Repeater()
	if err != nil {
		return err
	}
	if linkDesktopViewUserNull(bll) {
		return ErrLinkDesktopViewUserNullReference
	}
	if p.GetList == nil {
		return linkDesktopViewUserPending("wap_link_BLL.GetList")
	}
	data, err := p.GetList(bll, 1, where, legacy.Text{})
	if err != nil {
		return err
	}
	if linkDesktopViewUserNull(setterReceiver) {
		return ErrLinkDesktopViewUserNullReference
	}
	if p.SetDataSource == nil {
		return linkDesktopViewUserPending("Repeater.DataSource")
	}
	if err := p.SetDataSource(setterReceiver, data); err != nil {
		return err
	}
	bindReceiver, err := p.Repeater()
	if err != nil {
		return err
	}
	if linkDesktopViewUserNull(bindReceiver) {
		return ErrLinkDesktopViewUserNullReference
	}
	if p.DataBind == nil {
		return linkDesktopViewUserPending("Repeater.DataBind")
	}
	return p.DataBind(bindReceiver)
}

func linkDesktopViewUserPending(step string) error {
	return fmt.Errorf("%w: %s", ErrLinkDesktopViewUserPending, step)
}

func linkDesktopViewUserCopy(value legacy.Text) legacy.Text {
	if value == nil {
		return nil
	}
	return append(legacy.Text{}, value...)
}

func linkDesktopViewUserConcat(values ...legacy.Text) legacy.Text {
	out := legacy.Text{}
	for _, value := range values {
		out = append(out, value...)
	}
	return out
}

func linkDesktopViewUserNull(value any) bool {
	if value == nil {
		return true
	}
	v := reflect.ValueOf(value)
	switch v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return v.IsNil()
	}
	return false
}
