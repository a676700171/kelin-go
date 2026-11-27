package auth

import (
	"math/big"
	"regexp"
	"slices"
	"strconv"

	"kelin-go/internal/legacy"
)

// A purchase owns the remaining original write sequence and then Resume. The
// default stops before its first fcount write, never after a partial debit.
type WAPBookViewPurchaseContinuation struct {
	FirstSQL, TextPrice, Flag legacy.Text
	FirstBLL                  any
	RMB, Hidden               bool
	CompleteFirst             func(int64) error
	Resume                    func() error
}

type WAPBookViewChargeSteps struct {
	BBS                any
	BookText           func(*WAPBBSModel, string) (legacy.Text, error)
	BookNumber         func(*WAPBBSModel, string) (int64, error)
	SetBookNumber      func(*WAPBBSModel, string, int64) error
	ModelText          func(any, string) (legacy.Text, error)
	ModelNumber        func(any, string) (int64, error)
	ModelDecimal       func(any, string) (legacy.Decimal, error)
	ClassText          func(*WAPClassModel, string) (legacy.Text, error)
	IndexOf            WAPCultureIndexOf
	ArrayPart          func(legacy.Text, uint16, int) (legacy.Text, error)
	MergeConfig        func(legacy.Text, legacy.Text) (legacy.Text, error)
	IsNumeric          func(legacy.Text) (bool, error)
	ParseInt64         func(legacy.Text) (int64, error)
	DecimalFixed2      func(legacy.Decimal) (legacy.Text, error)
	URLEncode          func(legacy.Text) (legacy.Text, error)
	FcountFlag         func(legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error)
	HasReply           func(legacy.Text, legacy.Text, legacy.Text) (bool, error)
	ReplyDeniedMessage func() (legacy.Text, error)
	CheckManagerLvl    func(legacy.Text, legacy.Text) (bool, error)
	AllowUA            func(legacy.Text) (bool, error)
	AllowIP            func(legacy.Text) (bool, error)
	RequestValue       func(legacy.Text) (legacy.Text, error)
	AdminPassword      func() error
	ToWML              func(legacy.Text, *WAPWMLContext) (legacy.Text, error)
	Purchase           func(*WAPBookViewState, any, any, WAPBookViewPurchaseContinuation) error
	Attachment         func(*WAPBookViewState, any, any, legacy.Text) error
	PreNext            func(*WAPBookViewState, any, any, any, legacy.Text, legacy.Text, legacy.Text, legacy.Text, legacy.Text, legacy.Text, legacy.Text) error
	CachePolicy        func(*WAPBookViewState, any, any) error
	Observe            func(*WAPBookViewEvent) error
	AfterOperation     func(*WAPBookViewEvent) error
	AfterStore         func(*WAPBookViewState, string, any, int) error
}

type wapBookViewChargeRun struct {
	s        *WAPBookViewState
	p        WAPBookViewChargeSteps
	user, ad any
}

func wapBookViewChargeOp[T any](p WAPBookViewChargeSteps, stage, name string, args []any, action func() (T, error)) T {
	e := &WAPBookViewEvent{Stage: stage, Name: name, Args: args}
	if p.Observe != nil {
		wapBookViewMust(true, p.Observe(e))
	}
	v := wapBookViewMust(action())
	e.Value, e.Completed = v, true
	if p.AfterOperation != nil {
		wapBookViewMust(true, p.AfterOperation(e))
	}
	return v
}

func (r *wapBookViewChargeRun) field(name string, value *legacy.Text) legacy.Text {
	return wapBookViewRead(WAPBookViewPageSteps{Observe: r.p.Observe}, name, value)
}
func (r *wapBookViewChargeRun) store(name string, target *legacy.Text, value legacy.Text, offset int) {
	wapBookViewSet(WAPBookViewPageSteps{Observe: r.p.Observe}, name, target, value)
	if r.p.AfterStore != nil {
		wapBookViewMust(true, r.p.AfterStore(r.s, name, value, offset))
	}
}
func (r *wapBookViewChargeRun) content(value legacy.Text, offset int) {
	r.store("content", &r.s.Content, value, offset)
}

