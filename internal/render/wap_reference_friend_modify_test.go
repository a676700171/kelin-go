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

type friendModifyRenderFixture struct {
	s *auth.WAPReferenceFriendModifyState
	p WAPReferenceFriendModifyRenderSteps
	*friendWriteRenderTrace
}

func newFriendModifyRenderFixture(ver string) *friendModifyRenderFixture {
	x := legacy.TextFromString
	f := &friendModifyRenderFixture{s: &auth.WAPReferenceFriendModifyState{
		WAPLoadBodyState: newFriendWriteRenderBase(ver), INFO: x(""), ERROR: x("<ERROR>"),
		FriendType: x("2"), ID: x("11"), Page: x("3"), BackURL: x("back?x=1&y=2"),
		Book: &auth.WAPReferenceFriendListItem{FriendUsername: x("note<&>")},
	}}
	f.friendWriteRenderTrace = newFriendWriteRenderTrace(f.s.WAPLoadBodyState, func() legacy.Text { return f.s.StrHTML })
	f.p = WAPReferenceFriendModifyRenderSteps{
		WAPBookLockRenderSteps: f.chrome, HTMLText: f.html, URLEncode: f.encode, GetVS: f.vs,
		GetModifyActionToken: func() (legacy.Text, error) {
			if err := f.visit("token"); err != nil {
				return nil, err
			}
			return x("TOKEN{modify}"), nil
		},
	}
	return f
}

func (f *friendModifyRenderFixture) run() (bool, error) {
	return RenderWAPReferenceFriendModify(f.s, f.p)
}

func TestWAPReferenceFriendModifyRenderGolden(t *testing.T) {
	wants := map[string]string{
		"1": "<p><ERROR>\u5907\u6ce8:<input type=\"text\" name=\"remark17\" value=\"H{note<&>}\"/><br/>" +
			"<anchor><go href=\"/h/bbs/friendlist_Mod.aspx\" method=\"post\" accept-charset=\"utf-8\">" +
			"<postfield name=\"action\" value=\"gomod\"/><postfield name=\"siteid\" value=\"1000\"/>" +
			"<postfield name=\"classid\" value=\"9\"/><postfield name=\"id\" value=\"11\"/>" +
			"<postfield name=\"friendtype\" value=\"2\"/><postfield name=\"remark\" value=\"$(remark17)\"/>" +
			"<postfield name=\"page\" value=\"3\"/><postfield name=\"backurl\" value=\"H{back?x=1&y=2}\"/>" +
			"<postfield name=\"sid\" value=\"SID\"/><postfield name=\"actiontoken\" value=\"TOKEN{modify}\"/>" +
			"</go>\u4fdd\u5b58</anchor><br/>" + friendWriteRenderReturn + "<VS></p>",
		"2": "<div class=\"subtitle\">\u4fee\u6539\u5907\u6ce8</div><ERROR><div class=\"content\">" +
			"<form name=\"gt\" action=\"/h/bbs/friendlist_Mod.aspx\" method=\"post\">" +
			"\u5907\u6ce8\uff1a<br/><input type=\"text\" class=\"txt\" name=\"remark\" value=\"H{note<&>}\"/><br/>" +
			"<input type=\"hidden\" name=\"action\" value=\"gomod\"/><input type=\"hidden\" name=\"classid\" value=\"9\"/>" +
			"<input type=\"hidden\" name=\"siteid\" value=\"1000\"/><input type=\"hidden\" name=\"id\" value=\"11\"/>" +
			"<input type=\"hidden\" name=\"page\" value=\"3\"/><input type=\"hidden\" name=\"backurl\" value=\"H{back?x=1&y=2}\"/>" +
			"<input type=\"hidden\" name=\"friendtype\" value=\"2\"/><input type=\"hidden\" name=\"sid\" value=\"SID\"/>" +
			"<input type=\"hidden\" name=\"actiontoken\" value=\"TOKEN{modify}\"/>" +
			"<input type=\"submit\" class=\"btn\" name=\"bt\" value=\" \u4fdd \u5b58 \"/></form></div>" +
			"<div class=\"btBox\"><div class=\"bt1\">" + friendWriteRenderReturn + "</div></div>",
	}
	for _, ver := range []string{"1", "2"} {
		t.Run(ver, func(t *testing.T) {
			f := newFriendModifyRenderFixture(ver)
			if friendWriteRenderMustRun(t, f.run) {
				t.Fatal("ordinary body ended")
			}
			want := wants[ver]
			if f.s.StrHTML.String() != want || !slices.Equal(f.writes, []string{"<TOP>", want, "<DOWN>"}) {
				t.Fatalf("body or write boundaries\ngot %s\nwant %s\nwrites %q", f.s.StrHTML.String(), want, f.writes)
			}
			if strings.Contains(f.output.String(), "C{") || strings.Contains(f.output.String(), "\r") || strings.Contains(f.output.String(), "\n") {
				t.Fatal("normal conversion or invented literal whitespace")
			}
		})
	}
}

