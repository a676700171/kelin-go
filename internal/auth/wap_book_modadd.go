package auth

import (
	"errors"
	"fmt"
	"slices"

	"kelin-go/internal/legacy"
)

var ErrWAPBookModAddPending = errors.New("original Book_View_modadd dependency is pending")

func wapBookModAddPending(name string) error {
	return fmt.Errorf("%w: %s", ErrWAPBookModAddPending, name)
}

type WAPBookModAddState struct {
	*WAPLoadBodyState
	InstanceName, Action, ID, LPage, INFO, ERROR, BookContent, TitleMax, ContentMax legacy.Text
	Book                                                                            *WAPBBSModel
}

type wapBookModAddConstructorHooks struct {
	NewModel func() (*WAPBBSModel, error)
	Store    func(*WAPBookModAddState, string, any) error
	Base     func(*WAPBookModAddState) (*WAPLoadBodyState, error)
}

func NewWAPBookModAddState(config func(legacy.Text) (legacy.Text, error)) (*WAPBookModAddState, error) {
	return newWAPBookModAddState(config, nil)
}

func newWAPBookModAddState(config func(legacy.Text) (legacy.Text, error), h *wapBookModAddConstructorHooks) (*WAPBookModAddState, error) {
	s := &WAPBookModAddState{}
	if config == nil {
		return s, wapBookModAddPending("GetAppString(InstanceName)")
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
	}{
		{"action", "", &s.Action}, {"id", "", &s.ID}, {"lpage", "", &s.LPage}, {"INFO", "", &s.INFO}, {"ERROR", "", &s.ERROR},
		{"book_content", "", &s.BookContent}, {"titlemax", "2", &s.TitleMax}, {"contentmax", "2", &s.ContentMax},
	} {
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

type WAPBookModAddPageSteps struct {
	WAPBookEndPageSteps
	Update         func(any, *WAPBBSModel) error
	ModelSet       func(*WAPBBSModel, string, any) error
	ClassNumber    func(*WAPClassModel, string) (int64, error)
	ArrayPart      func(legacy.Text, uint16, int) (legacy.Text, error)
	IsNumeric      func(legacy.Text) (bool, error)
	IndexOf        WAPCultureIndexOf
	IsCheckManager func(legacy.Text, legacy.Text) (bool, error)
	IsUserManager  func(legacy.Text, legacy.Text, legacy.Text) (bool, error)
	End            func() error
}

func LoadWAPBookModAdd(s *WAPBookModAddState, base WAPHomepageSteps, page WAPBookModAddPageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPBookModAddPage(s, page)
}

type wapBookModAddRun struct {
	s *WAPBookModAddState
	p WAPBookModAddPageSteps
}

func (r wapBookModAddRun) need(ok bool, name string) {
	if !ok {
		panic(wapBookActionFailure{wapBookModAddPending(name)})
	}
}
func (r wapBookModAddRun) reference(v any) {
	if wapNullModelReference(v) {
		panic(wapBookActionFailure{legacy.ErrCLRNullString})
	}
}
func (r wapBookModAddRun) text(v legacy.Text) legacy.Text {
	if v == nil {
		panic(wapBookActionFailure{legacy.ErrCLRNullString})
	}
	return v
}
func (r wapBookModAddRun) request(name string) legacy.Text {
	r.need(r.p.RequestValue != nil, "GetRequestValue")
	return wapBookActionMust(r.p.RequestValue(legacy.TextFromString(name)))
}
func (r wapBookModAddRun) class(name string) legacy.Text {
	m := r.s.Class
	r.reference(m)
	if r.p.ClassText != nil {
		return wapBookActionMust(r.p.ClassText(m, name))
	}
	switch name {
	case "typePath":
		return m.TypePath
	case "smallimg":
		return m.SmallImg
	case "adminusername":
		return m.Admin
	}
	panic(wapBookActionFailure{wapBookModAddPending("class " + name)})
}
func (r wapBookModAddRun) childID() int64 {
	m := r.s.Class
	r.reference(m)
	if r.p.ClassNumber != nil {
		return wapBookActionMust(r.p.ClassNumber(m, "childid"))
	}
	return m.ParentID
}
func (r wapBookModAddRun) bookText(name string) legacy.Text {
	m := r.s.Book
	r.reference(m)
	if r.p.BookText != nil {
		return wapBookActionMust(r.p.BookText(m, name))
	}
	switch name {
	case "book_title":
		return m.BookTitle
	case "book_content":
		return m.BookContent
	case "book_pub":
		return m.BookPub
	case "whylock":
		return m.WhyLock
	}
	panic(wapBookActionFailure{wapBookModAddPending("book text " + name)})
}
func (r wapBookModAddRun) bookNumber(name string) int64 {
	m := r.s.Book
	r.reference(m)
	if r.p.BookNumber != nil {
		return wapBookActionMust(r.p.BookNumber(m, name))
	}
	switch name {
	case "id":
		return m.ID
	case "userid":
		return m.UserID
	case "book_classid":
		return m.BookClassID
	case "ischeck":
		return m.IsCheck
	case "islock":
		return m.IsLock
	}
	panic(wapBookActionFailure{wapBookModAddPending("book number " + name)})
}
func (r wapBookModAddRun) set(m *WAPBBSModel, name string, value legacy.Text) {
	r.reference(m)
	if r.p.ModelSet != nil {
		wapBookActionMust(true, r.p.ModelSet(m, name, value))
		return
	}
	switch name {
	case "book_title":
		m.BookTitle = value
	case "book_content":
		m.BookContent = value
	case "whylock":
		m.WhyLock = value
	default:
		panic(wapBookActionFailure{wapBookModAddPending("setter " + name)})
	}
}
func (r wapBookModAddRun) tip(message, back legacy.Text) {
	r.need(r.p.ShowTip != nil, "ShowTipInfo")
	wapBookActionMust(true, r.p.ShowTip(message, back))
}
func (r wapBookModAddRun) array(value legacy.Text, index int) legacy.Text {
	if r.p.ArrayPart != nil {
		return wapBookActionMust(r.p.ArrayPart(value, '|', index))
	}
	return BasePageArrayPart(value, '|', index)
}
func (r wapBookModAddRun) bookBack() legacy.Text {
	t := legacy.TextFromString
	return concatWAPGateText(t("bbs/book_view.aspx?siteid="), r.s.SiteID, t("&amp;classid="), wapBookActionNumber(r.bookNumber("book_classid")), t("&amp;id="), wapBookActionNumber(r.bookNumber("id")), t("&amp;lpage="), r.s.LPage)
}

func LoadWAPBookModAddPage(s *WAPBookModAddState, p WAPBookModAddPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	r, t, cat := wapBookModAddRun{s, p}, legacy.TextFromString, concatWAPGateText
	if !textEqual(s.ClassID, "0") {
		path := r.text(r.class("typePath"))
		lower := p.Lower
		if lower == nil {
			lower = legacy.CLRLowerZhCN
		}
		if !textEqual(wapBookActionMust(lower(path)), "bbs/index.aspx") {
			r.tip(t("\u62b1\u6b49\uff0c\u5f53\u524d\u8bbf\u95ee\u7684\u680f\u76eeID\u5bf9\u5e94\u975e\u8bba\u575b\u6a21\u5757\uff0c\u8bf7\u8054\u7cfb\u7ad9\u957f\u5904\u7406\u3002"), t(""))
		}
	}
	s.Action = r.request("action")
	s.ID = r.request("id")
	s.LPage = r.request("lpage")
	if textEqual(r.array(r.class("smallimg"), 4), "1") {
		r.tip(t("\u7eed\u8d34\u529f\u80fd\u5df2\u5173\u95ed\uff01\u3010\u7248\u52a1\u3011\u2192\u3010\u66f4\u591a\u680f\u76ee\u5c5e\u6027\u3011\u4e2d\u8bbe\u7f6e\u3002"), cat(t("wapindex.aspx?siteid="), s.SiteID, t("&amp;classid="), wapBookActionNumber(r.childID())))
	}
	user := s.UserID
	back := cat(t("bbs/book_view_mod.aspx?siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;id="), s.ID, t("&amp;lpage="), s.LPage)
	r.need(p.IsLogin != nil, "IsLogin")
	wapBookActionMust(true, p.IsLogin(user, back))
	r.need(p.NeedPassWordToAdmin != nil, "needPassWordToAdmin")
	wapBookActionMust(true, p.NeedPassWordToAdmin())
	r.need(p.NewBLL != nil, "new wap_bbs_BLL")
	bll := wapBookActionMust(p.NewBLL(s.InstanceName))
	id := wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.ID))
	r.reference(bll)
	r.need(p.GetModel != nil, "wap_bbs_BLL.GetModel")
	s.Book = wapBookActionMust(p.GetModel(bll, id))
	// All returning validation tips rejoin the independent site/class gates.
	if s.Book == nil {
		r.tip(t("\u5df2\u5220\u9664\uff01\u6216\u4e0d\u5b58\u5728\uff01"), t(""))
	} else if r.bookNumber("ischeck") == 1 {
		r.tip(t("\u6b63\u5728\u5ba1\u6838\u4e2d\uff01"), t(""))
	} else if !slices.Equal(wapBookActionNumber(r.bookNumber("book_classid")), s.ClassID) {
		r.tip(t("\u680f\u76eeID\u5bf9\u4e0d\u4e0a\uff01\u53ef\u80fd\u6ca1\u6709\u4f20classid\u503c\uff01"), t(""))
	} else if r.bookNumber("islock") == 1 {
		r.tip(t("\u6b64\u8d34\u5df2\u9501\uff01"), r.bookBack())
	} else if r.bookNumber("islock") == 2 {
		r.tip(t("\u6b64\u8d34\u5df2\u7ed3\uff01"), r.bookBack())
	}
	if !slices.Equal(wapBookActionNumber(r.bookNumber("userid")), s.SiteID) {
		r.need(p.End != nil, "Response.End")
		wapBookActionMust(true, p.End())
	}
	if !slices.Equal(wapBookActionNumber(r.bookNumber("book_classid")), s.ClassID) {
		r.need(p.End != nil, "Response.End")
		wapBookActionMust(true, p.End())
	}
	user = s.UserID
	pub := r.text(r.bookText("book_pub"))
	if (user == nil) != (pub == nil) || !slices.Equal(user, pub) {
		admin := r.class("adminusername")
		back := cat(t("bbs/book_view_admin.aspx?siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;lpage="), s.LPage, t("&amp;id="), s.ID)
		r.need(p.CheckManager != nil, "CheckManagerLvl(string,string,string)")
		wapBookActionMust(true, p.CheckManager(t("04"), admin, back))
	}
	if !textEqual(s.Action, "gomod") {
		return nil
	}
	mutationErr := func() (err error) { defer wapBookActionRecover(&err); r.submit(bll); return nil }()
	if mutationErr == nil {
		return nil
	}
	if errors.Is(mutationErr, ErrWAPBookModAddPending) || errors.Is(mutationErr, legacy.ErrCLRVisitFormatPending) || wapBookListUnfinished(mutationErr, p.IsPending) {
		return mutationErr
	}
	r.need(p.ExceptionText != nil, "Exception.ToString")
	s.ERROR = wapBookActionMust(p.ExceptionText(mutationErr))
	return nil
}
