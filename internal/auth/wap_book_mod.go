package auth

import (
	"errors"
	"fmt"
	"slices"

	"kelin-go/internal/legacy"
)

var ErrWAPBookModPending = errors.New("original Book_View_mod dependency is pending")

func wapBookModPending(name string) error { return fmt.Errorf("%w: %s", ErrWAPBookModPending, name) }

type WAPBookModState struct {
	*WAPLoadBodyState
	InstanceName, Action, ID, LPage, INFO, ERROR, TitleMax, ContentMax legacy.Text
	Book                                                               *WAPBBSModel
}

type wapBookModConstructorHooks struct {
	NewModel func() (*WAPBBSModel, error)
	Store    func(*WAPBookModState, string, any) error
	Base     func(*WAPBookModState) (*WAPLoadBodyState, error)
}

func NewWAPBookModState(config func(legacy.Text) (legacy.Text, error)) (*WAPBookModState, error) {
	return newWAPBookModState(config, nil)
}

func newWAPBookModState(config func(legacy.Text) (legacy.Text, error), h *wapBookModConstructorHooks) (*WAPBookModState, error) {
	s := &WAPBookModState{}
	if config == nil {
		return s, wapBookModPending("GetAppString(InstanceName)")
	}
	value, err := config(legacy.TextFromString("InstanceName"))
	if err != nil {
		return s, err
	}
	s.InstanceName = value
	store := func(name string, value any) error {
		if h != nil && h.Store != nil {
			return h.Store(s, name, value)
		}
		return nil
	}
	if err := store("a", value); err != nil {
		return s, err
	}
	model := NewWAPBBSModel()
	if h != nil && h.NewModel != nil {
		model, err = h.NewModel()
		if err != nil {
			return s, err
		}
	}
	s.Book = model
	if err := store("bbsVo", model); err != nil {
		return s, err
	}
	for _, field := range []struct {
		name, value string
		out         *legacy.Text
	}{{"action", "", &s.Action}, {"id", "", &s.ID}, {"lpage", "", &s.LPage}, {"INFO", "", &s.INFO}, {"ERROR", "", &s.ERROR}, {"titlemax", "2", &s.TitleMax}, {"contentmax", "2", &s.ContentMax}} {
		*field.out = legacy.TextFromString(field.value)
		if err := store(field.name, *field.out); err != nil {
			return s, err
		}
	}
	if h != nil && h.Base != nil {
		base, err := h.Base(s)
		if err != nil {
			return s, err
		}
		s.WAPLoadBodyState = base
	} else {
		s.WAPLoadBodyState = newWAPBaseState()
	}
	return s, nil
}

type WAPBookModPageSteps struct {
	WAPBookEndPageSteps
	Update         func(any, *WAPBBSModel) error
	ModelSet       func(*WAPBBSModel, string, any) error
	URLtoWAP       func(legacy.Text) (legacy.Text, error)
	ArrayPart      func(legacy.Text, uint16, int) (legacy.Text, error)
	IsNumeric      func(legacy.Text) (bool, error)
	IndexOf        WAPCultureIndexOf
	ParseInt64     func(legacy.Text) (int64, error)
	ParseInt32     func(legacy.Text) (int32, error)
	IsCheckManager func(legacy.Text, legacy.Text) (bool, error)
	End            func() error
}

func LoadWAPBookMod(s *WAPBookModState, base WAPHomepageSteps, page WAPBookModPageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPBookModPage(s, page)
}

type wapBookModRun struct {
	s *WAPBookModState
	p WAPBookModPageSteps
}

