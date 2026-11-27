package httpapp

import (
	"context"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func nativeMessageContentClassText(source, token, value string) (string, error) {
	if !strings.Contains(source, token) {
		return source, nil
	}
	// ClassInfo's string projection cannot distinguish nullable DAL cells from
	// empty strings. The original optional replacements skip NULL, not empty.
	if value == "" {
		return "", &NativeMemberMessageContentCapabilityError{Stage: "initial class nullable cell provenance", Token: token}
	}
	return strings.ReplaceAll(source, token, value), nil
}

func nativeMessageContentSiteDefault(value string, index int) string {
	parts := strings.Split(value+strings.Repeat("|", 38), "|")
	if index < 0 || index >= len(parts) {
		return "0"
	}
	return parts[index]
}

func nativeMessageContentVIPImage(value string, in NativeMemberMessageContentInput) (bool, error) {
	for _, extension := range []string{".gif", ".jpg", ".png"} {
		index, e := nativeMessageContentCultureIndex(value, extension, in)
		if e != nil {
			return false, e
		}
		if index > 0 {
			return true, nil
		}
	}
	return false, nil
}

func nativeMessageContentVIPDays(end time.Time, now func() (time.Time, error)) (string, error) {
	date, e := legacy.CLRBusinessDateTime(end, 0)
	if e != nil {
		return "", e
	}
	current, e := now()
	if e != nil {
		return "", e
	}
	clock, e := legacy.CLRBusinessDateTime(current.In(legacy.Shanghai()), 0)
	if e != nil {
		return "", e
	}
	// TimeSpan.TotalDays uses a double multiply, followed by Framework F0.
	return nativeMessageF0(float64(date.Ticks-clock.Ticks) * 1.1574074074074074e-12), nil
}

func nativeMessageContentVIPExpired(end time.Time, now func() (time.Time, error)) (string, error) {
	date, e := legacy.CLRBusinessDateTime(end, 0)
	if e != nil {
		return "", e
	}
	if date.Ticks == 0 {
		return "", nil
	}
	days, e := nativeMessageContentVIPDays(end, now)
	if e != nil {
		return "", e
	}
	number, e := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(days))
	if e != nil {
		return "", e
	}
	if number < 1 {
		return "<img src=\"/NetImages/vipx.gif\" alt=\"\u5df2\u8fc7\u671f" + days + "\u5929\"/>", nil
	}
	return "", nil
}

func nativeMessageContentColorNickname(user *auth.UserInfo, in NativeMemberMessageContentInput) (string, error) {
	parts := strings.Split(user.IDName+"#", "#")
	badge, color := parts[0], strings.Split(parts[1], "_")[0]
	image, e := nativeMessageContentVIPImage(badge, in)
	if e != nil {
		return "", e
	}
	var result strings.Builder
	if image {
		expired, e := nativeMessageContentVIPExpired(user.EndTime, in.Now)
		if e != nil {
			return "", e
		}
		if expired != "" {
			result.WriteString(expired)
		} else {
			result.WriteString("<img src=\"" + badge + "\" alt=\"" + nativeMessageLang("\u56fe|\u5716|PIC", in.Lang) + "\"/>")
		}
		result.WriteByte(' ')
	}
	if in.Ver != "1" && color != "" {
		result.WriteString("<font color=\"#" + color + "\">")
		result.WriteString(user.Nickname)
		result.WriteString("</font>")
	} else {
		result.WriteString(user.Nickname)
	}
	return result.String(), nil
}

func nativeMessageContentMyVIP(user *auth.UserInfo, in NativeMemberMessageContentInput) (string, error) {
	if user.IDName == "" {
		return "", &NativeMemberMessageContentCapabilityError{Stage: "initial user idname nullable provenance", Token: "[myvip]"}
	}
	badge := user.IDName
	if badge == "" || badge == "#" {
		badge = nativeMessageLang("\u666e\u901a\u4f1a\u5458|\u666e\u901a\u6703\u54e1|Ordinary Members", in.Lang)
	}
	badge = strings.Split(badge+"#", "#")[0]
	image, e := nativeMessageContentVIPImage(badge, in)
	if e != nil {
		return "", e
	}
	if image {
		badge = "<img src=\"" + badge + "\" alt=\"" + nativeMessageLang("\u56fe|\u5716|PIC", in.Lang) + "\"/>"
	}
	expired, e := nativeMessageContentVIPExpired(user.EndTime, in.Now)
	if e != nil {
		return "", e
	}
	if expired != "" {
		return expired, nil
	}
	return badge, nil
}

