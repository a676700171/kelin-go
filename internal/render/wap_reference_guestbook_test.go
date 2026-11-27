package render

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type guestbookRenderFixture struct {
	s         *auth.WAPReferenceGuestbookState
	p         WAPReferenceGuestbookRenderSteps
	out       legacy.Text
	converted []legacy.Text
	events    []string
	before    func(string) error
	web       legacy.Text
	manager   bool
	check     int64
}

func newGuestbookRenderFixture(ver string) *guestbookRenderFixture {
	x := legacy.TextFromString
	f := &guestbookRenderFixture{web: x(""), check: 1}
	f.s = auth.NewWAPReferenceGuestbookState(x("saved"), x("12"), x("20"))
	s := f.s
	s.Ver, s.Lang, s.SiteID, s.ClassID, s.UserID, s.ToUserID = x(ver), x("cn"), x("1000"), x("9"), x("42"), x("73")
	s.HTTPStart, s.SID, s.R, s.Face, s.ERROR = x("/h/"), x("SID"), x("r7"), x("face"), x("<ERROR>")
	s.WML = &auth.WAPWMLContext{}
	s.Class = &auth.WAPClassModel{Position: x("right")}
	s.Site, s.User = &struct{ name string }{"site"}, &struct{ name string }{"user"}
	s.LinkTOP, s.LinkURL = x("<PAGE_TOP>"), x("<PAGE_BOTTOM>")
	s.PageSize, s.CurrentPage, s.Total = 10, 3, 24
	visit := func(name string) error {
		f.events = append(f.events, name)
		if f.before != nil {
			return f.before(name)
		}
		return nil
	}
	context := func(w *auth.WAPWMLContext) error {
		if w != s.WML {
			return errors.New("wrong WML frame")
		}
		return nil
	}
	f.p = WAPReferenceGuestbookRenderSteps{
		WAPBookLockRenderSteps: WAPBookLockRenderSteps{
			GetLang: func(v legacy.Text) (legacy.Text, error) {
				if err := visit("lang:" + v.String()); err != nil {
					return nil, err
				}
				return x(strings.Split(v.String(), "|")[0]), nil
			},
			Top: func(_ legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
				if err := visit("top"); err != nil {
					return nil, err
				}
				return x("<TOP>"), context(w)
			},
			Down: func(w *auth.WAPWMLContext) (legacy.Text, error) {
				if err := visit("down"); err != nil {
					return nil, err
				}
				return x("<DOWN>"), context(w)
			},
			WEB: func(class legacy.Text) (legacy.Text, error) {
				if err := visit("web:" + class.String()); err != nil {
					return nil, err
				}
				return slices.Clone(f.web), nil
			},
			Convert: func(v legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
				if err := visit("convert"); err != nil {
					return nil, err
				}
				f.converted = append(f.converted, slices.Clone(v))
				return append(append(x("C{"), v...), '}'), context(w)
			},
			Response: func() (func(legacy.Text) error, error) {
				if err := visit("response"); err != nil {
					return nil, err
				}
				return func(v legacy.Text) error {
					if err := visit("write"); err != nil {
						return err
					}
					f.out = append(f.out, v...)
					return nil
				}, nil
			},
			Clear: func() error {
				if err := visit("clear"); err != nil {
					return err
				}
				f.out = legacy.Text{}
				return nil
			},
			End: func() error { return visit("end") },
		},
		ModelText: func(model any, field string) (legacy.Text, error) {
			if err := visit("text:" + field); err != nil {
				return nil, err
			}
			if model == s.User && field == "managerlvl" {
				return x("07"), nil
			}
			if model != s.Class || field != "position" {
				return nil, errors.New("wrong class accessor")
			}
			return slices.Clone(s.Class.Position), nil
		},
		ModelNumber: func(model any, field string) (int64, error) {
			if err := visit("number:" + field); err != nil {
				return 0, err
			}
			switch field {
			case "isCheck":
				if model != s.Site {
					return 0, errors.New("wrong site")
				}
				return f.check, nil
			}
			return 0, errors.New("wrong number accessor")
		},
		IsUserManager: func(user, level, scope legacy.Text) (bool, error) {
			if err := visit("manager:" + user.String()); err != nil {
				return false, err
			}
			if level.String() != "07" || scope == nil || len(scope) != 0 {
				return false, errors.New("wrong manager args")
			}
			return f.manager, nil
		},
		GetGuestbookActionToken: func() (legacy.Text, error) {
			if err := visit("token"); err != nil {
				return nil, err
			}
			return x("TOKEN"), nil
		},
		GetVS: func(w *auth.WAPWMLContext) (legacy.Text, error) {
			if err := visit("vs"); err != nil {
				return nil, err
			}
			return x("<VS>"), context(w)
		},
	}
	return f
}