func (r *wapBookViewChargeRun) replyDeniedMessage(whole bool) legacy.Text {
	if r.p.ReplyDeniedMessage != nil {
		return wapBookViewMust(r.p.ReplyDeniedMessage())
	}
	if whole {
		return legacy.TextFromString("{\u6b64\u5904\u5185\u5bb9\u9700\u8981\u56de\u590d\u624d\u80fd\u67e5\u770b}")
	}
	return legacy.TextFromString("{\u6b64\u5904\u5185\u5bb9\u987b\u56de\u590d\u540e\u624d\u80fd\u6d4f\u89c8}")
}
func (r *wapBookViewChargeRun) bookNumber(name string) int64 {
	b := r.s.Book
	return wapBookViewChargeOp(r.p, "getter", name, []any{b, "book"}, func() (int64, error) {
		if r.p.BookNumber != nil {
			return r.p.BookNumber(b, name)
		}
		if b == nil {
			return 0, legacy.ErrCLRNullString
		}
		switch name {
		case "isdown":
			return b.IsDown, nil
		case "viewtype":
			return b.ViewType, nil
		case "viewmoney":
			return b.ViewMoney, nil
		case "id":
			return b.ID, nil
		}
		return 0, wapBookViewPending("charge book getter " + name)
	})
}
func (r *wapBookViewChargeRun) pub() legacy.Text {
	b := r.s.Book
	return wapBookViewChargeOp(r.p, "getter", "book_pub", []any{b, "book"}, func() (legacy.Text, error) {
		if r.p.BookText != nil {
			return r.p.BookText(b, "book_pub")
		}
		if b == nil {
			return nil, legacy.ErrCLRNullString
		}
		return b.BookPub, nil
	})
}
func (r *wapBookViewChargeRun) setPrice(value int64) {
	b := r.s.Book
	wapBookViewChargeOp(r.p, "setter", "viewmoney", []any{b, "book", value}, func() (int64, error) {
		if r.p.SetBookNumber != nil {
			return value, r.p.SetBookNumber(b, "viewmoney", value)
		}
		if b == nil {
			return 0, legacy.ErrCLRNullString
		}
		b.ViewMoney = value
		return value, nil
	})
}
func (r *wapBookViewChargeRun) modelText(receiver, name string) legacy.Text {
	model := r.s.Site
	if receiver == "user" {
		model = r.s.User
	}
	return wapBookViewChargeOp(r.p, "getter", name, []any{model, receiver}, func() (legacy.Text, error) {
		if r.p.ModelText != nil {
			return r.p.ModelText(model, name)
		}
		if wapNullModelReference(model) {
			return nil, legacy.ErrCLRNullString
		}
		m, ok := model.(*WAPUserModel)
		if !ok {
			return nil, wapBookViewPending("charge user/site model")
		}
		switch name {
		case "Version":
			return m.Version, nil
		case "sitemoneyname":
			return m.SiteMoneyName, nil
		case "nickname":
			return m.Nickname, nil
		}
		return nil, wapBookViewPending("charge user/site getter " + name)
	})
}
func (r *wapBookViewChargeRun) number(name string) int64 {
	m := r.s.User
	return wapBookViewChargeOp(r.p, "getter", name, []any{m, "user"}, func() (int64, error) {
		if r.p.ModelNumber != nil {
			return r.p.ModelNumber(m, name)
		}
		if wapNullModelReference(m) {
			return 0, legacy.ErrCLRNullString
		}
		user, ok := m.(*WAPUserModel)
		if !ok {
			return 0, wapBookViewPending("charge user model")
		}
		if name == "money" {
			return user.Money, nil
		}
		if name == "expr" {
			return user.Expr, nil
		}
		if name == "userid" {
			return user.UserID, nil
		}
		return 0, wapBookViewPending("charge user getter " + name)
	})
}
func (r *wapBookViewChargeRun) decimal() legacy.Decimal {
	m := r.s.User
	return wapBookViewChargeOp(r.p, "getter", "RMB", []any{m, "user"}, func() (legacy.Decimal, error) {
		if r.p.ModelDecimal != nil {
			return r.p.ModelDecimal(m, "RMB")
		}
		if wapNullModelReference(m) {
			return legacy.Decimal{}, legacy.ErrCLRNullString
		}
		user, ok := m.(*WAPUserModel)
		if !ok {
			return legacy.Decimal{}, wapBookViewPending("charge user decimal")
		}
		return user.RMB, nil
	})
}
func (r *wapBookViewChargeRun) class(name string) legacy.Text {
	m := r.s.Class
	return wapBookViewChargeOp(r.p, "getter", name, []any{m, "class"}, func() (legacy.Text, error) {
		if r.p.ClassText != nil {
			return r.p.ClassText(m, name)
		}
		if m == nil {
			return nil, legacy.ErrCLRNullString
		}
		if name == "smallimg" {
			return m.SmallImg, nil
		}
		if name == "adminusername" {
			return m.Admin, nil
		}
		return nil, wapBookViewPending("charge class getter " + name)
	})
}
func wapBookViewChargeEqual(a, b legacy.Text) bool {
	return (a == nil) == (b == nil) && slices.Equal(a, b)
}

