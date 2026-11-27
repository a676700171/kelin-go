package auth

import (
	"errors"
	"fmt"
	"math/big"
	"slices"

	"kelin-go/internal/legacy"
)

var ErrWAPToGroupBuyPending = errors.New("original bbs/toGroupBuy dependency is pending")

func toGroupBuyPending(stage string) error {
	return fmt.Errorf("%w: %s", ErrWAPToGroupBuyPending, stage)
}

type WAPToGroupBuyState struct {
	*WAPLoadBodyState
	InstanceName, CheckIPTime, Action, BackURL, INFO, ERROR, ToID legacy.Text
	ToNeedMoney, State, ChangeMoney                               int64
	ChangePW, Num                                                 legacy.Text
	Identity                                                      *WAPSmallTypeModel
}

type wapToGroupBuyConstructorHooks struct {
	Config func(legacy.Text) (legacy.Text, error)
	Store  func(*WAPToGroupBuyState, string, any) error
	Base   func(*WAPToGroupBuyState) (*WAPLoadBodyState, error)
}

func NewWAPToGroupBuyState(config func(legacy.Text) (legacy.Text, error)) (*WAPToGroupBuyState, error) {
	return newWAPToGroupBuyState(&wapToGroupBuyConstructorHooks{Config: config})
}

func newWAPToGroupBuyState(h *wapToGroupBuyConstructorHooks) (*WAPToGroupBuyState, error) {
	s := &WAPToGroupBuyState{}
	if h == nil || h.Config == nil {
		return s, toGroupBuyPending("constructor settings")
	}
	store := func(name string, value any) error {
		if h.Store != nil {
			return h.Store(s, name, value)
		}
		return nil
	}
	for _, f := range []struct {
		key, name string
		out       *legacy.Text
	}{{"InstanceName", "a", &s.InstanceName}, {"KL_CheckIPTime", "KL_CheckIPTime", &s.CheckIPTime}} {
		value, err := h.Config(legacy.TextFromString(f.key))
		if err != nil {
			return s, err
		}
		*f.out = value
		if err := store(f.name, value); err != nil {
			return s, err
		}
	}
	for _, f := range []struct {
		name string
		out  *legacy.Text
	}{{"action", &s.Action}, {"backurl", &s.BackURL}, {"INFO", &s.INFO}, {"ERROR", &s.ERROR}, {"toid", &s.ToID}} {
		*f.out = legacy.Text{}
		if err := store(f.name, *f.out); err != nil {
			return s, err
		}
	}
	for _, name := range []string{"toNeedMoney", "STATE", "changeMoney"} {
		if err := store(name, int64(0)); err != nil {
			return s, err
		}
	}
	for _, f := range []struct {
		name string
		out  *legacy.Text
	}{{"changePW", &s.ChangePW}, {"num", &s.Num}} {
		*f.out = legacy.Text{}
		if err := store(f.name, *f.out); err != nil {
			return s, err
		}
	}
	if err := store("idVo", s.Identity); err != nil {
		return s, err
	}
	var err error
	if h.Base != nil {
		s.WAPLoadBodyState, err = h.Base(s)
	} else {
		s.WAPLoadBodyState = newWAPBaseState()
	}
	return s, err
}

