package auth

import (
	"context"
	"errors"
	"slices"

	"kelin-go/internal/legacy"
)

var ErrWAPSigninAdminPending = errors.New("original signin Admin dependency is pending")

type WAPSigninAdminState struct {
	ErrorText             legacy.Text
	Authorized, Submitted bool
}

type WAPSigninAdminSteps struct {
	ManagerLevel      func() (legacy.Text, error)
	FormGet           func(string) (legacy.Text, error)
	UserID            func() legacy.Text
	MainOwner         func() any
	Duser             func(context.Context, int64) (*WAPSigninUserModel, error)
	ParseInt64        func(legacy.Text) (int64, error)
	MD5, Lower, ToHtm func(legacy.Text) (legacy.Text, error)
	StringConcat      func([]legacy.Text) (legacy.Text, error)
	UpdateSQL         func(context.Context, any, legacy.Text) (int64, error)
}

// F38E6..473B. Form values are read before validation, and each UPDATE precedes
// raw display assignments/Parse. No transaction, Config reload or POST gate.
func LoadWAPSigninAdmin(ctx context.Context, prefix *WAPSigninPrefixState, p WAPSigninAdminSteps) (s *WAPSigninAdminState, err error) {
	s = &WAPSigninAdminState{ErrorText: legacy.Text{}}
	defer func() {
		if failure := recover(); failure != nil {
			if stopped, ok := failure.(signinPrefixFailure); ok {
				err = stopped.err
			} else {
				panic(failure)
			}
		}
	}()
	require := func(ok bool) {
		if !ok {
			panic(signinPrefixFailure{ErrWAPSigninAdminPending})
		}
	}
	signinPrefixNonNull(prefix != nil)
	x := legacy.TextFromString
	equal := func(text legacy.Text, value string) bool { return text != nil && slices.Equal(text, x(value)) }
	if !equal(prefix.Action, "Admin") {
		return s, nil
	}
	require(p.ManagerLevel != nil)
	if !equal(signinPrefixValue(p.ManagerLevel()), "00") && !equal(signinPrefixValue(p.ManagerLevel()), "01") {
		return s, nil
	}
	s.Authorized = true
	var fields, fragments []string
	switch {
	case equal(prefix.Mod, "InfoSet"):
		fields = []string{"Sitename", "face", "Greetings", "DLLKEY"}
		fragments = []string{"update [wap_qiandao_config] set Sitename='", "',face='", "',Greetings='", "',DLLKEY = '", "' where siteid="}
	case equal(prefix.Mod, "CoinSet"):
		fields = []string{"coin", "experience", "CoinIncrease", "ExperienceIncrease", "ALLCoinIncrease", "FirstSigninCoin", "FirstSigninExperience", "ALLFirstSigninCoin", "ALLFirstSigninExperience"}
		fragments = []string{"update [wap_qiandao_config] set coin=", ",experience=", ",CoinIncrease='", "',ExperienceIncrease = '", "',ALLCoinIncrease=", ",FirstSigninCoin=", ",FirstSigninExperience=", ",ALLFirstSigninCoin=", ",ALLFirstSigninExperience=", " where siteid="}
	case equal(prefix.Mod, "OtherSet"):
		fields = []string{"SigninCap", "SigninFloor", "NewSigninTop", "StarSigninTop"}
		fragments = []string{"update [wap_qiandao_config] set SigninCap=", ",SigninFloor=", ",NewSigninTop=", ",StarSigninTop = ", " where siteid="}
	default:
		return s, nil
	}
	require(p.FormGet != nil)
	if !slices.Equal(signinPrefixValue(p.FormGet("Mod")), prefix.Mod) {
		return s, nil
	}
	values := make([]legacy.Text, len(fields))
	for i, field := range fields {
		values[i] = signinPrefixValue(p.FormGet(field))
	}
	password := signinPrefixValue(p.FormGet("password"))
	for _, value := range append(append([]legacy.Text{}, values...), password) {
		// String.op_Inequality(null, "") is true. Do not replace with IsNullOrEmpty.
		if equal(value, "") {
			s.ErrorText = x("\u9519\u8bef\uff1a\u6240\u6709\u9009\u9879\u5fc5\u987b\u586b\u5199")
			return s, nil
		}
	}
	parse := func(value legacy.Text) int64 {
		require(p.ParseInt64 != nil)
		return signinPrefixValue(p.ParseInt64(value))
	}
	storedPassword := func() legacy.Text {
		require(p.UserID != nil && p.Duser != nil)
		model := signinPrefixValue(p.Duser(ctx, parse(p.UserID())))
		signinPrefixNonNull(model != nil)
		return model.Password
	}
	first := storedPassword()
	signinPrefixNonNull(first != nil)
	if len(first) == 16 {
		require(p.MD5 != nil)
		password = signinPrefixValue(p.MD5(password))
	}
	require(p.Lower != nil)
	lowered := signinPrefixValue(p.Lower(password))
	second := storedPassword()
	second = signinPrefixValue(p.Lower(second))
	if !slices.Equal(lowered, second) {
		s.ErrorText = x("\u9519\u8bef\uff1a\u5bc6\u7801\u9519\u8bef")
		return s, nil
	}
	require(p.MainOwner != nil)
	owner := p.MainOwner()
	parts := make([]legacy.Text, 0, len(values)*2+2)
	for i, value := range values {
		parts = append(parts, x(fragments[i]))
		require(p.ToHtm != nil)
		parts = append(parts, signinPrefixValue(p.ToHtm(value)))
	}
	parts = append(parts, x(fragments[len(values)]), prefix.SiteID)
	require(p.StringConcat != nil)
	command := signinPrefixValue(p.StringConcat(parts))
	signinPrefixNonNull(!wapNullModelReference(owner))
	require(p.UpdateSQL != nil)
	signinPrefixValue(p.UpdateSQL(ctx, owner, command))
	switch {
	case equal(prefix.Mod, "InfoSet"):
		prefix.Settings.SiteName, prefix.Settings.Face = values[0], values[1]
		prefix.Settings.Greetings, prefix.Settings.DLLKEY = values[2], values[3]
		prefix.DLLKEY = values[3]
	case equal(prefix.Mod, "CoinSet"):
		prefix.Settings.Coin = parse(values[0])
		prefix.Settings.Experience = parse(values[1])
		prefix.Settings.CoinIncrease, prefix.Settings.ExperienceIncrease = values[2], values[3]
		prefix.Settings.ALLCoinIncrease = parse(values[4])
		prefix.Settings.FirstSigninCoin = parse(values[5])
		prefix.Settings.FirstSigninExperience = parse(values[6])
		prefix.Settings.ALLFirstSigninCoin = parse(values[7])
		prefix.Settings.ALLFirstSigninExperience = parse(values[8])
	case equal(prefix.Mod, "OtherSet"):
		prefix.Settings.SigninCap = parse(values[0])
		prefix.Settings.SigninFloor = parse(values[1])
		prefix.Settings.NewSigninTop = parse(values[2])
		prefix.Settings.StarSigninTop = parse(values[3])
	}
	s.Submitted = true
	s.ErrorText = x("\u66f4\u65b0\u6210\u529f\uff01")
	return s, nil
}