func (r *wapBookViewChargeRun) index(source legacy.Text, needle string) int {
	return r.indexText(source, legacy.TextFromString(needle))
}

func (r *wapBookViewChargeRun) indexText(source, needle legacy.Text) int {
	if source == nil {
		panic(wapBookViewFailure{legacy.ErrCLRNullString})
	}
	if r.p.IndexOf == nil {
		panic(wapBookViewFailure{wapBookViewPending("charge String.IndexOf culture")})
	}
	return wapBookViewMust(r.p.IndexOf(source, needle))
}
func (r *wapBookViewChargeRun) part(value legacy.Text, index int) legacy.Text {
	return wapBookViewChargeOp(r.p, "array-part", "", []any{value, uint16('|'), index}, func() (legacy.Text, error) {
		if r.p.ArrayPart != nil {
			return r.p.ArrayPart(value, '|', index)
		}
		return BasePageArrayPart(value, '|', index), nil
	})
}
func (r *wapBookViewChargeRun) numeric(value legacy.Text) bool {
	return wapBookViewChargeOp(r.p, "numeric", "", []any{value}, func() (bool, error) {
		if r.p.IsNumeric != nil {
			return r.p.IsNumeric(value)
		}
		return legacy.CLRIsNumericZhCN(value)
	})
}
func (r *wapBookViewChargeRun) parse(value legacy.Text) int64 {
	return wapBookViewChargeOp(r.p, "parse-int64", "", []any{value}, func() (int64, error) {
		if r.p.ParseInt64 != nil {
			return r.p.ParseInt64(value)
		}
		return legacy.ParseCLRInt64ZhCN(value)
	})
}
func (r *wapBookViewChargeRun) cap() legacy.Text {
	value := r.part(r.modelText("site", "Version"), 22)
	if !r.numeric(value) {
		value = legacy.TextFromString("0")
	}
	if r.parse(value) < 2 {
		value = legacy.TextFromString("1000")
	}
	return value
}
func (r *wapBookViewChargeRun) flag() legacy.Text {
	s := r.s
	args := []any{r.field("siteid", &s.SiteID), r.field("userid", &s.UserID), r.field("IP", &s.IP)}
	return wapBookViewChargeOp(r.p, "fcount-flag", "", args, func() (legacy.Text, error) {
		if r.p.FcountFlag == nil {
			return nil, wapBookViewPending("charge getFcountSubMoneyFlag")
		}
		return r.p.FcountFlag(args[0].(legacy.Text), args[1].(legacy.Text), args[2].(legacy.Text))
	})
}
func (r *wapBookViewChargeRun) request() legacy.Text {
	name := legacy.TextFromString("buy")
	return wapBookViewChargeOp(r.p, "request", "", []any{name}, func() (legacy.Text, error) {
		if r.p.RequestValue == nil {
			return nil, wapBookViewPending("charge GetRequestValue(buy)")
		}
		return r.p.RequestValue(name)
	})
}
func (r *wapBookViewChargeRun) reply() bool {
	s := r.s
	args := []any{r.field("siteid", &s.SiteID), r.field("userid", &s.UserID), r.field("id", &s.ID)}
	return wapBookViewChargeOp(r.p, "has-reply", "", args, func() (bool, error) {
		if r.p.HasReply == nil {
			return false, wapBookViewPending("charge isHasReply")
		}
		return r.p.HasReply(args[0].(legacy.Text), args[1].(legacy.Text), args[2].(legacy.Text))
	})
}
func (r *wapBookViewChargeRun) manager() bool {
	level, names := legacy.TextFromString("04"), r.class("adminusername")
	return wapBookViewChargeOp(r.p, "manager", "", []any{level, names}, func() (bool, error) {
		if r.p.CheckManagerLvl == nil {
			return false, wapBookViewPending("charge CheckManagerLvl(string,string)")
		}
		return r.p.CheckManagerLvl(level, names)
	})
}
func (r *wapBookViewChargeRun) allowed(ip bool) bool {
	stage, value, action := "allow-ua", r.s.UA, r.p.AllowUA
	if ip {
		stage, value, action = "allow-ip", r.s.IP, r.p.AllowIP
	}
	return wapBookViewChargeOp(r.p, stage, "", []any{value}, func() (bool, error) {
		if action == nil {
			return false, wapBookViewPending("charge " + stage)
		}
		return action(value)
	})
}
func wapBookViewChargeNumber(value int64) legacy.Text {
	return legacy.TextFromString(strconv.FormatInt(value, 10))
}
func wapBookViewChargeDecimalAtLeast(value legacy.Decimal, price int64) bool {
	n, ok := new(big.Rat).SetString(value.String())
	if !ok {
		panic(wapBookViewFailure{wapBookViewPending("invalid CLR decimal representation")})
	}
	return n.Cmp(new(big.Rat).SetInt64(price)) >= 0
}
func (r *wapBookViewChargeRun) fixed2(value legacy.Decimal) legacy.Text {
	if r.p.DecimalFixed2 != nil {
		return wapBookViewMust(r.p.DecimalFixed2(value))
	}
	n, _ := new(big.Rat).SetString(value.String())
	text := n.FloatString(2)
	if text == "-0.00" {
		text = "0.00"
	}
	return legacy.TextFromString(text)
}
func (r *wapBookViewChargeRun) loginLink() legacy.Text {
	s, t := r.s, legacy.TextFromString
	back := concatWAPGateText(t("bbs/book_view.aspx?sitid="), r.field("siteid", &s.SiteID), t("&classid="), r.field("classid", &s.ClassID), t("&id="), r.field("id", &s.ID))
	encoded := t(legacy.URLEncode(back))
	if r.p.URLEncode != nil {
		encoded = wapBookViewMust(r.p.URLEncode(back))
	}
	return concatWAPGateText(t("\u8bf7\u5148<a href=\""), r.field("http_start", &s.HTTPStart), t("waplogin.aspx?siteid="), r.field("siteid", &s.SiteID),
		t("&amp;sid="), r.field("sid", &s.SID), t("&amp;backurl="), encoded, t("\">\u767b\u5f55\u7f51\u7ad9</a>\uff01}"))
}
func (r *wapBookViewChargeRun) confirmLink() legacy.Text {
	s, t := r.s, legacy.TextFromString
	return concatWAPGateText(t("<a href=\""), r.field("http_start", &s.HTTPStart), t("bbs/book_view.aspx?sitid="), r.field("siteid", &s.SiteID),
		t("&amp;classid="), r.field("classid", &s.ClassID), t("&amp;id="), r.field("id", &s.ID), t("&amp;lpage="), r.field("lpage", &s.LPage),
		t("&amp;buy=yes&amp;sid="), r.field("sid", &s.SID), t("\">\u786e\u8ba4\u652f\u4ed8</a>}"))
}
func (r *wapBookViewChargeRun) rechargeLink() legacy.Text {
	s, t := r.s, legacy.TextFromString
	return concatWAPGateText(t("<a href=\""), r.field("http_start", &s.HTTPStart), t("chinabank_wap/selbank_wap.aspx?siteid="), r.field("siteid", &s.SiteID),
		t("&amp;sid="), r.field("sid", &s.SID), t("\">\u70b9\u51fb\u6b64\u5728\u7ebf\u5145\u503c</a>\u3002}"))
}

