package render

import (
	"errors"
	"strconv"
	"strings"

	"kelin-go/internal/legacy"
)

var ErrWAPChromePending = errors.New("original WAP chrome profile not yet verified")

type WAPChrome struct {
	Ver, Lang, ShowLink, ManagerLevel                  string
	HTTPStart, URL, SID, SID1, CS, MyUA, Width, SiteID string
	CSS, GlobalTop, GlobalDown, Timer                  string
	SiteNickname, SiteName, ClassName, Title           string
	SiteOwnerID                                        int64
}

// PlainWAPTop covers the original chrome without timers or ToWML templates.
// The model's nickname accessor and other fields must already be prepared.
func PlainWAPTop(title string, p WAPChrome) (string, error) {
	if len(legacy.TextFromString(p.GlobalTop).Trim()) != 0 || p.Timer != "" || (p.Ver != "1" && strings.Index(p.CSS, "]") > 0) {
		return "", ErrWAPChromePending
	}
	var b strings.Builder
	if p.Ver == "1" {
		b.WriteString("<?xml version=\"1.0\" encoding=\"utf-8\"?><!DOCTYPE wml PUBLIC \"-//WAPFORUM//DTD WML 1.1//EN\" \"http://www.wapforum.org/DTD/wml_1.1.xml\">\n<wml>\n<head>\n<meta http-equiv=\"Cache-Control\" content=\"max-age=0\"/>\n<meta http-equiv=\"Cache-Control\" content=\"no-cache\"/>\n</head><card id=\"main\" title=\"" + title + "\">\n")
		return b.String(), nil
	}
	if p.Ver == "2" {
		b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?><!DOCTYPE html PUBLIC \"-//WAPFORUM//DTD XHTML Mobile 1.0//EN\" \"http://www.wapforum.org/DTD/xhtml-mobile10.dtd\">\n<html xmlns=\"http://www.w3.org/1999/xhtml\">\n<head>\n<meta http-equiv=\"Content-Type\" content=\"application/xhtml+xml; charset=utf-8\"/>\n<meta http-equiv=\"Cache-Control\" content=\"max-age=0\"/>\n")
	} else {
		b.WriteString("<html>\n<head>\n<meta http-equiv=\"Content-Type\" content=\"text/html;charset:utf-8\" />\n<meta http-equiv=\"Cache-Control\" content=\"no-cache\"/>\n<meta http-equiv=\"Pragma\" content=\"no-cache\"/>\n<meta http-equiv=\"Expires\" content=\"0\"/>\n")
	}
	b.WriteString("<meta name=\"viewport\" content=\"width=device-width; initial-scale=1.0; minimum-scale=1.0; maximum-scale=2.0\">\n")
	if !strings.Contains(p.CSS, "author") {
		b.WriteString(`<meta name="author" content="` + strconv.FormatInt(p.SiteOwnerID, 10) + "," + p.SiteNickname + "," + p.SiteName + "\" />\r\n")
	}
	if !strings.Contains(p.CSS, "keywords") {
		b.WriteString(`<meta name="keywords" content="` + p.ClassName + "," + p.Title + ",3g,mp3,3g手机,3g门户,3g建站,手机上网,手机看电影,手机游戏,手机看小说,手机流媒体,手机社区,手机下载,手机门户,3G门户\" />\r\n")
	}
	if !strings.Contains(p.CSS, "description") {
		b.WriteString(`<meta name="description" content="` + p.SiteName + "——手机上网第一站，直接用手机输入网址：" + p.HTTPStart + "，获取精彩3G内容。\" />\r\n")
	}
	b.WriteString(p.CSS + "\n<title>" + title + "</title>\n")
	if p.Ver == "2" {
		b.WriteString("</head>\n<body>\n")
	} else {
		b.WriteString("</head><body>\n")
	}
	return b.String(), nil
}

func PlainWAPDown(p WAPChrome) (string, error) {
	if len(legacy.TextFromString(p.GlobalDown).Trim()) != 0 {
		return "", ErrWAPChromePending
	}
	if p.Ver == "1" {
		return "\n</card>\n</wml>", nil
	}
	return "\n</body>\n</html>", nil
}

func WAPVersionLinks(p *WAPChrome) (string, error) {
	// CLR culture-search differences outside numeric manager levels remain
	// a separate boundary; do not silently use ordinal search for them.
	for _, c := range p.ManagerLevel {
		if c < '0' || c > '9' {
			return "", ErrWAPChromePending
		}
	}
	if p.ShowLink == "" {
		p.ShowLink = "1"
	}
	admin := `<a href="` + p.HTTPStart + "admin/loginwap.aspx?siteid=" + p.SiteID + "&amp;sid=" + p.SID + `">【网站管理后台】</a><br/>`
	isManager := strings.Index("|00|01|03|", p.ManagerLevel) > 0
	if p.ShowLink == "0" {
		if isManager {
			return "<br/>" + admin, nil
		}
		return "", nil
	}
	if p.Ver == "0" {
		return "<br/><a href=\"javascript:alert('WAP上浏览!');\">普通-彩版-电脑-选择<br/>简体-繁体-英文-选择</a>", nil
	}
	var b strings.Builder
	b.WriteString("<br/>")
	back := strings.NewReplacer("&", "%26", "=", "%3D", "?", "%3F").Replace(p.URL)
	link := func(ver, lang, label string) string {
		return `<a href="` + p.HTTPStart + p.URL + "&amp;sid=" + p.SID1 + "-" + ver + "-" + p.CS + "-" + lang + "-" + p.MyUA + "-" + p.Width + `">` + label + "</a>-"
	}
	if p.ShowLink == "1" || p.ShowLink == "2" {
		for _, v := range []struct{ ver, label string }{{"1", "普通"}, {"2", "彩版"}, {"3", "电脑"}} {
			if p.Ver == v.ver {
				b.WriteString(v.label + "-")
			} else {
				b.WriteString(link(v.ver, p.Lang, v.label))
			}
		}
		b.WriteString(`<a href="` + p.HTTPStart + "wapstyle/skin.html?siteid=" + p.SiteID + "&amp;sid=" + p.SID + "&amp;backurl=" + back + `">选择</a><br/>`)
	}
	if p.ShowLink == "1" || p.ShowLink == "3" {
		for _, v := range []struct{ lang, label string }{{"0", "简体"}, {"1", "繁体"}, {"2", "英文"}} {
			if p.Lang == v.lang {
				b.WriteString(v.label + "-")
			} else {
				b.WriteString(link(p.Ver, v.lang, v.label))
			}
		}
		b.WriteString(`<a href="` + p.HTTPStart + "wapstyle/lang.html?siteid=" + p.SiteID + "&amp;sid=" + p.SID + "&amp;backurl=" + back + `">选择</a><br/>`)
	}
	if p.ShowLink == "4" {
		b.WriteString("换肤:")
		for _, ver := range []string{"1", "2", "3"} {
			if p.Ver == ver {
				b.WriteString(ver + "-")
			} else {
				b.WriteString(link(ver, p.Lang, ver))
			}
		}
		b.WriteString(`<a href="` + p.HTTPStart + "wapstyle/skin.html?siteid=" + p.SiteID + "&amp;sid=" + p.SID + "&amp;backurl=" + back + `">&gt;&gt;</a><br/>`)
	}
	if isManager {
		// Original StringBuilder.Equals("") is always false; no extra br here.
		b.WriteString(admin)
	}
	return b.String(), nil
}
