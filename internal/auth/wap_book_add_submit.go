package auth

import (
	"errors"
	"math"
	"slices"
	"strconv"

	"kelin-go/internal/legacy"
)

type WAPBookAddSubmitSteps struct {
	ClassText              func(*WAPClassModel, string) (legacy.Text, error)
	SiteText, UserText     func(any, string) (legacy.Text, error)
	SiteNumber, UserNumber func(any, string) (int64, error)
	RequestValue           func(legacy.Text) (legacy.Text, error)
	ArrayPart              func(legacy.Text, uint16, int) (legacy.Text, error)
	SiteDefault            func(legacy.Text, int32) (legacy.Text, error)
	IsNumeric              func(legacy.Text) (bool, error)
	ParseInt64             func(legacy.Text) (int64, error)
	ParseInt32             func(legacy.Text) (int32, error)
	IndexOf                WAPCultureIndexOf
	Lower                  func(legacy.Text) (legacy.Text, error)
	Session                func() (any, error)
	SessionGet             func(any, legacy.Text) (any, error)
	SessionSet             func(any, legacy.Text, legacy.Text) error
	StringEqualsObject     func(legacy.Text, any) (bool, error)
	ShowTip                func(legacy.Text, legacy.Text) error
	IsCheckManager         func(legacy.Text, legacy.Text) (bool, error)
	MyID                   func(legacy.Text, legacy.Text) (legacy.Text, error)
	CardIDNames            func(legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error)
	DailyCount             func(legacy.Text, legacy.Text, legacy.Text, legacy.Text) (bool, error)
	LockUser               func(legacy.Text, legacy.Text, legacy.Text) (int64, error)
	NewBBSBLL              func(legacy.Text) (any, error)
	NewModel               func() (*WAPBBSModel, error)
	ModelSet               func(*WAPBBSModel, string, any) error
	Add                    func(any, *WAPBBSModel) (int64, error)
	Now                    func() (legacy.CLRDateTimeValue, error)
	UpdateSQL              func(any, legacy.Text) (int64, error)
	GetShowImg             func(legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error)
	Visit                  func(legacy.Text) error
	ClearBBS, ClearTemp    func(legacy.Text) error
	ExceptionString        func(error) (legacy.Text, error)
	ErrorToString          func(legacy.Text) (legacy.Text, error)
	IsPending              func(error) bool
}

type wapBookAddSubmitRun struct {
	s *WAPBookAddState
	p WAPBookAddSubmitSteps
}