func guestbookRenderRows() []*auth.WAPReferenceGuestbookItem {
	x := legacy.TextFromString
	return []*auth.WAPReferenceGuestbookItem{{ID: 11, UserID: 42, FromUserID: 88, Content: x("<b>first raw</b>")}, {ID: 12, UserID: 73, FromUserID: 42, Content: x("second&raw")}}
}

// Independent complete-body oracle transcribed from the pinned second ASPX.
// It deliberately does not use production renderer helpers or its output.
func guestbookSourceBody(f *guestbookRenderFixture, override bool) string {
	s := f.s
	wml := s.Ver.String() == "1"
	var b strings.Builder
	put := func(v ...string) {
		for _, part := range v {
			b.WriteString(part)
		}
	}
	put(s.StrHTML.String())
	if wml {
		put("<p align=\"", s.Class.Position.String(), "\">")
	} else {
		put("<div class=\"subtitle\">\u7559\u8a00\u677f</div>")
	}
	put(s.ERROR.String())
	info := s.INFO.String()
	if !wml && info != "" {
		put("<div class=\"tip\">")
	}
	switch info {
	case "OK":
		put("<b>\u7559\u8a00\u6210\u529f\uff01</b><br/> ")
		if f.check == 1 {
			put("<b>\u5ba1\u6838\u540e\u663e\u793a\uff01</b> <br/>")
		}
	case "NULL":
		put("<b>\u7559\u8a00\u5185\u5bb9\u4e0d\u80fd\u4e3a\u7a7a\uff01</b><br/>")
	case "REPEAT":
		put("<b>\u8bf7\u4e0d\u8981\u53d1\u91cd\u590d\u5185\u5bb9\uff01</b><br/>")
	case "WAITING":
		put("<b>\u8bf7\u518d\u8fc7", s.CheckIPTime.String(), "\u79d2\u540e\u64cd\u4f5c\uff01</b><br/>")
	case "MAX":
		put("<b>\u62b1\u6b49\uff0c\u60a8\u5df2\u8d85\u8fc7\u4e00\u5929\u7559\u8a00\u603b\u6570", s.CheckZoneReCount.String(), "\u6761\u4e86\uff0c\u8bf7\u660e\u5929\u518d\u6765\uff01</b><br/>")
	case "LOCK":
		put("<b>\u62b1\u6b49\uff0c\u60a8\u5df2\u7ecf\u88ab\u52a0\u5165\u9ed1\u540d\u5355\uff0c\u8bf7\u6ce8\u610f\u53d1\u5e16\u89c4\u5219\uff01</b><br/>")
	}
	if !wml && info != "" {
		put("</div>")
	}
	h, site, class, target, ot, r, face := s.HTTPStart.String(), s.SiteID.String(), s.ClassID.String(), s.ToUserID.String(), s.OT.String(), s.R.String(), s.Face.String()
	page := fmt.Sprint(s.CurrentPage)
	back := func() {
		put("<a href=\"", h, "bbs/userinfo.aspx?siteid=", site, "&amp;classid=", class, "&amp;touserid=", target, "\">\u8fd4\u56de\u4e0a\u7ea7</a> ")
	}
	order := func(kind string) {
		label := "\u6309\u6700\u65b0\u56de\u590d"
		if kind == "1" {
			label = "\u6309\u6700\u65e9\u56de\u590d"
		}
		put("href=\"", h, "bbs/userguessbook.aspx?action=class&amp;siteid=", site, "&amp;classid=", class, "&amp;page=", page, "&amp;touserid=", target, "&amp;ot=", kind, "&amp;go=", r, "\">", label, "</a> ")
	}
	if wml {
		back()
		put("<a ")
		if ot == "1" {
			order("0")
		} else {
			order("1")
		}
		put("<br/>")
	} else {
		put("<div class=\"content\"><form name=\"f\" action=\"", h, "bbs/userguessbook.aspx\" method=\"post\">")
	}
	put("<a href=\"", h, "bbs/userguessbook_pic.aspx?action=class&amp;siteid=", site, "&amp;classid=", class, "&amp;page=", page, "&amp;touserid=", target, "&amp;ot=", ot, "&amp;go=", r, "\"><img src=\"", h, "bbs/face/", face, ".gif\" alt=\"\u8868\u60c5\"/></a>")
	if wml {
		put("<input emptyok=\"true\" name=\"con", r, "tent\" value=\"\" maxlength=\"300\"/><br/><anchor><go href=\"", h, "bbs/userguessbook.aspx\" method=\"post\" accept-charset=\"utf-8\">")
	} else {
		put("<textarea name=\"content\" maxlength=\"1000\" rows=\"5\" class=\"KL_textarea\" style=\"width:100%\"></textarea><br/>")
	}
	field := func(name, value string) {
		if wml {
			put("<postfield name=\"", name, "\" value=\"", value, "\"/>")
		} else {
			put("<input type=\"hidden\" name=\"", name, "\" value=\"", value, "\"/>")
		}
	}
	field("action", "add")
	field("actiontoken", "TOKEN")
	field("touserid", target)
	field("siteid", site)
	if wml {
		field("content", "$(con"+r+"tent)")
	}
	field("face", face)
	field("classid", class)
	field("sid", s.SID.String())
	if wml {
		put("</go>\u6211\u8981\u7559\u8a00</anchor> <br/>", s.LinkTOP.String())
	} else {
		put("<input type=\"submit\" class=\"btn\" name=\"g\" value=\"\u6211\u8981\u7559\u8a00\"/></form></div><div class=\"btBox\"><div class=\"bt2\"><a ")
		if ot != "1" {
			put("class=\"btSelect\" ")
		}
		order("0")
		put("<a ")
		if ot == "1" {
			put("class=\"btSelect\" ")
		}
		order("1")
		put("</div></div><!--listS-->")
	}
	kk := s.KK + (s.CurrentPage-1)*s.PageSize - 1
	for i, item := range s.List {
		if !wml {
			put(fmt.Sprintf("<div class=\"line%d\">", i%2+1))
		}
		floor := s.Total - kk
		if ot == "1" {
			floor = kk + 1
		}
		put("[", fmt.Sprint(floor), "\u697c]")
		if !wml {
			put(" ")
		}
		put("[<a href=\"", h, "bbs/userguessbook_re.aspx?action=go&amp;siteid=", site, "&amp;classid=", class, "&amp;touserid=", target, "&amp;page=", page, "&amp;reid=", fmt.Sprint(item.ID), "&amp;ot=", ot, "\">\u56de</a>]")
		if s.UserID.String() == fmt.Sprint(item.UserID) || f.manager {
			put("[<a href=\"", h, "bbs/userguessbook_del.aspx?action=go&amp;siteid=", site, "&amp;classid=", class, "&amp;page=", page, "&amp;reid=", fmt.Sprint(item.ID), "&amp;touserid=", target, "&amp;ot=", ot, "\">\u5220</a>]")
		}
		put(item.Content.String())
		if wml {
			put("<br/>----------<br/>")
		} else {
			put("</div>")
		}
		kk++
	}
	if s.List == nil {
		if wml {
			put("\u6682\u65e0\u7559\u8a00\u8bb0\u5f55\uff01<br/>")
		} else {
			put("<div class=\"tip\">\u6682\u65e0\u7559\u8a00\u8bb0\u5f55\uff01</div>")
		}
	}
	if !wml {
		put("<!--listE-->")
	}
	put(s.LinkURL.String())
	if override && !wml {
		return b.String()
	}
	if !wml {
		put("<div class=\"btBox\"><div class=\"bt2\">")
	}
	back()
	put("<a href=\"", h, "myfile.aspx?siteid=", site, "&amp;classid=", class, "\">\u6211\u7684\u5730\u76d8</a>")
	if wml {
		put("<VS></p>")
	} else {
		put("</div></div>")
	}
	return b.String()
}

