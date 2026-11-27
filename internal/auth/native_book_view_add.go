package auth

import (
	"errors"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/legacy"
)

var ErrNativeBookViewAddPending = errors.New("native Book_View_add continuation is unbound")
var ErrNativeBookViewAddInput = errors.New("native Book_View_add input is outside its admitted domain")

// These are request-local business values. Never serialize credentials, put
// them into Session, or include them in diagnostic/error/redirect text.
type NativeBookViewAddInput struct {
	Title, Content, Image, Face, SubType          string
	Reshow, SendMoney, ViewType, ViewMoney, Width string
	Password                                      legacy.Text
	Secret                                        string
}

type NativeBookViewAddPolicy struct {
	Site                      *SiteInfo
	Class                     *ClassInfo
	User                      *UserInfo
	Now                       time.Time
	AnonymousOpen, DailyLimit string
}

type NativeBookViewAddAccess struct {
	Code                                       string
	Admin, NeedPassword, NeedSecret, Anonymous bool
	TitleMaxEnabled, ContentMaxEnabled         bool
	TitleMin, ContentMin, TitleMax, ContentMax int64
}

func NativeBookViewAddPart(value string, separator string, index int) string {
	parts := strings.Split(value, separator)
	if index < 0 || index >= len(parts) {
		return ""
	}
	return parts[index]
}

func NativeBookViewAddNumber(value string, fallback int64) int64 {
	n, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(value))
	if err != nil {
		return fallback
	}
	return n
}

func nativeBookViewAddNumeric(value string) bool {
	ok, _ := legacy.CLRIsNumericZhCN(legacy.TextFromString(value))
	return ok
}

// PageWap has distinct exact-list and hierarchical manager predicates.
func NativeBookViewAddManager(user *UserInfo, levels, classAdmin string, exact bool) bool {
	if user == nil || user.UserID == 0 {
		return false
	}
	id := strconv.FormatInt(user.UserID, 10)
	if strings.Contains("|"+classAdmin+"|", "|"+id+"|") {
		return true
	}
	if exact {
		return strings.Contains("|"+levels+"|", "|"+user.ManagerLevel+"|")
	}
	switch levels {
	case "00":
		return user.ManagerLevel == "00"
	case "01":
		return user.ManagerLevel == "00" || user.ManagerLevel == "01"
	case "03":
		return user.ManagerLevel == "00" || user.ManagerLevel == "01" || user.ManagerLevel == "03"
	case "04":
		return strings.Contains("|00|01|03|04|", "|"+user.ManagerLevel+"|")
	}
	return false
}

func NativeBookViewAddAccessFor(p NativeBookViewAddPolicy) (a NativeBookViewAddAccess, err error) {
	if p.Site == nil || p.Now.IsZero() {
		return a, ErrNativeBookViewAddPending
	}
	if p.Class == nil {
		a.Code = "CLASS"
		return a, nil
	}
	if p.Class.UserID != p.Site.UserID {
		return a, ErrNativeBookViewAddPending
	}
	class := func(i int) string { return NativeBookViewAddPart(p.Class.SmallImg, "|", i) }
	a.TitleMin, a.ContentMin = NativeBookViewAddNumber(class(24), 2), NativeBookViewAddNumber(class(25), 2)
	if class(24) == "0" {
		a.TitleMin = 2
	}
	if class(25) == "0" {
		a.ContentMin = 2
	}
	a.TitleMax, a.ContentMax = NativeBookViewAddNumber(class(30), 0), NativeBookViewAddNumber(class(31), 0)
	a.TitleMaxEnabled = nativeBookViewAddNumeric(class(30)) && class(30) != "0"
	a.ContentMaxEnabled = nativeBookViewAddNumeric(class(31)) && class(31) != "0"
	a.NeedPassword = NativeBookViewAddPart(p.Site.Version, "|", 31) == "1"
	a.NeedSecret = p.Class.TopicID != "" && p.Class.TopicID != "0" && NativeBookViewAddManager(p.User, "|00|01|03|04|", "", true)
	if p.Class.ClassID != 0 && !strings.EqualFold(p.Class.TypePath, "bbs/index.aspx") {
		a.Code = "MODULE"
		return a, nil
	}
	if class(2) == "1" && !NativeBookViewAddManager(p.User, "04", p.Class.Admin, false) {
		a.Code = "CLOSED"
		return a, nil
	}
	a.Anonymous = p.AnonymousOpen == "1" && class(11) == "1"
	if (p.User == nil || p.User.UserID == 0) && !a.Anonymous {
		a.Code = "LOGIN"
		return a, nil
	}
	if p.User == nil {
		return a, ErrNativeBookViewAddPending
	}
	allowed := class(27)
	if len(legacy.TextFromString(allowed).Trim()) != 0 && !NativeBookViewAddManager(p.User, "|00|01|03|04|", p.Class.Admin, true) &&
		!strings.Contains("|"+strings.ReplaceAll(allowed, "_", "|")+"|", "|"+strconv.FormatInt(p.User.SessionTimeout, 10)+"|") {
		a.Code = "IDENTITY"
		return a, nil
	}
	wait := NativeBookViewAddNumber(NativeBookViewAddPart(p.Site.Version, "|", 14), 0)
	// WapTool.DateDiff takes Duration() and Convert.ToInt64(double): absolute
	// minutes, ties-to-even (not truncation and not a signed time difference).
	minutes := math.Abs(float64(p.Now.Unix()-p.User.RegTime.Unix())/60 + float64(p.Now.Nanosecond()-p.User.RegTime.Nanosecond())/float64(time.Minute))
	if wait > 0 && int64(math.RoundToEven(minutes)) < wait {
		a.Code = "REGISTER_WAIT"
		return a, nil
	}
	if p.Class.ClassID == 0 {
		a.Code = "CLASS"
		return a, nil
	}
	a.Admin = p.User.ManagerLevel == "00" || p.User.ManagerLevel == "01"
	return a, nil
}

