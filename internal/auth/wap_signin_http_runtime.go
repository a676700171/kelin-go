package auth

import (
	"context"
	"slices"
	"time"

	"kelin-go/internal/legacy"
)

type WAPSigninRequestState struct {
	*WAPLoadBodyState
	Instance, Tomorrow                 legacy.Text
	HTML                               legacy.Text
	SigninTotal, TheDayStar, ToDaySign *WAPSigninModel
	SigninTotals                       *WAPSigninTotalModel
	Config                             *WAPSigninConfigModel
}

// F 0600002C initializes derived fields before the PageWap constructor.
func NewWAPSigninRequestState(app func(legacy.Text) (legacy.Text, error), now func() (legacy.CLRDateTimeValue, error)) (*WAPSigninRequestState, error) {
	if app == nil || now == nil {
		return nil, ErrWAPSigninPrefixPending
	}
	instance, err := app(legacy.TextFromString("InstanceName"))
	if err != nil {
		return nil, err
	}
	s := &WAPSigninRequestState{Instance: instance, HTML: legacy.Text{},
		SigninTotal: &WAPSigninModel{}, TheDayStar: &WAPSigninModel{}, ToDaySign: &WAPSigninModel{},
		SigninTotals: &WAPSigninTotalModel{}, Config: &WAPSigninConfigModel{}}
	d, err := now()
	if err != nil {
		return nil, err
	}
	d, err = legacy.CLRDateTimeAddWholeDays(d, 1)
	if err != nil {
		return nil, err
	}
	s.Tomorrow, err = legacy.FormatCLRVisitGeneralDateZhCN(d)
	if err != nil {
		return nil, err
	}
	s.WAPLoadBodyState = newWAPBaseState()
	return s, nil
}

func LoadWAPSigninLifecycle(s *WAPLoadBodyState, p WAPHomepageSteps) (bool, error) {
	if s == nil || s.SIDReadState == nil {
		return false, legacy.ErrCLRNullString
	}
	return loadWAPLifecycle(s, p.Bootstrap, p.Input, p.Defaults, p.Body, p.Class, p.Completion)
}

func WAPSigninDatePart(d legacy.CLRDateTimeValue, name string) (int32, error) {
	if err := d.Validate(); err != nil {
		return 0, err
	}
	t := time.Unix(d.Ticks/10000000-62135596800, d.Ticks%10000000*100).UTC()
	switch name {
	case "Year":
		return int32(t.Year()), nil
	case "Month":
		return int32(t.Month()), nil
	case "Day":
		return int32(t.Day()), nil
	case "Hour":
		return int32(t.Hour()), nil
	case "Minute":
		return int32(t.Minute()), nil
	case "Second":
		return int32(t.Second()), nil
	}
	return 0, ErrWAPSigninPrefixPending
}

type WAPSigninCommonPageState struct{ Countdown, HostURL, DayStar legacy.Text }

type WAPSigninCommonPageSteps struct {
	Now            func() (legacy.CLRDateTimeValue, error)
	ServerVariable func(string) (legacy.Text, error)
	Response       func() (func(legacy.Text) error, error)
	WML            func() (*WAPWMLContext, error)
	Top            func(legacy.Text, *WAPWMLContext) (legacy.Text, error)
	DayStar        func() *WAPSigninModel
	Duser          func(context.Context, int64) (*WAPSigninUserModel, error)
	StringConcat   func([]legacy.Text) (legacy.Text, error)
	ObjectConcat   func([]any) (legacy.Text, error)
}