func (r *wapBookViewChargeRun) purchase(flag, price legacy.Text, rmb, hidden bool, resume func(legacy.Text) error) error {
	if r.p.Observe != nil {
		wapBookViewMust(true, r.p.Observe(&WAPBookViewEvent{Stage: "admin-password"}))
	}
	if r.p.AdminPassword == nil {
		return wapBookViewPending("charge needPassWordToAdmin")
	}
	if err := r.p.AdminPassword(); err != nil {
		return err
	}
	s, t, marker := r.s, legacy.TextFromString, "BBSNEED"
	if rmb {
		marker += "RMB"
	}
	flag = concatWAPGateText(flag, t(marker), r.field("id", &s.ID))
	main := s.BLL
	sql := concatWAPGateText(t("update [fcount] set SubMoneyFlag='"), flag, t(",' where fip='"), r.field("IP", &s.IP),
		t("' and fuserid="), r.field("siteid", &s.SiteID), t(" and userid="), r.field("userid", &s.UserID))
	e := &WAPBookViewEvent{Stage: "write-sql", Args: []any{main, sql}}
	if r.p.Observe != nil {
		wapBookViewMust(true, r.p.Observe(e))
	}
	if wapNullModelReference(main) {
		return legacy.ErrCLRNullString
	}
	if r.p.Purchase == nil {
		return wapBookViewPending("complete original post purchase write sequence")
	}
	return r.p.Purchase(s, r.user, r.ad, WAPBookViewPurchaseContinuation{
		FirstSQL: sql, TextPrice: price, Flag: flag, FirstBLL: main, RMB: rmb, Hidden: hidden,
		CompleteFirst: func(rows int64) error {
			e.Value, e.Completed = rows, true
			if r.p.AfterOperation != nil {
				return r.p.AfterOperation(e)
			}
			return nil
		},
		Resume: func() error { return resume(flag) },
	})
}

