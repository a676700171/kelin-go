package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPMyBankPending = errors.New("original addMoneyToMyBank dependency is pending")

type WAPMyBankSteps struct {
	UserNumber   func(any, string) (int64, error)
	SiteText     func(any, string) (legacy.Text, error)
	LevelRegular func(legacy.Text, int32) (int64, error)
	Int64Text    func(int64) (legacy.Text, error)
	Now          func() (legacy.CLRDateTimeValue, error)
	DateText     func(legacy.CLRDateTimeValue) (legacy.Text, error)
	UpdateSQL    func(any, legacy.Text) error
}

type wapMyBankRun struct {
	s *WAPLoadBodyState
	p WAPMyBankSteps
}

func (r wapMyBankRun) need(ok bool, name string) {
	if !ok {
		panic(wapBookActionFailure{fmt.Errorf("%w: %s", ErrWAPMyBankPending, name)})
	}
}
func (r wapMyBankRun) number(name string) int64 {
	m := r.s.User
	if wapNullModelReference(m) {
		panic(wapBookActionFailure{legacy.ErrCLRNullString})
	}
	get := r.p.UserNumber
	if get == nil {
		get = WAPUserModelAccessors().UserNumber
	}
	return wapBookActionMust(get(m, name))
}
func (r wapMyBankRun) site(name string) legacy.Text {
	m := r.s.Site
	if wapNullModelReference(m) {
		panic(wapBookActionFailure{legacy.ErrCLRNullString})
	}
	get := r.p.SiteText
	if get == nil {
		get = WAPUserModelAccessors().UserText
	}
	return wapBookActionMust(get(m, name))
}
func (r wapMyBankRun) text(value int64) legacy.Text {
	get := r.p.Int64Text
	if get == nil {
		get = legacy.FormatCLRMembershipInt64ZhCN
	}
	return wapBookActionMust(get(value))
}
func (r wapMyBankRun) write(build func() legacy.Text) {
	owner := r.s.BLL
	sql := build()
	if wapNullModelReference(owner) {
		panic(wapBookActionFailure{legacy.ErrCLRNullString})
	}
	r.need(r.p.UpdateSQL != nil, "MainBll.UpdateSQL")
	wapBookActionMust(true, r.p.UpdateSQL(owner, sql))
}

// CLR unchecked Int64 arithmetic wraps at each multiply/add. Do not replace it
// with arbitrary precision, a balance cap, or an update to the live user model.
func AddWAPMoneyToMyBank(s *WAPLoadBodyState, p WAPMyBankSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil {
		return legacy.ErrCLRNullString
	}
	r := wapMyBankRun{s, p}
	if r.number("dtimes") < 30 {
		return nil
	}
	regular := r.site("lvlRegular")
	r.need(p.LevelRegular != nil, "getLvLRegular(7)")
	rate := wapBookActionMust(p.LevelRegular(regular, 7))
	months := r.number("dtimes") / 30
	remainder := r.number("dtimes") % 30
	interest := r.number("myBankMoney") * rate * months / 100
	balance := r.number("myBankMoney") + interest
	t := legacy.TextFromString
	r.write(func() legacy.Text {
		remainderText := r.text(remainder)
		site, user := s.SiteID, s.UserID
		// num3.ToString is an argument expression; boxed num5 is formatted
		// by object concatenation only after the remaining arguments are saved.
		balanceText := r.text(balance)
		return concatWAPGateText(t("update [user] set mybankmoney="), balanceText, t(",mybanktime=getdate()-"), remainderText, t(" where siteid="), site, t(" and  userid="), user)
	})
	monthsText := r.text(months)
	interestText := r.text(interest)
	message := concatWAPGateText(t("\u60a8\u7684\u94f6\u884c\u6708\u7ed3\u606f:"), monthsText, t("\u4e2a\u6708\uff0c\u5229\u606f:"), interestText)
	r.need(p.Now != nil, "DateTime.Now")
	now := wapBookActionMust(p.Now())
	r.need(p.DateText != nil, "DateTime.ToString")
	when := concatWAPGateText(t("\u6267\u884c\u65f6\u95f4"), wapBookActionMust(p.DateText(now)))
	r.write(func() legacy.Text {
		return concatWAPGateText(t("insert into wap_banklog(siteid,userid,remark,money)values("), s.SiteID, t(","), s.UserID, t(",'"), message, t(" ','0')"))
	})
	r.write(func() legacy.Text {
		prefix := concatWAPGateText(t("insert into wap_message(siteid,userid,nickname,title,content,touserid,issystem)values("), s.SiteID, t(","), s.SiteID, t(",'"))
		nickname := r.site("nickname")
		return concatWAPGateText(prefix, nickname, t("','"), message, t("','"), when, t("',"), s.UserID, t(",1)"))
	})
	return nil
}