// F IL3605..38D8 also executes for Page/New and Page/FengYun. DayStar's
// Duser is after showTop/Write; a late error must retain that written header.
func LoadWAPSigninCommonPage(ctx context.Context, prefix *WAPSigninPrefixState, p WAPSigninCommonPageSteps) (s *WAPSigninCommonPageState, err error) {
	s = &WAPSigninCommonPageState{Countdown: legacy.Text{}, DayStar: legacy.Text{}}
	defer func() {
		if failure := recover(); failure != nil {
			if stopped, ok := failure.(signinPrefixFailure); ok {
				err = stopped.err
			} else {
				panic(failure)
			}
		}
	}()
	signinPrefixNonNull(prefix != nil)
	signinPrefixRequire(p.Now != nil)
	first := signinPrefixValue(p.Now())
	second := signinPrefixValue(p.Now())
	second = signinPrefixValue(legacy.CLRDateTimeAddWholeDays(second, 1))
	signinPrefixValue(struct{}{}, first.Validate())
	const secondTicks, dayTicks int64 = 10000000, 864000000000
	start := legacy.CLRDateTimeValue{Ticks: first.Ticks / secondTicks * secondTicks}
	end := legacy.CLRDateTimeValue{Ticks: second.Ticks / dayTicks * dayTicks}
	span := signinPrefixValue(legacy.CLRDateTimeSubtract(end, start))
	hours, minutes, seconds := int32(span/36000000000%24), int32(span/600000000%60), int32(span/secondTicks%60)
	x := legacy.TextFromString
	signinPrefixRequire(p.ObjectConcat != nil)
	s.Countdown = signinPrefixValue(p.ObjectConcat([]any{x("\u8ddd\u79bb\u62a2\u591c\u732b\u8fd8\u6709"), hours, x("\u5c0f\u65f6"), minutes, x("\u5206"), seconds, x("\u79d2\uff01<br/>")}))
	if hours > 6 {
		s.Countdown = legacy.Text{}
	}
	if hours > 14 {
		s.Countdown = x("\u62a2\u7b7e\u7ed3\u675f\u5566\uff0c\u4eb2\u4eec\u65e9\u70b9\u4f11\u606f\u5427\uff01<br/>")
	}
	signinPrefixRequire(p.ServerVariable != nil && p.StringConcat != nil)
	host := signinPrefixValue(p.ServerVariable("HTTP_HOST"))
	s.HostURL = signinPrefixValue(p.StringConcat([]legacy.Text{x("http://"), host, x("/")}))
	signinPrefixRequire(p.Response != nil)
	write := signinPrefixValue(p.Response())
	host = signinPrefixValue(p.ServerVariable("HTTP_HOST"))
	title := signinPrefixValue(p.StringConcat([]legacy.Text{x("\u7b7e\u5230 - "), prefix.Settings.SiteName, x(" - "), host}))
	signinPrefixRequire(p.WML != nil && p.Top != nil)
	wml := signinPrefixValue(p.WML())
	head := signinPrefixValue(p.Top(title, wml))
	signinPrefixNonNull(write != nil)
	signinPrefixValue(struct{}{}, write(head))
	signinPrefixRequire(p.DayStar != nil)
	if p.DayStar() != nil {
		d := p.DayStar()
		signinPrefixNonNull(d != nil)
		signinPrefixRequire(p.Duser != nil)
		user := signinPrefixValue(p.Duser(ctx, d.UserID))
		signinPrefixNonNull(user != nil)
		s.DayStar = user.Nickname
		d = p.DayStar()
		signinPrefixNonNull(d != nil)
		s.DayStar = signinPrefixValue(p.ObjectConcat([]any{x("\u4eca\u65e5\u7b7e\u5230\u4e4b\u661f:<a href=\"/bbs/userinfo.aspx?siteid="), prefix.SiteID,
			x("&amp;touserid="), d.UserID, x("&amp;sid="), prefix.SID, x("\">"), s.DayStar, x("</a>")}))
	} else {
		s.DayStar = x("\u4eca\u65e5\u4e4b\u661f\u8fd8\u672a\u4ea7\u751f,\u5feb\u62a2\u7b7e\u5230\u5427!")
		s.Countdown = legacy.Text{}
	}
	return s, nil
}

// Exact F Regex: (\[img\])((/|/Signin/face/).[^\[]*)(\[\/img\]).
// The second alternative is subsumed by the first. Work in UTF-16 units:
// dot excludes LF only, while the following negated class permits LF.
type WAPSigninRegexInputNullError struct{}

func (*WAPSigninRegexInputNullError) Error() string {
	return "original Regex.Replace input argument was null"
}
func (*WAPSigninRegexInputNullError) CLRType() string   { return "System.ArgumentNullException" }
func (*WAPSigninRegexInputNullError) ParamName() string { return "input" }

func WAPSigninImgUBB(input legacy.Text) (legacy.Text, error) {
	if input == nil {
		return nil, &WAPSigninRegexInputNullError{}
	}
	open, close := legacy.TextFromString("[img]"), legacy.TextFromString("[/img]")
	out := legacy.Text{}
	last := 0
	for i := 0; i+len(open)+2 <= len(input); i++ {
		if !slices.Equal(input[i:i+len(open)], open) {
			continue
		}
		start := i + len(open)
		if input[start] != '/' || input[start+1] == '\n' {
			continue
		}
		end := start + 2
		for end < len(input) && input[end] != '[' {
			end++
		}
		if end+len(close) > len(input) || !slices.Equal(input[end:end+len(close)], close) {
			continue
		}
		out = append(out, input[last:i]...)
		out = append(out, legacy.TextFromString("<img src=\"")...)
		out = append(out, input[start:end]...)
		out = append(out, legacy.TextFromString("\" alt=\".\"/>")...)
		last = end + len(close)
		i = last - 1
	}
	out = append(out, input[last:]...)
	return out, nil
}
