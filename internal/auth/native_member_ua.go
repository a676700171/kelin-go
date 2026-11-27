package auth

import (
	"regexp"
	"slices"
	"strings"
	"time"

	"kelin-go/internal/legacy"
)

type NativeMemberUA struct {
	ID, WidthPX, HeightPX, IsCheck, UserID, SiteID, Rand, ShowIndex  int64
	NameCN, NameEN, Mode, Series, OSystem, Version, IsModify, Remark legacy.Text
	AddTime                                                          time.Time
}
type NativeMemberUAAddInput struct{ Series, OSystem, Version, NameCN, NameEN, Mode, ShowIndex, Remark, Screen legacy.Text }

// Source reads showindex/remark but always assigns 0/empty; screen parsing
// precedes the required-name check. Only Mode is stored trimmed.
func PlanNativeMemberUAAdd(input NativeMemberUAAddInput, site, user int64, manager legacy.Text, now time.Time) (out NativeMemberUA, invalid bool, err error) {
	if site <= 0 || user < 0 || now.IsZero() {
		return out, false, ErrNativeMemberProfileDisplay
	}
	for _, value := range []legacy.Text{input.Series, input.OSystem, input.Version, input.NameCN, input.NameEN, input.Mode, input.ShowIndex, input.Remark, input.Screen} {
		if value == nil {
			return out, false, legacy.ErrCLRNullString
		}
	}
	out.Series, out.OSystem, out.Version = slices.Clone(input.Series), slices.Clone(input.OSystem), slices.Clone(input.Version)
	out.Mode, out.NameCN, out.NameEN = slices.Clone(input.Mode.Trim()), slices.Clone(input.NameCN), slices.Clone(input.NameEN)
	screen := strings.Split(input.Screen.String()+"X", "X")
	out.WidthPX, err = legacy.ParseCLRInt64ZhCN(legacy.TextFromString(screen[0]))
	if err != nil {
		return out, false, err
	}
	out.HeightPX, err = legacy.ParseCLRInt64ZhCN(legacy.TextFromString(screen[1]))
	if err != nil {
		return out, false, err
	}
	out.ShowIndex, out.Remark = 0, legacy.Text{}
	if len(input.NameCN.Trim()) == 0 || len(input.Mode.Trim()) == 0 {
		return out, true, nil
	}
	out.IsModify = legacy.Text{}
	out.IsCheck = 1
	if len(manager) == 2 && manager[0] == '0' && manager[1] == '0' {
		out.IsCheck = 0
	}
	out.UserID, out.SiteID, out.Rand, out.AddTime = user, site, 0, now.In(legacy.Shanghai())
	return out, false, nil
}

var nativeMemberUAAutoPatterns = []struct{ trigger, pattern, remove string }{
	{"nokia", `(?i)Nokia([^/]+)`, "NOKIA"},
	{"mot", `(?i)MOT[-]?([^/]+)`, "MOT"},
	{"lg", `(?i)LG[-]?([^/]+)`, "LG"},
	// C# "\\*" becomes regex "\*" (literal star), not a backslash ban.
	{"samsung", `(?i)SGH[-]?([^/*]+)`, "SGH"},
	{"panasonic", `(?i)Panasonic[-]?([^/*]+)`, "PANASONIC"},
	{"sonyericsson", `(?i)SonyEricsson[-]?([^/*]+)`, "SONYERICSSON"},
}

func NativeMemberUAAuto(ua legacy.Text) (legacy.Text, error) {
	if ua == nil {
		return legacy.Text{}, nil
	}
	lower, err := legacy.CLRLowerZhCN(ua)
	if err != nil {
		return nil, err
	}
	for _, p := range nativeMemberUAAutoPatterns {
		if !strings.Contains(lower.String(), p.trigger) {
			continue
		}
		value := regexp.MustCompile(p.pattern).FindString(ua.String())
		return legacy.CLRUpperZhCN(legacy.TextFromString(value)).Replace(p.remove, ""), nil
	}
	return legacy.Text{}, nil
}
