package auth

import (
	"errors"
	"fmt"
	"strconv"

	"kelin-go/internal/legacy"
)

var ErrWAPSiteSetDefaultPending = errors.New("original Admin/SiteSetDefault dependency is pending")

type WAPSiteSetDefaultState struct {
	*WAPLoadBodyState
	Instance, Action, INFO, ERROR, IsCheckInfo legacy.Text
	Params                                     [33]legacy.Text
}

func NewWAPSiteSetDefaultState(config func(legacy.Text) (legacy.Text, error)) (*WAPSiteSetDefaultState, error) {
	s := &WAPSiteSetDefaultState{}
	if config == nil {
		return s, ErrWAPSiteSetDefaultPending
	}
	var err error
	s.Instance, err = config(legacy.TextFromString("InstanceName"))
	if err != nil {
		return s, err
	}
	s.Action, s.INFO, s.ERROR, s.IsCheckInfo = legacy.Text{}, legacy.Text{}, legacy.Text{}, legacy.Text{}
	for i := range s.Params {
		s.Params[i] = legacy.Text{}
	}
	s.WAPLoadBodyState = newWAPBaseState()
	return s, nil
}

type WAPSiteSetDefaultPageSteps struct {
	RequestValue       func(legacy.Text) (legacy.Text, error)
	UserText           func(any, string) (legacy.Text, error)
	UserNumber         func(any, string) (int64, error)
	SiteDefault        func(legacy.Text, int32) (legacy.Text, error)
	IsNumeric          func(legacy.Text) (bool, error)
	GetShowLink        func() (legacy.Text, error)
	SetShowLink        func(legacy.Text) error
	ParseInt32         func(legacy.Text) (int32, error)
	IsCheckUserManager func(legacy.Text, legacy.Text, legacy.Text, legacy.Text) error
	UpdateSQL          func(legacy.Text) error
	ExceptionText      func(error) (legacy.Text, error)
	ErrorToString      func(legacy.Text) (legacy.Text, error)
	IsPending          func(error) bool
}

func LoadWAPSiteSetDefault(s *WAPSiteSetDefaultState, base WAPHomepageSteps, page WAPSiteSetDefaultPageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPSiteSetDefaultPage(s, page)
}

type wapSiteDefaultRun struct{ p WAPSiteSetDefaultPageSteps }

func (r wapSiteDefaultRun) need(ok bool, name string) {
	if !ok {
		wapBookActionMust(false, fmt.Errorf("%w: %s", ErrWAPSiteSetDefaultPending, name))
	}
}

func (r wapSiteDefaultRun) text(model any, name string) legacy.Text {
	get := r.p.UserText
	if get == nil {
		get = WAPUserModelAccessors().UserText
	}
	return wapBookActionMust(get(model, name))
}

func (r wapSiteDefaultRun) checkSite(model any) bool {
	get := r.p.UserNumber
	if get == nil {
		get = WAPUserModelAccessors().UserNumber
	}
	return wapBookActionMust(get(model, "isCheckSite")) == 1
}

func (r wapSiteDefaultRun) numeric(v legacy.Text) bool {
	// The two original packages have different negative-number admission.
	// Select the actual package at the binding boundary, not here.
	r.need(r.p.IsNumeric != nil, "WapTool.IsNumeric")
	return wapBookActionMust(r.p.IsNumeric(v))
}

func (r wapSiteDefaultRun) request(name string) legacy.Text {
	r.need(r.p.RequestValue != nil, "GetRequestValue")
	return wapBookActionMust(r.p.RequestValue(legacy.TextFromString(name)))
}

func (r wapSiteDefaultRun) parse(v legacy.Text) int32 {
	parse := r.p.ParseInt32
	if parse == nil {
		parse = wapBookViewParseInt32
	}
	return wapBookActionMust(parse(v))
}

