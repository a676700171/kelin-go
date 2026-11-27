package auth

import (
	"errors"
	"fmt"
	"slices"
	"strconv"

	"kelin-go/internal/legacy"
)

var ErrWAPReferenceChromePending = errors.New("reference WapTool chrome dependency is pending")

type WAPReferenceChromeSteps struct {
	ToWML       func(legacy.Text, *WAPWMLContext) (legacy.Text, error)
	IndexOf     WAPCultureIndexOf
	StartsWith  WAPCultureStartsWith
	SiteText    func(any, string) (legacy.Text, error)
	SiteNumber  func(any, string) (int64, error)
	ClassName   func(any) (legacy.Text, error)
	SiteDefault func(legacy.Text, int32) (legacy.Text, error)
	KillNone    func() (legacy.Text, error)
	NewRandom   func() (WAPChromeRandom, error)
	Day         func() (legacy.Text, error)
	IsPending   func(error) bool
}

type referenceChromeFailure struct{ err error }

func referenceChromeMust[T any](v T, err error) T {
	if err != nil {
		panic(referenceChromeFailure{err})
	}
	return v
}
func referenceChromeNeed(ok bool, name string) {
	if !ok {
		panic(referenceChromeFailure{fmt.Errorf("%w: %s", ErrWAPReferenceChromePending, name)})
	}
}
func referenceChromeRecover(err *error) {
	if p := recover(); p != nil {
		if f, ok := p.(referenceChromeFailure); ok {
			*err = f.err
		} else {
			panic(p)
		}
	}
}
func referenceChromeReplaceTitle(title legacy.Text) legacy.Text {
	if title == nil {
		panic(referenceChromeFailure{legacy.ErrCLRNullString})
	}
	return title.Replace("\uff3b", "[").Replace("\uff3d", "]")
}

func referenceDefaultHeadCSS(css legacy.Text) legacy.Text {
	const retained = "<link rel=\"stylesheet\" href=\"/Template/default/default.css\" type=\"text/css\">\r\n" +
		"<script src=\"/Template/default/js/TouchSlide.1.1.js\"></script>\r\n"
	const duplicate = "<script src=\"/Template/default/js/common.js\" defer></script>\r\n"
	prefix := legacy.TextFromString(retained + duplicate)
	if len(css) < len(prefix) || !slices.Equal(css[:len(prefix)], prefix) {
		return css
	}
	// The default head already owns common.js. Keep the restored styles/scripts
	// and editable suffix in a request-local copy; never mutate cached CSS.
	keep := len(legacy.TextFromString(retained))
	result := make(legacy.Text, keep+len(css)-len(prefix))
	copy(result, css[:keep])
	copy(result[keep:], css[len(prefix):])
	return result
}