type WAPToGroupBuyPageSteps struct {
	Query, Form, RequestValue       func(legacy.Text) (legacy.Text, error)
	URLDecode, URLToWAP, MD5, Lower func(legacy.Text) (legacy.Text, error)
	IsLogin, ShowTip                func(legacy.Text, legacy.Text) error
	NewSmallTypeBLL                 func(legacy.Text) (any, error)
	GetModel                        func(any, int64) (*WAPSmallTypeModel, error)
	ModelNumber                     func(*WAPSmallTypeModel, string) (int64, error)
	SetModelNumber                  func(*WAPSmallTypeModel, string, int64) error
	UserText                        func(any, string) (legacy.Text, error)
	UserNumber                      func(any, string) (int64, error)
	UserDecimal                     func(any, string) (legacy.Decimal, error)
	UserDate                        func(any, string) (legacy.CLRDateTimeValue, error)
	IsNumeric                       func(legacy.Text) (bool, error)
	ParseInt32                      func(legacy.Text) (int32, error)
	ParseInt64                      func(legacy.Text) (int64, error)
	Int64Text                       func(int64) (legacy.Text, error)
	CheckIP                         func(int64) (bool, error)
	Now                             func() (legacy.CLRDateTimeValue, error)
	AddDays                         func(legacy.CLRDateTimeValue, int32) (legacy.CLRDateTimeValue, error)
	GeneralDate                     func(legacy.CLRDateTimeValue) (legacy.Text, error)
	OrderDate                       func(legacy.Text, legacy.CLRDateTimeValue) (legacy.Text, error)
	FixedText                       func(float64, legacy.Text) (legacy.Text, error)
	UpdateSQL                       func(any, legacy.Text) error
	Visit                           func(legacy.Text) error
}

type toGroupBuyRun struct {
	s *WAPToGroupBuyState
	p WAPToGroupBuyPageSteps
}

func (r toGroupBuyRun) need(ok bool, stage string) {
	if !ok {
		panic(wapBookActionFailure{toGroupBuyPending(stage)})
	}
}

func (r toGroupBuyRun) number(value int64) legacy.Text {
	format := r.p.Int64Text
	if format == nil {
		format = legacy.FormatCLRMembershipInt64ZhCN
	}
	return wapBookActionMust(format(value))
}

func (r toGroupBuyRun) parse64(value legacy.Text) int64 {
	parse := r.p.ParseInt64
	if parse == nil {
		parse = legacy.ParseCLRInt64ZhCN
	}
	return wapBookActionMust(parse(value))
}

func (r toGroupBuyRun) parse32(value legacy.Text) int32 {
	parse := r.p.ParseInt32
	if parse == nil {
		parse = wapBookViewParseInt32
	}
	return wapBookActionMust(parse(value))
}

func (r toGroupBuyRun) model(model *WAPSmallTypeModel, name string) int64 {
	if r.p.ModelNumber != nil {
		return wapBookActionMust(r.p.ModelNumber(model, name))
	}
	if model == nil {
		panic(wapBookActionFailure{legacy.ErrCLRNullString})
	}
	if name == "rank" {
		return model.Rank
	}
	return model.ID
}

func (r toGroupBuyRun) userNumber(name string) int64 {
	read := r.p.UserNumber
	if read == nil {
		read = WAPUserModelAccessors().UserNumber
	}
	return wapBookActionMust(read(r.s.User, name))
}

func LoadWAPToGroupBuy(s *WAPToGroupBuyState, base WAPHomepageSteps, p WAPToGroupBuyPageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPToGroupBuyPage(s, p)
}

func LoadWAPToGroupBuyPage(s *WAPToGroupBuyState, p WAPToGroupBuyPageSteps) error {
	return loadWAPToGroupBuyPage(s, p, LoadWAPToGroupBuyPayment)
}

