package auth

import (
	"errors"
	"slices"
	"strconv"
	"time"

	"kelin-go/internal/legacy"
)

var ErrWAPUBBPending = errors.New("original UBB content/culture/date dependencies are missing")
var ErrWAPUBBIndex = errors.New("original UBB array index out of range")

type WAPUBBSteps struct {
	IndexOf             WAPCultureIndexOf
	Lower               func(legacy.Text) (legacy.Text, error)
	NewRandom           func() (WAPChromeRandom, error)
	ShowImage           func(legacy.Text) (legacy.Text, error)
	Message             func(WAPExtendMessageInput, legacy.Text) (legacy.Text, error)
	Friend              func(legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error)
	AllowUA, AllowIP    func(legacy.Text) (bool, error)
	User, Site          func(*WAPWMLContext) (any, error)
	SessionTimeout      func(any) (int64, error)
	IDName, SiteVIP     func(any) (legacy.Text, error)
	CardName            func(legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error)
	MyID                func(legacy.Text, legacy.Text) (legacy.Text, error)
	Weather             func(legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error)
	ParseDate           func(legacy.Text) (time.Time, error)
	Now                 func() (time.Time, error)
	Countdown           func(time.Time, time.Time) (legacy.Text, error)
	ObserveIntercept    func(string, legacy.Text, *WAPWMLContext) error
	ObserveRegex        func(string) error
	ObserveMatch        func(string, legacy.Text, WAPUBBMatch) error
	ObserveNext         func(string, WAPUBBMatch, WAPUBBMatch) error
	ObserveRegexReplace func(string, legacy.Text, legacy.Text, int32, legacy.Text) error
	ObserveReplace      func(legacy.Text, legacy.Text, legacy.Text, legacy.Text) error
	ObserveNumeric      func(legacy.Text, bool) error
	LayoutRe            func(legacy.Text, *WAPWMLContext) (legacy.Text, error)
	LoginDeniedMessage  func(*WAPWMLContext) (legacy.Text, error)
}

// The private signal transports original exceptions across nested helpers. Only
// this signal is caught; Go programming panics are never disguised as UBB errors.
type wapUBBFailure struct{ err error }

func wapUBBMust[T any](value T, err error) T {
	if err != nil {
		panic(wapUBBFailure{err})
	}
	return value
}

func wapUBBCheck(err error) {
	if err != nil {
		panic(wapUBBFailure{err})
	}
}

type wapUBBRun struct {
	source legacy.Text
	w      *WAPWMLContext
	p      WAPUBBSteps
}

func (r *wapUBBRun) context() *WAPWMLContext {
	if r.w == nil {
		panic(wapUBBFailure{legacy.ErrCLRNullString})
	}
	return r.w
}

func (r *wapUBBRun) rich() bool {
	w := r.context()
	return !textEqual(w.Ver, "1") && !textEqual(w.CSS, "")
}

func (r *wapUBBRun) index(source legacy.Text, value string) int {
	if source == nil {
		panic(wapUBBFailure{legacy.ErrCLRNullString})
	}
	return wapUBBMust(r.p.IndexOf(source, legacy.TextFromString(value)))
}

func (r *wapUBBRun) lower(source legacy.Text) legacy.Text {
	if source == nil {
		panic(wapUBBFailure{legacy.ErrCLRNullString})
	}
	return wapUBBMust(r.p.Lower(source))
}

func (r *wapUBBRun) replace(source legacy.Text, pattern string, value legacy.Text) legacy.Text {
	if source == nil {
		panic(wapUBBFailure{legacy.ErrCLRNullString})
	}
	result := replaceWAPMessageText(source, pattern, value)
	if r.p.ObserveReplace != nil {
		wapUBBCheck(r.p.ObserveReplace(source, legacy.TextFromString(pattern), value, result))
	}
	return result
}