func (r *wapBookViewChargeRun) wholePurchase(prefix legacy.Text, rmb bool) error {
	s, t := r.s, legacy.TextFromString
	cap := r.cap()
	if r.bookNumber("viewmoney") > r.parse(cap) {
		r.setPrice(r.parse(cap))
	}
	if r.bookNumber("viewmoney") < 0 {
		r.setPrice(0)
	}
	flag, marker := r.flag(), "BBSNEED"
	if rmb {
		marker += "RMB"
	}
	if r.indexText(flag, concatWAPGateText(t(marker), r.field("id", &s.ID))) >= 0 {
		return r.hidden()
	}
	resume := func(purchasedFlag legacy.Text) error {
		if r.indexText(purchasedFlag, concatWAPGateText(t(marker), r.field("id", &s.ID))) >= 0 {
			return r.hidden()
		}
		return r.wholePurchaseMessage(prefix, rmb)
	}
	buy := r.request()
	guest := textEqual(r.field("userid", &s.UserID), "0")
	if textEqual(buy, "yes") && !guest {
		if rmb {
			if wapBookViewChargeDecimalAtLeast(r.decimal(), r.bookNumber("viewmoney")) {
				return r.purchase(flag, nil, true, false, resume)
			}
		} else if r.number("money") >= r.bookNumber("viewmoney") {
			return r.purchase(flag, nil, false, false, resume)
		}
	}
	return r.wholePurchaseMessage(prefix, rmb)
}

func (r *wapBookViewChargeRun) wholePurchaseMessage(prefix legacy.Text, rmb bool) error {
	s, t := r.s, legacy.TextFromString
	if rmb {
		r.content(concatWAPGateText(prefix, t("{\u6b64\u5904\u5185\u5bb9\u9700\u8981\u652f\u4ed8RMB\uffe5:"), wapBookViewChargeNumber(r.bookNumber("viewmoney")), t("\u624d\u80fd\u67e5\u770b\uff0c")), 0x13a0)
	} else {
		r.content(concatWAPGateText(prefix, t("{\u6b64\u5904\u5185\u5bb9\u9700\u8981\u652f\u4ed8"), r.modelText("site", "sitemoneyname"), t(":"), wapBookViewChargeNumber(r.bookNumber("viewmoney")), t("\u624d\u80fd\u67e5\u770b\uff0c")), 0x4294)
	}
	if textEqual(r.field("userid", &s.UserID), "0") {
		offset := 0x443d
		if rmb {
			offset = 0x2f88
		}
		r.content(concatWAPGateText(s.Content, r.loginLink()), offset)
	} else if rmb {
		if wapBookViewChargeDecimalAtLeast(r.decimal(), r.bookNumber("viewmoney")) {
			r.content(concatWAPGateText(s.Content, r.confirmLink()), 0x2889)
		} else {
			r.content(concatWAPGateText(s.Content, t("\u4f60\u53ea\u6709\uffe5:"), r.fixed2(r.decimal()), t("\uff0c\u4e0d\u80fd\u8d2d\u4e70\uff01"), r.rechargeLink()), 0x4617)
		}
	} else if r.number("money") >= r.bookNumber("viewmoney") {
		r.content(concatWAPGateText(s.Content, r.confirmLink()), 0x310c)
	} else {
		r.content(concatWAPGateText(s.Content, t("\u4f60\u53ea\u6709:"), wapBookViewChargeNumber(r.number("money")), t("\uff0c\u4e0d\u80fd\u8d2d\u4e70\uff01}")), 0x1553)
	}
	return r.hidden()
}

