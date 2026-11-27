package render

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type friendWriteRenderEvent struct{ name, output, body string }

type friendWriteRenderTrace struct {
	base   *auth.WAPLoadBodyState
	body   func() legacy.Text
	chrome WAPBookLockRenderSteps
	output legacy.Text
	writes []string
	events []friendWriteRenderEvent
	before func(string) error
	web    legacy.Text
}

func newFriendWriteRenderBase(ver string) *auth.WAPLoadBodyState {
	x := legacy.TextFromString
	return &auth.WAPLoadBodyState{
		SIDReadState: &auth.SIDReadState{Ver: x(ver), Lang: x("cn"), SiteID: x("1000"), UserID: x("42")},
		HTTPStart:    x("/h/"), ClassID: x("9"), SID: x("SID"), R: x("17"), WML: &auth.WAPWMLContext{},
	}
}

func (f *friendWriteRenderTrace) visit(name string) error {
	f.events = append(f.events, friendWriteRenderEvent{name, f.output.String(), f.body().String()})
	if f.before != nil {
		return f.before(name)
	}
	return nil
}

func (f *friendWriteRenderTrace) context(wml *auth.WAPWMLContext) error {
	if wml != f.base.WML {
		return errors.New("WML identity")
	}
	return nil
}

func (f *friendWriteRenderTrace) html(value legacy.Text) (legacy.Text, error) {
	if err := f.visit("html:" + value.String()); err != nil {
		return nil, err
	}
	return legacy.TextFromString("H{" + value.String() + "}"), nil
}

func (f *friendWriteRenderTrace) encode(value legacy.Text) (legacy.Text, error) {
	if err := f.visit("encode:" + value.String()); err != nil {
		return nil, err
	}
	return legacy.TextFromString("E{" + value.String() + "}"), nil
}

func (f *friendWriteRenderTrace) vs(wml *auth.WAPWMLContext) (legacy.Text, error) {
	if err := f.visit("vs"); err != nil {
		return nil, err
	}
	return legacy.TextFromString("<VS>"), f.context(wml)
}

func newFriendWriteRenderTrace(base *auth.WAPLoadBodyState, body func() legacy.Text) *friendWriteRenderTrace {
	x := legacy.TextFromString
	f := &friendWriteRenderTrace{base: base, body: body, web: x("")}
	f.chrome = WAPBookLockRenderSteps{
		GetLang: func(value legacy.Text) (legacy.Text, error) {
			if err := f.visit("lang:" + value.String()); err != nil {
				return nil, err
			}
			return x(strings.Split(value.String(), "|")[0]), nil
		},
		Top: func(title legacy.Text, wml *auth.WAPWMLContext) (legacy.Text, error) {
			if err := f.visit("top:" + title.String()); err != nil {
				return nil, err
			}
			return x("<TOP>"), f.context(wml)
		},
		Down: func(wml *auth.WAPWMLContext) (legacy.Text, error) {
			if err := f.visit("down"); err != nil {
				return nil, err
			}
			return x("<DOWN>"), f.context(wml)
		},
		WEB: func(class legacy.Text) (legacy.Text, error) {
			if err := f.visit("web:" + class.String()); err != nil {
				return nil, err
			}
			return slices.Clone(f.web), nil
		},
		Convert: func(value legacy.Text, wml *auth.WAPWMLContext) (legacy.Text, error) {
			if err := f.visit("convert:" + value.String()); err != nil {
				return nil, err
			}
			return x("C{" + value.String() + "}"), f.context(wml)
		},
		Response: func() (func(legacy.Text) error, error) {
			if err := f.visit("response"); err != nil {
				return nil, err
			}
			return func(value legacy.Text) error {
				if err := f.visit("write:" + value.String()); err != nil {
					return err
				}
				f.output = append(f.output, value...)
				f.writes = append(f.writes, value.String())
				return nil
			}, nil
		},
		Clear: func() error {
			if err := f.visit("clear"); err != nil {
				return err
			}
			f.output = legacy.Text{}
			return nil
		},
		End: func() error { return f.visit("end") },
	}
	return f
}

type friendDeleteRenderFixture struct {
	s *auth.WAPReferenceFriendDeleteState
	p WAPReferenceFriendDeleteRenderSteps
	*friendWriteRenderTrace
}

