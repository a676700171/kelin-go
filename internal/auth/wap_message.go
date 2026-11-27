package auth

import (
	"errors"
	"html"
	"slices"
	"strconv"
	"strings"

	"kelin-go/internal/legacy"
)

// The three model references are opaque, shared original objects, not shortened
// DAL projections. Bind their accessors explicitly at the page boundary.
type WAPWMLContext struct {
	Site         any         `legacy:"siteVo"`
	User         any         `legacy:"userVo"`
	Class        any         `legacy:"classVo"`
	CityCode     legacy.Text `legacy:"cityCode"`
	IP           legacy.Text `legacy:"IP"`
	UA           legacy.Text `legacy:"UA"`
	Money        int64       `legacy:"money"`
	Experience   int64       `legacy:"expR"`
	Timer        legacy.Text `legacy:"timer"`
	ManagerLevel legacy.Text `legacy:"managerlvl"`
	GlobalDown   legacy.Text `legacy:"KL_PAGE_DOWN"`
	GlobalTop    legacy.Text `legacy:"KL_PAGE_TOP"`
	ShowLink     legacy.Text `legacy:"showlink"`
	Width        legacy.Text `legacy:"width"`
	MyUA         legacy.Text `legacy:"myua"`
	CS           legacy.Text `legacy:"cs"`
	Lang         legacy.Text `legacy:"lang"`
	DefaultLang  legacy.Text `legacy:"defaultLang"`
	URL          legacy.Text `legacy:"strUrl"`
	CSS          legacy.Text `legacy:"mycss"`
	HTTPStart    legacy.Text `legacy:"http_start"`
	SID          legacy.Text `legacy:"sid"`
	SID2         legacy.Text `legacy:"sid2"`
	ParentID     legacy.Text `legacy:"parentid"`
	ClassID      legacy.Text `legacy:"classid"`
	UserID       legacy.Text `legacy:"userid"`
	Nickname     legacy.Text `legacy:"nickname"`
	SiteUsername legacy.Text `legacy:"siteUserName"`
	SiteID       legacy.Text `legacy:"siteid"`
	Ver          legacy.Text `legacy:"ver"`
	SID1         legacy.Text `legacy:"sid1"`
	Title        legacy.Text `legacy:"title"`
	Parameter1   legacy.Text `legacy:"parameter1"`
	Parameter2   legacy.Text `legacy:"parameter2"`
	Parameter3   legacy.Text `legacy:"parameter3"`
	ID           int64       `legacy:"id"`
}

type WAPMessageState struct {
	Site, User, Class                  any
	Ver, Lang, CS, MyUA, Width         legacy.Text
	SiteID, ClassID, Nickname, UserID  legacy.Text
	SID, SID1, SID2, HTTPStart, IP, UA legacy.Text
	GlobalTop, GlobalDown              legacy.Text
	CSS                                *WAPCSSBuffer
	WML                                *WAPWMLContext
}

type WAPTextBuffer struct{ Text legacy.Text }

// Response is deliberately acquired before template conversion, and again
// before End. End's error must represent nonlocal termination, not login success.
type WAPMessageResponse interface {
	WriteObject(*WAPTextBuffer) error
	WriteString(legacy.Text) error
	End() error
}

type WAPMessageSteps struct {
	URL          func() (legacy.Text, error)
	URLtoWAP     func(legacy.Text) (legacy.Text, error)
	GetLang      func(legacy.Text) (legacy.Text, error)
	Top          func(legacy.Text, *WAPWMLContext) (*WAPTextBuffer, error)
	Down         func(*WAPWMLContext) (*WAPTextBuffer, error)
	ToWML        func(legacy.Text, *WAPWMLContext) (legacy.Text, error)
	List, View   func(legacy.Text) (legacy.Text, error)
	IndexOf      WAPCultureIndexOf
	Response     func() (WAPMessageResponse, error)
	SiteName     func(any) (legacy.Text, error)
	ManagerLevel func(any) (legacy.Text, error)
	// Never synthesize a CLR stack trace from a Go error. These unresolved
	// diagnostic boundaries are required even when the happy path is verified.
	ExceptionText func(error) (legacy.Text, error)
	Diagnose      func(legacy.Text) (legacy.Text, error)
	// Migration gaps are not original CLR exceptions. Let the owning adapter
	// identify them before the original diagnostic catch can write or terminate.
	IsPending func(error) bool
	// NativePasswordTargets is optional and used only by the password prompt.
	NativePasswordTargets *WAPNativePasswordTargets
	// Optional read-only instrumentation; it cannot change setter semantics.
	ObserveContext func(string)
}