func (r *wapUBBRun) newRegex(n int) *WAPUBBRegex {
	pattern := wapUBBRegexPatterns[n]
	regex := wapUBBMust(NewWAPUBBRegex(pattern))
	if r.p.ObserveRegex != nil {
		wapUBBCheck(r.p.ObserveRegex(pattern))
	}
	return regex
}

func (r *wapUBBRun) set(regex *WAPUBBRegex, value legacy.Text, count int32) {
	result := wapUBBMust(regex.Replace(r.source, value, count))
	if r.p.ObserveRegexReplace != nil {
		wapUBBCheck(r.p.ObserveRegexReplace(regex.regex.String(), r.source, value, count, result))
	}
	r.source = result
}

func (r *wapUBBRun) matches(regex *WAPUBBRegex) []WAPUBBMatch {
	values := wapUBBMust(regex.Matches(r.source))
	if r.p.ObserveMatch != nil {
		wapUBBCheck(r.p.ObserveMatch(regex.regex.String(), r.source, values[0]))
	}
	return values
}

func (r *wapUBBRun) next(regex *WAPUBBRegex, values []WAPUBBMatch, n int) {
	if r.p.ObserveNext != nil {
		wapUBBCheck(r.p.ObserveNext(regex.regex.String(), values[n], values[n+1]))
	}
}

func (r *wapUBBRun) intercept(name string) {
	// Both original UBB_Expand methods are exactly ldarg.0; ret, with no cctor.
	if r.p.ObserveIntercept != nil {
		wapUBBCheck(r.p.ObserveIntercept(name, r.source, r.w))
	}
}

func (r *wapUBBRun) gate(token string, body func()) {
	if r.index(r.source, token) > 0 {
		body()
	}
}

func (r *wapUBBRun) simple(n int, value func() legacy.Text) {
	regex := r.newRegex(n)
	r.set(regex, value(), -1)
}

func (r *wapUBBRun) random() WAPChromeRandom {
	x := wapUBBMust(r.p.NewRandom())
	return x
}

func (r *wapUBBRun) catch(body, fallback func()) {
	defer func() {
		if caught := recover(); caught != nil {
			failure, ok := caught.(wapUBBFailure)
			if !ok || errors.Is(failure.err, ErrWAPUBBPending) {
				panic(caught)
			}
			fallback()
		}
	}()
	body()
}

func (r *wapUBBRun) repeated(regex *WAPUBBRegex, body func(WAPUBBMatch)) {
	values := r.matches(regex)
	for n, m := range values {
		if !m.Success {
			break
		}
		body(m)
		r.next(regex, values, n)
	}
}

func (r *wapUBBRun) randomTags(n int) {
	regex := r.newRegex(n)
	r.catch(func() {
		values := r.matches(regex)
		random := r.random() // The original constructs even without a match.
		for i, m := range values {
			if !m.Success {
				break
			}
			urls := splitUnits(r.replace(m.Groups[2].Value, "\uff5c", legacy.Text{'|'}), '|')
			var labels []legacy.Text
			if n == 13 {
				labels = splitUnits(r.replace(m.Groups[3].Value, "\uff5c", legacy.Text{'|'}), '|')
			}
			if random == nil {
				panic(wapUBBFailure{legacy.ErrCLRNullString})
			}
			choice := wapUBBMust(random.NextRange(0, len(urls)))
			if choice < 0 || choice >= len(urls) {
				panic(wapUBBFailure{ErrWAPUBBIndex})
			}
			if n == 14 {
				r.set(regex, wapUBBMust(r.p.ShowImage(urls[choice])), 1)
			} else {
				ver0 := textEqual(r.context().Ver, "0")
				if choice >= len(labels) {
					panic(wapUBBFailure{ErrWAPUBBIndex})
				}
				label := wapUBBMust(r.p.ShowImage(labels[choice]))
				link := concatWAPGateText(legacy.TextFromString(`<a href="`), urls[choice], legacy.TextFromString(`">`), label, legacy.TextFromString(`</a>`))
				if ver0 {
					link = concatWAPGateText(legacy.TextFromString("<a href=\"javascript:alert('UBB\u65b9\u6cd5:"), urls[choice], legacy.TextFromString(`');">`), label, legacy.TextFromString(`</a>`))
				}
				r.set(regex, link, 1)
			}
			r.next(regex, values, i)
		}
	}, func() { r.set(regex, legacy.TextFromString("{\u683c\u5f0f\u9519\u8bef}"), -1) })
}