func newFriendDeleteRenderFixture(ver string) *friendDeleteRenderFixture {
	x := legacy.TextFromString
	f := &friendDeleteRenderFixture{s: &auth.WAPReferenceFriendDeleteState{
		WAPLoadBodyState: newFriendWriteRenderBase(ver), Action: x("del"), INFO: x(""), ERROR: x("<ERROR>"),
		FriendType: x("2"), ID: x("11"), Page: x("3"), BackURL: x("back?x=1&y=2"),
	}}
	f.friendWriteRenderTrace = newFriendWriteRenderTrace(f.s.WAPLoadBodyState, func() legacy.Text { return f.s.StrHTML })
	f.p = WAPReferenceFriendDeleteRenderSteps{
		WAPBookLockRenderSteps: f.chrome, HTMLText: f.html, URLEncode: f.encode, GetVS: f.vs,
		GetDeleteActionToken: func(action legacy.Text) (legacy.Text, error) {
			if err := f.visit("token:" + action.String()); err != nil {
				return nil, err
			}
			return x("TOKEN{" + action.String() + "}"), nil
		},
	}
	return f
}

func (f *friendDeleteRenderFixture) run() (bool, error) {
	return RenderWAPReferenceFriendDelete(f.s, f.p)
}

func friendWriteRenderMustRun(t *testing.T, run func() (bool, error)) bool {
	t.Helper()
	ended, err := run()
	if err != nil {
		t.Fatal(err)
	}
	return ended
}

const friendWriteRenderReturn = "<a href=\"/h/bbs/friendlist.aspx?siteid=1000&amp;classid=9&amp;friendtype=2&amp;backurl=E{back?x=1&y=2}&amp;page=3\">\u8fd4\u56de\u5217\u8868</a>"

func TestWAPReferenceFriendDeleteRenderGolden(t *testing.T) {
	wants := map[string]string{
		"1": "<p><ERROR><anchor><go href=\"/h/bbs/friendlist_del.aspx\" method=\"post\" accept-charset=\"utf-8\">" +
			"<postfield name=\"action\" value=\"godel\" /><postfield name=\"siteid\" value=\"1000\" />" +
			"<postfield name=\"classid\" value=\"9\" /><postfield name=\"id\" value=\"11\" />" +
			"<postfield name=\"page\" value=\"3\" /><postfield name=\"friendtype\" value=\"2\" />" +
			"<postfield name=\"backurl\" value=\"H{back?x=1&y=2}\" /><postfield name=\"sid\" value=\"SID\" />" +
			"<postfield name=\"actiontoken\" value=\"TOKEN{godel}\" /></go>\u786e\u5b9a\u8981\u5220\u9664\u5417\uff1f\u662f\uff01</anchor><br/>" +
			friendWriteRenderReturn + "<VS></p>",
		"2": "<div class=\"subtitle\">\u5220\u9664</div><ERROR><div class=\"btBox\"><div class=\"bt1\">" +
			"<form action=\"/h/bbs/friendlist_del.aspx\" method=\"post\">" +
			"<input type=\"hidden\" name=\"action\" value=\"godel\"/><input type=\"hidden\" name=\"siteid\" value=\"1000\"/>" +
			"<input type=\"hidden\" name=\"classid\" value=\"9\"/><input type=\"hidden\" name=\"id\" value=\"11\"/>" +
			"<input type=\"hidden\" name=\"page\" value=\"3\"/><input type=\"hidden\" name=\"friendtype\" value=\"2\"/>" +
			"<input type=\"hidden\" name=\"backurl\" value=\"H{back?x=1&y=2}\"/><input type=\"hidden\" name=\"sid\" value=\"SID\"/>" +
			"<input type=\"hidden\" name=\"actiontoken\" value=\"TOKEN{godel}\"/>" +
			"<input type=\"submit\" class=\"btn\" value=\"\u786e\u5b9a\u8981\u5220\u9664\u5417\uff1f\u662f\uff01\"/></form></div></div>" +
			"<div class=\"btBox\"><div class=\"bt1\">" + friendWriteRenderReturn + "</div></div>",
	}
	for _, ver := range []string{"1", "2"} {
		for _, action := range []string{"del", "delall"} {
			t.Run(ver+"/"+action, func(t *testing.T) {
				f := newFriendDeleteRenderFixture(ver)
				f.s.Action = legacy.TextFromString(action)
				if friendWriteRenderMustRun(t, f.run) {
					t.Fatal("ordinary body ended")
				}
				want := wants[ver]
				if action == "delall" {
					want = strings.ReplaceAll(want, "godel", "godelall")
				}
				if f.s.StrHTML.String() != want || !slices.Equal(f.writes, []string{"<TOP>", want, "<DOWN>"}) {
					t.Fatalf("body or write boundaries\ngot %s\nwant %s\nwrites %q", f.s.StrHTML.String(), want, f.writes)
				}
				if strings.Contains(f.output.String(), "C{") || strings.Contains(f.output.String(), "\r") || strings.Contains(f.output.String(), "\n") {
					t.Fatal("normal body conversion or invented literal whitespace")
				}
			})
		}
	}
}