// Framework Decimal F2 rounds magnitude away from zero; it does not convert
// the 96-bit value to float or discard a declared source decimal scale first.
func nativeMessageContentDecimalF2(value legacy.Decimal) string {
	raw := value.String()
	negative := strings.HasPrefix(raw, "-")
	raw = strings.TrimPrefix(raw, "-")
	parts := strings.Split(raw, ".")
	whole, fraction := parts[0], ""
	if len(parts) > 1 {
		fraction = parts[1]
	}
	fraction += "00"
	coefficient, _ := new(big.Int).SetString(whole+fraction[:2], 10)
	if len(parts) > 1 && len(parts[1]) > 2 && parts[1][2] >= '5' {
		coefficient.Add(coefficient, big.NewInt(1))
	}
	digits := coefficient.String()
	if len(digits) < 3 {
		digits = strings.Repeat("0", 3-len(digits)) + digits
	}
	formatted := digits[:len(digits)-2] + "." + digits[len(digits)-2:]
	if negative && coefficient.Sign() != 0 {
		return "-" + formatted
	}
	return formatted
}

func nativeMessageContentHello(now func() (time.Time, error)) (string, error) {
	for _, period := range []struct {
		first, last int
		greeting    string
	}{{4, 8, "\u65e9\u4e0a\u597d\uff01"}, {8, 12, "\u4e0a\u5348\u597d\uff01"}, {12, 14, "\u4e2d\u5348\u597d\uff01"}, {14, 18, "\u4e0b\u5348\u597d\uff01"}, {18, 23, "\u665a\u4e0a\u597d\uff01"}} {
		first, e := now()
		if e != nil {
			return "", e
		}
		if first.In(legacy.Shanghai()).Hour() < period.first {
			continue
		}
		last, e := now()
		if e != nil {
			return "", e
		}
		if last.In(legacy.Shanghai()).Hour() < period.last {
			return period.greeting, nil
		}
	}
	return "\u5348\u591c\u597d\uff01", nil
}

func nativeMessageContentUARecord(row *auth.NativeMemberMessageUARecord, all bool, in NativeMemberMessageContentInput) (string, error) {
	if row == nil {
		return "\u672a\u9009", nil
	}
	if row.NameCN == nil || row.NameEN == nil || row.Mode == nil || row.Remark == nil {
		return "", auth.ErrNativeMemberMessage
	}
	result := row.Mode.String() + " " + strings.ReplaceAll(row.Remark.String(), "[sid]", in.SID)
	if all {
		lang, e := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(in.Lang))
		if e != nil {
			return "", e
		}
		name := row.NameCN.String()
		if lang > 1 {
			name = row.NameEN.String()
		}
		result = name + " " + result
	}
	return result, nil
}

func nativeMessageContentUA(ctx context.Context, source string, in NativeMemberMessageContentInput) (string, error) {
	for _, token := range []string{"[ua]", "[ua1]"} {
		if !strings.Contains(source, token) {
			continue
		}
		numeric, e := auth.NativeMemberMessageIsNumeric(in.MyUA)
		if e != nil {
			return "", e
		}
		ua := in.MyUA.String()
		if !numeric {
			ua = "0"
		}
		result := "\u672a\u9009"
		if ua != "0" {
			if nativeMemberLoginMissing(in.UAs) {
				return "", &NativeMemberMessageContentCapabilityError{Stage: "actual GetUAUBB wap2_mobile_ua four-column lookup", Token: token}
			}
			row, e := in.UAs.ReadMessageUA(ctx, in.Scope, in.MyUA)
			if e != nil {
				return "", e
			}
			result, e = nativeMessageContentUARecord(row, token == "[ua1]", in)
			if e != nil {
				return "", e
			}
		}
		source = strings.ReplaceAll(source, token, result)
	}
	return source, nil
}