func (r wapBookAddSubmitRun) need(ok bool, name string) {
	if !ok {
		panic(wapBookAddFailure{wapBookAddPending("submit " + name)})
	}
}
func (r wapBookAddSubmitRun) reference(v any) {
	if wapNullModelReference(v) {
		panic(wapBookAddFailure{legacy.ErrCLRNullString})
	}
}
func (r wapBookAddSubmitRun) text(v legacy.Text) legacy.Text {
	if v == nil {
		panic(wapBookAddFailure{legacy.ErrCLRNullString})
	}
	return v
}
func (r wapBookAddSubmitRun) request(name string) legacy.Text {
	r.need(r.p.RequestValue != nil, "GetRequestValue")
	return addMust(r.p.RequestValue(legacy.TextFromString(name)))
}
func (r wapBookAddSubmitRun) class(name string) legacy.Text {
	m := r.s.Class
	r.reference(m)
	if r.p.ClassText != nil {
		return addMust(r.p.ClassText(m, name))
	}
	switch name {
	case "smallimg":
		return m.SmallImg
	case "adminusername":
		return m.Admin
	}
	panic(wapBookAddFailure{wapBookAddPending("submit class " + name)})
}
func (r wapBookAddSubmitRun) modelText(model any, name string, site bool) legacy.Text {
	r.reference(model)
	fn := r.p.UserText
	if site {
		fn = r.p.SiteText
	}
	if fn != nil {
		return addMust(fn(model, name))
	}
	return addMust(WAPUserModelAccessors().UserText(model, name))
}
func (r wapBookAddSubmitRun) modelNumber(model any, name string, site bool) int64 {
	r.reference(model)
	fn := r.p.UserNumber
	if site {
		fn = r.p.SiteNumber
	}
	if fn != nil {
		return addMust(fn(model, name))
	}
	return addMust(WAPUserModelAccessors().UserNumber(model, name))
}
func (r wapBookAddSubmitRun) site(name string) legacy.Text { return r.modelText(r.s.Site, name, true) }
func (r wapBookAddSubmitRun) user(name string) legacy.Text { return r.modelText(r.s.User, name, false) }
func (r wapBookAddSubmitRun) array(v legacy.Text, index int) legacy.Text {
	r.need(r.p.ArrayPart != nil, "getArryString")
	return addMust(r.p.ArrayPart(v, '|', index))
}
func (r wapBookAddSubmitRun) numeric(v legacy.Text) bool {
	fn := r.p.IsNumeric
	if fn == nil {
		fn = legacy.CLRIsNumericZhCN
	}
	return addMust(fn(v))
}
func (r wapBookAddSubmitRun) parse(v legacy.Text) int64 {
	fn := r.p.ParseInt64
	if fn == nil {
		fn = legacy.ParseCLRInt64ZhCN
	}
	return addMust(fn(v))
}
func (r wapBookAddSubmitRun) parse32(v legacy.Text) int32 {
	if r.p.ParseInt32 != nil {
		return addMust(r.p.ParseInt32(v))
	}
	n := addMust(legacy.ParseCLRInt64ZhCN(v))
	if n < math.MinInt32 || n > math.MaxInt32 {
		panic(wapBookAddFailure{wapBookAddPending("submit Int32 overflow response domain")})
	}
	return int32(n)
}
func (r wapBookAddSubmitRun) index(v, q legacy.Text) int {
	r.text(v)
	r.need(r.p.IndexOf != nil, "culture String.IndexOf")
	return addMust(r.p.IndexOf(v, q))
}
func (r wapBookAddSubmitRun) lower(v legacy.Text) legacy.Text {
	r.text(v)
	fn := r.p.Lower
	if fn == nil {
		fn = legacy.CLRLowerZhCN
	}
	return addMust(fn(v))
}
func (r wapBookAddSubmitRun) siteDefault(v legacy.Text, index int32) legacy.Text {
	r.need(r.p.SiteDefault != nil, "GetSiteDefault")
	return addMust(r.p.SiteDefault(v, index))
}
func (r wapBookAddSubmitRun) session() any {
	r.need(r.p.Session != nil, "Session")
	return addMust(r.p.Session())
}
func (r wapBookAddSubmitRun) tip(message, url legacy.Text) {
	r.need(r.p.ShowTip != nil, "ShowTipInfo")
	addCall(r.p.ShowTip(message, url))
}
func (r wapBookAddSubmitRun) now() legacy.CLRDateTimeValue {
	r.need(r.p.Now != nil, "DateTime.Now")
	return addMust(r.p.Now())
}
func (r wapBookAddSubmitRun) update(source legacy.Text, owner any) {
	r.reference(owner)
	r.need(r.p.UpdateSQL != nil, "saved MainBll.UpdateSQL")
	addMust(r.p.UpdateSQL(owner, source))
}
func (r wapBookAddSubmitRun) set(model *WAPBBSModel, name string, value any) {
	r.reference(model)
	if r.p.ModelSet != nil {
		addCall(r.p.ModelSet(model, name, value))
		return
	}
	switch name {
	case "ischeck":
		model.IsCheck = value.(int64)
	case "userid":
		model.UserID = value.(int64)
	case "book_classid":
		model.BookClassID = value.(int64)
	case "book_title":
		model.BookTitle = value.(legacy.Text)
	case "book_author":
		model.BookAuthor = value.(legacy.Text)
	case "book_pub":
		model.BookPub = value.(legacy.Text)
	case "book_content":
		model.BookContent = value.(legacy.Text)
	case "book_date":
		model.BookDate = value.(legacy.CLRDateTimeValue)
	case "reShow":
		model.ReShow = value.(int64)
	case "sendMoney":
		model.SendMoney = value.(int64)
	case "viewmoney":
		model.ViewMoney = value.(int64)
	case "viewtype":
		model.ViewType = value.(int64)
	case "reDate":
		model.ReDate = value.(legacy.CLRDateTimeValue)
	default:
		panic(wapBookAddFailure{wapBookAddPending("submit model setter " + name)})
	}
}

