package auth

import (
	"errors"

	"kelin-go/internal/legacy"
)

type WAPIsCheckManagerActionSteps struct {
	IsLogin             func(legacy.Text, legacy.Text) error
	UserText            func(any, string) (legacy.Text, error)
	IndexOf             WAPCultureIndexOf
	Lang                func(legacy.Text) (legacy.Text, error)
	ShowTip             func(legacy.Text, legacy.Text) error
	NeedPassWordToAdmin func() error
}

// The three-argument IsCheckManagerLvl is not the allow04 CheckManager action:
// it always checks both memberships and reaches the password after a tip returns.
func RequireWAPIsCheckManager(s *WAPLoadBodyState, allowed, admin, back legacy.Text, p WAPIsCheckManagerActionSteps) error {
	if s == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	if p.IsLogin == nil {
		return wapRequestValuePending("IsCheckManagerLvl IsLogin")
	}
	if err := p.IsLogin(s.UserID, back); err != nil {
		return err
	}
	bar := legacy.TextFromString("|")
	if p.IndexOf == nil {
		return wapRequestValuePending("IsCheckManagerLvl classadmin.IndexOf")
	}
	position, err := p.IndexOf(concatWAPGateText(bar, admin, bar), concatWAPGateText(bar, s.UserID, bar))
	if err != nil {
		return err
	}
	classAllowed := position >= 0
	wrappedAllowed := concatWAPGateText(bar, allowed, bar)
	user := s.User
	if wapNullModelReference(user) {
		return legacy.ErrCLRNullString
	}
	get := p.UserText
	if get == nil {
		get = WAPUserModelAccessors().UserText
	}
	level, err := get(user, "managerlvl")
	if err != nil {
		return err
	}
	position, err = p.IndexOf(wrappedAllowed, concatWAPGateText(bar, level, bar))
	if err != nil {
		return err
	}
	if !classAllowed && position < 0 {
		if p.Lang == nil || p.ShowTip == nil {
			return wapRequestValuePending("IsCheckManagerLvl GetLang/ShowTipInfo")
		}
		message, err := p.Lang(legacy.TextFromString("\u60a8\u6ca1\u6709\u6743\u9650\uff01|\u60a8\u6c92\u6709\u6b0a\u9650\uff01|You do not have permission!"))
		if err != nil {
			return err
		}
		if err := p.ShowTip(message, back); err != nil {
			return err
		}
	}
	if p.NeedPassWordToAdmin == nil {
		return wapRequestValuePending("IsCheckManagerLvl needPassWordToAdmin")
	}
	return p.NeedPassWordToAdmin()
}

// The old boolean overload accepts four exact allow codes, not a feature list.
// All other allow codes return false after the guest/class-admin decisions.
func CheckWAPManagerLevel(allow, admin legacy.Text, p WAPInputManagerSteps) (bool, error) {
	if p.UserID == nil {
		return false, wapRequestValuePending("CheckManagerLvl userid")
	}
	id, err := p.UserID()
	if err != nil || textEqual(id, "0") {
		return false, err
	}
	bar := legacy.TextFromString("|")
	wrappedAdmin := concatWAPGateText(bar, admin, bar)
	id, err = p.UserID()
	if err != nil {
		return false, err
	}
	if p.IndexOf == nil {
		return false, wapRequestValuePending("CheckManagerLvl classadmin.IndexOf")
	}
	position, err := p.IndexOf(wrappedAdmin, concatWAPGateText(bar, id, bar))
	if err != nil || position >= 0 {
		return position >= 0 && err == nil, err
	}
	var levels []string
	switch {
	case textEqual(allow, "00"):
		levels = []string{"00"}
	case textEqual(allow, "01"):
		levels = []string{"00", "01"}
	case textEqual(allow, "03"):
		levels = []string{"00", "01", "03"}
	case textEqual(allow, "04"):
		levels = []string{"00", "01", "03", "04"}
	default:
		return false, nil
	}
	for _, accepted := range levels {
		if p.User == nil || p.ManagerLevel == nil {
			return false, wapRequestValuePending("CheckManagerLvl userVo.managerlvl")
		}
		user, err := p.User()
		if err != nil {
			return false, err
		}
		if wapNullModelReference(user) {
			return false, legacy.ErrCLRNullString
		}
		level, err := p.ManagerLevel(user)
		if err != nil {
			return false, err
		}
		if !textEqual(level, accepted) {
			continue
		}
		if accepted != "04" {
			return true, nil
		}
		if p.RequestURL == nil || p.Lower == nil || p.StartsWith == nil {
			return false, wapRequestValuePending("CheckManagerLvl Request URL culture")
		}
		url, err := p.RequestURL()
		if err != nil {
			return false, err
		}
		if url == nil {
			return false, legacy.ErrCLRNullString
		}
		url, err = p.Lower(url)
		if err != nil {
			return false, err
		}
		if url == nil {
			return false, legacy.ErrCLRNullString
		}
		return p.StartsWith(url, legacy.TextFromString("/bbs/"))
	}
	return false, nil
}