func loadWAPToGroupBuyPage(s *WAPToGroupBuyState, p WAPToGroupBuyPageSteps, payment func(*WAPToGroupBuyState, WAPToGroupBuyPageSteps) error) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	r, x := toGroupBuyRun{s, p}, legacy.TextFromString
	r.need(p.Query != nil, "QueryString.Get(backurl)")
	s.BackURL = wapBookActionMust(p.Query(x("backurl")))
	if s.BackURL == nil || textEqual(s.BackURL, "") {
		r.need(p.Form != nil, "Form.Get(backurl)")
		s.BackURL = wapBookActionMust(p.Form(x("backurl")))
	}
	if s.BackURL == nil || textEqual(s.BackURL, "") {
		s.BackURL = concatWAPGateText(x("myfile.aspx?siteid="), s.SiteID)
	}
	r.need(p.URLDecode != nil, "UrlDecode")
	s.BackURL = wapBookActionMust(p.URLDecode(s.BackURL))
	r.need(p.URLToWAP != nil, "URLtoWAP")
	s.BackURL = wapBookActionMust(p.URLToWAP(s.BackURL))
	r.need(p.IsLogin != nil, "IsLogin")
	wapBookActionMust(true, p.IsLogin(s.UserID, s.BackURL))
	for _, f := range []struct {
		name string
		out  *legacy.Text
	}{{"action", &s.Action}, {"changePW", &s.ChangePW}, {"toid", &s.ToID}, {"num", &s.Num}} {
		r.need(p.RequestValue != nil, "GetRequestValue")
		*f.out = wapBookActionMust(p.RequestValue(x(f.name)))
	}
	numeric := p.IsNumeric
	if numeric == nil {
		numeric = legacy.CLRIsNumericZhCN
	}
	if !wapBookActionMust(numeric(s.Num)) {
		s.Num = x("1")
	}
	if r.parse32(s.Num) > 100 {
		s.Num = x("1000")
	}
	r.need(p.NewSmallTypeBLL != nil, "new smallType BLL")
	bll := wapBookActionMust(p.NewSmallTypeBLL(s.InstanceName))
	id := r.parse64(s.ToID)
	if wapNullModelReference(bll) {
		return legacy.ErrCLRNullString
	}
	r.need(p.GetModel != nil, "saved GetModel")
	s.Identity = wapBookActionMust(p.GetModel(bll, id))
	if s.Identity == nil {
		r.need(p.ShowTip != nil, "missing identity ShowTipInfo")
		wapBookActionMust(true, p.ShowTip(x("\u4e0d\u5b58\u5728\u6b64\u8eab\u4efd\u7ea7\u522b\uff01"), legacy.Text{}))
	}
	// Keep the setter receiver captured before the separate getter and parse.
	model := s.Identity
	rank := r.model(s.Identity, "rank") * int64(r.parse32(s.Num))
	if p.SetModelNumber != nil {
		wapBookActionMust(true, p.SetModelNumber(model, "rank", rank))
	} else {
		if model == nil {
			return legacy.ErrCLRNullString
		}
		model.Rank = rank
	}
	s.ToNeedMoney = r.model(s.Identity, "rank")
	s.State = s.ToNeedMoney
	if s.State < 1 {
		s.INFO = x("CLOSE")
	}
	userID := r.number(r.userNumber("userid"))
	siteID := r.number(r.userNumber("siteid"))
	if (userID == nil) == (siteID == nil) && slices.Equal(userID, siteID) {
		s.INFO = x("MASTERNO")
	}
	if textEqual(s.Action, "add") {
		return payment(s, p)
	}
	return nil
}

func (r toGroupBuyRun) now() legacy.CLRDateTimeValue {
	r.need(r.p.Now != nil, "DateTime.Now")
	return wapBookActionMust(r.p.Now())
}

func (r toGroupBuyRun) end() legacy.CLRDateTimeValue {
	r.need(r.p.UserDate != nil, "user.endTime")
	return wapBookActionMust(r.p.UserDate(r.s.User, "endTime"))
}

func (r toGroupBuyRun) money() *big.Rat {
	r.need(r.p.UserDecimal != nil, "user.RMB")
	value := wapBookActionMust(r.p.UserDecimal(r.s.User, "RMB"))
	number, ok := new(big.Rat).SetString(value.String())
	r.need(ok, "CLR decimal representation")
	return number
}