func LoadWAPSiteSetDefaultPage(s *WAPSiteSetDefaultState, p WAPSiteSetDefaultPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	r := wapSiteDefaultRun{p}
	s.Action = r.request("action")
	for _, slot := range []int{0, 1, 2, 3, 4, 5} {
		r.need(p.SiteDefault != nil, "GetSiteDefault")
		s.Params[slot] = wapBookActionMust(p.SiteDefault(r.text(s.Site, "Version"), int32(slot)))
	}
	r.need(p.GetShowLink != nil, "wmlVo.showlink getter")
	s.Params[6] = wapBookActionMust(p.GetShowLink())
	for _, slot := range []int{7, 8, 9} {
		s.Params[slot] = wapBookActionMust(p.SiteDefault(r.text(s.Site, "Version"), int32(slot)))
	}
	// String.Concat treats null as empty and Split retains empty entries.
	version := concatWAPGateText(r.text(s.Site, "Version"), legacy.TextFromString("|||||||||||||||||||||||||||||||||||||||||||||"))
	parts := wapSiteDefaultSplit(version)
	for slot := 10; slot <= 16; slot++ {
		s.Params[slot] = parts[slot]
	}
	s.Params[17] = wapBookActionMust(p.SiteDefault(r.text(s.Site, "Version"), 17))
	for slot := 18; slot <= 22; slot++ {
		s.Params[slot] = parts[slot]
	}
	if !r.numeric(s.Params[22]) {
		s.Params[22] = legacy.TextFromString("1000")
	}
	for slot := 23; slot <= 29; slot++ {
		s.Params[slot] = parts[slot]
	}
	if textEqual(s.Params[29], "") {
		s.Params[29] = wapSiteDefaultSignature()
	}
	for slot := 30; slot <= 32; slot++ {
		s.Params[slot] = parts[slot]
	}
	r.need(p.IsCheckUserManager != nil, "IsCheckUserManager")
	level := r.text(s.User, "managerlvl")
	back := concatWAPGateText(legacy.TextFromString("admin/basesitemodifywml.aspx?siteid="), s.SiteID)
	wapBookActionMust(true, p.IsCheckUserManager(s.UserID, level, legacy.Text{}, back))
	if r.checkSite(s.Site) {
		s.IsCheckInfo = legacy.TextFromString("<br/>(\u5f53\u524d\u8d85\u7ea7\u7ba1\u7406\u5458\u8bbe\u4e3a\u9700\u8981\u5ba1\u6838\uff0c\u6b64\u5904\u65e0\u6548)<br/>")
		s.Params[30] = legacy.TextFromString("1")
	}
	if !textEqual(s.Action, "gomod") {
		return nil
	}
	inner := submitWAPSiteSetDefault(s, p)
	if inner == nil {
		return nil
	}
	if errors.Is(inner, ErrWAPSiteSetDefaultPending) || p.IsPending != nil && p.IsPending(inner) {
		return inner
	}
	r.need(p.ExceptionText != nil, "catch Exception.ToString")
	raw := wapBookActionMust(p.ExceptionText(inner))
	r.need(p.ErrorToString != nil, "catch WapTool.ErrorToString")
	s.ERROR = wapBookActionMust(p.ErrorToString(raw))
	return nil
}

func wapSiteDefaultSignature() legacy.Text {
	return legacy.TextFromString("\u8fd9\u5bb6\u4f19\u5f88\u61d2\uff0c\u4ec0\u4e48\u90fd\u6ca1\u7559\u4e0b\uff01")
}

func wapSiteDefaultSplit(v legacy.Text) []legacy.Text {
	parts := []legacy.Text{}
	start := 0
	for i := 0; i <= len(v); i++ {
		if i == len(v) || v[i] == '|' {
			parts = append(parts, append(legacy.Text{}, v[start:i]...))
			start = i + 1
		}
	}
	return parts
}

func submitWAPSiteSetDefault(s *WAPSiteSetDefaultState, p WAPSiteSetDefaultPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	r := wapSiteDefaultRun{p}
	for slot := 0; slot <= 29; slot++ {
		v := r.request("par" + strconv.Itoa(slot))
		switch slot {
		case 10, 11, 12, 16, 20, 21, 29:
			if v == nil {
				return legacy.ErrCLRNullString
			}
			replacement := ""
			if slot == 10 || slot == 11 {
				replacement = "\uff5c"
			}
			v = v.Replace("|", replacement)
		}
		s.Params[slot] = v
	}
	if textEqual(s.Params[29], "") {
		s.Params[29] = wapSiteDefaultSignature()
	}
	if len(s.Params[29]) > 50 {
		s.Params[29] = append(legacy.Text{}, s.Params[29][:50]...)
	}
	for slot := 30; slot <= 32; slot++ {
		s.Params[slot] = r.request("par" + strconv.Itoa(slot))
	}
	normalize := func(slot int) {
		if !r.numeric(s.Params[slot]) {
			value := "0"
			if slot == 22 {
				value = "1000"
			}
			s.Params[slot] = legacy.TextFromString(value)
		}
	}
	for slot := 0; slot <= 9; slot++ {
		normalize(slot)
	}
	// This mutation precedes the rate/dimension parses and survives failure.
	r.need(p.SetShowLink != nil, "wmlVo.showlink setter")
	wapBookActionMust(true, p.SetShowLink(s.Params[6]))
	if r.parse(s.Params[5]) > 10000 {
		s.Params[5] = legacy.TextFromString("10000")
	}
	if r.parse(s.Params[8]) > 500 {
		s.Params[8] = legacy.TextFromString("500")
	}
	if r.parse(s.Params[8]) < 50 {
		s.Params[8] = legacy.TextFromString("50")
	}
	if r.parse(s.Params[9]) > 500 {
		s.Params[9] = legacy.TextFromString("500")
	}
	for _, slot := range []int{13, 14, 15, 17, 18, 19, 22, 23, 24, 25, 26, 27, 28, 30} {
		normalize(slot)
	}
	if r.checkSite(s.Site) {
		s.Params[30] = legacy.TextFromString("1")
	}
	normalize(31)
	serialized := legacy.Text{}
	for slot, v := range s.Params {
		if slot > 0 {
			serialized = append(serialized, '|')
		}
		serialized = append(serialized, v...)
	}
	sql := concatWAPGateText(legacy.TextFromString("update [user] set version='"), serialized, legacy.TextFromString("' where userid="), s.SiteID)
	r.need(p.UpdateSQL != nil, "MainBll.UpdateSQL")
	wapBookActionMust(true, p.UpdateSQL(sql))
	s.INFO = legacy.TextFromString("OK")
	return nil
}
