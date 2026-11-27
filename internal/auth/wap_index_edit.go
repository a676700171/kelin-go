package auth

import (
	"errors"
	"fmt"
	"reflect"
	"strconv"

	"kelin-go/internal/legacy"
)

var ErrWapIndexEditPending = errors.New("original WapIndexEdit dependency is pending")
var ErrWapIndexEditIndex = errors.New("original WapIndexEdit index out of range")

func wapIndexEditPending(name string) error {
	return fmt.Errorf("%w: %s", ErrWapIndexEditPending, name)
}

type WapIndexEditState struct {
	Base                       BasePageState
	ClassID, ChildID, ShowHTML legacy.Text
	Site                       *WAPUserModel
	Class                      *WAPClassModel
	Children                   *WAPClassList
	HTML, CSS                  *WAPTextBuffer
}

type WapIndexEditInitSteps struct {
	NewUser         func() (*WAPUserModel, error)
	NewClass        func() (*WAPClassModel, error)
	NewList         func() (*WAPClassList, error)
	NewBuilder      func() (*WAPTextBuffer, error)
	BaseConstructor func(*WapIndexEditState) error
}

// Derived field initializers precede the original BasePage constructor.
func InitWapIndexEdit(s *WapIndexEditState, p WapIndexEditInitSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	s.ClassID, s.ChildID, s.ShowHTML = legacy.Text{}, legacy.Text{}, legacy.Text{}
	var err error
	if p.NewUser == nil {
		return wapIndexEditPending("user_Model constructor")
	}
	if s.Site, err = p.NewUser(); err != nil {
		return err
	}
	if p.NewClass == nil {
		return wapIndexEditPending("class_Model constructor")
	}
	if s.Class, err = p.NewClass(); err != nil {
		return err
	}
	if p.NewList == nil {
		return wapIndexEditPending("List constructor")
	}
	if s.Children, err = p.NewList(); err != nil {
		return err
	}
	if p.NewBuilder == nil {
		return wapIndexEditPending("StringBuilder constructor")
	}
	if s.HTML, err = p.NewBuilder(); err != nil {
		return err
	}
	if s.CSS, err = p.NewBuilder(); err != nil {
		return err
	}
	if p.BaseConstructor == nil {
		return wapIndexEditPending("BasePage constructor")
	}
	return p.BaseConstructor(s)
}

type WapIndexEditSteps struct {
	CheckManager                       func(legacy.Text) error
	GetRequestValue                    func(legacy.Text) (legacy.Text, error)
	Numeric                            func(legacy.Text) (bool, error)
	SiteID, Username, Nickname, UserID func() (legacy.Text, error)
	ClearTemp, ClearClass              func(legacy.Text) error
	SiteCSS                            func(legacy.Text, legacy.Text) (*WAPTextBuffer, error)
	SiteInfo                           func(legacy.Text) (*WAPUserModel, error)
	ClassInfo                          func(legacy.Text, legacy.Text) (*WAPClassModel, error)
	ChildList                          func(int64, int64) (*WAPClassList, error)
	UpdatePosition                     func(int64, int64, legacy.Text) error
	SetDefault                         func(int64, int64) error
	Execute                            func(connection legacy.Text, commandType int64, sql legacy.Text) (int64, error)
	UserText                           func(*WAPUserModel, string) (legacy.Text, error)
	UserNumber                         func(*WAPUserModel, string) (int64, error)
	ClassText                          func(*WAPClassModel, string) (legacy.Text, error)
	ClassNumber                        func(*WAPClassModel, string) (int64, error)
	SetClass                           func(*WAPClassModel, string, any) error
	SetWML                             func(*WAPWMLContext, string, any) error
	GetWML                             func(*WAPWMLContext, string) (any, error)
	ListCount                          func(*WAPClassList) (int, error)
	ListItem                           func(*WAPClassList, int) (*WAPClassModel, error)
	Append                             func(*WAPTextBuffer, legacy.Text) error
	BuilderText                        func(*WAPTextBuffer) (legacy.Text, error)
	ServerURL                          func() (legacy.Text, error)
	QueryIsNull                        func() (bool, error)
	QueryText                          func() (legacy.Text, error)
	ToWML                              func(legacy.Text, *WAPWMLContext) (legacy.Text, error)
}

