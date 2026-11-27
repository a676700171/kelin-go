package auth

import (
	"errors"
	"strconv"

	"kelin-go/internal/legacy"
)

// IndexOf is an unresolved CLR current-culture search boundary, NOT an ordinal
// or Go strings.Index fallback. Its result is a UTF-16 position or -1.
type WAPCultureIndexOf func(source, value legacy.Text) (int, error)

type WAPMobileAccess struct {
	Config   func(key string) (legacy.Text, error)
	IndexOf  WAPCultureIndexOf
	IPNumber func(legacy.Text) (int64, error)
}

func (p WAPMobileAccess) AllowIP(ip legacy.Text) (bool, error) {
	if p.Config == nil || p.IPNumber == nil {
		return false, errors.New("WAP IP filter dependencies are missing")
	}
	if ip == nil {
		return true, nil
	}
	config, err := p.Config("KL_Allow_IP")
	if err != nil {
		return false, err
	}
	number, err := p.IPNumber(ip)
	if err != nil {
		return false, err
	}
	// Only range parsing is inside the original catch. A malformed request IP
	// escapes, while a malformed range stops iteration and returns false.
	if config == nil {
		return false, nil
	}
	for _, item := range splitUnits(config, '|') {
		rangeParts := splitUnits(item, '-')
		lower, err := p.IPNumber(rangeParts[0])
		if err != nil {
			return false, nil
		}
		if number < lower {
			continue
		}
		if len(rangeParts) < 2 {
			return false, nil
		}
		upper, err := p.IPNumber(rangeParts[1])
		if err != nil {
			return false, nil
		}
		if number <= upper {
			return true, nil
		}
	}
	return false, nil
}

func (p WAPMobileAccess) AllowUA(ua legacy.Text) (bool, error) {
	if p.Config == nil || p.IndexOf == nil {
		return false, errors.New("WAP UA filter dependencies are missing")
	}
	if ua == nil {
		return true, nil
	}
	config, err := p.Config("KL_Allow_UA")
	if err != nil {
		return false, err
	}
	config = concatWAPGateText(config, legacy.TextFromString("|UC|CE|Symbian|NetFront|SmartPhone|SP|kia|WAP|MIDP"))
	if len(ua) == 0 {
		return true, nil
	}
	ua, err = legacy.CLRLowerZhCN(ua)
	if err != nil {
		return true, nil
	}
	config, err = legacy.CLRLowerZhCN(config)
	if err != nil {
		return true, nil
	}
	for _, item := range splitUnits(config, '|') {
		if len(item) == 0 {
			continue
		}
		index, err := p.IndexOf(ua, item)
		if err != nil {
			return false, nil
		}
		if index >= 0 {
			return true, nil
		}
	}
	return false, nil
}

// A field view of the site object, not a shortened DAL projection.
type WAPSiteCheckData struct {
	SiteID, Valid, LockUser                        int64
	ManagerLevel, Version, UAFilter, Mobile, Email legacy.Text
}

type WAPSiteCheck struct {
	AdminInfo        func(kind legacy.Text) (legacy.Text, error)
	SiteDefault      func(value legacy.Text, index int32) (legacy.Text, error)
	AllowUA, AllowIP func(legacy.Text) (bool, error)
	IndexOf          WAPCultureIndexOf
}

var ErrWAPSiteCheckIndex = errors.New("legacy site check IP_UA array index out of range")