var (
	ErrWAPMessagePending = errors.New("WAP message rendering dependencies are missing")
	ErrWAPMessageRange   = errors.New("original message Substring index out of range")
	ErrWAPMessageQuery   = errors.New("original password query array index out of range")
	ErrWAPMessageModel   = errors.New("original message dereferenced a null site model")
)

// ShowWAPTipInfo prepares/reuses wmlVo, renders with ShowWEB_list, and preserves
// the original outer catch and terminal Response.End. No HTTP route uses this
// until complete chrome, ToWML, culture search and diagnostics are bound.
func ShowWAPTipInfo(s *WAPMessageState, message, back legacy.Text, p WAPMessageSteps) error {
	return showWAPTipInfo(wapDetachedMessageFrame(s), message, back, p)
}

func showWAPTipInfo(s *wapMessageFrame, message, back legacy.Text, p WAPMessageSteps) error {
	if message == nil || len(message) == 0 {
		return nil
	}
	if s == nil || p.URL == nil || p.GetLang == nil || p.Top == nil || p.Down == nil || p.ToWML == nil || p.List == nil || p.IndexOf == nil || p.Response == nil || p.ManagerLevel == nil || p.SiteName == nil || p.ExceptionText == nil || p.Diagnose == nil {
		return ErrWAPMessagePending
	}
	if err := renderWAPTip(s, message, back, p); err != nil {
		if errors.Is(err, ErrWAPMessagePending) || p.IsPending != nil && p.IsPending(err) {
			return err
		}
		response, responseErr := p.Response()
		if responseErr != nil {
			return responseErr
		}
		text, diagnosticErr := p.ExceptionText(err)
		if diagnosticErr != nil {
			return diagnosticErr
		}
		diagnostic, diagnosticErr := p.Diagnose(text)
		if diagnosticErr != nil {
			return diagnosticErr
		}
		if err := response.WriteString(concatWAPGateText(legacy.TextFromString("\u53c2\u6570\u5f02\u5e38:"), diagnostic)); err != nil {
			return err
		}
	}
	response, err := p.Response()
	if err != nil {
		return err
	}
	return response.End()
}