type wapIndexEditFailure struct{ err error }

// These are original passive property assignments, not storage/approval
// fallbacks. A mismatched slot remains pending instead of coercing its type.
func wapIndexEditSetProperty(owner any, name string, value any) error {
	v := reflect.ValueOf(owner)
	if !v.IsValid() || v.IsNil() {
		return legacy.ErrCLRNullString
	}
	v, typ := v.Elem(), v.Type().Elem()
	for i := 0; i < typ.NumField(); i++ {
		if typ.Field(i).Tag.Get("legacy") != name {
			continue
		}
		out, in := v.Field(i), reflect.ValueOf(value)
		if !in.IsValid() || !in.Type().AssignableTo(out.Type()) {
			return wapIndexEditPending("model setter type " + name)
		}
		out.Set(in)
		return nil
	}
	return wapIndexEditPending("model setter " + name)
}

func SetWapIndexEditClass(model *WAPClassModel, name string, value any) error {
	switch name {
	case "childid", "classname", "position", "siteimg", "introduce", "sitedowntip", "siterowremark", "sitelist":
		return wapIndexEditSetProperty(model, name, value)
	}
	return wapIndexEditPending("unreached class_Model setter " + name)
}

func SetWapIndexEditWML(model *WAPWMLContext, name string, value any) error {
	if name == "siteVo" {
		if _, ok := value.(*WAPUserModel); !ok {
			return wapIndexEditPending("full user_Model reference")
		}
	}
	if name == "classVo" {
		if _, ok := value.(*WAPClassModel); !ok {
			return wapIndexEditPending("full class_Model reference")
		}
	}
	switch name {
	case "siteVo", "classVo", "ver", "lang", "siteid", "siteUserName", "nickname", "userid", "money", "expR", "IP", "classid", "parentid", "sid", "http_start", "mycss", "strUrl":
		return wapIndexEditSetProperty(model, name, value)
	}
	return wapIndexEditPending("unreached wml setter " + name)
}

func wapIndexEditMust[T any](v T, err error) T {
	if err != nil {
		panic(wapIndexEditFailure{err})
	}
	return v
}
func wapIndexEditCheck(err error) {
	if err != nil {
		panic(wapIndexEditFailure{err})
	}
}

type wapIndexEditRun struct {
	s *WapIndexEditState
	p WapIndexEditSteps
}