func (r *wapUBBRun) countTags(n int) {
	regex := r.newRegex(n)
	r.catch(func() {
		values := r.matches(regex)
		if n == 15 {
			r.random()
		} // Present but unused in the original msg branch.
		for i, m := range values {
			if !m.Success {
				break
			}
			w := r.context()
			var value legacy.Text
			if n == 16 {
				value = wapUBBMust(r.p.Friend(w.SiteID, w.UserID, m.Groups[2].Value))
			} else {
				value = wapUBBMust(r.p.Message(WAPExtendMessageInput{Ver: w.Ver, UserID: w.UserID, SiteID: w.SiteID, HTTPStart: w.HTTPStart, SID: w.SID, ClassID: w.ClassID}, legacy.Text{'1'}))
				if textEqual(value, "0") {
					value = legacy.Text{}
				} else {
					value = r.replace(m.Groups[2].Value, "x", value)
					w = r.context()
					if !textEqual(w.Ver, "0") {
						back := concatWAPGateText(legacy.TextFromString("wapindex.aspx?siteid="), w.SiteID, legacy.TextFromString("&amp;classid="), w.ClassID)
						value = concatWAPGateText(legacy.TextFromString(`<a href="`), w.HTTPStart, legacy.TextFromString(`bbs/messagelist.aspx?siteid=`), w.SiteID, legacy.TextFromString(`&amp;sid=`), w.SID, legacy.TextFromString(`&amp;backurl=`+legacy.URLEncode(back)+`">`), value, legacy.TextFromString(`</a>`))
					} else {
						value = concatWAPGateText(legacy.TextFromString("<a href=\"javascript:alert('UBB\u65b9\u6cd5\uff1a\u94fe\u63a5\u81f3"), w.HTTPStart, legacy.TextFromString("bbs/messagelist.aspx?siteid="), w.SiteID, legacy.TextFromString("&sid="), w.SID, legacy.TextFromString("\n\n\u8bf7\u7528IE\u6216\u624b\u673a\u8bbf\u95ee\u6d4b\u8bd5\uff01');\">"), value, legacy.TextFromString("</a>"))
					}
				}
			}
			r.set(regex, value, 1)
			r.next(regex, values, i)
		}
	}, func() { r.set(regex, legacy.TextFromString("{\u683c\u5f0f\u9519\u8bef}"), -1) })
}

func (r *wapUBBRun) numericTag(n int, message string, amount func() int64) {
	regex := r.newRegex(n)
	if textEqual(r.context().Ver, "0") {
		r.set(regex, legacy.TextFromString(message), -1)
		return
	}
	m := r.matches(regex)[0]
	value := legacy.Text{}
	if len(m.Groups) > 2 {
		value = m.Groups[2].Value
	}
	_, parseError := legacy.ParseInt64(value.String())
	numeric := len(value) != 0 && parseError == nil
	if r.p.ObserveNumeric != nil {
		wapUBBCheck(r.p.ObserveNumeric(value, numeric))
	}
	if !numeric {
		return
	}
	denied := amount() <= 0
	if !denied {
		denied = amount() < wapUBBMust(legacy.ParseInt64(value.String()))
	}
	if denied {
		r.set(regex, legacy.TextFromString(message), -1)
	} else {
		r.set(regex, legacy.TextFromString("$3"), -1)
	}
}