// Check restores WapTool.checkSiteInfo. Empty text means only this method had
// no site error; it does not authenticate the claimed userid or bypass later
// PageWap checks. The original claimed-owner filtering exemption is retained.
func (p WAPSiteCheck) Check(site *WAPSiteCheckData, ipUA, userID legacy.Text) (legacy.Text, error) {
	if p.AdminInfo == nil || p.SiteDefault == nil || p.AllowUA == nil || p.AllowIP == nil || p.IndexOf == nil {
		return nil, errors.New("WAP site check dependencies are missing")
	}
	adminMessage := func(message, key string) (legacy.Text, error) {
		info, err := p.AdminInfo(legacy.TextFromString(key))
		if err != nil {
			return nil, err
		}
		return concatWAPGateText(legacy.TextFromString(message+"<br/>----------<br/>"), info), nil
	}
	if site == nil {
		return adminMessage("\u6b64\u57df\u540d\u5bf9\u5e94\u7684\u7f51\u7ad9\u8fd8\u6ca1\u6709\u5f00\u901a\uff0c\u8bf7\u8054\u7cfb\u7f51\u7ad9\u7cfb\u7edf\u7ba1\u7406\u5458\uff01", "infodomainname")
	}
	if textEqual(site.ManagerLevel, "02") {
		return adminMessage("\u6b64\u57df\u540d\u5bf9\u5e94\u7684\u7f51\u7ad9\u8fd8\u6ca1\u6709\u5f00\u901a\u6216\u6743\u9650\u964d\u7ea7\uff0c\u8bf7\u8054\u7cfb\u7f51\u7ad9\u7cfb\u7edf\u7ba1\u7406\u5458\uff01", "infodomainname")
	}
	if site.Valid < 0 {
		return adminMessage("\u6b64\u57df\u540d\u5bf9\u5e94\u7684\u7f51\u7ad9\u5df2\u8fc7\u671f\uff0c\u8bf7\u767b\u5f55\u7535\u8111WEB\u7f51\u7ad9\u540e\u53f0\u5145\u503c\u6216\u8054\u7cfb\u7ba1\u7406\u5458\uff01", "infoclose")
	}
	if site.LockUser == 1 {
		return adminMessage("\u6b64\u57df\u540d\u5bf9\u5e94\u7684\u7f51\u7ad9\u88ab\u9501\u5b9a\uff0c\u8bf7\u8054\u7cfb\u7ba1\u7406\u5458\uff01", "infolock")
	}
	if textEqual(userID, strconv.FormatInt(site.SiteID, 10)) {
		return legacy.Text{}, nil
	}
	if ipUA == nil {
		return nil, legacy.ErrCLRNullString
	}
	parts := splitUnits(ipUA, '|')
	if len(parts) < 2 {
		return nil, ErrWAPSiteCheckIndex
	}
	if site.Version == nil {
		return nil, legacy.ErrCLRNullString
	}
	mode, err := p.SiteDefault(site.Version, 7)
	if err != nil {
		return nil, err
	}
	message := legacy.Text{}
	allowed := true
	label := ""
	switch {
	case textEqual(mode, "1"):
		label = "UA"
		allowed, err = p.AllowUA(parts[1])
	case textEqual(mode, "2"):
		label = "IP"
		allowed, err = p.AllowIP(parts[0])
	case textEqual(mode, "3"):
		label = "UA+IP"
		allowed, err = p.AllowUA(parts[1])
		if err == nil && !allowed {
			allowed, err = p.AllowIP(parts[0])
		}
	}
	if err != nil {
		return nil, err
	}
	if !allowed {
		message = concatWAPGateText(legacy.TextFromString("\u6b64\u7f51\u7ad9\u8bbe\u7f6e\u4e86\u53ea\u5141\u8bb8\u624b\u673a\u8bbf\u95ee["+label+"]\uff0c\u5982\u679c\u4f60\u662f\u624b\u673a\u8bbf\u95ee\u8bf7\u5c06\u4ee5\u4e0b\u4fe1\u606f\u53d1\u7ed9\u7ad9\u957f\uff1a"), ipUA,
			legacy.TextFromString("<br/>----------<br/>TEL:"), site.Mobile, legacy.TextFromString("<br/>Email:"), site.Email)
	}
	if site.UAFilter == nil {
		return nil, legacy.ErrCLRNullString
	}
	filter := site.UAFilter.Replace("_", "|").Replace("-", "|")
	for _, item := range splitUnits(filter, '|') {
		if len(item.Trim()) == 0 {
			continue
		}
		ipUA, err = legacy.CLRLowerZhCN(ipUA)
		if err != nil {
			return nil, err
		}
		lowerItem, err := legacy.CLRLowerZhCN(item)
		if err != nil {
			return nil, err
		}
		index, err := p.IndexOf(ipUA, lowerItem)
		if err != nil {
			return nil, err
		}
		if index >= 0 {
			// Trim only tests emptiness. Matching/reporting retain the untrimmed
			// item, and this custom rejection replaces an earlier mode rejection.
			return concatWAPGateText(legacy.TextFromString("\u62b1\u6b49\uff0c\u672c\u7f51\u7ad9\u8bbe\u7f6e\u4e86\u624b\u673a\u578b\u53f7\u6216IP\u8fc7\u6ee4:"), item,
				legacy.TextFromString("\uff0c\u4f60\u7684\u65e0\u6743\u67e5\u770b\uff0c\u5982\u679c\u60a8\u662f\u624b\u673a\u7528\u6237\uff0c\u8bf7\u4e0e\u8be5\u7ad9\u7ad9\u957f\u8054\u7cfb\u3002<br/>----------<br/>TEL:"),
				site.Mobile, legacy.TextFromString("<br/>Email:"), site.Email,
				legacy.TextFromString("<br/>--------------<br/>\u6211\u7684\u624b\u673a\u4fe1\u606f\uff1a"), ipUA), nil
		}
	}
	return message, nil
}