func (r *wapIndexEditRun) value(name string) legacy.Text {
	if r.p.GetRequestValue == nil {
		panic(wapIndexEditFailure{wapIndexEditPending("BasePage.GetRequestValue")})
	}
	return wapIndexEditMust(r.p.GetRequestValue(legacy.TextFromString(name)))
}
func (r *wapIndexEditRun) site() legacy.Text {
	if r.p.SiteID == nil {
		panic(wapIndexEditFailure{wapIndexEditPending("BasePage.SiteId")})
	}
	return wapIndexEditMust(r.p.SiteID())
}
func (r *wapIndexEditRun) long(value legacy.Text) int64 {
	return wapIndexEditMust(legacy.ParseCLRInt64ZhCN(value))
}
func wapIndexEditLong(value int64) legacy.Text {
	return legacy.TextFromString(strconv.FormatInt(value, 10))
}
func (r *wapIndexEditRun) ct(c *WAPClassModel, name string) legacy.Text {
	if c == nil {
		panic(wapIndexEditFailure{legacy.ErrCLRNullString})
	}
	if r.p.ClassText != nil {
		return wapIndexEditMust(r.p.ClassText(c, name))
	}
	if name == "typeName" {
		return c.TypeName
	}
	return wapIndexEditMust(wapIndexClassText(c, name))
}
func (r *wapIndexEditRun) cn(c *WAPClassModel, name string) int64 {
	if c == nil {
		panic(wapIndexEditFailure{legacy.ErrCLRNullString})
	}
	if r.p.ClassNumber != nil {
		return wapIndexEditMust(r.p.ClassNumber(c, name))
	}
	if name == "rank" {
		return c.Rank
	}
	return wapIndexEditMust(wapIndexClassNumber(c, name))
}
func (r *wapIndexEditRun) ut(u *WAPUserModel, name string) legacy.Text {
	if u == nil {
		panic(wapIndexEditFailure{legacy.ErrCLRNullString})
	}
	if r.p.UserText != nil {
		return wapIndexEditMust(r.p.UserText(u, name))
	}
	value := wapIndexEditMust(u.Get(name))
	return value.(legacy.Text)
}
func (r *wapIndexEditRun) un(u *WAPUserModel, name string) int64 {
	if u == nil {
		panic(wapIndexEditFailure{legacy.ErrCLRNullString})
	}
	if r.p.UserNumber != nil {
		return wapIndexEditMust(r.p.UserNumber(u, name))
	}
	return wapIndexEditMust(u.Get(name)).(int64)
}
func (r *wapIndexEditRun) setClass(c *WAPClassModel, name string, value any) {
	if c == nil {
		panic(wapIndexEditFailure{legacy.ErrCLRNullString})
	}
	if r.p.SetClass == nil {
		wapIndexEditCheck(SetWapIndexEditClass(c, name, value))
		return
	}
	wapIndexEditCheck(r.p.SetClass(c, name, value))
}
func (r *wapIndexEditRun) wml(w *WAPWMLContext, name string, value any) {
	if w == nil {
		panic(wapIndexEditFailure{legacy.ErrCLRNullString})
	}
	if r.p.SetWML == nil {
		wapIndexEditCheck(SetWapIndexEditWML(w, name, value))
		return
	}
	wapIndexEditCheck(r.p.SetWML(w, name, value))
}
func (r *wapIndexEditRun) append(b *WAPTextBuffer, value legacy.Text) {
	if b == nil {
		panic(wapIndexEditFailure{legacy.ErrCLRNullString})
	}
	if r.p.Append != nil {
		wapIndexEditCheck(r.p.Append(b, value))
		return
	}
	b.Text = append(b.Text, value...)
}
func (r *wapIndexEditRun) builder(b *WAPTextBuffer) legacy.Text {
	if b == nil {
		panic(wapIndexEditFailure{legacy.ErrCLRNullString})
	}
	if r.p.BuilderText != nil {
		return wapIndexEditMust(r.p.BuilderText(b))
	}
	return append(legacy.Text{}, b.Text...)
}
func (r *wapIndexEditRun) item(i int) *WAPClassModel {
	list := r.s.Children
	if list == nil {
		panic(wapIndexEditFailure{legacy.ErrCLRNullString})
	}
	if r.p.ListItem != nil {
		return wapIndexEditMust(r.p.ListItem(list, i))
	}
	if i < 0 || i >= len(list.Rows) {
		panic(wapIndexEditFailure{ErrWapIndexEditIndex})
	}
	return list.Rows[i]
}
func (r *wapIndexEditRun) count() int {
	list := r.s.Children
	if list == nil {
		panic(wapIndexEditFailure{legacy.ErrCLRNullString})
	}
	if r.p.ListCount != nil {
		return wapIndexEditMust(r.p.ListCount(list))
	}
	return len(list.Rows)
}
func (r *wapIndexEditRun) clear() {
	if r.p.ClearTemp == nil {
		panic(wapIndexEditFailure{wapIndexEditPending("ClearDataTemp")})
	}
	wapIndexEditCheck(r.p.ClearTemp(r.site()))
	if r.p.ClearClass == nil {
		panic(wapIndexEditFailure{wapIndexEditPending("ClearDataClass")})
	}
	wapIndexEditCheck(r.p.ClearClass(r.site()))
}