func newWAPBookHiddenRegex(tag string) *WAPUBBRegex {
	pattern := `(\[` + tag + `\])(.[^\[]*)(\[\/` + tag + `\])`
	if tag != "reply" {
		pattern = `(\[` + tag + `=(.[^\]]*)\])(.[^\[]*)(\[\/` + tag + `\])`
	}
	return &WAPUBBRegex{regex: regexp.MustCompile(pattern)}
}

func (r *wapBookViewChargeRun) hidden() error {
	s, t := r.s, legacy.TextFromString
	tag := ""
	// Each later closing tag overwrites the earlier selection; not three passes.
	for _, candidate := range []string{"reply", "buy", "buyrmb"} {
		if r.index(s.Content, "[/"+candidate+"]") > 0 {
			tag = candidate
		}
	}
	if tag == "" {
		return r.finish()
	}
	converted := wapBookViewChargeOp(r.p, "to-wml", "", []any{s.Content, s.WML}, func() (legacy.Text, error) {
		if r.p.ToWML == nil {
			return nil, wapBookViewPending("charge hidden ToWML")
		}
		return r.p.ToWML(s.Content, s.WML)
	})
	r.content(converted, 0x0c65)
	regex := newWAPBookHiddenRegex(tag)
	replace := func(value legacy.Text, offset int) error {
		r.content(wapBookViewMust(regex.Replace(s.Content, value, -1)), offset)
		return r.finish()
	}
	if tag == "reply" {
		if !r.reply() && !r.manager() && !wapBookViewChargeEqual(r.field("userid", &s.UserID), r.pub()) {
			return replace(r.replyDeniedMessage(false), 0x4b65)
		}
		return replace(t("$2"), 0x4bf3)
	}
	price := t("")
	if matches := regex.matches(s.Content, 1); len(matches) != 0 {
		price = matches[0].Groups[2].Value
	}
	if !r.numeric(price) {
		price = t("0")
	}
	cap := r.cap()
	if r.parse(price) > r.parse(cap) {
		price = cap
	}
	rmb, marker := tag == "buyrmb", "BBSNEED"
	if rmb {
		marker += "RMB"
	}
	flag := r.flag()
	paid := func() error {
		offset := 0x25a9
		if rmb {
			offset = 0x4af7
		}
		return replace(t("$3"), offset)
	}
	show := func(currentFlag legacy.Text) error {
		return r.hiddenPurchaseMessage(currentFlag, price, rmb, marker, paid, replace)
	}
	if r.indexText(flag, concatWAPGateText(t(marker), r.field("id", &s.ID))) < 0 {
		buy := r.request()
		guest := textEqual(r.field("userid", &s.UserID), "0")
		if textEqual(buy, "yes") && !guest {
			if rmb {
				if wapBookViewChargeDecimalAtLeast(r.decimal(), r.parse(price)) {
					return r.purchase(flag, price, true, true, show)
				}
			} else if r.number("money") >= r.parse(price) {
				return r.purchase(flag, price, false, true, show)
			}
		}
	}
	return show(flag)
}