func TestWAPReferenceGuestbookRenderCompleteSourceBodies(t *testing.T) {
	for _, ver := range []string{"1", "4"} {
		for _, ot := range []string{"0", "1"} {
			for _, info := range []string{"", "OK", "NULL", "REPEAT", "WAITING", "MAX", "LOCK", "unknown"} {
				for _, kind := range []string{"nil", "empty", "rows"} {
					t.Run(ver+"/"+ot+"/"+info+"/"+kind, func(t *testing.T) {
						f := newGuestbookRenderFixture(ver)
						f.s.OT = legacy.TextFromString(ot)
						f.s.INFO = legacy.TextFromString(info)
						if kind == "empty" {
							f.s.List = []*auth.WAPReferenceGuestbookItem{}
						} else if kind == "rows" {
							f.s.List = guestbookRenderRows()
						}
						body := guestbookSourceBody(f, false)
						want := "<TOP>C{" + body + "}<DOWN>\r\n"
						ended, err := RenderWAPReferenceGuestbook(f.s, f.p)
						if err != nil || ended || f.out.String() != want || f.s.StrHTML.String() != body || len(f.converted) != 1 || f.converted[0].String() != body {
							t.Fatalf("complete source mismatch: ended=%v err=%v\ngot=%q\nwant=%q", ended, err, f.out.String(), want)
						}
						if got, err := friendListRenderSIDLink(f.out.String()); err != nil || got != "" {
							t.Fatal("SID escaped into ordinary href", got, err)
						}
						if !slices.Equal(f.events[:4], []string{"response", "lang:\u7559\u8a00\u677f|\u7559\u8a00\u677f|GuessBook", "top", "write"}) {
							t.Fatal("Top preceded by literal/body", f.events)
						}
					})
				}
			}
		}
	}
}