func (r wapBookModRun) need(ok bool, name string) {
	if !ok {
		panic(wapBookActionFailure{wapBookModPending(name)})
	}
}
func (r wapBookModRun) reference(value any) {
	if wapNullModelReference(value) {
		panic(wapBookActionFailure{legacy.ErrCLRNullString})
	}
}
func (r wapBookModRun) text(value legacy.Text) legacy.Text {
	if value == nil {
		panic(wapBookActionFailure{legacy.ErrCLRNullString})
	}
	return value
}
func (r wapBookModRun) request(name string) legacy.Text {
	r.need(r.p.RequestValue != nil, "GetRequestValue")
	return wapBookActionMust(r.p.RequestValue(legacy.TextFromString(name)))
}
func (r wapBookModRun) class(name string) legacy.Text {
	model := r.s.Class
	r.reference(model)
	if r.p.ClassText != nil {
		return wapBookActionMust(r.p.ClassText(model, name))
	}
	switch name {
	case "adminusername":
		return model.Admin
	case "smallimg":
		return model.SmallImg
	}
	panic(wapBookActionFailure{wapBookModPending("class " + name)})
}
func (r wapBookModRun) bookText(name string) legacy.Text {
	model := r.s.Book
	r.reference(model)
	if r.p.BookText != nil {
		return wapBookActionMust(r.p.BookText(model, name))
	}
	switch name {
	case "book_title":
		return model.BookTitle
	case "book_content":
		return model.BookContent
	case "book_pub":
		return model.BookPub
	case "whylock":
		return model.WhyLock
	}
	panic(wapBookActionFailure{wapBookModPending("book text " + name)})
}
func (r wapBookModRun) bookNumber(name string) int64 {
	model := r.s.Book
	r.reference(model)
	if r.p.BookNumber != nil {
		return wapBookActionMust(r.p.BookNumber(model, name))
	}
	switch name {
	case "id":
		return model.ID
	case "userid":
		return model.UserID
	case "book_classid":
		return model.BookClassID
	case "ischeck":
		return model.IsCheck
	case "islock":
		return model.IsLock
	}
	panic(wapBookActionFailure{wapBookModPending("book number " + name)})
}
func (r wapBookModRun) set(model *WAPBBSModel, name string, value any) {
	r.reference(model)
	if r.p.ModelSet != nil {
		wapBookActionMust(true, r.p.ModelSet(model, name, value))
		return
	}
	switch name {
	case "book_title":
		model.BookTitle = value.(legacy.Text)
	case "book_content":
		model.BookContent = value.(legacy.Text)
	case "viewtype":
		model.ViewType = value.(int64)
	case "viewmoney":
		model.ViewMoney = value.(int64)
	case "whylock":
		model.WhyLock = value.(legacy.Text)
	default:
		panic(wapBookActionFailure{wapBookModPending("book setter " + name)})
	}
}
func (r wapBookModRun) tip(message, back legacy.Text) {
	r.need(r.p.ShowTip != nil, "ShowTipInfo")
	wapBookActionMust(true, r.p.ShowTip(message, back))
}
func (r wapBookModRun) parse(value legacy.Text) int64 {
	fn := r.p.ParseInt64
	if fn == nil {
		fn = legacy.ParseCLRInt64ZhCN
	}
	return wapBookActionMust(fn(value))
}
func (r wapBookModRun) bookBack() legacy.Text {
	t := legacy.TextFromString
	return concatWAPGateText(t("bbs/book_view.aspx?siteid="), r.s.SiteID, t("&amp;classid="), wapBookActionNumber(r.bookNumber("book_classid")), t("&amp;id="), wapBookActionNumber(r.bookNumber("id")), t("&amp;lpage="), r.s.LPage)
}

func wapBookModTextEqual(a, b legacy.Text) bool {
	return (a == nil) == (b == nil) && slices.Equal(a, b)
}

func LoadWAPBookModPage(s *WAPBookModState, p WAPBookModPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	r, t, cat := wapBookModRun{s, p}, legacy.TextFromString, concatWAPGateText
	s.Action = r.request("action")
	s.ID = r.request("id")
	s.LPage = r.request("lpage")
	r.need(p.NewBLL != nil, "new wap_bbs_BLL")
	bll := wapBookActionMust(p.NewBLL(s.InstanceName))
	id := r.parse(s.ID)
	r.reference(bll)
	r.need(p.GetModel != nil, "wap_bbs_BLL.GetModel")
	s.Book = wapBookActionMust(p.GetModel(bll, id))
	// Every returning tip rejoins the site gate, skipping later tip branches.
	if s.Book == nil {
		r.tip(t("\u5df2\u5220\u9664\uff01\u6216\u4e0d\u5b58\u5728\uff01"), t(""))
	} else if r.bookNumber("ischeck") == 1 {
		r.tip(t("\u6b63\u5728\u5ba1\u6838\u4e2d\uff01"), t(""))
	} else if !wapBookModTextEqual(wapBookActionNumber(r.bookNumber("book_classid")), s.ClassID) {
		r.tip(t("\u680f\u76eeID\u5bf9\u4e0d\u4e0a\uff01\u53ef\u80fd\u6ca1\u6709\u4f20classid\u503c\uff01"), t(""))
	} else if r.bookNumber("islock") == 1 {
		r.tip(t("\u6b64\u8d34\u5df2\u9501\uff01"), r.bookBack())
	} else if r.bookNumber("islock") == 2 {
		r.tip(t("\u6b64\u8d34\u5df2\u7ed3\uff01"), r.bookBack())
	}
	if !wapBookModTextEqual(wapBookActionNumber(r.bookNumber("userid")), s.SiteID) {
		r.need(p.End != nil, "Response.End")
		wapBookActionMust(true, p.End())
	}
	if !wapBookModTextEqual(wapBookActionNumber(r.bookNumber("book_classid")), s.ClassID) {
		r.need(p.End != nil, "Response.End")
		wapBookActionMust(true, p.End())
	}
	user := s.UserID
	pub := r.text(r.bookText("book_pub")) // Original book_pub.ToString().
	if !wapBookModTextEqual(user, pub) {
		admin := r.class("adminusername")
		back := cat(t("bbs/book_view_admin.aspx?siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;lpage="), s.LPage, t("&amp;id="), s.ID)
		r.need(p.CheckManager != nil, "CheckManagerLvl(string,string,string)")
		wapBookActionMust(true, p.CheckManager(t("04"), admin, back))
	} else {
		user := s.UserID
		back := cat(t("bbs/book_view_mod.aspx?siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;id="), s.ID, t("&amp;lpage="), s.LPage)
		r.need(p.IsLogin != nil, "IsLogin")
		wapBookActionMust(true, p.IsLogin(user, back))
		r.need(p.NeedPassWordToAdmin != nil, "needPassWordToAdmin")
		wapBookActionMust(true, p.NeedPassWordToAdmin())
	}
	if !textEqual(s.Action, "gomod") {
		return nil
	}
	return r.submit(bll)
}