func prepareWAPTipContext(s *wapMessageFrame, p WAPMessageSteps) error {
	observe := func(name string) {
		if p.ObserveContext != nil {
			p.ObserveContext(name)
		}
	}
	if *s.WML == nil {
		*s.WML = &WAPWMLContext{}
		observe("new")
	}
	w := *s.WML
	w.Site = s.Site()
	observe("set:siteVo")
	w.Class = s.Class()
	observe("set:classVo")
	w.User = s.User()
	observe("set:userVo")
	set := func(target *legacy.Text, value legacy.Text, name string) {
		*target = value
		observe("set:" + name)
	}
	set(&w.Ver, *s.Ver, "ver")
	set(&w.Lang, *s.Lang, "lang")
	set(&w.CS, *s.CS, "cs")
	set(&w.MyUA, *s.MyUA, "myua")
	set(&w.Width, *s.Width, "width")
	set(&w.DefaultLang, legacy.TextFromString("0"), "defaultLang")
	set(&w.SiteID, *s.SiteID, "siteid")
	set(&w.SiteUsername, legacy.Text{}, "siteUserName")
	set(&w.Nickname, *s.Nickname, "nickname")
	set(&w.UserID, *s.UserID, "userid")
	w.Money = 0
	observe("set:money")
	w.Experience = 0
	observe("set:expR")
	set(&w.ClassID, *s.ClassID, "classid")
	set(&w.ParentID, legacy.TextFromString("0"), "parentid")
	set(&w.SID, *s.SID, "sid")
	set(&w.HTTPStart, *s.HTTPStart, "http_start")
	set(&w.IP, *s.IP, "IP")
	set(&w.UA, *s.UA, "UA")
	css := legacy.Text{}
	if buffer := s.CSS(); buffer != nil {
		css = concatWAPGateText(buffer.Text)
	}
	set(&w.CSS, css, "mycss")
	url, err := p.URL()
	if err != nil {
		return err
	}
	set(&w.URL, url, "strUrl")
	set(&w.SID1, *s.SID1, "sid1")
	set(&w.SID2, *s.SID2, "sid2")
	set(&w.ShowLink, legacy.TextFromString("1"), "showlink")
	set(&w.GlobalTop, *s.GlobalTop, "KL_PAGE_TOP")
	set(&w.GlobalDown, *s.GlobalDown, "KL_PAGE_DOWN")
	set(&w.CityCode, legacy.Text{}, "cityCode")
	level := legacy.TextFromString("02")
	if user := s.User(); user != nil {
		level, err = p.ManagerLevel(user)
		if err != nil {
			return err
		}
	}
	set(&w.ManagerLevel, level, "managerlvl")
	return nil
}

func appendWAPBuffer(body *WAPTextBuffer, value *WAPTextBuffer) {
	if value != nil {
		body.Text = append(body.Text, value.Text...)
	}
}

func wapMessageTop(s *WAPMessageState, title string, p WAPMessageSteps) (*WAPTextBuffer, error) {
	return wapMessageFrameTop(wapDetachedMessageFrame(s), title, p)
}

func wapMessageFrameTop(s *wapMessageFrame, title string, p WAPMessageSteps) (*WAPTextBuffer, error) {
	if p.GetLang == nil {
		return nil, ErrWAPMessagePending
	}
	text, err := p.GetLang(legacy.TextFromString(title))
	if err != nil {
		return nil, err
	}
	if p.Top == nil {
		return nil, ErrWAPMessagePending
	}
	top, err := p.Top(text, *s.WML)
	if err != nil {
		return nil, err
	}
	body := &WAPTextBuffer{Text: legacy.Text{}}
	appendWAPBuffer(body, top)
	return body, nil
}