func TestWAPReferenceGuestbookRenderOwnerAndManagerShortCircuit(t *testing.T) {
	for _, ver := range []string{"1", "4"} {
		for _, manager := range []bool{false, true} {
			f := newGuestbookRenderFixture(ver)
			f.s.List = guestbookRenderRows()
			f.manager = manager
			body := guestbookSourceBody(f, false)
			ended, err := RenderWAPReferenceGuestbook(f.s, f.p)
			if err != nil || ended || f.s.StrHTML.String() != body {
				t.Fatal(err, ended)
			}
			if strings.Count(strings.Join(f.events, "|"), "text:managerlvl") != 1 || strings.Count(strings.Join(f.events, "|"), "manager:42") != 1 {
				t.Fatal("owner did not short-circuit or author admitted", f.events)
			}
			want := 1
			if manager {
				want = 2
			}
			if strings.Count(body, "userguessbook_del.aspx") != want {
				t.Fatal(body)
			}
		}
	}
}

func TestWAPReferenceGuestbookRenderWEBReplacementBeforeConversion(t *testing.T) {
	for _, web := range []string{"X[view]Y[view]Z", "plain", " "} {
		f := newGuestbookRenderFixture("4")
		f.web = legacy.TextFromString(web)
		f.s.List = guestbookRenderRows()
		body := guestbookSourceBody(f, true)
		replaced := strings.ReplaceAll(web, "[view]", body)
		ended, err := RenderWAPReferenceGuestbook(f.s, f.p)
		if err != nil || !ended || f.out.String() != "C{"+replaced+"}" || f.s.StrHTML.String() != body || len(f.converted) != 1 || f.converted[0].String() != replaced {
			t.Fatal(err, ended, f.out.String())
		}
		for _, event := range f.events {
			if event == "down" || event == "vs" {
				t.Fatal("WEB reached footer", f.events)
			}
		}
		want := []string{"response", "clear", "response", "convert", "write", "response", "end"}
		if !slices.Equal(f.events[len(f.events)-len(want):], want) {
			t.Fatal(f.events)
		}
	}
	f := newGuestbookRenderFixture("1")
	f.web = legacy.TextFromString("WEB[view]")
	if ended, err := RenderWAPReferenceGuestbook(f.s, f.p); err != nil || ended {
		t.Fatal(err, ended)
	}
	for _, e := range f.events {
		if strings.HasPrefix(e, "web:") {
			t.Fatal("WML reached WEB")
		}
	}
}