func (r *wapBookViewChargeRun) hiddenPurchaseMessage(flag, price legacy.Text, rmb bool, marker string, paid func() error, replace func(legacy.Text, int) error) error {
	s, t := r.s, legacy.TextFromString
	// Even an existing purchase reaches the author comparison first; only
	// an author skips the subsequent marker search, not the getter itself.
	if wapBookViewChargeEqual(r.field("userid", &s.UserID), r.pub()) ||
		r.indexText(flag, concatWAPGateText(t(marker), r.field("id", &s.ID))) >= 0 {
		return paid()
	}
	guest := textEqual(r.field("userid", &s.UserID), "0")
	message := t("{\u6b64\u5904\u5185\u5bb9\u9700\u8981\u652f\u4ed8RMB\uffe5:")
	if !rmb {
		message = concatWAPGateText(t("{\u6b64\u5904\u5185\u5bb9\u9700\u8981\u652f\u4ed8"), r.modelText("site", "sitemoneyname"), t(":"))
	}
	message = concatWAPGateText(message, price, t("\u4e2a\u624d\u80fd\u6d4f\u89c8\uff0c"))
	if guest {
		message = concatWAPGateText(message, r.loginLink())
	} else if rmb {
		if wapBookViewChargeDecimalAtLeast(r.decimal(), r.parse(price)) {
			message = concatWAPGateText(message, r.confirmLink())
		} else {
			message = concatWAPGateText(message, t("\u4f60\u53ea\u6709:"), r.fixed2(r.decimal()), t("\uff0c\u4e0d\u80fd\u8d2d\u4e70\uff01"), r.rechargeLink())
		}
	} else if r.number("money") >= r.parse(price) {
		message = concatWAPGateText(message, r.confirmLink())
	} else {
		message = concatWAPGateText(message, t("\u4f60\u53ea\u6709:"), wapBookViewChargeNumber(r.number("money")), t("\uff0c\u4e0d\u80fd\u8d2d\u4e70\uff01}"))
	}
	offset := 0x4848
	if rmb {
		offset = 0x466a
	}
	return replace(message, offset)
}

func (r *wapBookViewChargeRun) finish() error {
	s, t := r.s, legacy.TextFromString
	for i, pattern := range []string{"[next]", "[go]", "\uff3e"} {
		if s.Content == nil {
			return legacy.ErrCLRNullString
		}
		r.content(replaceWAPMessageText(s.Content, pattern, t("")), []int{0x3fc6, 0x3fe1, 0x3ffc}[i])
	}
	mine := r.part(r.class("smallimg"), 15)
	show := wapBookViewChargeOp(r.p, "merge-config", "", []any{s.ShowPreNextTitle, mine}, func() (legacy.Text, error) {
		if r.p.MergeConfig != nil {
			return r.p.MergeConfig(s.ShowPreNextTitle, mine)
		}
		return WAPGetSystemAndMyConfig(s.ShowPreNextTitle, mine), nil
	})
	r.store("KL_ShowPreNextTitle_bbs", &s.ShowPreNextTitle, show, 0x4021)
	if textEqual(show, "1") {
		if s.PreNextTitle == nil {
			return legacy.ErrCLRNullString
		}
		wapBookViewChargeOp(r.p, "cache-policy", "", []any{0x0d96}, func() (bool, error) {
			if r.p.CachePolicy == nil {
				return false, wapBookViewPending("Book_View pre-next cache/response continuation")
			}
			return true, r.p.CachePolicy(s, r.user, r.ad)
		})
		return nil
	}
	column := r.field("classid", &s.ClassID)
	if !textEqual(r.field("stype", &s.SType), "") {
		column = concatWAPGateText(column, t(" and topic="), r.field("stype", &s.SType))
	}
	args := []any{r.p.BBS, s.Ver, s.Lang, s.HTTPStartURL, s.SiteID, column, s.ID, t("desc")}
	wapBookViewChargeOp(r.p, "pre-next", "", args, func() (bool, error) {
		if wapNullModelReference(r.p.BBS) {
			return false, legacy.ErrCLRNullString
		}
		if r.p.PreNext == nil {
			return false, wapBookViewPending("Book_View GetPreNextTitle/reply/response continuation")
		}
		return true, r.p.PreNext(s, r.user, r.ad, args[0], args[1].(legacy.Text), args[2].(legacy.Text), args[3].(legacy.Text), args[4].(legacy.Text), args[5].(legacy.Text), args[6].(legacy.Text), args[7].(legacy.Text))
	})
	return nil
}

