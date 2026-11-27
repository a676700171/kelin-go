package auth

import (
	"regexp"

	"kelin-go/internal/legacy"
)

var nativeProfileRankImage = regexp.MustCompile(`(\[img\])(.[^\[]*)(\[/img\])`)

// Latest GetLevl/GetHandle keep the old rank selection, then apply their
// case-sensitive image regex only when current-culture IndexOf is > 0.
func NativeMemberProfileRank(level legacy.Text, expr, money int64, typ legacy.Text, title bool, index WAPCultureIndexOf) (legacy.Text, error) {
	var value legacy.Text
	var err error
	if title {
		value, err = GetWAPProfileHandle(level, expr, money, typ)
	} else {
		value, err = GetWAPProfileLevel(level, expr, money, typ)
	}
	if err != nil || len(value) == 0 {
		return value, err
	}
	if index == nil {
		return nil, ErrNativeMemberProfileDisplay
	}
	found, err := index(value, legacy.TextFromString("[/img]"))
	if err != nil {
		return nil, err
	}
	if found <= 0 {
		return value, nil
	}
	return legacy.TextFromString(nativeProfileRankImage.ReplaceAllString(value.String(), `<img src="$2" alt="."/>`)), nil
}

// Latest GetMedal supports absolute/root image paths. The limited overload
// deliberately emits limit+1 images before adding its source more link.
func NativeMemberProfileMedals(moneyName, httpStart, site, target, limit legacy.Text, limited bool, matching WAPCultureSteps) (legacy.Text, error) {
	t := legacy.TextFromString
	out := legacy.Text{}
	count := int64(0)
	if limited && (!NativeMemberProfileSourceNumeric(limit) || len(limit) == 1 && limit[0] == '0') {
		limit = t("5")
	}
	for _, entry := range splitUnits(moneyName, '|') {
		if len(entry) == 0 {
			continue
		}
		if matching.IndexOf == nil || matching.StartsWith == nil {
			return nil, ErrNativeMemberProfileDisplay
		}
		found, err := matching.IndexOf(entry, t("XinZhang"))
		if err != nil {
			return nil, err
		}
		path := entry
		if found >= 0 {
			path = wapProfileOnlineConcat(httpStart, entry)
		} else {
			root, err := matching.StartsWith(entry, t("/"))
			if err != nil {
				return nil, err
			}
			remote := false
			if !root {
				remote, err = matching.StartsWith(entry, t("http"))
				if err != nil {
					return nil, err
				}
			}
			if !root && !remote {
				path = wapProfileOnlineConcat(httpStart, t("bbs/medal/"), entry)
			}
		}
		out = wapProfileOnlineConcat(out, t(`<img src="`), path, t(`" alt="."/>`))
		count++
		if limited {
			n, err := legacy.ParseCLRInt64ZhCN(limit)
			if err != nil {
				return nil, err
			}
			if n < -2147483648 || n > 2147483647 {
				return nil, legacy.ErrCLROverflow
			}
			if count > n {
				out = wapProfileOnlineConcat(out, t(`<a href="`), httpStart, t("bbs/viewXunZhangALL.aspx?siteid="), site, t("&amp;touserid="), target, t(`">`), t("\u66f4\u591a..."), t("</a>"))
				break
			}
		}
	}
	return out, nil
}
