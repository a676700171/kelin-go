package auth

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"kelin-go/internal/legacy"
)

var ErrWAPCheckUserViewPending = errors.New("original CheckUserView dependency is pending")

type WAPCheckUserViewSteps struct {
	User         WAPBodyUserSteps
	UserDate     func(any, string) (time.Time, error)
	ClassText    func(*WAPClassModel, string) (legacy.Text, error)
	ClassNumber  func(*WAPClassModel, string) (int64, error)
	RolePass     func(userID, classID legacy.Text) (bool, error)
	Manager      func(userID, level, admin legacy.Text) (bool, error)
	Days         func(siteID, userID int64, end time.Time) (int64, error)
	DayText      func(siteID, userID int64, end time.Time, lang legacy.Text) (legacy.Text, error)
	Card         func(siteID, allow, lang legacy.Text) (legacy.Text, error)
	MyID         func(id, lang legacy.Text) (legacy.Text, error)
	Query        func() (legacy.Text, error)
	Request      func(legacy.Text) (legacy.Text, error)
	Flag         func(siteID, userID, ip legacy.Text) (legacy.Text, error)
	Visit        func(legacy.Text) error
	UpdateSQL    func(bll any, sql legacy.Text) (int64, error)
	GetLang      func(legacy.Text) (legacy.Text, error)
	ShowTip      func(message, back legacy.Text) error
	ShowPassword func(message, back legacy.Text) error
	Lower        func(legacy.Text) (legacy.Text, error)
	IndexOf      WAPCultureIndexOf
	Numeric      func(legacy.Text) (bool, error)
	Parse        func(legacy.Text) (int64, error)
}

type wapCheckViewFailure struct{ err error }

func wapCheckViewMust[T any](value T, err error) T {
	if err != nil {
		panic(wapCheckViewFailure{err})
	}
	return value
}

func wapCheckViewPending(name string) {
	panic(wapCheckViewFailure{fmt.Errorf("%w: %s", ErrWAPCheckUserViewPending, name)})
}