// UBBWAP restores the entire original UBBCode order. Real content, culture and
// date callbacks remain mandatory dependencies, not successful identity stubs.
func UBBWAP(source legacy.Text, w *WAPWMLContext, p WAPUBBSteps) (result legacy.Text, err error) {
	defer func() {
		if caught := recover(); caught != nil {
			if failure, ok := caught.(wapUBBFailure); ok {
				result = nil
				err = failure.err
			} else {
				panic(caught)
			}
		}
	}()
	if source == nil {
		return nil, legacy.ErrCLRNullString
	}
	if slices.Index(source, '[') < 0 || slices.Index(source, ']') < 0 {
		return concatWAPGateText(source), nil
	}
	if p.IndexOf == nil || p.Lower == nil || p.NewRandom == nil || p.ShowImage == nil || p.Message == nil || p.Friend == nil || p.AllowUA == nil || p.AllowIP == nil || p.User == nil || p.Site == nil || p.SessionTimeout == nil || p.IDName == nil || p.SiteVIP == nil || p.CardName == nil || p.MyID == nil || p.Weather == nil || p.ParseDate == nil || p.Now == nil || p.Countdown == nil {
		return nil, ErrWAPUBBPending
	}
	r := &wapUBBRun{source: source, w: w, p: p}
	t := legacy.TextFromString
	c := concatWAPGateText
	r.intercept("center")
	r.gate("[/img]", func() {
		n := 1
		if r.index(r.lower(r.context().URL), "index") > 0 {
			n = 0
		}
		r.simple(n, func() legacy.Text { return t(`<img src="$2" alt="."/>`) })
		r.simple(2, func() legacy.Text { return t(`<img src="$2" alt="$4"/>`) })
	})
	r.gate("[/bgsound]", func() { r.simple(3, func() legacy.Text { return t(`<bgsound src="$2" loop="infinite"/>`) }) })
	r.gate("[/call]", func() {
		for _, n := range []int{4, 5} {
			r.simple(n, func() legacy.Text {
				label := "$2"
				if n == 5 {
					label = "$3"
				}
				if textEqual(r.context().Ver, "0") {
					return t(`<a href="javascript:alert('UBB` + "\u65b9\u6cd5" + `:wtai://wp/mc;$2');">` + label + `</a>`)
				}
				return t(`<a href="wtai://wp/mc;$2">` + label + `</a>`)
			})
		}
	})
	for _, entry := range []struct {
		token  string
		n      int
		parent bool
	}{{"back", 6, true}, {"index", 8, false}} {
		e := entry
		if e.n == 8 {
			r.gate("[/return]", func() {
				r.simple(7, func() legacy.Text {
					if textEqual(r.context().Ver, "1") {
						return t(`<anchor title="back"><prev/>$2</anchor>`)
					}
					return t(`<a href="javascript:window.history.back();">$2</a>`)
				})
			})
		}
		r.gate("[/"+e.token+"]", func() {
			r.simple(e.n, func() legacy.Text {
				w := r.context()
				column := t("0")
				if e.parent {
					column = w.ParentID
				}
				start := c(w.HTTPStart, t("wapindex.aspx?siteid="))
				if textEqual(w.Ver, "0") {
					start = t("wapindexEdit.aspx?siteid=")
				}
				return c(t(`<a href="`), start, w.SiteID, t("&amp;classid="), column, t("&amp;sid="), w.SID, t(`">$2</a>`))
			})
		})
	}
	r.gate("[/a]", func() {
		for _, n := range []int{9, 10} {
			r.simple(n, func() legacy.Text {
				if textEqual(r.context().Ver, "1") {
					return t("")
				}
				if n == 9 {
					return t(`<a name="$2"></a>`)
				}
				return t(`<a href="#$2">$3</a>`)
			})
		}
	})
	r.gate("[/url]", func() {
		for _, n := range []int{11, 12} {
			r.simple(n, func() legacy.Text {
				label := "$2"
				if n == 12 {
					label = "$3"
				}
				if textEqual(r.context().Ver, "0") {
					return t(`<a href="javascript:alert('UBB` + "\u65b9\u6cd5" + `:$2');">` + label + `</a>`)
				}
				return t(`<a href="$2">` + label + `</a>`)
			})
		}
	})
	r.gate("[/rndurl]", func() { r.randomTags(13) })
	r.gate("[/rndtxt]", func() { r.randomTags(14) })
	r.gate("[/msg]", func() { r.countTags(15) })
	r.gate("[/friend]", func() { r.countTags(16) })
	r.gate("[/anchor]", func() {
		r.simple(17, func() legacy.Text {
			if !r.rich() {
				return t(`<anchor>$3<go sendreferer="true" href="$2"></go></anchor>`)
			}
			if textEqual(r.context().Ver, "0") {
				return t("<input type=\"button\" value=\"$3\" name=\"BT\" onclick=\"javascript:alert('UBB\u65b9\u6cd5\u94fe\u63a5\u81f3:$2 \u8bf7\u7528\u624b\u673a\u6216IE\u8bbf\u95ee\u6d4b\u8bd5\uff01');\" >")
			}
			return t(`<input type="button" value="$3" name="BT" onclick="javascript:window.location.href='$2';" >`)
		})
	})
	for _, e := range []struct {
		token string
		n     int
	}{{"i", 18}, {"u", 19}, {"b", 20}} {
		e := e
		r.gate("[/"+e.token+"]", func() { r.simple(e.n, func() legacy.Text { return t("<" + e.token + ">$2</" + e.token + ">") }) })
	}
	for _, e := range []struct {
		token       string
		n           int
		rich, plain string
	}{
		{"input", 21, "", `<input type="text" format="*m" name="key" size="$2" value="$3"/>`},
		{"option", 22, `<option value="$2">$3</option>`, `<option onpick="$2">$3</option>`},
		{"sel", 23, `<select name="sel" onchange="window.location.href=this.value;">$2</select>`, `<select value="0">$2</select>`},
	} {
		e := e
		r.gate("[/"+e.token+"]", func() {
			r.simple(e.n, func() legacy.Text {
				if r.rich() {
					return t(e.rich)
				}
				return t(e.plain)
			})
		})
	}
	r.gate("[/ancho]", func() {
		r.simple(24, func() legacy.Text {
			if r.rich() {
				return t("")
			}
			w := r.context()
			return c(t(`<anchor><go href="`), w.HTTPStart, t(`$2/book_list.aspx" method="get"><postfield name="action" value="search"/><postfield name="siteid" value="`), w.SiteID, t(`"/><postfield name="classid" value="$3"/><postfield name="key" value="$(key)"/><postfield name="type" value="title"/><postfield name="sid" value="`), w.SID, t(`"/></go>$4</anchor>`))
		})
	})
	form := r.rich() && !textEqual(r.context().Ver, "0")
	if form {
		w := r.context()
		r.source = r.replace(r.source, "[form2]", c(t(`<form name="fs" action="`), w.HTTPStart, t(`search.aspx" method="get">`)))
		w = r.context()
		r.source = r.replace(r.source, "[/form2]", c(t(`<input type="hidden" name="sid" value="`), w.SID, t(`"/><input type="hidden" name="siteid" value="`), w.SiteID, t(`"/><input type="hidden" name="classid" value="`), w.ClassID, t(`"/></form>`)))
	} else {
		r.source = r.replace(r.source, "[form2]", t(""))
		r.source = r.replace(r.source, "[/form2]", t(""))
	}
	for _, e := range []struct {
		token       string
		n           int
		rich, plain string
	}{
		{"input2", 25, `<input type="text" name="key" size="$2" value="$3"/>`, ""},
		{"option2", 26, `<option value="$2">$3</option>`, " "},
		{"sel2", 27, `<select name="function">$2</select>`, ""},
		{"button2", 28, `<input type="submit" value="$2"/>`, ""},
		{"urlancho", 29, `<form name="f" action="$2" method="get"/><input type="button" value="$4"></form>`, `<anchor><go href="$2" method="get" accept-charset="utf-8"><postfield name="$3" value="$(key)"/></go>$4</anchor>`},
	} {
		e := e
		r.gate("[/"+e.token+"]", func() {
			if e.n == 26 {
				r.source = r.replace(r.source, "[/option2][br][option2=", t("[/option2][option2="))
			}
			r.simple(e.n, func() legacy.Text {
				if r.rich() {
					return t(e.rich)
				}
				return t(e.plain)
			})
		})
	}
	for _, e := range []struct {
		tag string
		n   int
	}{{"search", 30}, {"new", 31}, {"hot", 32}, {"good", 33}, {"days", 34}} {
		e := e
		r.gate("[/"+e.tag+"]", func() {
			r.simple(e.n, func() legacy.Text {
				w := r.context()
				path := "$2/book_list.aspx?action=" + e.tag + "&amp;siteid="
				label := "$4"
				suffix := "&amp;classid=$3&amp;sid="
				if e.tag == "search" {
					path = "$2/book_search.aspx?siteid="
				}
				if e.tag == "days" {
					path = "$2/book_list.aspx?action=search&amp;siteid="
					label = "$5"
					suffix = "&amp;classid=$3&amp;type=days&amp;key=$4&amp;sid="
				}
				url := c(w.HTTPStart, t(path), w.SiteID, t(suffix), w.SID)
				if textEqual(w.Ver, "0") {
					return c(t("<a href=\"javascript:alert('UBB\u94fe\u63a5\u81f3:"), url, t(`');">`+label+`</a>`))
				}
				return c(t(`<a href="`), url, t(`">`+label+`</a>`))
			})
		})
		if e.tag == "hot" && p.LayoutRe != nil {
			r.source = wapUBBMust(p.LayoutRe(r.source, r.w))
		}
	}
	r.gate("[/login]", func() {
		r.simple(35, func() legacy.Text {
			w := r.context()
			if textEqual(w.Ver, "0") {
				if p.LoginDeniedMessage != nil {
					return wapUBBMust(p.LoginDeniedMessage(w))
				}
				return t("{\u6b64\u5904\u5185\u5bb9\u987b\u767b\u9646\u540e\u624d\u80fd\u6d4f\u89c8}")
			}
			if !textEqual(w.UserID, "0") {
				return t("$2")
			}
			if p.LoginDeniedMessage != nil {
				return wapUBBMust(p.LoginDeniedMessage(w))
			}
			return c(t("{\u6b64\u5904\u5185\u5bb9\u987b<a href=\""), w.HTTPStart, t("waplogin.aspx?siteid="), w.SiteID, t("&amp;classid=0&amp;sid"), w.SID, t("\">\u767b\u9646</a>\u540e\u624d\u80fd\u6d4f\u89c8}"))
		})
	})
	r.gate("[/mobi]", func() {
		r.simple(36, func() legacy.Text {
			w := r.context()
			allowed := false
			if !textEqual(w.Ver, "0") {
				allowed = wapUBBMust(p.AllowUA(w.UA))
				if !allowed {
					allowed = wapUBBMust(p.AllowIP(r.context().IP))
				}
			}
			if allowed {
				return t("$2")
			}
			return t("{\u6b64\u5904\u5185\u5bb9\u987b\u624b\u673a\u624d\u80fd\u6d4f\u89c8}")
		})
	})
	r.gate("[/coin]", func() {
		r.numericTag(37, "{\u6b64\u5904\u5185\u5bb9\u9700\u8981\u91d1\u94b1\u6570\u8fbe\u5230<b>$2</b>\u624d\u53ef\u4ee5\u6d4f\u89c8}", func() int64 { return r.context().Money })
	})
	r.gate("[/grade]", func() {
		r.numericTag(38, "{\u6b64\u5904\u5185\u5bb9\u9700\u8981\u7ecf\u9a8c\u8fbe\u5230<b>$2</b>\u624d\u53ef\u4ee5\u6d4f\u89c8}", func() int64 { return r.context().Experience })
	})
	r.gate("[/vip]", func() {
		regex := r.newRegex(39)
		w := r.context()
		if textEqual(w.Ver, "0") {
			r.set(regex, t("{\u6b64\u5904\u5185\u5bb9\u9700\u8981<b>VIP$2</b>\u624d\u53ef\u4ee5\u6d4f\u89c8}"), -1)
			return
		}
		m := r.matches(regex)[0]
		value := t("")
		if len(m.Groups) > 2 {
			value = m.Groups[2].Value
		}
		model := wapUBBMust(p.User(w))
		timeout := wapUBBMust(p.SessionTimeout(model))
		if r.index(c(t("|"), value, t("|")), "|"+strconv.FormatInt(timeout, 10)+"|") >= 0 {
			r.set(regex, t("$3"), -1)
			return
		}
		card := wapUBBMust(p.CardName(r.context().SiteID, value, r.context().Lang))
		model = wapUBBMust(p.User(r.context()))
		id := wapUBBMust(p.IDName(model))
		name := wapUBBMust(p.MyID(id, r.context().Lang))
		r.set(regex, c(t("{\u6b64\u5904\u5185\u5bb9\u9700\u8981<b>"), card, t("</b>\u624d\u53ef\u4ee5\u6d4f\u89c8\uff0c\u6211\u5f53\u524d\u4e3a\uff1a"), name, t("}")), -1)
	})
	for _, e := range []struct {
		tag         string
		n           int
		rich, plain string
	}{{"font", 40, "<font face='$2'>$3</font>", "$3"}, {"size", 41, "<font size='$2'>$3</font>", "$3"}, {"backcolor", 42, "<span style='background-color: $2'>$3</span>", "$3"}, {"forecolor", 43, "<font color='$2'>$3</font>", "$3"}} {
		e := e
		r.gate("[/"+e.tag+"]", func() {
			r.simple(e.n, func() legacy.Text {
				if r.rich() {
					return t(e.rich)
				}
				return t(e.plain)
			})
		})
	}
	r.gate("[img=", func() {
		r.simple(44, func() legacy.Text {
			if r.rich() {
				return t(`<img border="0" src="$3" alt="$1X$2" width="$1" height="$2"/>`)
			}
			return t(`<img src="$3" alt="$1X$2" />`)
		})
	})
	r.gate("[/strike]", func() {
		r.simple(45, func() legacy.Text {
			if r.rich() {
				return t("<strike>$2</strike>")
			}
			return t("$2")
		})
	})
	r.gate("[/tq]", func() {
		r.source = r.replace(r.source, "[tq]", t("[tq=0]"))
		regex := r.newRegex(46)
		values := r.matches(regex)
		r.random()
		for n, m := range values {
			if !m.Success {
				break
			}
			kind := m.Groups[2].Value
			r.context().CityCode = concatWAPGateText(m.Groups[3].Value)
			value := wapUBBMust(p.Weather(r.context().CityCode, t(""), kind))
			if value == nil {
				value = t("")
			}
			index := r.index(value, " ")
			if index > 0 {
				end := t("</a>")
				if textEqual(kind, "2") {
					end = t("</a><br/>")
				}
				value = c(value[:index], end, value[index:])
				w := r.context()
				value = c(t(`<a href="`), w.HTTPStart, t("utility/weather/show.aspx?key="), w.CityCode, t("&amp;classid="), w.ClassID, t("&amp;siteid="), w.SiteID, t("&amp;sid="), w.SID, t(`">`), value)
			}
			r.set(regex, value, 1)
			r.next(regex, values, n)
		}
	})
	r.gate("[/codo]", func() {
		regex := r.newRegex(47)
		m := r.matches(regex)[0]
		r.catch(func() {
			value := t("")
			if len(m.Groups) > 2 {
				value = m.Groups[2].Value
			}
			target := wapUBBMust(p.ParseDate(c(value, t(" 00:00:01"))))
			now := wapUBBMust(p.Now())
			r.set(regex, wapUBBMust(p.Countdown(target, now)), -1)
		}, func() { r.set(regex, t("{DateTime ERROR}"), -1) })
	})
	r.gate("[/u]", func() {
		regex := r.newRegex(48)
		if textEqual(r.context().Ver, "1") {
			r.set(regex, t("$3"), -1)
			return
		}
		r.repeated(regex, func(m WAPUBBMatch) {
			value := r.replace(m.Groups[3].Value, "<br/>", t("</li><li>"))
			r.set(regex, c(t(`<u class="$2"><li>`), value, t("</li></u>")), 1)
		})
	})
	r.gate("[/fly]", func() {
		r.simple(49, func() legacy.Text {
			if r.rich() {
				return t(`<marquee  behavior="scroll" scrollamount="2" onMouseOut="this.start()" onMouseOver="this.stop()">$2</marquee>`)
			}
			return t("$2")
		})
	})
	r.gate("[/show]", func() {
		regex := r.newRegex(50)
		r.repeated(regex, func(m WAPUBBMatch) {
			value := m.Groups[4].Value
			url := r.lower(r.context().URL)
			index := wapUBBMust(p.IndexOf(url, m.Groups[2].Value))
			if index < 0 || textEqual(r.context().Ver, "0") {
				value = t("")
			} else if textEqual(m.Groups[3].Value, "1") || textEqual(m.Groups[3].Value, "2") {
				model := wapUBBMust(p.Site(r.context()))
				vip := wapUBBMust(p.SiteVIP(model))
				expected := "1"
				if textEqual(m.Groups[3].Value, "2") {
					expected = "0"
				}
				if !textEqual(vip, expected) {
					value = t("")
				}
			}
			r.set(regex, value, 1)
		})
	})
	r.intercept("end") // EndIntercept precedes the version/login/layout tail.
	r.gate("[/wap1]", func() {
		regex := r.newRegex(51)
		w := r.context()
		if textEqual(w.Ver, "2") || textEqual(w.Ver, "3") {
			r.set(regex, t(""), -1)
		}
		if r.rich() {
			r.set(regex, t(""), -1)
		} else {
			r.set(regex, t("$2"), -1)
		}
	})
	r.gate("[/wap2]", func() {
		regex := r.newRegex(52)
		w := r.context()
		if textEqual(w.Ver, "2") || textEqual(w.Ver, "3") || !textEqual(w.CSS, "") {
			r.set(regex, t("$2"), -1)
		} else {
			r.rich()
			r.set(regex, t(""), -1)
		}
	})
	r.gate("[/nologins]", func() {
		r.simple(53, func() legacy.Text {
			if textEqual(r.context().UserID, "0") {
				return t("$2")
			}
			return t("")
		})
	})
	r.gate("[/logins]", func() {
		r.simple(54, func() legacy.Text {
			if textEqual(r.context().UserID, "0") {
				return t("")
			}
			return t("$2")
		})
	})
	for _, e := range []struct {
		tag, html string
		n         int
	}{{"span", "span", 55}, {"p", "p", 56}, {"div5", "div", 57}, {"div4", "div", 58}, {"div3", "div", 59}, {"div2", "div", 60}, {"div1", "div", 61}} {
		e := e
		r.gate("[/"+e.tag+"]", func() {
			r.simple(e.n, func() legacy.Text {
				if r.rich() {
					return t("<" + e.html + ` class="$2">$3</` + e.html + ">")
				}
				return t("$3")
			})
		})
	}
	r.gate("[/table]", func() {
		for _, e := range []struct {
			n     int
			value string
		}{{62, "<td>$2</td>"}, {63, `<td class="$2">$3</td>`}, {64, "<tr>$2</tr>"}, {65, `<tr class="$2">$3</tr>`}, {66, "<table>$2</table>"}, {67, `<talbe class="$2">$3</table>`}} {
			e := e
			r.simple(e.n, func() legacy.Text { return t(e.value) })
		}
	})
	r.gate("[/div]", func() {
		r.simple(68, func() legacy.Text {
			if r.rich() {
				return t(`<div class="$2">$3</div>`)
			}
			return t("$3")
		})
	})
	return r.source, nil
}