func TestWAPReferenceFriendModifyRenderInfoAndBookAccess(t *testing.T) {
	for _, ver := range []string{"1", "2", "other"} {
		for _, info := range []legacy.Text{legacy.TextFromString(""), nil, legacy.TextFromString("OK"), legacy.TextFromString("ok"), legacy.TextFromString("Invalid parameter.")} {
			t.Run(fmt.Sprintf("%s/%v/%t", ver, info, info == nil), func(t *testing.T) {
				f := newFriendModifyRenderFixture(ver)
				f.s.INFO = info
				form := info != nil && len(info) == 0
				ok := info != nil && info.String() == "OK"
				if !form {
					f.s.Book = nil
				}
				friendWriteRenderMustRun(t, f.run)
				body := f.s.StrHTML.String()
				if strings.Contains(body, "name=\"actiontoken\"") != form || strings.Contains(body, "\u4fee\u6539\u5907\u6ce8\u6210\u529f\uff01") != ok {
					t.Fatalf("INFO branch: %s", body)
				}
				if !strings.Contains(body, "<ERROR>") || strings.Count(f.output.String(), "<ERROR>") != 1 || !strings.Contains(body, friendWriteRenderReturn) || strings.Contains(body, "sid=SID") {
					t.Fatal("error/return URL changed")
				}
				if ver != "1" && (!strings.Contains(body, "<div class=\"content\">") || strings.Contains(body, "class=\"tip\"")) {
					t.Fatal("original HTML content/success structure")
				}
				if !form && slices.ContainsFunc(f.events, func(e friendWriteRenderEvent) bool { return e.name == "token" || strings.HasPrefix(e.name, "html:") }) {
					t.Fatal("form-only callback or Book access outside exact empty INFO")
				}
				if strings.Contains(body, "<VS>") != (ver == "1") {
					t.Fatal("version compared loosely")
				}
			})
		}
	}
}

func TestWAPReferenceFriendModifyRenderNullEmptyRemarkAndR(t *testing.T) {
	for _, ver := range []string{"1", "2"} {
		for _, remark := range []legacy.Text{nil, legacy.TextFromString(""), legacy.TextFromString("  ")} {
			for _, suffix := range []legacy.Text{nil, legacy.TextFromString(""), legacy.TextFromString("5&")} {
				t.Run(fmt.Sprintf("%s/%v/%t/%v/%t", ver, remark, remark == nil, suffix, suffix == nil), func(t *testing.T) {
					f := newFriendModifyRenderFixture(ver)
					f.s.Book.FriendUsername, f.s.R = remark, suffix
					friendWriteRenderMustRun(t, f.run)
					body := f.s.StrHTML.String()
					if !strings.Contains(body, "value=\"H{"+remark.String()+"}\"") {
						t.Fatal("stored remark was trimmed/defaulted or not passed to HtmlText")
					}
					if ver == "1" && (!strings.Contains(body, "name=\"remark"+suffix.String()+"\"") || !strings.Contains(body, "name=\"remark\" value=\"$(remark"+suffix.String()+")\"")) {
						t.Fatal("WML R concatenation")
					}
					if ver != "1" && strings.Contains(body, "$(remark") {
						t.Fatal("HTML received WML variable")
					}
				})
			}
		}
	}
}

func TestWAPReferenceFriendModifyRenderWEB(t *testing.T) {
	f := newFriendModifyRenderFixture("2")
	friendWriteRenderAssertWEB(t, f.friendWriteRenderTrace, f.run)
	wml := newFriendModifyRenderFixture("1")
	wml.web = legacy.TextFromString("WEB[view]")
	if friendWriteRenderMustRun(t, wml.run) || slices.ContainsFunc(wml.events, func(e friendWriteRenderEvent) bool { return strings.HasPrefix(e.name, "web:") }) {
		t.Fatal("WML queried WEB")
	}
}

func TestWAPReferenceFriendModifyRenderLiveRAndReturnCapture(t *testing.T) {
	f := newFriendModifyRenderFixture("1")
	html := f.p.HTMLText
	f.p.HTMLText = func(value legacy.Text) (legacy.Text, error) {
		if value.String() == "note<&>" {
			f.s.R = legacy.TextFromString("98")
			f.s.Book.FriendUsername = legacy.TextFromString("changed")
		}
		return html(value)
	}
	encode := f.p.URLEncode
	f.p.URLEncode = func(value legacy.Text) (legacy.Text, error) {
		f.s.HTTPStart, f.s.SiteID, f.s.Page = legacy.TextFromString("/changed/"), legacy.TextFromString("2000"), legacy.TextFromString("7")
		return encode(value)
	}
	friendWriteRenderMustRun(t, f.run)
	body := f.s.StrHTML.String()
	if !strings.Contains(body, "name=\"remark17\" value=\"H{note<&>}\"") || !strings.Contains(body, "value=\"$(remark98)\"") {
		t.Fatal("WML input prefix/R/Book evaluation order")
	}
	if !strings.Contains(body, strings.Replace(friendWriteRenderReturn, "&amp;page=3", "&amp;page=7", 1)) {
		t.Fatal("return prefix or page callback evaluation order")
	}
}