func (r *wapIndexEditRun) mutation(action legacy.Text) {
	switch {
	case textEqual(action, "updpostion"):
		value := r.value("siteposition")
		site, class := r.long(r.site()), r.long(r.s.ClassID)
		if r.p.UpdatePosition == nil {
			panic(wapIndexEditFailure{wapIndexEditPending("setUpdatePostion")})
		}
		wapIndexEditCheck(r.p.UpdatePosition(site, class, value))
	case textEqual(action, "updIsModel"):
		value := r.value("css")
		css, site := r.long(value), r.long(r.site())
		if r.p.SetDefault == nil {
			panic(wapIndexEditFailure{wapIndexEditPending("setDefault")})
		}
		wapIndexEditCheck(r.p.SetDefault(css, site))
	case textEqual(action, "order"):
		value := r.value("moveid")
		if value == nil {
			panic(wapIndexEditFailure{legacy.ErrCLRNullString})
		}
		parts := []legacy.Text{}
		start := 0
		for i := 0; i <= len(value); i++ {
			if i == len(value) || value[i] == '_' {
				parts = append(parts, append(legacy.Text{}, value[start:i]...))
				start = i + 1
			}
		}
		part := func(i int) legacy.Text {
			if i >= len(parts) {
				panic(wapIndexEditFailure{ErrWapIndexEditIndex})
			}
			return parts[i]
		}
		for _, indices := range [][2]int{{3, 0}, {1, 2}} {
			connection := r.s.Base.Connection
			sql := concatWAPGateText(legacy.TextFromString("update [class] set rank="), wapIndexEditLong(r.long(part(indices[0]))), legacy.TextFromString(" where userid="), r.site(), legacy.TextFromString(" and classid="), wapIndexEditLong(r.long(part(indices[1]))))
			if r.p.Execute == nil {
				panic(wapIndexEditFailure{wapIndexEditPending("DbHelperSQL.ExecuteNonQuery")})
			}
			wapIndexEditMust(r.p.Execute(connection, 1, sql))
		}
	}
}