func renderWAPTip(s *wapMessageFrame, message, back legacy.Text, p WAPMessageSteps) error {
	if err := prepareWAPTipContext(s, p); err != nil {
		return err
	}
	body, err := wapMessageFrameTop(s, "\u63d0\u793a\u4fe1\u606f|\u63d0\u793a\u4fe1\u606f|show Tip", p)
	if err != nil {
		return err
	}
	appendText := func(parts ...legacy.Text) { body.Text = append(body.Text, concatWAPGateText(parts...)...) }
	appendString := func(value string) { appendText(legacy.TextFromString(value)) }
	wml := textEqual(*s.Ver, "1")
	if wml {
		appendString("<p>")
	} else {
		tips, err := p.GetLang(legacy.TextFromString("\u6e29\u99a8\u63d0\u793a\uff1a|\u6e29\u99a8\u63d0\u793a\uff1a|Tips:"))
		if err != nil {
			return err
		}
		appendText(legacy.TextFromString(`<div class="title">`), tips, legacy.TextFromString(`</div><div class="tip">`))
	}
	converted, err := p.ToWML(message, *s.WML)
	if err != nil {
		return err
	}
	appendText(converted)
	if !textEqual(back, "") {
		prefix := concatWAPGateText(legacy.TextFromString(` <a href="`), *s.HTTPStart, back, legacy.TextFromString("&amp;sid="), *s.SID1, *s.SID2, legacy.TextFromString(`">`))
		label, err := p.GetLang(legacy.TextFromString("\u8fd4\u56de|\u8fd4\u56de|back"))
		if err != nil {
			return err
		}
		appendText(prefix, label, legacy.TextFromString("</a>"))
	}
	if !wml {
		appendString("</div>")
	}
	if !textEqual(*s.SiteID, "") {
		prefix := concatWAPGateText(*s.HTTPStart, legacy.TextFromString("wapindex.aspx?siteid="), *s.SiteID, legacy.TextFromString("&amp;sid="), *s.SID1, *s.SID2, legacy.TextFromString(`">`))
		label, err := p.GetLang(legacy.TextFromString("\u8fd4\u56de\u9996\u9875|\u8fd4\u56de\u9996\u9801|back Index"))
		if err != nil {
			return err
		}
		if wml {
			appendString(`<br/><a href="`)
		} else {
			appendString(`<div class="mylink"><a href="`)
		}
		appendText(prefix, label)
		if wml {
			appendString("</a></p>")
		} else {
			appendString("</a></div>")
		}
	}
	template, err := p.List(*s.ClassID)
	if err != nil {
		return err
	}
	if textEqual(template, "") {
		return writeWAPMessageFrameBody(s, body, p)
	}
	view, err := wapMessageView(body.Text, p.IndexOf)
	if err != nil {
		return err
	}
	response, err := p.Response()
	if err != nil {
		return err
	}
	if template == nil {
		return legacy.ErrCLRNullString
	}
	output := replaceWAPMessageText(template, "[view]", view)
	if s.Site() == nil {
		return ErrWAPMessageModel
	}
	name, err := p.SiteName(s.Site())
	if err != nil {
		return err
	}
	return response.WriteString(replaceWAPMessageText(output, "[classname]", name))
}

func writeWAPMessageBody(s *WAPMessageState, body *WAPTextBuffer, p WAPMessageSteps) error {
	return writeWAPMessageFrameBody(wapDetachedMessageFrame(s), body, p)
}

func writeWAPMessageFrameBody(s *wapMessageFrame, body *WAPTextBuffer, p WAPMessageSteps) error {
	if p.Down == nil {
		return ErrWAPMessagePending
	}
	down, err := p.Down(*s.WML)
	if err != nil {
		return err
	}
	appendWAPBuffer(body, down)
	if p.Response == nil {
		return ErrWAPMessagePending
	}
	response, err := p.Response()
	if err != nil {
		return err
	}
	return response.WriteObject(body)
}

func wapMessageView(body legacy.Text, indexOf WAPCultureIndexOf) (legacy.Text, error) {
	index, err := indexOf(body, legacy.TextFromString(`<div class="title">`))
	if err != nil {
		return nil, err
	}
	if index < 0 || index > len(body) {
		return nil, ErrWAPMessageRange
	}
	return concatWAPGateText(body[index:]), nil
}

func replaceWAPMessageText(source legacy.Text, pattern string, value legacy.Text) legacy.Text {
	find := legacy.TextFromString(pattern)
	out := make(legacy.Text, 0, len(source))
	for i := 0; i < len(source); {
		if i+len(find) <= len(source) && slices.Equal(source[i:i+len(find)], find) {
			out = append(out, value...)
			i += len(find)
		} else {
			out = append(out, source[i])
			i++
		}
	}
	return out
}

// ShowWAPNeedPassword does not prepare wmlVo. The HTML TIP is appended raw,
// only the assembled nonempty view template is passed through ToWML, and
// [classname] is NOT replaced. Only the hidden-field loop swallows errors.
func ShowWAPNeedPassword(s *WAPMessageState, tip, back legacy.Text, p WAPMessageSteps) error {
	return showWAPNeedPassword(wapDetachedMessageFrame(s), tip, back, p)
}

type WAPNativePasswordTargets struct {
	submit, home, site, class string
	recordID, page            string
}