func (r toGroupBuyRun) pay() {
	s, p, x := r.s, r.p, legacy.TextFromString
	if s.State < 1 {
		s.INFO = x("CLOSE")
		return
	}
	r.need(p.MD5 != nil, "PubConstant.md5")
	digest := wapBookActionMust(p.MD5(s.ChangePW))
	r.need(p.Lower != nil, "password ToLower")
	digest = wapBookActionMust(p.Lower(digest))
	read := p.UserText
	if read == nil {
		read = WAPUserModelAccessors().UserText
	}
	password := wapBookActionMust(read(s.User, "password"))
	password = wapBookActionMust(p.Lower(password))
	if (digest == nil) != (password == nil) || !slices.Equal(digest, password) {
		s.INFO = x("PWERR")
		return
	}
	seconds := r.parse64(s.CheckIPTime)
	r.need(p.CheckIP != nil, "isCheckIPTime")
	if wapBookActionMust(p.CheckIP(seconds)) {
		s.INFO = x("WAITING")
		return
	}
	firstBalance := r.money()
	enough := false
	if firstBalance.Cmp(big.NewRat(1, 1)) >= 0 {
		secondBalance := r.money()
		enough = secondBalance.Cmp(new(big.Rat).SetInt64(s.ToNeedMoney)) >= 0
	}
	if !enough {
		s.INFO = x("NOTMONEY")
		return
	}
	current := r.number(r.userNumber("SessionTimeout"))
	same := (current == nil) == (s.ToID == nil) && slices.Equal(current, s.ToID)
	var date legacy.CLRDateTimeValue
	extend := false
	if same && r.end().Ticks != 0 {
		// Preserve the original redundant second getter before subtraction.
		if r.end().Ticks == 0 {
			extend = true
		} else {
			end := r.end()
			days := wapBookActionMust(legacy.CLRDateTimeTotalDays(end, r.now()))
			format := p.FixedText
			if format == nil {
				format = legacy.FormatCLRMembershipDoubleZhCN
			}
			extend = r.parse64(wapBookActionMust(format(days, x("f0")))) >= 1
		}
	}
	if extend {
		date = r.end()
	} else {
		date = r.now()
	}
	days := r.parse32(s.Num) * int32(30)
	r.need(p.AddDays != nil, "DateTime.AddDays")
	date = wapBookActionMust(p.AddDays(date, days))
	r.need(p.GeneralDate != nil, "DateTime.ToString")
	dateText := wapBookActionMust(p.GeneralDate(date))
	endSQL := concatWAPGateText(x(",endtime='"), dateText, x("' "))
	orderNow := r.now()
	r.need(p.OrderDate != nil, "order DateTime.ToString")
	order := concatWAPGateText(wapBookActionMust(p.OrderDate(x("yyyyMMddhhmmss"), orderNow)), x("-"), s.UserID)
	owner := s.BLL
	sql := concatWAPGateText(x("update [user] set RMB=RMB-"), r.number(s.ToNeedMoney), x(",sessiontimeout="), r.number(r.model(s.Identity, "id")), endSQL, x("  where siteid="), s.SiteID, x(" and userid="), s.UserID)
	r.write(owner, sql)
	owner = s.BLL
	sql = concatWAPGateText(x("insert into [chinabank_wap_order](siteid,userid,orderid,amount,cardno,cardpwd,frpid,code,codeinfo,banktype)values('"), s.SiteID, x("',"), s.UserID, x(",'"), order, x("',-"), r.number(s.ToNeedMoney), x(",'','','','1','\u8d2d\u4e70\u8eab\u4efd\u7ea7\u522b',-2)"))
	r.write(owner, sql)
	s.INFO = x("OK")
}

func (r toGroupBuyRun) write(owner any, sql legacy.Text) {
	if wapNullModelReference(owner) {
		panic(wapBookActionFailure{legacy.ErrCLRNullString})
	}
	r.need(r.p.UpdateSQL != nil, "complete saved payment commands")
	wapBookActionMust(true, r.p.UpdateSQL(owner, sql))
}

// A production caller must bind the complete payment family together. These
// controlled callbacks do not assert native storage acceptance or enable HTTP.
func LoadWAPToGroupBuyPayment(s *WAPToGroupBuyState, p WAPToGroupBuyPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	r := toGroupBuyRun{s, p}
	if textEqual(s.INFO, "") {
		r.pay()
	}
	r.need(p.Visit != nil, "VisiteCount after addMoney")
	return p.Visit(legacy.TextFromString("\u8d2d\u4e70\u4e86\u8eab\u4efd\u7ea7\u522b"))
}