// The reference header is independent of retained chrome used by accounts.
// Its custom-head fast path precedes version defaults, Random, and metadata.
func ShowWAPReferenceTop(title legacy.Text, w *WAPWMLContext, p WAPReferenceChromeSteps) (result *WAPTextBuffer, err error) {
	defer referenceChromeRecover(&err)
	if w == nil {
		return nil, legacy.ErrCLRNullString
	}
	x := legacy.TextFromString
	convert := func(v legacy.Text) legacy.Text {
		referenceChromeNeed(p.ToWML != nil, "ToWML")
		return referenceChromeMust(p.ToWML(v, w))
	}
	text := func(site any, name string) legacy.Text {
		if wapNullModelReference(site) {
			panic(referenceChromeFailure{legacy.ErrCLRNullString})
		}
		referenceChromeNeed(p.SiteText != nil, "site."+name)
		return referenceChromeMust(p.SiteText(site, name))
	}
	className := func(c any) legacy.Text {
		if wapNullModelReference(c) {
			panic(referenceChromeFailure{legacy.ErrCLRNullString})
		}
		referenceChromeNeed(p.ClassName != nil, "class.classname")
		return referenceChromeMust(p.ClassName(c))
	}
	index := func(value legacy.Text, needle string) int {
		if value == nil {
			panic(referenceChromeFailure{legacy.ErrCLRNullString})
		}
		referenceChromeNeed(p.IndexOf != nil, "String.IndexOf")
		return referenceChromeMust(p.IndexOf(value, x(needle)))
	}
	if !wapNullModelReference(w.Site) {
		referenceChromeNeed(p.SiteNumber != nil, "site.sex")
		if referenceChromeMust(p.SiteNumber(w.Site, "sex")) == 1 {
			b := &WAPTextBuffer{Text: legacy.Text{}}
			wapChromeAppend(b, convert(w.GlobalTop))
			return b, nil
		}
	}
	b := &WAPTextBuffer{Text: legacy.Text{}}
	add := func(parts ...legacy.Text) { wapChromeAppend(b, parts...) }
	if w.Ver == nil {
		w.Ver = x("2")
	}
	if !textEqual(w.Ver, "1") {
		referenceChromeNeed(p.KillNone != nil, "KL_Kill_None")
		if textEqual(referenceChromeMust(p.KillNone()), "1") {
			referenceChromeNeed(p.NewRandom != nil, "new Random")
			r := referenceChromeMust(p.NewRandom())
			if r == nil {
				return nil, legacy.ErrCLRNullString
			}
			referenceChromeMust(r.NextRange(5000, 99999))
		}
	}
	timerURL := func() legacy.Text {
		value := w.URL
		if value == nil {
			panic(referenceChromeFailure{legacy.ErrCLRNullString})
		}
		referenceChromeNeed(p.StartsWith != nil, "String.StartsWith")
		if !referenceChromeMust(p.StartsWith(value, x("http"))) {
			value = concatWAPGateText(w.HTTPStart, w.URL)
		}
		return value
	}
	if textEqual(w.Ver, "1") {
		add(x("<?xml version=\"1.0\" encoding=\"utf-8\"?><!DOCTYPE wml PUBLIC \"-//WAPFORUM//DTD WML 1.1//EN\" \"http://www.wapforum.org/DTD/wml_1.1.xml\">\n<wml>\n<head>\n<meta http-equiv=\"Cache-Control\" content=\"max-age=0\"/>\n<meta http-equiv=\"Cache-Control\" content=\"no-cache\"/>\n"))
		if w.Timer != nil && len(w.Timer) != 0 {
			url := timerURL()
			add(x("</head><card id=\"main\" ontimer=\""), url, x("\" title=\""))
			add(referenceChromeReplaceTitle(title))
			seconds := referenceChromeMust(legacy.ParseCLRInt64ZhCN(w.Timer))
			add(x("\"><timer value=\""), x(strconv.FormatInt(seconds*10, 10)), x("\" />\n"))
		} else {
			add(x("</head><card id=\"main\" title=\""))
			add(referenceChromeReplaceTitle(title))
			add(x("\">\n"))
		}
		if len(referenceChromeMust(TrimWAPVersionAuto(w.GlobalTop))) != 0 {
			add(x("<p>"))
			add(convert(w.GlobalTop))
			add(x("</p>"))
		}
		return b, nil
	}
	add(x("<!DOCTYPE html><html>\n<head>\n<meta http-equiv=\"Content-Type\" content=\"text/html; charset=utf-8\"/>\n<meta http-equiv=\"Cache-Control\" content=\"no-cache\"/>\n"))
	if index(w.CSS, "viewport") < 0 {
		add(x("<meta name=\"viewport\" content=\"width=device-width; initial-scale=1.0; minimum-scale=1.0; maximum-scale=1.0\">\n"))
	}
	if w.Timer != nil && len(w.Timer) != 0 {
		url := timerURL()
		add(x("<meta http-equiv=\"refresh\" content=\""), w.Timer, x(";url="), url, x("\" />\n"))
	}
	func() {
		defer func() {
			if caught := recover(); caught != nil {
				f, ok := caught.(referenceChromeFailure)
				if !ok || errors.Is(f.err, ErrWAPReferenceChromePending) || p.IsPending != nil && p.IsPending(f.err) {
					panic(caught)
				}
			}
		}()
		if index(w.CSS, "keywords") < 0 {
			var value legacy.Text
			if !wapNullModelReference(w.Site) && !textEqual(text(w.Site, "keywords"), "") {
				value = text(w.Site, "keywords")
			} else {
				title := w.Title
				name := className(w.Class)
				value = concatWAPGateText(title, x(" "), name)
			}
			add(x("<meta name=\"keywords\" content=\""), value, x("\" />\r\n"))
		}
		address := func() legacy.Text {
			if w.HTTPStart == nil {
				panic(referenceChromeFailure{legacy.ErrCLRNullString})
			}
			return w.HTTPStart.Replace("http:", "").Replace("https:", "").Replace("/", "")
		}
		if index(w.CSS, "description") < 0 {
			var value legacy.Text
			if !wapNullModelReference(w.Site) && !textEqual(text(w.Site, "descriptions"), "") {
				value = text(w.Site, "descriptions")
			} else {
				title := w.Title
				name := className(w.Class)
				site := text(w.Site, "sitename")
				value = concatWAPGateText(title, x(" "), name, x(" "), site, x(" "), address())
			}
			add(x("<meta name=\"description\" content=\""), value, x("\" />\r\n"))
		}
		if index(w.CSS, "author") < 0 {
			add(x("<meta name=\"author\" content=\""), text(w.Site, "sitename"), x(" "), address(), x("\" />\r\n"))
		}
	}()
	day := func() legacy.Text {
		referenceChromeNeed(p.Day != nil, "DateTime.Now yyyyMMdd")
		return referenceChromeMust(p.Day())
	}
	if index(w.CSS, ".btBox") < 0 && index(w.CSS, "default.css") < 0 {
		add(x("<link rel=\"stylesheet\" href=\"/Template/default/default.css?v="), day(), x("\" type=\"text/css\" />\r\n"))
	}
	add(x("<script src=\"/Template/default/js/common.js?v="), day(), x("\" type=\"text/javascript\"></script>\r\n"))
	css := referenceDefaultHeadCSS(w.CSS)
	if index(w.CSS, "]") > 0 {
		v := convert(css)
		if v == nil {
			return nil, legacy.ErrCLRNullString
		}
		add(v.Replace("<br/>", "\r\n"))
	} else {
		add(css)
	}
	add(x("\n<title>"))
	add(referenceChromeReplaceTitle(title))
	suffix := x("")
	if !wapNullModelReference(w.Site) {
		version := text(w.Site, "Version")
		referenceChromeNeed(p.SiteDefault != nil, "GetSiteDefault")
		suffix = referenceChromeMust(p.SiteDefault(version, 58))
	}
	if !textEqual(suffix, " ") {
		appendSite := func() {
			if !wapNullModelReference(w.Site) {
				add(x("_"))
				if !textEqual(suffix, "") {
					add(suffix)
				} else {
					add(text(w.Site, "sitename"))
				}
			}
		}
		if index(w.URL, "list.") > 0 || index(w.URL, "apindex.") > 0 && !textEqual(w.ClassID, "0") {
			appendSite()
		} else if index(w.URL, "view.") > 0 {
			if !wapNullModelReference(w.Class) {
				add(x("_"))
				add(className(w.Class))
			}
			appendSite()
		}
	}
	add(x("</title>\n</head>\n<body>\n"))
	if index(w.GlobalTop, "]") > 0 {
		add(convert(referenceChromeMust(TrimWAPVersionAuto(w.GlobalTop))))
	} else {
		add(referenceChromeMust(TrimWAPVersionAuto(w.GlobalTop)))
	}
	return b, nil
}