// The try/catch covers the submit only. Completed Session/INSERT/UPDATE writes
// survive later errors; missing migration adapters must not become success.
func LoadWAPBookAddSubmit(s *WAPBookAddState, p WAPBookAddSubmitSteps) (err error) {
	defer func() {
		if caught := recover(); caught != nil {
			if f, ok := caught.(wapBookAddFailure); ok {
				err = f.err
			} else {
				panic(caught)
			}
		}
	}()
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	r := wapBookAddSubmitRun{s, p}
	func() {
		defer func() {
			if caught := recover(); caught != nil {
				f, ok := caught.(wapBookAddFailure)
				if !ok || wapBookAddFacePending(f.err) || errors.Is(f.err, ErrWAPReplyGuardPending) || p.IsPending != nil && p.IsPending(f.err) {
					panic(caught)
				}
				r.need(p.ExceptionString != nil && p.ErrorToString != nil, "Exception.ToString/ErrorToString")
				s.ERROR = addMust(p.ErrorToString(addMust(p.ExceptionString(f.err))))
			}
		}()
		r.run()
	}()
	if textEqual(s.INFO, "WAITING") {
		r.need(p.Visit != nil, "VisiteCount WAITING")
		addCall(p.Visit(legacy.TextFromString("\u53d1\u8868\u65b0\u8d34\u3002")))
	}
	return nil
}

