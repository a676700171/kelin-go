package auth

import (
	"fmt"
	"slices"

	"kelin-go/internal/legacy"
)

type WAPVSSteps struct {
	IndexOf          WAPCultureIndexOf
	LatestLayoutOnly bool
	ObserveRead      func(string, legacy.Text) error
	ObserveSet       func(string, legacy.Text) error
}

// GetWAPVS uses the same WML object throughout. Observers run after the actual
// read/write, so a later failure does not undo the original ShowLink mutation.
func GetWAPVS(w *WAPWMLContext, p WAPVSSteps) (result legacy.Text, err error) {
	defer func() {
		if caught := recover(); caught != nil {
			failure, ok := caught.(wapUBBFailure)
			if !ok {
				panic(caught)
			}
			result, err = nil, failure.err
		}
	}()
	if w == nil {
		return nil, legacy.ErrCLRNullString
	}
	text := legacy.TextFromString
	selectedLabel := text("\u65b0\u7248")
	if textEqual(w.Ver, "2") {
		selectedLabel = text("WAP2\u7248")
	}
	read := func(name string) legacy.Text {
		var value legacy.Text
		switch name {
		case "showlink":
			value = w.ShowLink
		case "ver":
			value = w.Ver
		case "lang":
			value = w.Lang
		case "managerlvl":
			value = w.ManagerLevel
		case "strUrl":
			value = w.URL
		case "http_start":
			value = w.HTTPStart
		case "sid":
			value = w.SID
		case "sid1":
			value = w.SID1
		case "cs":
			value = w.CS
		case "myua":
			value = w.MyUA
		case "width":
			value = w.Width
		case "siteid":
			value = w.SiteID
		default:
			panic("unexpected GetVS WML property")
		}
		if p.ObserveRead != nil {
			if err := p.ObserveRead(name, value); err != nil {
				panic(wapUBBFailure{err})
			}
		}
		return value
	}
	equal := func(value legacy.Text, literal string) bool {
		return value != nil && slices.Equal(value, text(literal))
	}
	if equal(read("showlink"), "") {
		w.ShowLink = text("1")
		if p.ObserveSet != nil {
			if err := p.ObserveSet("showlink", w.ShowLink); err != nil {
				return nil, err
			}
		}
	}
	allowed := func() bool {
		level := read("managerlvl")
		if p.IndexOf == nil {
			panic(wapUBBFailure{fmt.Errorf("%w: GetVS IndexOf", ErrWAPExtendPending)})
		}
		return wapUBBMust(p.IndexOf(text("|00|01|03|"), level)) > 0
	}
	admin := func() legacy.Text {
		return concatWAPGateText(text("<a href=\""), read("http_start"), text("admin/loginwap.aspx?siteid="), read("siteid"), text("&amp;sid="), read("sid"), text("\">\u3010\u7f51\u7ad9\u7ba1\u7406\u540e\u53f0\u3011</a><br/>"))
	}
	if equal(read("showlink"), "0") {
		if allowed() {
			return concatWAPGateText(text("<br/>"), admin()), nil
		}
		return text(""), nil
	}
	back := read("strUrl")
	if back == nil {
		return nil, legacy.ErrCLRNullString
	}
	back = back.Replace("&", "%26").Replace("=", "%3D").Replace("?", "%3F")
	if equal(read("ver"), "0") {
		if p.LatestLayoutOnly {
			return text("<br/>\u65b0\u7248"), nil
		}
		return text("<br/><a href=\"javascript:alert('WAP\u4e0a\u6d4f\u89c8!');\">\u666e\u901a-\u5f69\u7248-\u7535\u8111-\u9009\u62e9<br/>\u7b80\u4f53-\u7e41\u4f53-\u82f1\u6587-\u9009\u62e9</a>"), nil
	}
	output := text("<br/>")
	appendText := func(parts ...legacy.Text) { output = append(output, concatWAPGateText(parts...)...) }
	versionLink := func(version, label string) legacy.Text {
		return concatWAPGateText(text("<a href=\""), read("http_start"), read("strUrl"), text("&amp;sid="), read("sid1"), text("-"+version+"-"), read("cs"), text("-"), read("lang"), text("-"), read("myua"), text("-"), read("width"), text("\">"+label+"</a>-"))
	}
	skinLink := func(label string) legacy.Text {
		return concatWAPGateText(text("<a href=\""), read("http_start"), text("wapstyle/skin.html?siteid="), read("siteid"), text("&amp;sid="), read("sid"), text("&amp;backurl="), back, text("\">"+label+"</a><br/>"))
	}
	if equal(read("showlink"), "1") || equal(read("showlink"), "2") {
		if p.LatestLayoutOnly {
			appendText(selectedLabel, text("<br/>"))
		} else {
			for i, label := range []string{"\u666e\u901a", "\u5f69\u7248", "\u7535\u8111"} {
				version := string(rune('1' + i))
				if equal(read("ver"), version) {
					appendText(text(label + "-"))
				} else {
					appendText(versionLink(version, label))
				}
			}
			appendText(skinLink("\u9009\u62e9"))
		}
	}
	if equal(read("showlink"), "1") || equal(read("showlink"), "3") {
		for i, label := range []string{"\u7b80\u4f53", "\u7e41\u4f53", "\u82f1\u6587"} {
			language := string(rune('0' + i))
			if equal(read("lang"), language) {
				appendText(text(label + "-"))
			} else {
				appendText(text("<a href=\""), read("http_start"), read("strUrl"), text("&amp;sid="), read("sid1"), text("-"), read("ver"), text("-"), read("cs"), text("-"+language+"-"), read("myua"), text("-"), read("width"), text("\">"+label+"</a>-"))
			}
		}
		appendText(text("<a href=\""), read("http_start"), text("wapstyle/lang.html?siteid="), read("siteid"), text("&amp;sid="), read("sid"), text("&amp;backurl="), back, text("\">\u9009\u62e9</a><br/>"))
	}
	if equal(read("showlink"), "4") {
		if p.LatestLayoutOnly {
			appendText(selectedLabel, text("<br/>"))
		} else {
			appendText(text("\u6362\u80a4:"))
			for i := 0; i < 3; i++ {
				version := string(rune('1' + i))
				if equal(read("ver"), version) {
					appendText(text(version + "-"))
				} else {
					appendText(versionLink(version, version))
				}
			}
			appendText(skinLink("&gt;&gt;"))
		}
	}
	if allowed() {
		// The original calls Object.Equals on StringBuilder with a string. It
		// is false even for an empty builder; it is not a content/length check.
		appendText(admin())
	}
	return output, nil
}