func TestWAPReferenceFriendDeleteRenderActionAndInfo(t *testing.T) {
	for _, ver := range []string{"1", "2", "other"} {
		for _, action := range []string{"del", "delall", "", "DEL", "godel", "godelall"} {
			for _, info := range []legacy.Text{legacy.TextFromString(""), nil, legacy.TextFromString("OK"), legacy.TextFromString("ok"), legacy.TextFromString("Invalid parameter.")} {
				t.Run(fmt.Sprintf("%s/%s/%v/%t", ver, action, info, info == nil), func(t *testing.T) {
					f := newFriendDeleteRenderFixture(ver)
					f.s.Action, f.s.INFO = legacy.TextFromString(action), info
					friendWriteRenderMustRun(t, f.run)
					wantForm := info != nil && len(info) == 0 && (action == "del" || action == "delall")
					wantOK := info != nil && info.String() == "OK"
					body := f.s.StrHTML.String()
					if strings.Contains(body, "name=\"actiontoken\"") != wantForm || strings.Contains(body, "\u5220\u9664\u6210\u529f\uff01") != wantOK {
						t.Fatalf("action/info branches: %s", body)
					}
					if !strings.Contains(body, "<ERROR>") || !strings.Contains(body, friendWriteRenderReturn) || strings.Contains(body, "sid=SID") || strings.Count(f.output.String(), "<ERROR>") != 1 {
						t.Fatal("error placement or original return URL changed")
					}
					if wantForm && !slices.ContainsFunc(f.events, func(e friendWriteRenderEvent) bool { return e.name == "token:go"+action }) {
						t.Fatal("wrong confirmation token action")
					}
					if !wantForm && slices.ContainsFunc(f.events, func(e friendWriteRenderEvent) bool {
						return strings.HasPrefix(e.name, "token:") || strings.HasPrefix(e.name, "html:")
					}) {
						t.Fatal("form-only callbacks executed")
					}
					if strings.Contains(body, "<VS>") != (ver == "1") {
						t.Fatal("version must compare exactly to 1")
					}
					if wantOK && ver != "1" && !strings.Contains(body, "<div class=\"tip\"><b>\u5220\u9664\u6210\u529f\uff01</b><br/></div>") {
						t.Fatal("HTML success block")
					}
				})
			}
		}
	}
}

func friendWriteRenderAssertWEB(t *testing.T, f *friendWriteRenderTrace, run func() (bool, error)) {
	t.Helper()
	f.web = legacy.TextFromString("WEB[view]|[view]")
	if !friendWriteRenderMustRun(t, run) {
		t.Fatal("WEB did not end")
	}
	body := f.body().String()
	want := "C{WEB" + body + "|" + body + "}"
	if f.output.String() != want || strings.Contains(f.output.String(), "<DOWN>") || !strings.Contains(body, "\u8fd4\u56de\u5217\u8868</a></div></div>") {
		t.Fatalf("WEB must contain raw complete body including return footer: %s", f.output.String())
	}
	names := []string{}
	for _, e := range f.events {
		if e.name == "response" || e.name == "clear" || e.name == "end" || strings.HasPrefix(e.name, "web:") || strings.HasPrefix(e.name, "convert:") || strings.HasPrefix(e.name, "write:") {
			names = append(names, e.name)
		}
	}
	wantNames := []string{"response", "write:<TOP>", "web:9", "response", "clear", "response", "convert:WEB[view]|[view]", "write:" + want, "response", "end"}
	if !slices.Equal(names, wantNames) {
		t.Fatalf("WEB receiver/conversion/end order got %q want %q", names, wantNames)
	}
}

func TestWAPReferenceFriendDeleteRenderWEB(t *testing.T) {
	f := newFriendDeleteRenderFixture("2")
	friendWriteRenderAssertWEB(t, f.friendWriteRenderTrace, f.run)
	wml := newFriendDeleteRenderFixture("1")
	wml.web = legacy.TextFromString("WEB[view]")
	if friendWriteRenderMustRun(t, wml.run) || slices.ContainsFunc(wml.events, func(e friendWriteRenderEvent) bool { return strings.HasPrefix(e.name, "web:") }) {
		t.Fatal("WML called WEB")
	}
}