func (r wapBookAddSubmitRun) run() {
	s, p, t := r.s, r.p, legacy.TextFromString
	s.BookTitle = r.request("book_title")
	s.BookContent = r.request("book_content")
	s.BookTitle = r.text(s.BookTitle).Replace("/", "\uff0f").Replace("[", "\uff3b").Replace("]", "\uff3d")
	s.TitleMax = r.array(r.class("smallimg"), 24)
	s.ContentMax = r.array(r.class("smallimg"), 25)
	if !r.numeric(s.TitleMax) || textEqual(s.TitleMax, "0") {
		s.TitleMax = t("2")
	}
	if !r.numeric(s.ContentMax) || textEqual(s.ContentMax, "0") {
		s.ContentMax = t("2")
	}
	for _, field := range []struct {
		name string
		out  *legacy.Text
	}{{"needpw", &s.NeedPassword}, {"face", &s.Face}, {"stype", &s.SType}, {"viewtype", &s.ViewType}, {"viewmoney", &s.ViewMoney}, {"reshow", &s.ReShow}, {"sendmoney", &s.SendMoney}} {
		*field.out = r.request(field.name)
	}
	cap := r.array(r.site("Version"), 22)
	if r.index(s.SType, t("$")) >= 0 {
		s.SType = t("")
	}
	for _, field := range []*legacy.Text{&s.ReShow, &s.SendMoney, &s.ViewMoney, &s.ViewType} {
		if !r.numeric(*field) {
			*field = t("0")
		}
	}
	if !r.numeric(cap) {
		cap = t("0")
	}
	if r.parse(cap) < 2 {
		cap = t("1000")
	}
	if r.parse(s.SendMoney) > r.parse(cap) {
		s.SendMoney = cap
	}
	if r.parse(s.ReShow) > r.parse(cap) {
		s.ReShow = cap
	}
	if textEqual(s.ViewType, "6") && r.parse(s.ViewMoney) > r.parse(cap) {
		s.ViewMoney = cap
	}
	if r.parse(s.ReShow) > 0 {
		allowed := textEqual(r.array(r.site("Version"), 18), "1")
		if !allowed {
			allowed = r.index(t("|00|01|"), r.user("managerlvl")) >= 0
		}
		if !allowed {
			r.tip(t("\u7ad9\u957f\u5173\u95ed\u6b64\u7248\u4e3b\u53d1\u7b7e\u5230\u8d34\u6743\u9650\u3002<br/><br/>\u3010\u7f51\u7ad9\u9ed8\u8ba4\u8bbe\u7f6e\u3011\u4e2d\u914d\u7f6e\u3002"), concatWAPGateText(t("bbs/book_view_add.aspx?siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;page="), s.Page))
		}
	}
	levels := r.array(r.class("smallimg"), 21)
	if len(r.text(levels).Trim()) != 0 {
		levels = concatWAPGateText(t("|"), levels, t("|"))
		special := r.parse32(s.ViewType) > 2
		for _, tag := range []string{"[/reply]", "[/buy]", "[/coin]", "[/grade]"} {
			if special {
				break
			}
			special = r.index(s.BookContent, t(tag)) > 0
		}
		if special {
			r.need(p.IsCheckManager != nil, "IsCheckManagerLvl")
			allowed := addMust(p.IsCheckManager(t("|00|01|03|04|"), r.class("adminusername")))
			if !allowed && r.index(levels, t("|"+strconv.FormatInt(r.modelNumber(s.User, "SessionTimeout", false), 10)+"|")) < 0 {
				r.need(p.MyID != nil && p.CardIDNames != nil, "special membership names")
				message := concatWAPGateText(t("\u6211\u5f53\u524d\u7684\u7528\u6237\u7ea7\u522b\uff1a"), addMust(p.MyID(r.user("idname"), s.Lang)), t(" \u4e0d\u5141\u8bb8\u53d1\u7279\u6b8a\u8d34\u3002<br/>\u5141\u8bb8\u53d1\u7279\u6b8a\u8d34\u7528\u6237\u7ea7\u522b\u4e3a\uff1a"), addMust(p.CardIDNames(s.SiteID, levels, s.Lang)))
				r.tip(message, concatWAPGateText(t("bbs/book_list.aspx?siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;page="), s.Page))
			}
		}
	}
	if textEqual(s.NeedPasswordFlag, "1") {
		digest := r.lower(addMust(legacy.MD5Text(s.NeedPassword)))
		if !slices.Equal(digest, r.lower(r.user("password"))) {
			s.INFO = t("PWERROR")
			return
		}
	}
	if int64(len(r.text(s.BookTitle).Trim())) < r.parse(s.TitleMax) || int64(len(r.text(s.BookContent).Trim())) < r.parse(s.ContentMax) {
		s.INFO = t("NULL")
		return
	}
	if r.index(s.BookTitle, t("$(")) >= 0 || r.index(s.BookContent, t("$(")) >= 0 {
		s.INFO = t("ERR_FORMAT")
		return
	}
	title := s.BookTitle
	session := r.session()
	r.reference(session)
	r.need(p.SessionGet != nil, "Session.Item get")
	item := addMust(p.SessionGet(session, t("content")))
	equal := false
	if p.StringEqualsObject != nil {
		equal = addMust(p.StringEqualsObject(title, item))
	} else {
		switch item := item.(type) {
		case legacy.Text:
			equal = item != nil && slices.Equal(title, item)
		case string:
			equal = slices.Equal(title, t(item))
		}
	}
	if equal {
		s.INFO = t("REPEAT")
		return
	}
	if !textEqual(s.CheckBBSCount, "0") {
		r.need(p.DailyCount != nil, "CheckUserBBSCount")
		if !addMust(p.DailyCount(s.SiteID, s.UserID, s.CheckBBSCount, t("bbs"))) {
			s.INFO = t("MAX")
			return
		}
	}
	if r.modelNumber(s.User, "money", false) < r.parse(s.SendMoney) {
		s.INFO = t("SENDMONEY")
		return
	}
	r.need(p.LockUser != nil, "isLockuser")
	if addMust(p.LockUser(s.SiteID, s.UserID, s.ClassID)) > -1 {
		s.INFO = t("LOCK")
		return
	}
	session = r.session()
	r.reference(session)
	r.need(p.SessionSet != nil, "Session.Item set")
	addCall(p.SessionSet(session, t("content"), s.BookTitle))
	s.SType = r.text(s.SType).Replace("\u7c7b\u522b", "")
	s.Face = r.text(s.Face).Replace("\u8868\u60c5", "")
	if !textEqual(s.SType, "") {
		s.BookTitle = concatWAPGateText(t("["), s.SType, t("]"), s.BookTitle)
	}
	if len(r.text(s.Face).Trim()) > 3 && textEqual(r.lower(s.Face[len(s.Face)-3:]), "gif") {
		s.BookTitle = concatWAPGateText(t("[img]face/"), s.Face, t("[/img]"), s.BookTitle)
	}
	if len(r.text(s.BookTitle)) > 200 {
		s.BookTitle = s.BookTitle[:200]
	}
	r.need(p.NewBBSBLL != nil, "new wap_bbs_BLL")
	bll := addMust(p.NewBBSBLL(s.InstanceName))
	model := NewWAPBBSModel()
	if p.NewModel != nil {
		model = addMust(p.NewModel())
	}
	r.set(model, "ischeck", r.modelNumber(s.Site, "isCheck", true))
	r.set(model, "userid", r.parse(s.SiteID))
	r.set(model, "book_classid", r.parse(s.ClassID))
	r.set(model, "book_title", s.BookTitle)
	r.set(model, "book_author", r.user("nickname"))
	r.set(model, "book_pub", s.UserID)
	r.set(model, "book_content", s.BookContent)
	r.set(model, "book_date", r.now())
	r.set(model, "reShow", r.parse(s.ReShow))
	r.set(model, "sendMoney", r.parse(s.SendMoney))
	r.set(model, "viewmoney", r.parse(s.ViewMoney))
	r.set(model, "viewtype", r.parse(s.ViewType))
	r.set(model, "reDate", r.now())
	r.reference(bll)
	r.need(p.Add != nil, "saved wap_bbs_BLL.Add")
	s.GetID = addMust(p.Add(bll, model))
	s.GetMoney = r.siteDefault(r.site("moneyregular"), 0)
	if !r.numeric(s.GetMoney) {
		s.GetMoney = t("0")
	}
	s.GetExpr = r.siteDefault(r.site("lvlRegular"), 0)
	if !r.numeric(s.GetExpr) {
		s.GetExpr = t("0")
	}
	main := s.BLL
	r.update(concatWAPGateText(t("update [user] set [money]=([money]+"), s.GetMoney, t("-"), s.SendMoney, t("),expR=expR+"), s.GetExpr, t(" where userid="), s.UserID), main)
	if r.parse(s.SendMoney) > 0 {
		main = s.BLL
		r.update(concatWAPGateText(t("insert into wap_banklog(siteid,userid,remark,money)values("), s.SiteID, t(","), s.UserID, t(",'\u53d1\u5e03\u8d4f\u8d34["), t(strconv.FormatInt(s.GetID, 10)), t("]"), s.SendMoney, t("','-"), s.SendMoney, t("')")), main)
	}
	visitPrefix := concatWAPGateText(t("\u53d1\u8868\u65b0\u8d34:<a href=\""), s.HTTPStart, t("bbs/book_view.aspx?siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;id="), t(strconv.FormatInt(s.GetID, 10)), t("&amp;sid=[sid]\">"))
	r.need(p.GetShowImg != nil, "GetShowImg")
	titleShown := addMust(p.GetShowImg(model.BookTitle, t("200"), t("bbs")))
	r.need(p.Visit != nil, "VisiteCount")
	addCall(p.Visit(concatWAPGateText(visitPrefix, titleShown, t("</a>"))))
	s.INFO = t("OK")
	r.need(p.ClearBBS != nil, "ClearDataBBS")
	addCall(p.ClearBBS(concatWAPGateText(t("bbs"), s.SiteID, s.ClassID)))
	r.need(p.ClearTemp != nil, "ClearDataTemp")
	addCall(p.ClearTemp(concatWAPGateText(t("bbsTotal"), s.SiteID, s.ClassID)))
}