func TestWAPReferenceGuestbookRenderLiveReadsAndRawUTF16(t *testing.T) {
	f := newGuestbookRenderFixture("4")
	f.s.List = guestbookRenderRows()
	f.manager = true
	raw := legacy.Text{0xd800, '&', '<', 0xdc00}
	f.s.List[1].Content = raw
	f.before = func(name string) error {
		if name == "token" {
			f.s.ToUserID = legacy.TextFromString("99")
			f.s.ClassID = legacy.TextFromString("8")
		}
		if name == "manager:42" {
			f.s.List[1].ID = 123
		}
		return nil
	}
	if ended, err := RenderWAPReferenceGuestbook(f.s, f.p); err != nil || ended {
		t.Fatal(err, ended)
	}
	body := f.s.StrHTML.String()
	if !strings.Contains(body, "name=\"touserid\" value=\"99\"") || !strings.Contains(body, "name=\"classid\" value=\"8\"") || !slices.Contains(f.events, "web:8") {
		t.Fatal("token-side fields were snapshotted", body, f.events)
	}
	if !strings.Contains(body, "&amp;reid=12&amp;ot=0\">\u56de</a>") || !strings.Contains(body, "&amp;reid=123&amp;touserid=99") {
		t.Fatal("row ID was not reread after manager callback", body)
	}
	if len(f.converted) != 1 || !slices.Equal(f.converted[0], f.s.StrHTML) {
		t.Fatal("raw UTF16 conversion input changed")
	}
	if !slices.ContainsFunc(f.converted[0], func(v uint16) bool { return v == 0xd800 }) || !slices.ContainsFunc(f.converted[0], func(v uint16) bool { return v == 0xdc00 }) {
		t.Fatal("surrogates lost")
	}
	f = newGuestbookRenderFixture("1")
	f.s.StrHTML = legacy.TextFromString("PREEXISTING")
	f.s.INFO = legacy.TextFromString("OK")
	f.before = func(name string) error {
		if name == "number:isCheck" {
			f.s.INFO = legacy.TextFromString("")
		}
		return nil
	}
	if _, err := RenderWAPReferenceGuestbook(f.s, f.p); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(f.s.StrHTML.String(), "PREEXISTING<p") || !strings.Contains(f.s.StrHTML.String(), "\u5ba1\u6838\u540e\u663e\u793a") {
		t.Fatal("builder cleared or model result ignored")
	}
}

func TestWAPReferenceGuestbookRenderFailureAtEveryCallback(t *testing.T) {
	for _, mode := range []string{"wml", "html", "web"} {
		makeFixture := func() *guestbookRenderFixture {
			ver := "4"
			if mode == "wml" {
				ver = "1"
			}
			f := newGuestbookRenderFixture(ver)
			f.s.INFO = legacy.TextFromString("OK")
			f.s.List = guestbookRenderRows()
			if mode == "web" {
				f.web = legacy.TextFromString("X[view]Y")
			}
			return f
		}
		baseline := makeFixture()
		if _, err := RenderWAPReferenceGuestbook(baseline.s, baseline.p); err != nil {
			t.Fatal(err)
		}
		for failure := range baseline.events {
			t.Run(fmt.Sprintf("%s/%d/%s", mode, failure, baseline.events[failure]), func(t *testing.T) {
				f := makeFixture()
				sentinel := errors.New("guestbook callback failure")
				n := 0
				f.before = func(string) error {
					at := n
					n++
					if at == failure {
						return sentinel
					}
					return nil
				}
				_, err := RenderWAPReferenceGuestbook(f.s, f.p)
				if err != sentinel || !slices.Equal(f.events, baseline.events[:failure+1]) {
					t.Fatal("failed callback did not stop", err, f.events)
				}
			})
		}
	}
}