func TestWAPReferenceFriendModifyRenderWEBBodyReadAfterConversion(t *testing.T) {
	f := newFriendModifyRenderFixture("2")
	f.web = legacy.TextFromString("WEB[view]")
	convert := f.p.Convert
	f.p.Convert = func(value legacy.Text, wml *auth.WAPWMLContext) (legacy.Text, error) {
		result, err := convert(value, wml)
		f.s.StrHTML = append(f.s.StrHTML, legacy.TextFromString("<LATE_BODY>")...)
		return result, err
	}
	if !friendWriteRenderMustRun(t, f.run) || f.output.String() != "C{WEB"+f.s.StrHTML.String()+"}" || !strings.Contains(f.output.String(), "<LATE_BODY>") {
		t.Fatal("Replace argument captured before ToWML receiver")
	}
}

func TestWAPReferenceFriendModifyRenderFailureAtEachCallback(t *testing.T) {
	for _, ver := range []string{"1", "2", "WEB"} {
		t.Run(ver, func(t *testing.T) {
			friendWriteRenderAssertFailures(t, func() (*friendWriteRenderTrace, func() (bool, error)) {
				f := newFriendModifyRenderFixture(ver)
				if ver == "WEB" {
					f.web = legacy.TextFromString("WEB[view]")
				}
				return f.friendWriteRenderTrace, f.run
			})
		})
	}
}

func TestWAPReferenceFriendModifyRenderNullAndMissingSteps(t *testing.T) {
	for _, tc := range []struct {
		name string
		set  func(*friendModifyRenderFixture)
	}{
		{"state", func(f *friendModifyRenderFixture) { f.s = nil }},
		{"base", func(f *friendModifyRenderFixture) { f.s.WAPLoadBodyState = nil }},
		{"sid", func(f *friendModifyRenderFixture) { f.s.SIDReadState = nil }},
		{"book", func(f *friendModifyRenderFixture) { f.s.Book = nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFriendModifyRenderFixture("2")
			tc.set(f)
			_, err := f.run()
			var null *WAPPersonalRenderError
			if !errors.As(err, &null) || null.CLRType() != "System.NullReferenceException" {
				t.Fatalf("got %v", err)
			}
		})
	}
	for _, ver := range []string{"1", "2"} {
		t.Run("book prefix/"+ver, func(t *testing.T) {
			f := newFriendModifyRenderFixture(ver)
			f.s.Book = nil
			_, err := f.run()
			want := "<p><ERROR>"
			if ver == "2" {
				want = "<div class=\"subtitle\">\u4fee\u6539\u5907\u6ce8</div><ERROR><div class=\"content\"><form name=\"gt\" action=\"/h/bbs/friendlist_Mod.aspx\" method=\"post\">"
			}
			if err == nil || f.output.String() != "<TOP>" || f.s.StrHTML.String() != want {
				t.Fatal("null book failed at wrong Append boundary")
			}
		})
	}
	for _, tc := range []struct {
		name string
		set  func(*friendModifyRenderFixture)
	}{
		{"html", func(f *friendModifyRenderFixture) { f.p.HTMLText = nil }},
		{"token", func(f *friendModifyRenderFixture) { f.p.GetModifyActionToken = nil }},
		{"encode", func(f *friendModifyRenderFixture) { f.p.URLEncode = nil }},
		{"vs", func(f *friendModifyRenderFixture) { f.s.Ver = legacy.TextFromString("1"); f.p.GetVS = nil }},
		{"web", func(f *friendModifyRenderFixture) { f.p.WEB = nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFriendModifyRenderFixture("2")
			tc.set(f)
			_, err := f.run()
			if !errors.Is(err, auth.ErrWAPReferenceFriendListPending) {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func TestWAPReferenceFriendModifyRenderNullReceiverEvaluatesTop(t *testing.T) {
	f := newFriendModifyRenderFixture("2")
	f.p.Response = func() (func(legacy.Text) error, error) { return nil, nil }
	_, err := f.run()
	var null *WAPPersonalRenderError
	if !errors.As(err, &null) || f.output.String() != "" || !slices.ContainsFunc(f.events, func(e friendWriteRenderEvent) bool { return e.name == "top:\u4fee\u6539\u5907\u6ce8" }) {
		t.Fatalf("null receiver/argument order: %v", err)
	}
}