func ShowWAPReferenceDown(w *WAPWMLContext, p WAPReferenceChromeSteps) (result *WAPTextBuffer, err error) {
	defer referenceChromeRecover(&err)
	if w == nil {
		return nil, legacy.ErrCLRNullString
	}
	convert := func(v legacy.Text) legacy.Text {
		referenceChromeNeed(p.ToWML != nil, "ToWML")
		return referenceChromeMust(p.ToWML(v, w))
	}
	if !wapNullModelReference(w.Site) {
		referenceChromeNeed(p.SiteNumber != nil, "site.age")
		if referenceChromeMust(p.SiteNumber(w.Site, "age")) == 1 {
			b := &WAPTextBuffer{Text: legacy.Text{}}
			wapChromeAppend(b, convert(w.GlobalDown))
			return b, nil
		}
	}
	b := &WAPTextBuffer{Text: legacy.Text{}}
	x := legacy.TextFromString
	if textEqual(w.Ver, "1") {
		if len(referenceChromeMust(TrimWAPVersionAuto(w.GlobalDown))) != 0 {
			wapChromeAppend(b, x("<p>"))
			wapChromeAppend(b, convert(w.GlobalDown))
			wapChromeAppend(b, x("</p>"))
		}
		wapChromeAppend(b, x("\n</card>\n</wml>"))
	} else {
		if len(referenceChromeMust(TrimWAPVersionAuto(w.GlobalDown))) != 0 {
			wapChromeAppend(b, convert(w.GlobalDown))
		}
		wapChromeAppend(b, x("\n</body>\n</html>"))
	}
	return b, nil
}