type NativeBookViewAddPrepared struct {
	Input                                                                 NativeBookViewAddInput
	Access                                                                NativeBookViewAddAccess
	Code                                                                  string
	Reshow, SendMoney, ViewType, ViewMoney, Width                         int64
	BaseMoney, BaseExpr, MoneyPercent, ExprPercent, MoneyDelta, ExprDelta int64
	SessionTitle, StoredTitle                                             string
}

type NativeBookViewAddGuards interface {
	DailyCount(contextSite, contextUser, limit, kind legacy.Text) (bool, error)
	LockUser(contextSite, contextUser, class legacy.Text) (int64, error)
}

var nativeBookViewAddJS = []*regexp.Regexp{
	regexp.MustCompile(`(?i)script`), regexp.MustCompile(`(?i)eval`), regexp.MustCompile(`(?i)alert`), regexp.MustCompile(`(?i)frame`),
}

func NativeBookViewAddFilterHTML(value string) string {
	for i, replacement := range []string{"*s*c*r*i*p*t", "*e*v*a*l*", "*a*l*e*r**t", "*f*r*a*m*e"} {
		value = nativeBookViewAddJS[i].ReplaceAllString(value, replacement)
	}
	return value
}

func nativeBookViewAddCheckedAdd(a, b int64) (int64, error) {
	if b > 0 && a > math.MaxInt64-b || b < 0 && a < math.MinInt64-b {
		return 0, ErrNativeBookViewAddInput
	}
	return a + b, nil
}

func nativeBookViewAddPercent(base, percent int64) (int64, error) {
	if base == math.MinInt64 && percent == -1 || percent == math.MinInt64 && base == -1 {
		return 0, ErrNativeBookViewAddInput
	}
	product := base * percent
	if percent != 0 && product/percent != base {
		return 0, ErrNativeBookViewAddInput
	}
	return product / 100, nil
}