// The complete original Page_Load; authorization and mutations do not borrow
// PageWap's member/site input filters or its homepage rendering lifecycle.
func LoadWapIndexEdit(s *WapIndexEditState, p WapIndexEditSteps) (err error) {
	defer func() {
		if v := recover(); v != nil {
			if f, ok := v.(wapIndexEditFailure); ok {
				err = f.err
			} else {
				panic(v)
			}
		}
	}()
	if s == nil {
		return legacy.ErrCLRNullString
	}
	r := &wapIndexEditRun{s, p}
	t := legacy.TextFromString
	cat := concatWAPGateText
	if p.CheckManager == nil {
		return wapIndexEditPending("BasePage.CheckManagerLvl")
	}
	wapIndexEditCheck(p.CheckManager(t("01")))
	s.ClassID = r.value("classid")
	if p.Numeric == nil {
		return wapIndexEditPending("WapTool.IsNumeric")
	}
	if !wapIndexEditMust(p.Numeric(s.ClassID)) {
		s.ClassID = t("0")
	}
	s.ChildID = r.value("childid")
	if textEqual(s.ClassID, "") {
		s.ClassID = t("0")
	}
	if textEqual(s.ChildID, "") {
		s.ChildID = t("0")
	}
	r.clear()
	action := r.value("action")
	if action == nil {
		return legacy.ErrCLRNullString
	}
	r.mutation(action.Trim())
	if p.SiteCSS == nil {
		return wapIndexEditPending("getSiteCSS")
	}
	s.CSS = wapIndexEditMust(p.SiteCSS(r.site(), t("")))
	if textEqual(s.ClassID, "0") {
		if p.SiteInfo == nil {
			return wapIndexEditPending("getSiteInfo")
		}
		s.Site = wapIndexEditMust(p.SiteInfo(r.site()))
		r.setClass(s.Class, "childid", int64(0))
		for _, fields := range [][2]string{{"classname", "sitename"}, {"position", "siteposition"}, {"siteimg", "siteimg"}, {"introduce", "siteuptip"}, {"sitedowntip", "sitedowntip"}, {"siterowremark", "siterowremark"}} {
			r.setClass(s.Class, fields[0], r.ut(s.Site, fields[1]))
		}
		r.setClass(s.Class, "sitelist", r.un(s.Site, "sitelistflag"))
	} else {
		if p.ClassInfo == nil {
			return wapIndexEditPending("getClassInfo")
		}
		s.Class = wapIndexEditMust(p.ClassInfo(r.site(), s.ClassID))
	}
	if p.ChildList == nil {
		return wapIndexEditPending("GetChildList")
	}
	s.Children = wapIndexEditMust(p.ChildList(r.long(r.site()), r.long(s.ClassID)))
	r.append(s.HTML, cat(t("<p align=\""), r.ct(s.Class, "position"), t("\">")))
	r.append(s.HTML, cat(t("[div=logo]<img Style=\"cursor:hand\" title=\"\u4fee\u6539\u680f\u76eeLOGO\" src=\"../"), r.ct(s.Class, "siteimg"), t("\" onclick=\"gotonew("), s.ClassID, t(",'"), r.ct(s.Class, "siteimg"), t("')\"/><br>[/div]")))
	r.append(s.HTML, cat(t("[div=sys]<input type=\"button\" onclick=\"selectid3('"), s.ClassID, t("','"), wapIndexEditLong(r.cn(s.Class, "sitelist")), t("')\" value=\"\u3010\u663e/\u9690\u6ce8\u518c\u767b\u5f55\u3011\" class=\"klbt\"/> <input type=\"button\" onclick=\"window.location='myfile_to.aspx?classid="), s.ClassID, t("';\" value=\"\u3010\u7f16\u8f91\u6211\u7684\u5730\u76d8\u3011\" class=\"klbt\"/><br>[/div]")))
	if r.cn(s.Class, "sitelist") == 1 {
		r.append(s.HTML, t("[div=welcome]"))
		r.append(s.HTML, t("[hello] \u6e38\u5ba2888<br/><a href=\"myfile_to.aspx\" title=\"\u7f16\u8f91\u6211\u7684\u5730\u76d8\">\u767b\u5f55</a>|<a href=\"myfile_to.aspx\" title=\"\u7f16\u8f91\u6211\u7684\u5730\u76d8\">\u6ce8\u518c</a>|<a href=\"javascript:alert('\u8bf7\u5728\u4e0a\u9762\u5de5\u5177\u680f\u4e0b\u62c9\u9009\u62e9\uff01');\">\u754c\u9762</a>|<a href=\"javascript:alert('\u5728WAP\u7f51\u7ad9\u4e0a\u9009\u62e9\uff01');\">\u8bed\u8a00</a>|<a href=\"javascript:alert('\u5728WAP\u7f51\u7ad9\u4e0a\u9009\u62e9\uff01');\">\u673a\u578b</a><br>"))
		r.append(s.HTML, t("[/div]"))
	}
	r.append(s.HTML, cat(t("<input type=\"button\" value=\"\u9876\" title=\"\u4fee\u6539\u9875\u9762\u9876\u90e8\u4fe1\u606f\" onclick=\"gototop("), s.ClassID, t(",'');\" class=\"klbt\"/>")))
	r.append(s.HTML, r.ct(s.Class, "introduce"))
	if textEqual(r.ct(s.Class, "introduce"), "") || textEqual(r.builder(s.CSS), "") {
		r.append(s.HTML, t("<br>"))
	}
	for i := 0; s.Children != nil && i < r.count(); i++ {
		r.append(s.HTML, r.ct(r.item(i), "siterowremark"))
		r.append(s.HTML, cat(t("<input type=\"button\" value=\"\u63d2\" title=\"\u680f\u76ee\u524d\u63d2\u5165\u5185\u5bb9\" onclick=\"gotorow('','','"), wapIndexEditLong(r.cn(r.item(i), "classid")), t("');\" class=\"klbt\" >")))
		if textEqual(r.ct(r.item(i), "typePath"), "null/index.") {
			r.append(s.HTML, t("<span style=\"background-color: #FFCCFF\">"))
		}
		if r.cn(r.item(i), "ishidden") == 1 {
			r.append(s.HTML, t("<span style=\"background-color: #C0C0C0\">"))
		}
		r.append(s.HTML, cat(t("<input type=\"radio\" style=\"cursor:hand\" title=\"\u4fee\u6539\u680f\u76ee\u5c5e\u6027\" name=\"id\" onclick=\"selectid('"), wapIndexEditLong(r.cn(r.item(i), "classid")), t("')\">")))
		r.append(s.HTML, cat(t("<a href=\"wapindexedit.aspx?siteid="), r.site(), t("&amp;classid="), wapIndexEditLong(r.cn(r.item(i), "classid")), t("&amp;path="), r.ct(r.item(i), "typePath"), t("\" title=\"\u680f\u76eeID\uff1a"), wapIndexEditLong(r.cn(r.item(i), "classid")), t(" \n\u6392\u5e8f\u53f7\uff1a"), wapIndexEditLong(r.cn(r.item(i), "rank")), t(" \n\u6307\u5411\u94fe\u63a5\uff1a"), r.ct(r.item(i), "typeName"), t("\">"), r.ct(r.item(i), "classname"), t("</a>")))
		r.append(s.HTML, cat(t("<img border=\"0\"  width=\"5\" Style=\"cursor:hand\"  align=\"bottom\" title=\"\u680f\u76ee\u4e0a\u79fb\" src=\"../NetImages/u.gif\" onclick=\"javascript:up('"), wapIndexEditLong(r.cn(r.item(i), "classid")), t("_"), wapIndexEditLong(r.cn(r.item(i), "rank")), t("')\"> <img width=\"5\"  src=\"../NetImages/d.gif\" title=\"\u680f\u76ee\u4e0b\u79fb\" border=\"0\" Style=\"cursor:hand\"  align=\"bottom\" onclick=\"javascript:down('"), wapIndexEditLong(r.cn(r.item(i), "classid")), t("_"), wapIndexEditLong(r.cn(r.item(i), "rank")), t("')\">")))
		r.append(s.HTML, cat(t("<input type=\"hidden\" name=\"rank\" value=\""), wapIndexEditLong(r.cn(r.item(i), "classid")), t("_"), wapIndexEditLong(r.cn(r.item(i), "rank")), t("\">")))
		if textEqual(r.ct(r.item(i), "typePath"), "null/index.") {
			r.append(s.HTML, t("</span>"))
		}
		if r.cn(r.item(i), "ishidden") == 1 {
			r.append(s.HTML, t("</span>"))
		}
	}
	if s.Children == nil {
		r.append(s.HTML, t("<font color=\"#FF0000\"><br><br>---------------------------------------"))
		if !textEqual(s.ClassID, "0") {
			r.append(s.HTML, t("<br><br><b>1.\u5728\u624b\u673a\u4e0a\u5c06\u8df3\u8f6c\u5230\u8bbe\u5b9a\u7684\u529f\u80fd\u6a21\u5757\u4e0a\u53bb\uff0c\u9ed8\u8ba4\u663e\u793a\u5217\u8868\u9875\u9762\uff01</b><br><br>"))
			r.append(s.HTML, t("<b>2.\u60a8\u53ef\u4ee5\u5728\u6b64\u9875\u9762\u7ee7\u7eed\u65b0\u5efa\u680f\u76ee\uff01\u5b9e\u73b0\u663e\u793a\u5b50\u680f\u76ee\u9875\u9762\uff01</b>"))
		} else {
			r.append(s.HTML, t("<br><br><b>\u62b1\u6b49\uff0c\u4f60\u8fd8\u6ca1\u6709\u65b0\u589e\u680f\u76ee\uff0c\u8bf7\u5728\u53f3\u8fb9\u65b0\u589e\u680f\u76ee\uff01(\u65b0\u589e\u680f\u76ee\u5373\u4e3a\u5206\u7c7b\uff01)</b><br><br>"))
		}
		r.append(s.HTML, t("<br><br>---------------------------------------</font>"))
	}
	r.append(s.HTML, cat(t("<br><input type=\"button\" value=\"\u5e95\" title=\"\u4fee\u6539\u5e95\u90e8\u4fe1\u606f\" onclick=\"gotodown("), s.ClassID, t(",'');\" class=\"klbt\"/>"), r.ct(s.Class, "sitedowntip")))
	if !textEqual(s.ClassID, "0") {
		r.append(s.HTML, cat(t("[div=sys]<br><input type=\"button\" onclick=\"window.location='wapindexedit.aspx?siteid="), r.site(), t("&classid="), wapIndexEditLong(r.cn(s.Class, "childid")), t("';\" value=\"\u3010\u8fd4\u56de\u7f16\u8f91\u4e0a\u7ea7\u3011\" class=\"klbt\"/>")))
		r.append(s.HTML, cat(t(" <input type=\"button\" onclick=\"window.location='wapindexedit.aspx?siteid="), r.site(), t("&classid=0';\" value=\"\u3010\u8fd4\u56de\u7f16\u8f91\u9996\u9875\u3011\" class=\"klbt\"/>[/div]")))
	}
	r.append(s.HTML, t("</p>"))
	r.wml(s.Base.WML, "siteVo", s.Site)
	r.wml(s.Base.WML, "classVo", s.Class)
	r.wml(s.Base.WML, "ver", t("0"))
	r.wml(s.Base.WML, "lang", t("0"))
	r.wml(s.Base.WML, "siteid", r.site())
	for _, field := range []struct {
		name string
		get  func() (legacy.Text, error)
	}{{"siteUserName", p.Username}, {"nickname", p.Nickname}, {"userid", p.UserID}} {
		owner := s.Base.WML
		if field.get == nil {
			return wapIndexEditPending("BasePage." + field.name)
		}
		r.wml(owner, field.name, wapIndexEditMust(field.get()))
	}
	r.wml(s.Base.WML, "money", int64(0))
	r.wml(s.Base.WML, "expR", int64(0))
	r.wml(s.Base.WML, "IP", t("0"))
	r.wml(s.Base.WML, "classid", s.ClassID)
	r.wml(s.Base.WML, "parentid", wapIndexEditLong(r.cn(s.Class, "childid")))
	r.wml(s.Base.WML, "sid", t("-0-0-0-0-0"))
	r.wml(s.Base.WML, "http_start", s.Base.HTTPStart)
	r.wml(s.Base.WML, "mycss", r.builder(s.CSS))
	owner := s.Base.WML
	if p.ServerURL == nil {
		return wapIndexEditPending("Request.ServerVariables[URL]")
	}
	r.wml(owner, "strUrl", wapIndexEditMust(p.ServerURL()))
	if p.QueryIsNull == nil {
		return wapIndexEditPending("Request.QueryString")
	}
	if !wapIndexEditMust(p.QueryIsNull()) {
		owner := s.Base.WML
		if owner == nil {
			return legacy.ErrCLRNullString
		}
		current := owner.URL
		if p.GetWML != nil {
			current = wapIndexEditMust(p.GetWML(owner, "strUrl")).(legacy.Text)
		}
		if p.QueryText == nil {
			return wapIndexEditPending("Request.QueryString.ToString")
		}
		r.wml(owner, "strUrl", cat(current, wapIndexEditMust(p.QueryText())))
	}
	if p.ToWML == nil {
		return wapIndexEditPending("WapTool.ToWML")
	}
	s.ShowHTML = wapIndexEditMust(p.ToWML(r.builder(s.HTML), s.Base.WML))
	r.clear()
	return nil
}