func NewWAPNativePasswordTargets(submit, home string, site, class int64) (*WAPNativePasswordTargets, error) {
	if !wapNativePasswordPath(submit) || (home != "/" && !wapNativePasswordPath(home)) || site <= 0 || class < 0 {
		return nil, ErrWAPMessageQuery
	}
	return &WAPNativePasswordTargets{submit: submit, home: home, site: strconv.FormatInt(site, 10), class: strconv.FormatInt(class, 10)}, nil
}

// Record targets restore only the read context after a password prompt.
func NewWAPNativePasswordRecordTargets(submit, home string, site, class, id, page int64) (*WAPNativePasswordTargets, error) {
	if id <= 0 || page <= 0 {
		return nil, ErrWAPMessageQuery
	}
	targets, err := NewWAPNativePasswordTargets(submit, home, site, class)
	if err != nil {
		return nil, err
	}
	targets.recordID = strconv.FormatInt(id, 10)
	targets.page = strconv.FormatInt(page, 10)
	return targets, nil
}

func wapNativePasswordPath(path string) bool {
	name, htmlPath := strings.CutSuffix(path, ".html")
	name, rooted := strings.CutPrefix(name, "/")
	if !htmlPath || !rooted {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if part == "" {
			return false
		}
		for _, r := range part {
			if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' || r == '-') {
				return false
			}
		}
	}
	return true
}

func (n *WAPNativePasswordTargets) SubmitURL() legacy.Text {
	target := n.submit + "?siteid=" + n.site + "&classid=" + n.class
	if n.recordID != "" {
		target += "&id=" + n.recordID + "&page=" + n.page
	}
	return legacy.TextFromString(target)
}