// These are shared dependency mechanics, not a shared reply-action lifecycle.
type WAPBookRePageSteps struct {
	WAPBookEndPageSteps
	NewReplyBLL          func(legacy.Text) (any, error)
	GetReplyModel        func(any, int64) (*WAPBBSReplyModel, error)
	ReplyText            func(*WAPBBSReplyModel, string) (legacy.Text, error)
	ReplyNumber          func(*WAPBBSReplyModel, string) (int64, error)
	IsCheckManagerAction func(legacy.Text, legacy.Text, legacy.Text) error
	QueryURL             func() (legacy.Text, error)
}

type wapBookReRun struct {
	base    *WAPLoadBodyState
	reply   **WAPBBSReplyModel
	p       WAPBookRePageSteps
	pending func(string) error
}

func (r wapBookReRun) need(ok bool, name string) {
	if !ok {
		panic(wapBookActionFailure{r.pending(name)})
	}
}

func (r wapBookReRun) reference(v any) {
	if wapNullModelReference(v) {
		panic(wapBookActionFailure{legacy.ErrCLRNullString})
	}
}

func (r wapBookReRun) text(v legacy.Text) legacy.Text {
	if v == nil {
		panic(wapBookActionFailure{legacy.ErrCLRNullString})
	}
	return v
}

func (r wapBookReRun) request(name string) legacy.Text {
	r.need(r.p.RequestValue != nil, "GetRequestValue")
	return wapBookActionMust(r.p.RequestValue(legacy.TextFromString(name)))
}

func (r wapBookReRun) class(name string) legacy.Text {
	m := r.base.Class
	r.reference(m)
	if r.p.ClassText != nil {
		return wapBookActionMust(r.p.ClassText(m, name))
	}
	if name == "typePath" {
		return m.TypePath
	}
	return m.Admin
}

func (r wapBookReRun) column() {
	if textEqual(r.base.ClassID, "0") {
		return
	}
	path := r.text(r.class("typePath"))
	lower := r.p.Lower
	if lower == nil {
		lower = legacy.CLRLowerZhCN
	}
	if !textEqual(wapBookActionMust(lower(path)), "bbs/index.aspx") {
		r.tip(legacy.TextFromString("\u62b1\u6b49\uff0c\u5f53\u524d\u8bbf\u95ee\u7684\u680f\u76eeID\u5bf9\u5e94\u975e\u8bba\u575b\u6a21\u5757\uff0c\u8bf7\u8054\u7cfb\u7ad9\u957f\u5904\u7406\u3002"), legacy.TextFromString(""))
	}
}

func (r wapBookReRun) tip(message, back legacy.Text) {
	r.need(r.p.ShowTip != nil, "ShowTipInfo")
	wapBookActionMust(true, r.p.ShowTip(message, back))
}

func (r wapBookReRun) replyText(name string) legacy.Text {
	m := *r.reply
	r.reference(m)
	if r.p.ReplyText != nil {
		return wapBookActionMust(r.p.ReplyText(m, name))
	}
	switch name {
	case "content":
		return m.Content
	case "nickname":
		return m.Nickname
	case "devid":
		return m.DevID
	}
	panic(wapBookActionFailure{r.pending("reply " + name)})
}