func TestWAPReferenceFriendDeleteRenderLiveCapture(t *testing.T) {
	f := newFriendDeleteRenderFixture("1")
	top := f.p.Top
	f.p.Top = func(title legacy.Text, wml *auth.WAPWMLContext) (legacy.Text, error) {
		f.s.Action = legacy.TextFromString("delall")
		return top(title, wml)
	}
	encode := f.p.URLEncode
	f.p.URLEncode = func(value legacy.Text) (legacy.Text, error) {
		f.s.HTTPStart = legacy.TextFromString("/changed/")
		f.s.SiteID = legacy.TextFromString("2000")
		f.s.FriendType = legacy.TextFromString("5")
		f.s.Page = legacy.TextFromString("7")
		return encode(value)
	}
	friendWriteRenderMustRun(t, f.run)
	body := f.s.StrHTML.String()
	if !strings.Contains(body, "name=\"action\" value=\"godel\"") || !strings.Contains(body, "TOKEN{godel}") || strings.Contains(body, "TOKEN{godelall}") {
		t.Fatal("confirmAction read after top instead of captured before it")
	}
	wantURL := strings.Replace(friendWriteRenderReturn, "&amp;page=3", "&amp;page=7", 1)
	if !strings.Contains(body, wantURL) {
		t.Fatal("return prefix or post-encode page evaluated at wrong time")
	}
}

func friendWriteRenderAssertFailures(t *testing.T, makeFixture func() (*friendWriteRenderTrace, func() (bool, error))) {
	t.Helper()
	baseline, run := makeFixture()
	friendWriteRenderMustRun(t, run)
	for stop, e := range baseline.events {
		t.Run(fmt.Sprint(stop), func(t *testing.T) {
			f, run := makeFixture()
			sentinel := errors.New("injected")
			i := 0
			f.before = func(string) error {
				current := i
				i++
				if current == stop {
					return sentinel
				}
				return nil
			}
			_, err := run()
			if !errors.Is(err, sentinel) || len(f.events) != stop+1 || f.output.String() != e.output || f.body().String() != e.body {
				t.Fatalf("failure snapshot/order at %s: err=%v, events=%d want=%d", e.name, err, len(f.events), stop+1)
			}
		})
	}
}

func TestWAPReferenceFriendDeleteRenderFailureAtEachCallback(t *testing.T) {
	for _, ver := range []string{"1", "2", "WEB"} {
		t.Run(ver, func(t *testing.T) {
			friendWriteRenderAssertFailures(t, func() (*friendWriteRenderTrace, func() (bool, error)) {
				f := newFriendDeleteRenderFixture(ver)
				f.s.Action = legacy.TextFromString("delall")
				if ver == "WEB" {
					f.web = legacy.TextFromString("WEB[view]")
				}
				return f.friendWriteRenderTrace, f.run
			})
		})
	}
}

func TestWAPReferenceFriendDeleteRenderNullAndMissingSteps(t *testing.T) {
	for _, tc := range []struct {
		name string
		set  func(*friendDeleteRenderFixture)
	}{
		{"state", func(f *friendDeleteRenderFixture) { f.s = nil }},
		{"base", func(f *friendDeleteRenderFixture) { f.s.WAPLoadBodyState = nil }},
		{"sid", func(f *friendDeleteRenderFixture) { f.s.SIDReadState = nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFriendDeleteRenderFixture("2")
			tc.set(f)
			_, err := f.run()
			var null *WAPPersonalRenderError
			if !errors.As(err, &null) || null.CLRType() != "System.NullReferenceException" {
				t.Fatalf("got %v", err)
			}
		})
	}
	for _, tc := range []struct {
		name string
		set  func(*friendDeleteRenderFixture)
	}{
		{"html", func(f *friendDeleteRenderFixture) { f.p.HTMLText = nil }},
		{"token", func(f *friendDeleteRenderFixture) { f.p.GetDeleteActionToken = nil }},
		{"encode", func(f *friendDeleteRenderFixture) { f.p.URLEncode = nil }},
		{"vs", func(f *friendDeleteRenderFixture) { f.s.Ver = legacy.TextFromString("1"); f.p.GetVS = nil }},
		{"web", func(f *friendDeleteRenderFixture) { f.p.WEB = nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFriendDeleteRenderFixture("2")
			tc.set(f)
			_, err := f.run()
			if !errors.Is(err, auth.ErrWAPReferenceFriendListPending) {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func TestWAPReferenceFriendDeleteRenderNullReceiverEvaluatesTop(t *testing.T) {
	f := newFriendDeleteRenderFixture("2")
	f.p.Response = func() (func(legacy.Text) error, error) { return nil, nil }
	_, err := f.run()
	var null *WAPPersonalRenderError
	if !errors.As(err, &null) || f.output.String() != "" || !slices.ContainsFunc(f.events, func(e friendWriteRenderEvent) bool { return e.name == "top:\u5220\u9664" }) {
		t.Fatalf("null receiver/argument order: %v", err)
	}
}
