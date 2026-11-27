package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPCheckUserViewSubMoneyPending = errors.New("original CheckUserViewSubMoney dependency is pending")

type WAPCheckUserViewSubMoneySteps struct {
	ClassText   func(*WAPClassModel, string) (legacy.Text, error)
	UserNumber  func(any, string) (int64, error)
	Numeric     func(legacy.Text) (bool, error)
	Parse       func(legacy.Text) (int64, error)
	BoxedConcat func([]any) (legacy.Text, error)
	IsLogin     func(userID, backURL legacy.Text) error
	Flag        func(siteID, userID, ip legacy.Text) (legacy.Text, error)
	IndexOf     WAPCultureIndexOf
	UpdateSQL   func(bll any, sql legacy.Text) (int64, error)
	ShowTip     func(message, backURL legacy.Text) error
}

func wapCheckSubMoneyPending(name string) error {
	return fmt.Errorf("%w: %s", ErrWAPCheckUserViewSubMoneyPending, name)
}

type wapCheckSubMoneyRun struct {
	s *WAPLoadBodyState
	p WAPCheckUserViewSubMoneySteps
}

func (r wapCheckSubMoneyRun) price() (legacy.Text, error) {
	if r.s == nil || r.s.Class == nil {
		return nil, legacy.ErrCLRNullString
	}
	if r.p.ClassText == nil {
		return nil, wapCheckSubMoneyPending("classVo.subMoney")
	}
	return r.p.ClassText(r.s.Class, "subMoney")
}

func (r wapCheckSubMoneyRun) money() (int64, error) {
	if r.s == nil || wapNullModelReference(r.s.User) {
		return 0, legacy.ErrCLRNullString
	}
	if r.p.UserNumber == nil {
		return 0, wapCheckSubMoneyPending("userVo.money")
	}
	return r.p.UserNumber(r.s.User, "money")
}

func (r wapCheckSubMoneyRun) identity() (*WAPLoadBodyState, error) {
	if r.s == nil || r.s.SIDReadState == nil {
		return nil, legacy.ErrCLRNullString
	}
	return r.s, nil
}

func (r wapCheckSubMoneyRun) parse(value legacy.Text) (int64, error) {
	if r.p.Parse == nil {
		return 0, wapCheckSubMoneyPending("Int64.Parse")
	}
	return r.p.Parse(value)
}

func (r wapCheckSubMoneyRun) boxes(values ...any) (legacy.Text, error) {
	if r.p.BoxedConcat == nil {
		return nil, wapCheckSubMoneyPending("String.Concat(object[])")
	}
	return r.p.BoxedConcat(values)
}

func (r wapCheckSubMoneyRun) update(receiver any, source legacy.Text) error {
	// Original callvirt tests the saved receiver only after its SQL operands
	// have evaluated; a getter/format failure must not be hidden by null BLL.
	if wapNullModelReference(receiver) {
		return legacy.ErrCLRNullString
	}
	if r.p.UpdateSQL == nil {
		return wapCheckSubMoneyPending("MainBll.UpdateSQL")
	}
	_, err := r.p.UpdateSQL(receiver, source)
	return err
}

// Preserve the original sequential method without a business catch, new
// transaction, in-memory balance update or tokenized flag interpretation.
func CheckWAPUserViewSubMoney(s *WAPLoadBodyState, idFlag, backurl, preURL legacy.Text, p WAPCheckUserViewSubMoneySteps) error {
	r := wapCheckSubMoneyRun{s: s, p: p}
	price, err := r.price()
	if err != nil {
		return err
	}
	if p.Numeric == nil {
		return wapCheckSubMoneyPending("IsNumeric")
	}
	numeric, err := p.Numeric(price)
	if err != nil || !numeric {
		return err
	}
	price, err = r.price()
	if err != nil {
		return err
	}
	if price != nil && price.String() == "0" {
		return nil
	}
	page, err := r.identity()
	if err != nil {
		return err
	}
	if p.IsLogin == nil {
		return wapCheckSubMoneyPending("IsLogin")
	}
	if err := p.IsLogin(page.UserID, backurl); err != nil {
		return err
	}
	page, err = r.identity()
	if err != nil {
		return err
	}
	if p.Flag == nil {
		return wapCheckSubMoneyPending("getFcountSubMoneyFlag")
	}
	flag, err := p.Flag(page.SiteID, page.UserID, page.IP)
	if err != nil {
		return err
	}
	if flag == nil {
		return legacy.ErrCLRNullString
	}
	if p.IndexOf == nil {
		return wapCheckSubMoneyPending("String.IndexOf CurrentCulture")
	}
	index, err := p.IndexOf(flag, idFlag)
	if err != nil || index >= 0 {
		return err
	}
	balance, err := r.money()
	if err != nil {
		return err
	}
	price, err = r.price()
	if err != nil {
		return err
	}
	needed, err := r.parse(price)
	if err != nil {
		return err
	}
	text, cat := legacy.TextFromString, concatWAPGateText
	if balance < needed {
		balance, err = r.money()
		if err != nil {
			return err
		}
		price, err = r.price()
		if err != nil {
			return err
		}
		message, err := r.boxes(text("\u4f60\u53ea\u6709:"), balance, text("\u4e2a\u5e01\uff01\u67e5\u770b\u6b64\u5185\u5bb9\u9700\u8981"), price, text("\u4e2a\u3002"))
		if err != nil {
			return err
		}
		if p.ShowTip == nil {
			return wapCheckSubMoneyPending("ShowTipInfo")
		}
		return p.ShowTip(message, preURL)
	}

	receiver := s.BLL
	price, err = r.price()
	if err != nil {
		return err
	}
	page, err = r.identity()
	if err != nil {
		return err
	}
	sql := cat(text("update [user] set money=money-"), price, text(" where siteid="), page.SiteID, text(" and userid="), page.UserID)
	if err := r.update(receiver, sql); err != nil {
		return err
	}
	receiver = s.BLL
	page, err = r.identity()
	if err != nil {
		return err
	}
	sql = cat(text("update [fcount] set SubMoneyFlag='"), flag, idFlag, text(",' where fip='"), page.IP, text("' and fuserid="), page.SiteID, text(" and userid="), page.UserID)
	if err := r.update(receiver, sql); err != nil {
		return err
	}
	receiver = s.BLL
	page, err = r.identity()
	if err != nil {
		return err
	}
	bankSite, bankUser := page.SiteID, page.UserID
	remarkPrice, err := r.price()
	if err != nil {
		return err
	}
	originalMoney, err := r.money()
	if err != nil {
		return err
	}
	remainingMoney, err := r.money()
	if err != nil {
		return err
	}
	price, err = r.price()
	if err != nil {
		return err
	}
	needed, err = r.parse(price)
	if err != nil {
		return err
	}
	remainingMoney = int64(uint64(remainingMoney) - uint64(needed))
	finalPrice, err := r.price()
	if err != nil {
		return err
	}
	sql, err = r.boxes(text("insert into wap_banklog(siteid,userid,remark,money)values("), bankSite, text(","), bankUser,
		text(",'\u67e5\u770b\u5185\u5bb9(\u6807\u8bc6:"), idFlag, text(")\u6263\u5e01:"), remarkPrice, text("(\u539f:"), originalMoney,
		text(",\u4f59:"), remainingMoney, text(")','-"), finalPrice, text("')"))
	if err != nil {
		return err
	}
	return r.update(receiver, sql)
}