// The caller retains the original outer business catch. Content was paged
// before this stage; [go] is extracted only here, with culture IndexOf > 0.
func LoadWAPBookViewChargeGate(s *WAPBookViewState, user, ad any, p WAPBookViewChargeSteps) (err error) {
	defer func() {
		if caught := recover(); caught != nil {
			if f, ok := caught.(wapBookViewFailure); ok {
				err = f.err
			} else {
				panic(caught)
			}
		}
	}()
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	r := &wapBookViewChargeRun{s: s, p: p, user: user, ad: ad}
	if r.bookNumber("isdown") > 0 {
		if p.Attachment == nil {
			return wapBookViewPending("Book_View attachment settings/list/response continuation")
		}
		return p.Attachment(s, user, ad, s.InstanceName)
	}
	return loadWAPBookViewContentGate(r)
}

// Attachments enter this same permission/purchase segment after their content
// has been appended. Do not re-enter the isdown dispatch and load them twice.
func LoadWAPBookViewContentGate(s *WAPBookViewState, user, ad any, p WAPBookViewChargeSteps) (err error) {
	defer func() {
		if caught := recover(); caught != nil {
			if f, ok := caught.(wapBookViewFailure); ok {
				err = f.err
			} else {
				panic(caught)
			}
		}
	}()
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	return loadWAPBookViewContentGate(&wapBookViewChargeRun{s: s, p: p, user: user, ad: ad})
}

func loadWAPBookViewContentGate(r *wapBookViewChargeRun) error {
	s, t := r.s, legacy.TextFromString
	prefix := t("")
	if r.index(s.Content, "[go]") > 0 {
		r.content(replaceWAPMessageText(s.Content, "[go]", t("\uff3e")), 0x3b95)
		prefix = concatWAPGateText(wapPaginationSplit(s.Content, 0xff3e)[0], t("<br/>"))
	}
	if r.bookNumber("viewtype") == 1 {
		if textEqual(r.field("userid", &s.UserID), "0") {
			r.content(concatWAPGateText(prefix, t("{\u6b64\u5904\u5185\u5bb9\u9700\u8981\u767b\u5f55\u624d\u80fd\u67e5\u770b}")), 0x0f61)
		}
	} else if r.bookNumber("viewtype") == 2 {
		if !r.allowed(false) && !r.allowed(true) && !wapBookViewChargeEqual(r.field("userid", &s.UserID), r.pub()) {
			r.content(concatWAPGateText(prefix, t("{\u6b64\u5904\u5185\u5bb9\u9700\u8981\u624b\u673a\u8bbf\u95ee\u624d\u80fd\u67e5\u770b\uff0c\u5f53\u524dUA+IP:"), s.UA, t(" "), s.IP, t("}")), 0x3f1b)
		}
	} else if r.bookNumber("viewtype") == 3 && !wapBookViewChargeEqual(r.field("userid", &s.UserID), r.pub()) {
		if !r.reply() && !r.manager() {
			r.content(concatWAPGateText(prefix, r.replyDeniedMessage(true)), 0x2a01)
		}
	} else if r.bookNumber("viewtype") == 4 && !wapBookViewChargeEqual(r.field("userid", &s.UserID), r.pub()) {
		if r.number("money") < r.bookNumber("viewmoney") {
			r.content(concatWAPGateText(prefix, t("{\u6b64\u5904\u5185\u5bb9\u9700\u8981"), r.modelText("site", "sitemoneyname"), t(":"), wapBookViewChargeNumber(r.bookNumber("viewmoney")), t("\u624d\u80fd\u67e5\u770b}")), 0x3c75)
		}
	} else if r.bookNumber("viewtype") == 5 && !wapBookViewChargeEqual(r.field("userid", &s.UserID), r.pub()) {
		if r.number("expr") < r.bookNumber("viewmoney") {
			r.content(concatWAPGateText(prefix, t("{\u6b64\u5904\u5185\u5bb9\u9700\u8981\u7ecf\u9a8c:"), wapBookViewChargeNumber(r.bookNumber("viewmoney")), t("\u624d\u80fd\u67e5\u770b}")), 0x0d23)
		}
	} else if r.bookNumber("viewtype") == 6 && !wapBookViewChargeEqual(r.field("userid", &s.UserID), r.pub()) {
		return r.wholePurchase(prefix, false)
	} else if r.bookNumber("viewtype") == 7 && !wapBookViewChargeEqual(r.field("userid", &s.UserID), r.pub()) {
		return r.wholePurchase(prefix, true)
	}
	return r.hidden()
}