func TestWAPReferenceGuestbookRenderNullAndMissingReachedDependencies(t *testing.T) {
	for _, s := range []*auth.WAPReferenceGuestbookState{nil, {}, {WAPLoadBodyState: &auth.WAPLoadBodyState{}}} {
		if _, err := RenderWAPReferenceGuestbook(s, WAPReferenceGuestbookRenderSteps{}); err == nil {
			t.Fatal("null frame admitted")
		}
	}
	for _, tc := range []struct {
		name string
		edit func(*guestbookRenderFixture)
	}{
		{"Top", func(f *guestbookRenderFixture) { f.p.Top = nil }},
		{"Convert", func(f *guestbookRenderFixture) { f.p.Convert = nil }},
		{"Down", func(f *guestbookRenderFixture) { f.p.Down = nil }},
		{"WEB", func(f *guestbookRenderFixture) { f.p.WEB = nil }},
		{"Token", func(f *guestbookRenderFixture) { f.p.GetGuestbookActionToken = nil }},
		{"Number", func(f *guestbookRenderFixture) { f.s.INFO = legacy.TextFromString("OK"); f.p.ModelNumber = nil }},
		{"Manager", func(f *guestbookRenderFixture) { f.s.List = guestbookRenderRows(); f.p.IsUserManager = nil }},
		{"NilRow", func(f *guestbookRenderFixture) { f.s.List = []*auth.WAPReferenceGuestbookItem{nil} }},
		{"NullSite", func(f *guestbookRenderFixture) { f.s.INFO = legacy.TextFromString("OK"); f.s.Site = nil }},
		{"NullUser", func(f *guestbookRenderFixture) {
			f.s.List = guestbookRenderRows()
			f.s.User = (*auth.WAPUserModel)(nil)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newGuestbookRenderFixture("4")
			tc.edit(f)
			if _, err := RenderWAPReferenceGuestbook(f.s, f.p); err == nil {
				t.Fatal("missing dependency admitted")
			}
		})
	}
	for _, tc := range []struct {
		name string
		edit func(*guestbookRenderFixture)
	}{
		{"class", func(f *guestbookRenderFixture) { f.s.Class = nil }},
		{"ModelText", func(f *guestbookRenderFixture) { f.p.ModelText = nil }},
		{"VS", func(f *guestbookRenderFixture) { f.p.GetVS = nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newGuestbookRenderFixture("1")
			tc.edit(f)
			if _, err := RenderWAPReferenceGuestbook(f.s, f.p); err == nil {
				t.Fatal("missing WML dependency admitted")
			}
		})
	}
	// Site/user are not touched for non-OK empty HTML lists; class text is WML-only.
	f := newGuestbookRenderFixture("4")
	f.s.Site, f.s.User, f.s.Class = nil, nil, nil
	f.p.ModelNumber, f.p.ModelText, f.p.IsUserManager = nil, nil, nil
	if _, err := RenderWAPReferenceGuestbook(f.s, f.p); err != nil {
		t.Fatal("unreached model dependency required", err)
	}
}

func TestWAPReferenceGuestbookRenderWEBMissingClearEndAndNullResponse(t *testing.T) {
	for _, missing := range []string{"clear", "end"} {
		f := newGuestbookRenderFixture("4")
		f.web = legacy.TextFromString("WEB[view]")
		if missing == "clear" {
			f.p.Clear = nil
		} else {
			f.p.End = nil
		}
		if _, err := RenderWAPReferenceGuestbook(f.s, f.p); !errors.Is(err, auth.ErrWAPReferenceGuestbookPending) {
			t.Fatal(missing, err)
		}
	}
	f := newGuestbookRenderFixture("4")
	f.p.Response = func() (func(legacy.Text) error, error) { return nil, nil }
	_, err := RenderWAPReferenceGuestbook(f.s, f.p)
	var null *WAPPersonalRenderError
	if !errors.As(err, &null) || null.Kind != "System.NullReferenceException" || !slices.Equal(f.events, []string{"lang:\u7559\u8a00\u677f|\u7559\u8a00\u677f|GuessBook", "top"}) {
		t.Fatal("null response skipped argument evaluation", err, f.events)
	}
}

func TestWAPReferenceGuestbookRenderPinnedSourceTemplate(t *testing.T) {
	data, err := os.ReadFile("../../reference/new-userguessbook-20261109/userGuessBook.aspx")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(data)) != "33C921312004709E69363C73277A536BFC7AC6470EB370119770967F5E075B13" {
		t.Fatal("source template identity changed")
	}
	if !slices.Equal(data[len(data)-4:], []byte{'%', '>', '\r', '\n'}) || !strings.HasPrefix(string(data), "<%@ Page") {
		t.Fatal("source literal boundary changed")
	}
}