// Latest Book_View_add, not Book_add: password, secret, size, duplicate,
// daily count, bounty, lock and fee stop in the observed source order.
func PrepareNativeBookViewAdd(p NativeBookViewAddPolicy, input NativeBookViewAddInput, previousTitle string, guards NativeBookViewAddGuards) (out NativeBookViewAddPrepared, err error) {
	out.Access, err = NativeBookViewAddAccessFor(p)
	if err != nil || out.Access.Code != "" {
		out.Code = out.Access.Code
		return out, err
	}
	input.Title = strings.NewReplacer("/", "\uff0f", "[", "\uff3b", "]", "\uff3d").Replace(input.Title)
	class := func(i int) string { return NativeBookViewAddPart(p.Class.SmallImg, "|", i) }
	if class(41) == "1" && len(legacy.TextFromString(input.SubType).Trim()) == 0 {
		out.Code = "STYPE"
		out.Input = input
		return out, nil
	}
	if strings.Contains(input.SubType, "$") {
		input.SubType = ""
	}
	out.Reshow, out.SendMoney = NativeBookViewAddNumber(input.Reshow, 0), NativeBookViewAddNumber(input.SendMoney, 0)
	out.ViewType, out.ViewMoney = NativeBookViewAddNumber(input.ViewType, 0), NativeBookViewAddNumber(input.ViewMoney, 0)
	if !out.Access.Admin {
		out.Reshow = 0
	}
	cap := NativeBookViewAddNumber(NativeBookViewAddPart(p.Site.Version, "|", 22), 0)
	if cap < 2 {
		cap = 1000
	}
	if out.Reshow > cap {
		out.Reshow = cap
	}
	if out.SendMoney > cap {
		out.SendMoney = cap
	}
	if input.ViewType == "6" && out.ViewMoney > cap {
		out.ViewMoney = cap
	}
	input.Reshow, input.SendMoney, input.ViewType, input.ViewMoney = strconv.FormatInt(out.Reshow, 10), strconv.FormatInt(out.SendMoney, 10), strconv.FormatInt(out.ViewType, 10), strconv.FormatInt(out.ViewMoney, 10)
	out.Input = input
	// Native frontend deliberately admits only the original eight UI options.
	if out.ViewType < 0 || out.ViewType > 7 {
		out.Code = "VIEWTYPE"
		return out, nil
	}
	if out.Reshow > 0 && NativeBookViewAddPart(p.Site.Version, "|", 18) != "1" && !out.Access.Admin {
		out.Code = "RESHOW"
		return out, nil
	}
	allowed := class(21)
	special := out.ViewType > 2
	for _, marker := range []string{"[/reply]", "[/buy]", "[/coin]", "[/grade]"} {
		special = special || strings.Index(input.Content, marker) > 0
	}
	if len(legacy.TextFromString(allowed).Trim()) != 0 && special && !NativeBookViewAddManager(p.User, "|00|01|03|04|", p.Class.Admin, true) &&
		!strings.Contains("|"+strings.ReplaceAll(allowed, "_", "|")+"|", "|"+strconv.FormatInt(p.User.SessionTimeout, 10)+"|") {
		out.Code = "SPECIAL"
		return out, nil
	}
	if out.Access.NeedPassword {
		digest, err := legacy.MD5Text(input.Password)
		if err != nil {
			return out, err
		}
		expected := p.User.Password
		if out.Access.Anonymous {
			expected = ""
		}
		if !strings.EqualFold(digest.String(), expected) {
			out.Code = "PWERROR"
			return out, nil
		}
	}
	if out.Access.NeedSecret && input.Secret != p.Class.TopicID {
		out.Code = "ERROR_Secret"
		return out, nil
	}
	if int64(len(legacy.TextFromString(input.Title).Trim())) < out.Access.TitleMin || int64(len(legacy.TextFromString(input.Content).Trim())) < out.Access.ContentMin {
		out.Code = "NULL"
		return out, nil
	}
	if out.Access.TitleMaxEnabled && int64(len(legacy.TextFromString(input.Title).Trim())) > out.Access.TitleMax || out.Access.ContentMaxEnabled && int64(len(legacy.TextFromString(input.Content).Trim())) > out.Access.ContentMax {
		out.Code = "TITLEMAX"
		return out, nil
	}
	if strings.Contains(input.Title, "$(") || strings.Contains(input.Content, "$(") {
		out.Code = "ERR_FORMAT"
		return out, nil
	}
	if input.Title == previousTitle {
		out.Code = "REPEAT"
		return out, nil
	}
	if guards == nil {
		return out, ErrNativeBookViewAddPending
	}
	if !NativeBookViewAddManager(p.User, p.User.ManagerLevel, p.Class.Admin, false) && p.DailyLimit != "0" {
		ok, err := guards.DailyCount(legacy.TextFromString(strconv.FormatInt(p.Site.UserID, 10)), legacy.TextFromString(strconv.FormatInt(p.User.UserID, 10)), legacy.TextFromString(p.DailyLimit), legacy.TextFromString("bbs"))
		if err != nil {
			return out, err
		}
		if !ok {
			out.Code = "MAX"
			return out, nil
		}
	}
	if p.User.Money < out.SendMoney {
		out.Code = "SENDMONEY"
		return out, nil
	}
	lock, err := guards.LockUser(legacy.TextFromString(strconv.FormatInt(p.Site.UserID, 10)), legacy.TextFromString(strconv.FormatInt(p.User.UserID, 10)), legacy.TextFromString(strconv.FormatInt(p.Class.ClassID, 10)))
	if err != nil {
		return out, err
	}
	if lock > -1 {
		out.Code = "LOCK"
		return out, nil
	}
	fee := NativeBookViewAddPart(class(34)+",", ",", 0)
	if strings.HasPrefix(fee, "-") {
		amount, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(fee))
		if err != nil {
			return out, err
		}
		balance, err := nativeBookViewAddCheckedAdd(p.User.Money, amount)
		if err != nil {
			return out, err
		}
		if balance < 0 {
			out.Code = "NOMONEY"
			return out, nil
		}
	}
	out.Width = NativeBookViewAddNumber(input.Width, 0)
	if out.Width > 1024 {
		out.Width = 1024
	}
	out.SessionTitle = input.Title
	return out, nil
}