func (r wapBookReRun) replyNumber(name string) int64 {
	m := *r.reply
	r.reference(m)
	if r.p.ReplyNumber != nil {
		return wapBookActionMust(r.p.ReplyNumber(m, name))
	}
	switch name {
	case "userid":
		return m.UserID
	case "id":
		return m.ID
	case "bookid":
		return m.BookID
	case "classid":
		return m.ClassID
	case "book_top":
		return m.BookTop
	}
	panic(wapBookActionFailure{r.pending("reply " + name)})
}

func (r wapBookReRun) userText(name string) legacy.Text {
	m := r.base.User
	r.reference(m)
	get := r.p.UserText
	if get == nil {
		get = WAPUserModelAccessors().UserText
	}
	return wapBookActionMust(get(m, name))
}

func wapBookReBack(base *WAPLoadBodyState, id, page, lpage, ot legacy.Text) legacy.Text {
	t := legacy.TextFromString
	return concatWAPGateText(t("bbs/book_re.aspx?action=class&amp;siteid="), base.SiteID, t("&amp;classid="), base.ClassID, t("&amp;lpage="), lpage, t("&amp;page="), page, t("&amp;ot="), ot, t("&amp;id="), id)
}

func (r wapBookReRun) manager(back func() legacy.Text) {
	admin := r.class("adminusername")
	target := back()
	r.need(r.p.IsCheckManagerAction != nil, "IsCheckManagerLvl(string,string,string)")
	wapBookActionMust(true, r.p.IsCheckManagerAction(legacy.TextFromString("|00|01|03|04|"), admin, target))
}

func (r wapBookReRun) loadReply(instance legacy.Text, id *legacy.Text) any {
	r.need(r.p.NewReplyBLL != nil, "new wap_bbsre_BLL")
	bll := wapBookActionMust(r.p.NewReplyBLL(instance))
	number := wapBookActionMust(legacy.ParseCLRInt64ZhCN(*id))
	r.reference(bll)
	r.need(r.p.GetReplyModel != nil, "wap_bbsre_BLL.GetModel")
	*r.reply = wapBookActionMust(r.p.GetReplyModel(bll, number))
	return bll
}

func (r wapBookReRun) clear(id legacy.Text) {
	key := concatWAPGateText(legacy.TextFromString("bbsRe"), r.base.SiteID, id)
	r.need(r.p.ClearCache != nil, "WapTool.ClearDataBBSRe")
	wapBookActionMust(true, r.p.ClearCache(key))
}

func (r wapBookReRun) write(build func() legacy.Text) {
	owner := r.base.BLL
	sql := build()
	r.reference(owner)
	r.need(r.p.UpdateSQL != nil, "MainBll.UpdateSQL")
	wapBookActionMust(true, r.p.UpdateSQL(owner, sql))
}

func (r wapBookReRun) mutation(page error, body func(), errorOut *legacy.Text) error {
	err := func() (err error) { defer wapBookActionRecover(&err); body(); return nil }()
	if err == nil {
		return nil
	}
	if errors.Is(err, page) || errors.Is(err, ErrWAPAttachmentListPending) || errors.Is(err, ErrWAPBBSReplyListPending) || errors.Is(err, legacy.ErrCLRVisitFormatPending) || wapBookListUnfinished(err, r.p.IsPending) {
		return err
	}
	r.need(r.p.ExceptionText != nil, "Exception.ToString")
	*errorOut = wapBookActionMust(r.p.ExceptionText(err))
	return nil
}

type wapBookReConstructorField struct {
	name string
	out  *legacy.Text
}

func wapBookReInitialize(config func(legacy.Text) (legacy.Text, error), instance *legacy.Text, fields []wapBookReConstructorField, reply **WAPBBSReplyModel, frame **WAPLoadBodyState, pending func(string) error, store func(string, any) error, base func() (*WAPLoadBodyState, error)) error {
	if config == nil {
		return pending("GetAppString(InstanceName)")
	}
	value, err := config(legacy.TextFromString("InstanceName"))
	if err != nil {
		return err
	}
	*instance = value
	if err := store("a", value); err != nil {
		return err
	}
	for _, f := range fields {
		*f.out = legacy.TextFromString("")
		if err := store(f.name, *f.out); err != nil {
			return err
		}
	}
	*reply = nil
	if err := store("bbsReVo", *reply); err != nil {
		return err
	}
	valueBase, err := base()
	if err != nil {
		return err
	}
	*frame = valueBase
	return nil
}