// All helpers use the live page frame. A returning ShowTip/ShowPassword does
// not imply Response.End: the original method can continue to later gates.
func CheckWAPUserView(s *WAPLoadBodyState, p WAPCheckUserViewSteps) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			if failure, ok := recovered.(wapCheckViewFailure); ok {
				err = failure.err
			} else {
				panic(recovered)
			}
		}
	}()
	if s == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	cat := concatWAPGateText
	t := legacy.TextFromString
	num := func(v int64) legacy.Text { return t(strconv.FormatInt(v, 10)) }
	check := func(e error) { wapCheckViewMust(struct{}{}, e) }
	userNumber := func(model any, name string) int64 {
		if wapNullModelReference(model) {
			panic(wapCheckViewFailure{legacy.ErrCLRNullString})
		}
		if p.User.UserNumber == nil {
			wapCheckViewPending("userVo." + name)
		}
		return wapCheckViewMust(p.User.UserNumber(model, name))
	}
	userText := func(model any, name string) legacy.Text {
		if wapNullModelReference(model) {
			panic(wapCheckViewFailure{legacy.ErrCLRNullString})
		}
		if p.User.UserText == nil {
			wapCheckViewPending("userVo." + name)
		}
		return wapCheckViewMust(p.User.UserText(model, name))
	}
	classText := func(model *WAPClassModel, name string) legacy.Text {
		if model == nil {
			panic(wapCheckViewFailure{legacy.ErrCLRNullString})
		}
		if p.ClassText == nil {
			wapCheckViewPending("classVo." + name)
		}
		return wapCheckViewMust(p.ClassText(model, name))
	}
	parent := func(model *WAPClassModel) legacy.Text {
		if model == nil {
			panic(wapCheckViewFailure{legacy.ErrCLRNullString})
		}
		if p.ClassNumber == nil {
			wapCheckViewPending("classVo.childid")
		}
		return num(wapCheckViewMust(p.ClassNumber(model, "childid")))
	}
	date := func(model any) time.Time {
		if wapNullModelReference(model) {
			panic(wapCheckViewFailure{legacy.ErrCLRNullString})
		}
		if p.UserDate == nil {
			wapCheckViewPending("userVo.endTime")
		}
		return wapCheckViewMust(p.UserDate(model, "endTime"))
	}
	days := func() int64 {
		site, user, end := userNumber(s.User, "siteid"), userNumber(s.User, "userid"), date(s.User)
		if p.Days == nil {
			wapCheckViewPending("showIDEndTime")
		}
		return wapCheckViewMust(p.Days(site, user, end))
	}
	lang := func(value legacy.Text) legacy.Text {
		if p.GetLang == nil {
			wapCheckViewPending("GetLang")
		}
		return wapCheckViewMust(p.GetLang(value))
	}
	tip := func(message, back legacy.Text) {
		if p.ShowTip == nil {
			wapCheckViewPending("ShowTipInfo")
		}
		check(p.ShowTip(message, back))
	}
	query := func() legacy.Text {
		if p.Query == nil {
			wapCheckViewPending("GetUrlQueryString")
		}
		return wapCheckViewMust(p.Query())
	}
	index := func(source, value legacy.Text) int {
		if source == nil {
			panic(wapCheckViewFailure{legacy.ErrCLRNullString})
		}
		if p.IndexOf == nil {
			wapCheckViewPending("culture String.IndexOf")
		}
		return wapCheckViewMust(p.IndexOf(source, value))
	}
	back := func() legacy.Text {
		return cat(t("wapindex.aspx?siteid="), s.SiteID, t("&amp;classid="), parent(s.Class))
	}
	if userNumber(s.Site, "siteRight") == 1 && textEqual(userText(s.User, "managerlvl"), "02") {
		if p.RolePass == nil {
			wapCheckViewPending("isUserRightPASS")
		}
		if !wapCheckViewMust(p.RolePass(s.UserID, s.ClassID)) {
			tip(lang(t("\u62b1\u6b49\uff0c\u4f60\u5bf9\u5e94\u7684\u89d2\u8272\u6ca1\u6709\u6743\u9650\u6d4f\u89c8\uff01|\u62b1\u6b49\uff0c\u4f60\u5bf9\u5e94\u7684\u89d2\u8272\u6ca1\u6709\u6743\u9650\u6d4f\u89c8\uff01|Sorry, you do not have permission to view!")), cat(t("wapindex.aspx?siteid="), s.SiteID, t("&amp;classid=0")))
		}
	}
	identity := num(userNumber(s.User, "SessionTimeout"))
	allow := classText(s.Class, "allowUser")
	password := classText(s.Class, "password")
	if textEqual(allow, "") && textEqual(classText(s.Class, "needMoney"), "") && textEqual(password, "") {
		return nil
	}
	if textEqual(s.UserID, "0") {
		prefix := cat(t("\u8bf7\u5148\u767b\u5f55\u7f51\u7ad9\uff01<a href=\""), s.HTTPStart, t("waplogin.aspx?siteid="), s.SiteID, t("&amp;backurl="))
		url := query()
		if url == nil {
			return legacy.ErrCLRNullString
		}
		tip(cat(prefix, t(legacy.URLEncode(url.Replace("&amp;", "&"))), t("&amp;sid="), s.SID2, t("\">\u70b9\u51fb\u6b64\u767b\u5f55</a>")), t(""))
		return nil
	}
	id, level, admin := s.UserID, userText(s.User, "managerlvl"), classText(s.Class, "adminusername")
	if p.Manager == nil {
		wapCheckViewPending("IsUserManager")
	}
	if wapCheckViewMust(p.Manager(id, level, admin)) {
		return nil
	}
	if !textEqual(allow, "") {
		allow, identity = cat(t("|"), allow, t("|")), cat(t("|"), identity, t("|"))
		allowed := index(allow, identity) >= 0
		if !allowed {
			allowed = index(allow, s.UserID) >= 0
		}
		if !allowed {
			message := lang(t("\u62b1\u6b49\uff0c\u4f60\u6ca1\u6709\u6743\u9650\u6d4f\u89c8\uff01|\u62b1\u6b49\uff0c\u4f60\u6c92\u6709\u6b0a\u9650\u6d4f\u89bd\uff01|Sorry, you do not have permission to view!"))
			if p.Card == nil {
				wapCheckViewPending("GetCardIDNameFormID_multiple")
			}
			message = cat(message, t("<br/>\u5141\u8bb8\u8eab\u4efd\u4e3a\uff1a"), wapCheckViewMust(p.Card(s.SiteID, allow, s.Lang)))
			idName := userText(s.User, "idname")
			if p.MyID == nil {
				wapCheckViewPending("GetMyID")
			}
			message = cat(message, t("<br/>\u6211\u5f53\u524d\u8eab\u4efd\u4e3a\uff1a"), wapCheckViewMust(p.MyID(idName, s.Lang)), t("<br/><a href=\""), s.HTTPStart, t("bbs/toGroupInfo.aspx?siteid="), s.SiteID, t("&amp;sid="), s.SID, t("\">"))
			site, user, end, langValue := userNumber(s.User, "siteid"), userNumber(s.User, "userid"), date(s.User), s.Lang
			if p.DayText == nil {
				wapCheckViewPending("showIDEndTime text")
			}
			message = cat(message, wapCheckViewMust(p.DayText(site, user, end, langValue)), t("</a>\u3002"))
			tip(message, back())
		} else if days() < 1 {
			part := func(prefix, suffix string) legacy.Text {
				return cat(t(prefix), num(days()), t("\u5929\uff0c\u8bf7<a href=\""), s.HTTPStart, t("bbs/toGroupInfo.aspx?siteid="), s.SiteID, t("&amp;sid="), s.SID, t(suffix))
			}
			message := cat(part("\u62b1\u6b49\uff0c\u4f60\u8eab\u4efd\u5df2\u8fc7\u671f\uff1a", "\">\u70b9\u51fb\u6b64\u5145\u503c</a>\uff01|"), part("\u62b1\u6b49\uff0c\u4f60\u8eab\u4efd\u5df2\u8fc7\u671f\uff1a", "\">\u70b9\u51fb\u6b64\u5145\u503c</a>\uff01|"), part("Sorry, \u4f60\u8eab\u4efd\u5df2\u8fc7\u671f\uff1a", "\">\u70b9\u51fb\u6b64\u5145\u503c</a>!"))
			tip(lang(message), back())
		}
	}
	if !textEqual(classText(s.Class, "needMoney"), "") {
		value := classText(s.Class, "needMoney")
		if p.Numeric == nil {
			wapCheckViewPending("IsNumeric")
		}
		if wapCheckViewMust(p.Numeric(value)) {
			money := userNumber(s.User, "money")
			value = classText(s.Class, "needMoney")
			if p.Parse == nil {
				wapCheckViewPending("Int64.Parse")
			}
			needed := wapCheckViewMust(p.Parse(value))
			if money < needed {
				part := func(prefix, middle, suffix string) legacy.Text {
					return cat(t(prefix), classText(s.Class, "needMoney"), t(middle), num(userNumber(s.User, "money")), t(suffix))
				}
				tip(lang(cat(part("\u62b1\u6b49\uff0c\u9700\u8981", "\u5e01\u67e5\u770b\uff0c\u4f60\u53ea\u6709", "\uff01|"), part("\u62b1\u6b49\uff0c\u9700\u8981", "\u5e01\u67e5\u770b\uff0c\u4f60\u53ea\u6709", "\uff01|"), part("Sorry\uff0cneed ", "money,But you have", "!"))), back())
			}
		}
	}
	if textEqual(password, "") {
		return nil
	}
	if p.Visit == nil {
		wapCheckViewPending("VisiteCount")
	}
	check(p.Visit(t("\u767b\u5f55\u9700\u8981\u5bc6\u7801\u7684\u680f\u76ee...")))
	if p.Request == nil {
		wapCheckViewPending("GetRequestValue")
	}
	request := wapCheckViewMust(p.Request(t("needpassword")))
	if p.Flag == nil {
		wapCheckViewPending("getFcountSubMoneyFlag")
	}
	flag := wapCheckViewMust(p.Flag(s.SiteID, s.UserID, s.IP))
	if !textEqual(request, "") {
		lower := func(source legacy.Text) legacy.Text {
			if source == nil {
				panic(wapCheckViewFailure{legacy.ErrCLRNullString})
			}
			if p.Lower == nil {
				wapCheckViewPending("String.ToLower")
			}
			return wapCheckViewMust(p.Lower(source))
		}
		requestLower := lower(request)
		passwordLower := lower(password)
		if (requestLower == nil) == (passwordLower == nil) && slices.Equal(requestLower, passwordLower) {
			bll := s.BLL
			sql := cat(t("update fcount set SubMoneyFlag='"), flag, t("CPASS"), s.ClassID, t(",' where fip='"), s.IP, t("' and fuserid="), s.SiteID, t(" and userid="), s.UserID)
			if wapNullModelReference(bll) {
				return legacy.ErrCLRNullString
			}
			if p.UpdateSQL == nil {
				wapCheckViewPending("MainBll.UpdateSQL")
			}
			wapCheckViewMust(p.UpdateSQL(bll, sql))
			flag = cat(flag, t("CPASS"), s.ClassID, t(","))
		}
	}
	if index(flag, cat(t("CPASS"), s.ClassID)) >= 0 {
		return nil
	}
	message := t("<b>\u5bc6\u7801\u9519\u8bef\uff01</b><br/>")
	if textEqual(request, "") {
		message = t("\u6b64\u680f\u76ee\u9700\u8981\u5bc6\u7801\u8bbf\u95ee<br/>")
	}
	url := query()
	if p.ShowPassword == nil {
		wapCheckViewPending("ShowNeedPassword")
	}
	check(p.ShowPassword(message, url))
	return nil
}