func FinishNativeBookViewAdd(p NativeBookViewAddPolicy, out *NativeBookViewAddPrepared, attachmentCount int) error {
	if out == nil || out.Code != "" || p.Site == nil || p.Class == nil || p.User == nil || attachmentCount < 0 {
		return ErrNativeBookViewAddInput
	}
	out.BaseMoney = NativeBookViewAddNumber(NativeBookViewAddPart(p.Site.MoneyRegular, "|", 0), 0)
	out.BaseExpr = NativeBookViewAddNumber(NativeBookViewAddPart(p.Site.LvlRegular, "|", 0), 0)
	index := 34
	if attachmentCount > 0 {
		index = 35
	}
	rule := NativeBookViewAddPart(p.Class.SmallImg, "|", index) + ","
	if value := NativeBookViewAddPart(rule, ",", 0); nativeBookViewAddNumeric(strings.ReplaceAll(value, "-", "")) {
		v, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(value))
		if err != nil {
			return err
		}
		out.BaseMoney = v
	}
	if value := NativeBookViewAddPart(rule, ",", 1); nativeBookViewAddNumeric(strings.ReplaceAll(value, "-", "")) {
		v, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(value))
		if err != nil {
			return err
		}
		out.BaseExpr = v
	}
	var err error
	out.MoneyPercent, err = nativeBookViewAddPercent(out.BaseMoney, NativeBookViewAddNumber(NativeBookViewAddPart(p.User.IDName+"___", "_", 1), 0))
	if err != nil {
		return err
	}
	out.ExprPercent, err = nativeBookViewAddPercent(out.BaseExpr, NativeBookViewAddNumber(NativeBookViewAddPart(p.User.IDName+"___", "_", 2), 0))
	if err != nil {
		return err
	}
	if cap := NativeBookViewAddNumber(NativeBookViewAddPart(p.Site.Version, "|", 61), 1000); out.MoneyPercent > cap {
		out.MoneyPercent = cap
	}
	if cap := NativeBookViewAddNumber(NativeBookViewAddPart(p.Site.Version, "|", 62), 1000); out.ExprPercent > cap {
		out.ExprPercent = cap
	}
	if out.SendMoney == math.MinInt64 {
		return ErrNativeBookViewAddInput
	}
	out.MoneyDelta, err = nativeBookViewAddCheckedAdd(out.BaseMoney, -out.SendMoney)
	if err != nil {
		return err
	}
	out.MoneyDelta, err = nativeBookViewAddCheckedAdd(out.MoneyDelta, out.MoneyPercent)
	if err != nil {
		return err
	}
	out.ExprDelta, err = nativeBookViewAddCheckedAdd(out.BaseExpr, out.ExprPercent)
	if err != nil {
		return err
	}
	title := out.Input.Title
	stype, face := strings.ReplaceAll(out.Input.SubType, "类别", ""), strings.ReplaceAll(out.Input.Face, "表情", "")
	if len(legacy.TextFromString(stype).Trim()) > 0 {
		title = "[" + stype + "]" + title
	}
	trimmed := legacy.TextFromString(face).Trim()
	if len(trimmed) > 3 && strings.EqualFold(face[len(face)-3:], "gif") {
		title = "[img]face/" + face + "[/img]" + title
	}
	wire := legacy.TextFromString(title)
	if len(wire) > 200 {
		wire = wire[:200]
	}
	// Reject unpaired-surrogate truncation, rather than silently store U+FFFD.
	for i := 0; i < len(wire); i++ {
		if wire[i] >= 0xd800 && wire[i] <= 0xdbff {
			i++
			if i == len(wire) || wire[i] < 0xdc00 || wire[i] > 0xdfff {
				return ErrNativeBookViewAddPending
			}
		} else if wire[i] >= 0xdc00 && wire[i] <= 0xdfff {
			return ErrNativeBookViewAddPending
		}
	}
	out.StoredTitle = wire.String()
	return nil
}