func showWAPNeedPassword(s *wapMessageFrame, tip, back legacy.Text, p WAPMessageSteps) error {
	if s == nil {
		return ErrWAPMessagePending
	}
	native := p.NativePasswordTargets
	if native == nil {
		if back == nil {
			return legacy.ErrCLRNullString
		}
		back = back.Replace("needpassword=", "n=")
		if p.URLtoWAP == nil {
			return ErrWAPMessagePending
		}
		var err error
		back, err = p.URLtoWAP(back)
		if err != nil {
			return err
		}
	} else if native.submit == "" {
		return ErrWAPMessageQuery
	}
	body, err := wapMessageFrameTop(s, "\u8bf7\u8f93\u5165\u5bc6\u7801|\u8bf7\u8f93\u5165\u5bc6\u7801|show my password", p)
	if err != nil {
		return err
	}
	appendText := func(parts ...legacy.Text) { body.Text = append(body.Text, concatWAPGateText(parts...)...) }
	appendString := func(value string) { appendText(legacy.TextFromString(value)) }
	sid := func() legacy.Text {
		if native == nil {
			return *s.SID
		}
		return legacy.TextFromString(html.EscapeString(s.SID.String()))
	}
	wml := textEqual(*s.Ver, "1")
	if wml {
		appendText(legacy.TextFromString("<p>"), tip, legacy.TextFromString("\u8f93\u5165\u5bc6\u7801:<br/><input type=\"password\" name=\"needpassword\"/><br/>"))
		target := func() legacy.Text {
			if native == nil {
				return concatWAPGateText(*s.HTTPStart, back)
			}
			return native.SubmitURL().Replace("&", "&amp;")
		}()
		appendText(legacy.TextFromString(`<anchor><go href="`), target, legacy.TextFromString(`" method="post" accept-charset="utf-8"><postfield name="needpassword" value="$(needpassword)" /><postfield name="sid" value="`), sid(), legacy.TextFromString(`" />`))
		if native != nil && native.recordID != "" {
			appendString(`<postfield name="id" value="` + native.recordID + `" /><postfield name="page" value="` + native.page + `" />`)
		}
		goLabel, err := p.GetLang(legacy.TextFromString("\u786e\u5b9a|\u786e\u5b9a|GO"))
		if err != nil {
			return err
		}
		appendText(legacy.TextFromString("</go>"), goLabel, legacy.TextFromString(`</anchor><br/><a href="`))
	} else {
		tips, err := p.GetLang(legacy.TextFromString("\u6e29\u99a8\u63d0\u793a\uff1a|\u6e29\u99a8\u63d0\u793a\uff1a|Tips:"))
		if err != nil {
			return err
		}
		appendText(legacy.TextFromString(`<div class="title">`), tips, legacy.TextFromString(`</div><div class="tip">`), tip, legacy.TextFromString(`</div><div class="subtitle">`))
		input := "\u8f93\u5165\u5bc6\u7801:<br/><input type=\"password\" name=\"needpassword\" value=\"\"/><br/>"
		if native != nil {
			appendString(`<form name="go" action="` + native.submit + `" method="post">` + input +
				`<input type="hidden" name="siteid" value="` + native.site + `" /><input type="hidden" name="classid" value="` + native.class + `" />`)
			if native.recordID != "" {
				appendString(`<input type="hidden" name="id" value="` + native.recordID + `" /><input type="hidden" name="page" value="` + native.page + `" />`)
			}
		} else {
			if back == nil {
				return legacy.ErrCLRNullString
			}
			parts := splitUnits(back.Replace("&amp;", "&"), '?')
			if len(parts) < 2 {
				return ErrWAPMessageQuery
			}
			appendText(legacy.TextFromString(`<form name="go" action="`), *s.HTTPStart, parts[0], legacy.TextFromString(`" method="post">`))
			appendString(input)
			for _, item := range splitUnits(parts[1], '&') {
				pair := splitUnits(item, '=')
				if len(pair) < 2 {
					break
				}
				appendText(legacy.TextFromString(`<input type="hidden" name="`), pair[0], legacy.TextFromString(`" value="`), pair[1], legacy.TextFromString(`" />`))
			}
		}
		appendText(legacy.TextFromString(`<input type="hidden" name="sid" value="`), sid(), legacy.TextFromString("\" /><input type=\"submit\" name=\"go\" value=\"\u786e\u5b9a\"/></form></div><div class=\"mylink\"><a href=\""))
	}
	// C# loads these concat operands before GetLang, which may mutate the page.
	var homePrefix legacy.Text
	if native == nil {
		homePrefix = concatWAPGateText(*s.HTTPStart, legacy.TextFromString("wapindex.aspx?siteid="), *s.SiteID, legacy.TextFromString("&amp;sid="), *s.SID1, *s.SID2, legacy.TextFromString(`">`))
	} else {
		homePrefix = legacy.TextFromString(native.home + "?siteid=" + native.site + `&amp;classid=0">`)
	}
	home, err := p.GetLang(legacy.TextFromString("\u8fd4\u56de\u9996\u9875|\u8fd4\u56de\u9996\u9801|back Index"))
	if err != nil {
		return err
	}
	appendText(homePrefix, home)
	if wml {
		appendString("</a></p>")
	} else {
		appendString("</a></div>")
	}
	if p.View == nil {
		return ErrWAPMessagePending
	}
	template, err := p.View(*s.ClassID)
	if err != nil {
		return err
	}
	if textEqual(template, "") {
		err = writeWAPMessageFrameBody(s, body, p)
	} else {
		if p.IndexOf == nil {
			return ErrWAPMessagePending
		}
		var view legacy.Text
		view, err = wapMessageView(body.Text, p.IndexOf)
		if err == nil {
			if p.Response == nil {
				return ErrWAPMessagePending
			}
			var response WAPMessageResponse
			response, err = p.Response()
			if err == nil {
				if template == nil {
					err = legacy.ErrCLRNullString
				} else {
					if p.ToWML == nil {
						return ErrWAPMessagePending
					}
					var output legacy.Text
					output, err = p.ToWML(replaceWAPMessageText(template, "[view]", view), *s.WML)
					if err == nil {
						err = response.WriteString(output)
					}
				}
			}
		}
	}
	if err != nil {
		return err
	}
	if p.Response == nil {
		return ErrWAPMessagePending
	}
	response, err := p.Response()
	if err != nil {
		return err
	}
	return response.End()
}
