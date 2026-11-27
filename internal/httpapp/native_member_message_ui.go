package httpapp

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var nativeMessageUI = regexp.MustCompile(`(\[ui\])(.[^\[]*)(\[/ui\])`)
var nativeMessageUIUsers = regexp.MustCompile(`(\[ui=([\s\S]*?)\])([\s\S]*?)(\[/ui\])`)
var nativeMessageLevelImage = regexp.MustCompile(`(\[img\])(.[^\[]*)(\[/img\])`)

func nativeMessageContentLevel(site *auth.SiteInfo, user *auth.UserInfo, id string) (string, error) {
	if site == nil || site.SiteID != user.SiteID {
		return "", &NativeMemberMessageContentCapabilityError{Stage: "initial site level configuration", Token: id}
	}
	if site.LvlNumer == "" {
		return "", nil
	}
	parts := strings.Split(site.LvlNumer, "_")
	index := 2
	if id == "24" {
		index = 1
	}
	// These are the original GetLevl/GetHandle catch paths, not capability-as-
	// empty success: split and actual Framework long.Parse failures are caught.
	if len(parts) <= index {
		return "", nil
	}
	thresholds, names := strings.Split(parts[0], "|"), strings.Split(parts[index], "|")
	value := user.Expr
	if nativeMessageContentSiteDefault(site.Version, 27) == "1" {
		value = user.Money
	}
	for position := len(thresholds) - 1; position >= 0; position-- {
		threshold, e := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(thresholds[position]))
		if e != nil {
			return "", nil
		}
		if value <= threshold {
			continue
		}
		if len(names) <= position {
			return "", nil
		}
		name := names[position]
		if strings.Index(name, "[/img]") > 0 {
			name = nativeMessageLevelImage.ReplaceAllString(name, `<img src="$2" alt="."/>`)
		}
		return name, nil
	}
	return "", nil
}

func nativeMessageContentOnlineTime(site *auth.SiteInfo, user *auth.UserInfo, in NativeMemberMessageContentInput) (string, error) {
	if site == nil || site.SiteID != user.SiteID {
		return "", &NativeMemberMessageContentCapabilityError{Stage: "initial site online-time configuration", Token: "29"}
	}
	if site.LvlTimeImg == "" {
		return "", nil
	}
	parts := strings.Split(site.LvlTimeImg, "_")
	if len(parts) < 2 {
		return "", nil
	}
	thresholds, names := strings.Split(parts[0], "|"), strings.Split(parts[1], "|")
	for position := len(thresholds) - 1; position >= 0; position-- {
		number, e := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(thresholds[position]))
		if e != nil || number < -2147483648 || number > 2147483647 {
			return "", nil
		}
		threshold := int32(uint32(int32(number)) * 86400)
		if user.LoginTimes <= int64(threshold) {
			continue
		}
		if len(names) <= position {
			return "", nil
		}
		if in.HTTPStart == nil {
			return "", &NativeMemberMessageContentCapabilityError{Stage: "actual common http_start for online-time image", Token: "29"}
		}
		return "<img src=\"" + in.HTTPStart.String() + "bbs/medal/" + names[position] + "\" alt=\".\"/>", nil
	}
	return "", nil
}

func nativeMessageContentMedals(user *auth.UserInfo, in NativeMemberMessageContentInput) (string, error) {
	if user.MoneyName == "" {
		return "", nil
	}
	if in.CommonSite == nil || in.CommonSite.SiteID != user.SiteID {
		return "", &NativeMemberMessageContentCapabilityError{Stage: "initial site medal limit", Token: "14"}
	}
	limit := nativeMessageContentSiteDefault(in.CommonSite.Version, 47)
	numeric, e := auth.NativeMemberMessageIsNumeric(legacy.TextFromString(limit))
	if e != nil {
		return "", e
	}
	if !numeric || limit == "0" {
		limit = "5"
	}
	var result strings.Builder
	count := 0
	for _, image := range strings.Split(user.MoneyName, "|") {
		if image == "" {
			continue
		}
		xunzhang, e := nativeMessageContentRawIndex(image, "XinZhang", in)
		if e != nil {
			return "", e
		}
		target := image
		if xunzhang >= 0 {
			if in.HTTPStart == nil {
				return "", &NativeMemberMessageContentCapabilityError{Stage: "actual common http_start for medal image", Token: "14"}
			}
			target = in.HTTPStart.String() + image
		} else {
			slash, e := nativeMessageContentRawStarts(image, "/", in)
			if e != nil {
				return "", e
			}
			if !slash {
				http, e := nativeMessageContentRawStarts(image, "http", in)
				if e != nil {
					return "", e
				}
				if !http {
					if in.HTTPStart == nil {
						return "", &NativeMemberMessageContentCapabilityError{Stage: "actual common http_start for medal image", Token: "14"}
					}
					target = in.HTTPStart.String() + "bbs/medal/" + image
				}
			}
		}
		result.WriteString("<img src=\"" + target + "\" alt=\".\"/>")
		count++
		maximum, e := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(limit))
		if e != nil {
			return "", e
		}
		if maximum < -2147483648 || maximum > 2147483647 {
			return "", legacy.ErrCLROverflow
		}
		// Source renders one more image than its limit before adding More.
		if int64(count) > maximum {
			return "", &NativeMemberMessageContentCapabilityError{Stage: "actual native viewXunZhangALL route/common http_start", Token: "14"}
		}
	}
	return result.String(), nil
}