// getExtendFun consumes only the original common-phase models. It never reads
// a sender as viewer, queries a replacement row or invents a missing model.
func nativeMessageContentIdentity(ctx context.Context, source string, in NativeMemberMessageContentInput) (string, error) {
	user := in.CommonUser
	if user != nil && (user.SiteID != in.Scope.SiteID || user.UserID != in.Scope.UserID || !user.LatestProfileFieldsRead) {
		return "", auth.ErrNativeMemberMessage
	}
	if strings.Contains(source, "[MaxPerPage_Content]") {
		value := "60001"
		if user != nil {
			value = strconv.FormatInt(user.MaxPerPageContent, 10)
		}
		source = strings.ReplaceAll(source, "[MaxPerPage_Content]", value)
	}
	if strings.Contains(source, "[nickname]") {
		value := in.CommonNickname.String()
		if user != nil {
			var e error
			value, e = nativeMessageContentColorNickname(user, in)
			if e != nil {
				return "", e
			}
		}
		source = strings.ReplaceAll(source, "[nickname]", value)
	}
	if strings.Contains(source, "[fid]") {
		random, e := legacy.NewDefaultFrameworkRandom(legacy.EnvironmentTickCount)
		if e != nil {
			return "", e
		}
		value, e := random.NextRange(1000, 10000)
		if e != nil {
			return "", e
		}
		source = strings.ReplaceAll(source, "[fid]", strconv.Itoa(value))
	}
	source = strings.NewReplacer("[siteid]", in.SiteID, "[classid]", in.ClassID, "[parentid]", in.ParentID).Replace(source)
	if column := in.CommonClass; column != nil {
		if column.UserID != in.Scope.SiteID {
			return "", auth.ErrNativeMemberMessage
		}
		source = strings.ReplaceAll(source, "[classname]", column.Name)
		for _, item := range []struct{ token, value string }{{"[classtop]", column.Introduce}, {"[classdown]", column.DownTip}, {"[classinsert]", column.RowRemark}, {"[classimageurl]", column.SiteImg}} {
			var e error
			source, e = nativeMessageContentClassText(source, item.token, item.value)
			if e != nil {
				return "", e
			}
		}
		for _, item := range []struct{ token, format string }{{"[classtime]", "2006-01-02 15:04:05"}, {"[classtime1]", "01-02"}, {"[classtime2]", "2006-01-02"}, {"[classtime3]", "01-02 15:04"}} {
			if strings.Contains(source, item.token) {
				if _, e := legacy.CLRBusinessDateTime(column.Created, 0); e != nil {
					return "", e
				}
				source = strings.ReplaceAll(source, item.token, column.Created.Format(item.format))
			}
		}
		source = strings.ReplaceAll(source, "[classclick]", strconv.FormatInt(column.Hits, 10))
		var e error
		source, e = nativeMessageContentClassText(source, "[classadmin]", column.Admin)
		if e != nil {
			return "", e
		}
	}
	if site := in.CommonSite; site != nil {
		if site.SiteID != in.Scope.SiteID {
			return "", auth.ErrNativeMemberMessage
		}
		source = strings.ReplaceAll(source, "[sitename]", site.SiteName)
		if strings.Contains(source, "[sitename2]") {
			name := site.SiteName
			for _, separator := range []string{"_", "|", " ", ","} {
				name = strings.Split(name, separator)[0]
			}
			source = strings.ReplaceAll(source, "[sitename2]", name)
		}
		source = strings.ReplaceAll(source, "[siteimg]", site.SiteImg)
		for _, item := range []struct {
			token string
			index int
		}{{"[alltop]", 10}, {"[alldown]", 11}} {
			if !strings.Contains(source, item.token) {
				continue
			}
			if site.Version == "" {
				return "", &NativeMemberMessageContentCapabilityError{Stage: "initial site Version nullable provenance", Token: item.token}
			}
			parts := strings.Split(site.Version, "|")
			if len(parts) <= item.index {
				return "", &NativeMemberMessageContentCapabilityError{Stage: "CLR source Version index failure", Token: item.token}
			}
			source = strings.ReplaceAll(source, item.token, parts[item.index])
		}
		if strings.Index(source, "[title]") > 0 {
			title := in.CommonTitle.String()
			if (strings.Index(in.Path, "view.") > 0 || strings.Index(in.Path, "list.") > 0 || strings.Index(in.Path, "apindex.") > 0 && in.ClassID != "0") && in.Ver == "2" {
				if site.Version == "" {
					return "", &NativeMemberMessageContentCapabilityError{Stage: "initial site Version nullable provenance", Token: "[title]"}
				}
				title += nativeMessageContentSiteDefault(site.Version, 58)
			}
			source = strings.ReplaceAll(source, "[title]", title)
		}
	}
	if in.CommonSite == nil {
		for _, token := range []string{"[keywords]", "[descriptions]", "[description]", "[imageurl]"} {
			if strings.Index(source, token) > 0 {
				source = strings.ReplaceAll(source, token, "")
			}
		}
		if strings.Index(source, "[/times]") > 0 {
			source = regexp.MustCompile(`(\[times\])([\s\S]*?)(\[/times\])`).ReplaceAllString(source, "")
		}
	}
	// MessageList_view never assigns wml.id or wml.title; the original default
	// id is zero and Replace(null title) removes the token (subject to >0 test).
	source = strings.ReplaceAll(source, "[id]", "")
	if in.CommonSite == nil && strings.Index(source, "[title]") > 0 {
		source = strings.ReplaceAll(source, "[title]", in.CommonTitle.String())
	}
	if strings.Contains(source, "[domain]") {
		if in.HTTPStart == nil {
			return "", &NativeMemberMessageContentCapabilityError{Stage: "actual common http_start", Token: "[domain]"}
		}
		domain := strings.ReplaceAll(in.HTTPStart.String(), "http:", "")
		domain = strings.ReplaceAll(domain, "https:", "")
		domain = strings.ReplaceAll(domain, "/", "")
		source = strings.ReplaceAll(source, "[domain]", domain)
	}
	source = strings.ReplaceAll(source, "[userid]", in.UserID)
	source = strings.ReplaceAll(source, "[sid]", in.SID)
	if strings.Contains(source, "[money]") {
		money := int64(0)
		if user != nil {
			money = user.Money
		}
		source = strings.ReplaceAll(source, "[money]", strconv.FormatInt(money, 10))
	}
	if strings.Contains(source, "[rmb]") {
		value := "0"
		if user != nil {
			value = nativeMessageContentDecimalF2(user.RMB)
		}
		source = strings.ReplaceAll(source, "[rmb]", value)
	}
	if strings.Contains(source, "[myvip]") {
		value := "\u3000"
		if user != nil {
			var e error
			value, e = nativeMessageContentMyVIP(user, in)
			if e != nil {
				return "", e
			}
		}
		source = strings.ReplaceAll(source, "[myvip]", value)
	}
	for _, item := range []struct{ token, value string }{{"[ver]", in.Ver}, {"[sid1]", in.SID1}, {"[sid2]", in.SID2}, {"[cs]", in.CSS}, {"[lang]", in.Lang}, {"[myua]", in.MyUA.String()}, {"[width]", in.Width.String()}, {"[ip]", in.IP}} {
		source = strings.ReplaceAll(source, item.token, item.value)
	}
	var e error
	source, e = nativeMessageContentUA(ctx, source, in)
	if e != nil {
		return "", e
	}
	if strings.Contains(source, "[hello]") {
		hello, e := nativeMessageContentHello(in.Now)
		if e != nil {
			return "", e
		}
		source = strings.ReplaceAll(source, "[hello]", hello)
	}
	return source, nil
}