func nativeMessageContentUIDate(value time.Time) (string, error) {
	date, e := legacy.CLRBusinessDateTime(value, 0)
	if e != nil {
		return "", e
	}
	if date.Ticks == 0 {
		return "", nil
	}
	// The source format is hh, not HH, and supplies no AM/PM suffix.
	hour := value.Hour() % 12
	if hour == 0 {
		hour = 12
	}
	digits := strconv.Itoa(hour)
	if hour < 10 {
		digits = "0" + digits
	}
	return value.Format("2006-01-02 ") + digits + value.Format(":04:05"), nil
}

func nativeMessageContentUIHead(user *auth.UserInfo, tag string, in NativeMemberMessageContentInput) (string, error) {
	if user.HeadImg == "" {
		return "", &NativeMemberMessageContentCapabilityError{Stage: "initial user headimg nullable provenance", Token: tag}
	}
	lower, e := legacy.CLRLowerZhCN(legacy.TextFromString(user.HeadImg))
	if e != nil {
		return "", e
	}
	target := user.HeadImg
	http, e := nativeMessageContentRawStarts(lower.String(), "http", in)
	if e != nil {
		return "", e
	}
	if !http {
		if in.HTTPStart == nil {
			return "", &NativeMemberMessageContentCapabilityError{Stage: "actual common http_start", Token: tag}
		}
		slash, e := nativeMessageContentRawIndex(user.HeadImg, "/", in)
		if e != nil {
			return "", e
		}
		prefix := "bbs/head/"
		if slash >= 0 {
			prefix = ""
		}
		target = in.HTTPStart.String() + prefix + user.HeadImg
	}
	if tag == "18" {
		return "<img src=\"" + target + "\" alt=\"\u5934\u50cf\"/>", nil
	}
	return target, nil
}

func nativeMessageContentUIValue(id string, in NativeMemberMessageContentInput) (string, error) {
	user := in.CommonUser
	if id == "0" {
		return in.UserID, nil
	}
	if id == "1" {
		if user == nil {
			return "\u6e38\u5ba2888", nil
		}
		return user.Nickname, nil
	}
	if user == nil {
		return "", nil
	}
	if user.SiteID != in.Scope.SiteID || user.UserID != in.Scope.UserID || !user.LatestProfileFieldsRead {
		return "", auth.ErrNativeMemberMessage
	}
	integer := func(value int64) (string, error) { return strconv.FormatInt(value, 10), nil }
	switch id {
	case "2":
		if user.Sex == 0 {
			return "\u5973", nil
		}
		return "\u7537", nil
	case "3":
		return integer(user.Age)
	case "4":
		return user.TiZhong, nil
	case "5":
		return user.XingZuo, nil
	case "6":
		return strings.Split(user.AiHao+"_", "_")[0], nil
	case "7":
		return strings.Split(user.AiHao+"_", "_")[1], nil
	case "8":
		return user.FenFuo, nil
	case "9":
		return user.ZhiYe, nil
	case "10":
		return user.City, nil
	case "11":
		return user.Mobile, nil
	case "12":
		return user.Email, nil
	case "13":
		return integer(user.Money)
	case "14":
		return nativeMessageContentMedals(user, in)
	case "15":
		return nativeMessageContentUIDate(user.RegTime)
	case "16":
		return user.LastLoginIP, nil
	case "17":
		return nativeMessageContentUIDate(user.LastLoginTime)
	case "18":
		return nativeMessageContentUIHead(user, id, in)
	case "19":
		return user.Remark, nil
	case "20":
		return integer(user.Expr)
	case "21":
		return nativeMessageContentDecimalF2(user.RMB), nil
	case "22":
		return integer(user.MyBankMoney)
	case "23", "24":
		return nativeMessageContentLevel(in.CommonSite, user, id)
	case "25":
		if user.IsOnline == "" {
			return "", &NativeMemberMessageContentCapabilityError{Stage: "initial user isonline nullable provenance", Token: id}
		}
		if user.IsOnline == "1" {
			return "\u5728\u7ebf", nil
		}
		return "\u79bb\u7ebf", nil
	case "26":
		return integer(user.BBSCount)
	case "27":
		return integer(user.BBSReCount)
	case "28":
		return integer(user.TJCount)
	case "29":
		return nativeMessageContentOnlineTime(in.CommonSite, user, in)
	case "30":
		return integer(user.ZoneCount)
	case "31":
		return nativeMessageContentUIHead(user, id, in)
	case "32":
		return "", &NativeMemberMessageContentCapabilityError{Stage: "actual GetBGimage", Token: id}
	default:
		return "", nil
	}
}

func nativeMessageContentUI(source string, in NativeMemberMessageContentInput) (string, error) {
	if strings.Index(source, "[/ui]") <= 0 {
		return source, nil
	}
	original := source
	for _, match := range nativeMessageUI.FindAllStringSubmatch(original, -1) {
		numeric, e := auth.NativeMemberMessageIsNumeric(legacy.TextFromString(match[2]))
		if e != nil {
			return "", e
		}
		replacement := "{ui\u683c\u5f0f\u9519\u8bef}"
		if numeric {
			replacement, e = nativeMessageContentUIValue(match[2], in)
			if e != nil {
				if nativeMessageSourceCaught(e) {
					return nativeMessageContentReplaceAll(source, nativeMessageUI, "{ui\u683c\u5f0f\u9519\u8bef}")
				}
				return "", e
			}
		}
		source, e = nativeMessageContentReplaceFirst(source, nativeMessageUI, replacement)
		if e != nil {
			return "", e
		}
	}
	if nativeMessageUIUsers.MatchString(source) {
		return "", &NativeMemberMessageContentCapabilityError{Stage: "actual unscoped GetUserInfoFromID_UBB query", Token: "[ui=]"}
	}
	return source, nil
}
