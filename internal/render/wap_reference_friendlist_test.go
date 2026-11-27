package render

import (
	"errors"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type friendListRenderEvent struct {
	name, output, body string
}

type friendListRenderFixture struct {
	s      *auth.WAPReferenceFriendListState
	p      WAPReferenceFriendListRenderSteps
	output legacy.Text
	writes []string
	events []friendListRenderEvent
	before func(string) error
	web    legacy.Text
}

func newFriendListRenderFixture(ver string) *friendListRenderFixture {
	x := legacy.TextFromString
	f := &friendListRenderFixture{web: x("")}
	f.s = &auth.WAPReferenceFriendListState{
		WAPLoadBodyState: &auth.WAPLoadBodyState{
			SIDReadState: &auth.SIDReadState{Ver: x(ver), Lang: x("cn"), SiteID: x("1000"), UserID: x("42")},
			HTTPStart:    x("/h/"), SID: x("SID"), ClassID: x("9"), WML: &auth.WAPWMLContext{},
		},
		FriendType: x("0"), ToUserID: x("73"), BackURL: x("back?x=1&y=2"),
		Key: x("0042&"), INFO: x(""), ERROR: x("<ERROR>"), AddFriendCount: x("10"),
		LinkTOP: x("<PAGE_TOP>"), LinkURL: x("<PAGE_BOTTOM>"), KK: 1, CurrentPage: 3,
	}
	visit := func(name string) error {
		f.events = append(f.events, friendListRenderEvent{name, f.output.String(), f.s.StrHTML.String()})
		if f.before != nil {
			return f.before(name)
		}
		return nil
	}
	checkWML := func(wml *auth.WAPWMLContext) error {
		if wml != f.s.WML {
			return errors.New("WML identity")
		}
		return nil
	}
	f.p = WAPReferenceFriendListRenderSteps{
		WAPBookLockRenderSteps: WAPBookLockRenderSteps{
			GetLang: func(value legacy.Text) (legacy.Text, error) {
				if err := visit("lang:" + value.String()); err != nil {
					return nil, err
				}
				return x(strings.Split(value.String(), "|")[0]), nil
			},
			Top: func(title legacy.Text, wml *auth.WAPWMLContext) (legacy.Text, error) {
				if err := visit("top:" + title.String()); err != nil {
					return nil, err
				}
				return x("<TOP>"), checkWML(wml)
			},
			Down: func(wml *auth.WAPWMLContext) (legacy.Text, error) {
				if err := visit("down"); err != nil {
					return nil, err
				}
				return x("<DOWN>"), checkWML(wml)
			},
			WEB: func(class legacy.Text) (legacy.Text, error) {
				if err := visit("web:" + class.String()); err != nil {
					return nil, err
				}
				return slices.Clone(f.web), nil
			},
			Convert: func(value legacy.Text, wml *auth.WAPWMLContext) (legacy.Text, error) {
				if err := visit("convert:" + value.String()); err != nil {
					return nil, err
				}
				return x("C{" + value.String() + "}"), checkWML(wml)
			},
			Response: func() (func(legacy.Text) error, error) {
				if err := visit("response"); err != nil {
					return nil, err
				}
				return func(value legacy.Text) error {
					if err := visit("write:" + value.String()); err != nil {
						return err
					}
					f.writes = append(f.writes, value.String())
					f.output = append(f.output, value...)
					return nil
				}, nil
			},
			Clear: func() error {
				if err := visit("clear"); err != nil {
					return err
				}
				f.output = legacy.Text{}
				return nil
			},
			End: func() error { return visit("end") },
		},
		HTMLText: func(value legacy.Text) (legacy.Text, error) {
			if err := visit("html:" + value.String()); err != nil {
				return nil, err
			}
			return x("H{" + value.String() + "}"), nil
		},
		URLEncode: func(value legacy.Text) (legacy.Text, error) {
			if err := visit("encode:" + value.String()); err != nil {
				return nil, err
			}
			return x("E{" + value.String() + "}"), nil
		},
		GetAddFriendActionToken: func() (legacy.Text, error) {
			if err := visit("token"); err != nil {
				return nil, err
			}
			return x("TOKEN"), nil
		},
		GetNickNameFromID: func(site, user legacy.Text) (legacy.Text, error) {
			if err := visit("nickname:" + site.String() + ":" + user.String()); err != nil {
				return nil, err
			}
			return x("sender<" + user.String() + ">"), nil
		},
		DateTimeText: func(date legacy.CLRDateTimeValue) (legacy.Text, error) {
			if err := visit(fmt.Sprintf("date:%d", date.Ticks)); err != nil {
				return nil, err
			}
			return x(fmt.Sprintf("DATE%d", date.Ticks)), nil
		},
		GetVS: func(wml *auth.WAPWMLContext) (legacy.Text, error) {
			if err := visit("vs"); err != nil {
				return nil, err
			}
			return x("<VS>"), checkWML(wml)
		},
	}
	return f
}

func friendListRenderRows() []*auth.WAPReferenceFriendListItem {
	x := legacy.TextFromString
	return []*auth.WAPReferenceFriendListItem{
		{ID: 11, SiteID: 1000, UserID: 42, FriendUserID: 73, FriendType: 0,
			FriendNickname: x("recipient<&>"), FriendUsername: x("remark<&>"), AddTime: legacy.CLRDateTimeValue{Ticks: 101}},
		{ID: 12, SiteID: 1000, UserID: 52, FriendUserID: 83, FriendType: 0,
			FriendNickname: x("second"), FriendUsername: x(""), AddTime: legacy.CLRDateTimeValue{Ticks: 202}},
	}
}

func renderFriendListFixture(t *testing.T, f *friendListRenderFixture) bool {
	t.Helper()
	ended, err := RenderWAPReferenceFriendList(f.s, f.p)
	if err != nil {
		t.Fatal(err)
	}
	return ended
}

var friendListRenderHref = regexp.MustCompile(`\bhref="([^"]*)"`)
var friendListRenderSIDParameter = regexp.MustCompile(`(?i)(?:\?|&)sid=`)

func friendListRenderSIDLink(body string) (string, error) {
	for _, match := range friendListRenderHref.FindAllStringSubmatch(body, -1) {
		// Match a query key, not the suffix of classid; include encoded backurls.
		decoded, err := url.QueryUnescape(html.UnescapeString(match[1]))
		if err != nil {
			return "", err
		}
		if friendListRenderSIDParameter.MatchString(decoded) {
			return match[1], nil
		}
	}
	return "", nil
}

func TestWAPReferenceFriendListRenderSIDParameterBoundary(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		want       bool
	}{
		{"classid", `<a href="/bbs/userinfo.aspx?siteid=1000&amp;classid=9&amp;touserid=73">user</a>`, false},
		{"field", `<input type="hidden" name="sid" value="SID"/>`, false},
		{"raw", `<a href="/bbs/userinfo.aspx?siteid=1000&sid=SID">user</a>`, true},
		{"first", `<a href="/bbs/userinfo.aspx?sid=SID">user</a>`, true},
		{"amp", `<a href="/bbs/userinfo.aspx?classid=9&amp;sid=SID">user</a>`, true},
		{"encoded", `<a href="/bbs/userinfo.aspx?backurl=bbs%2ffriendlist.aspx%3fclassid%3d9%26sid%3dSID">user</a>`, true},
		{"encoded classid", `<a href="/bbs/userinfo.aspx?backurl=bbs%2ffriendlist.aspx%3fclassid%3d9">user</a>`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			link, err := friendListRenderSIDLink(tc.body)
			if err != nil || (link != "") != tc.want {
				t.Fatalf("SID query key got %q err %v want %v", link, err, tc.want)
			}
		})
	}
}

func TestWAPReferenceFriendListRenderEmptyGolden(t *testing.T) {
	wants := map[string]string{
		"1": "<p align=\"left\"><a href=\"/h/back?x=1&y=2\">[\u8fd4\u56de\u6e90\u6765\u9875]</a><br/>" +
			"\u8f93\u5165\u4f1a\u5458ID:<input type=\"text\" name=\"key\" value=\"H{0042&}\" size=\"8\"/>" +
			"<anchor><go href=\"/h/bbs/friendlist.aspx\" method=\"get\" accept-charset=\"utf-8\">" +
			"<postfield name=\"action\" value=\"class\" /><postfield name=\"siteid\" value=\"1000\" />" +
			"<postfield name=\"classid\" value=\"9\" /><postfield name=\"key\" value=\"$(key)\" />" +
			"<postfield name=\"backurl\" value=\"H{back?x=1&y=2}\" /><postfield name=\"friendtype\" value=\"0\" />" +
			"<postfield name=\"sid\" value=\"SID\" /></go>\u641c\u7d22</anchor><br/>---------<br/><PAGE_TOP>" +
			"\u6ca1\u6709\u6211\u7684\u597d\u53cb<br/><PAGE_BOTTOM>" +
			"<a href=\"/h/back?x=1&y=2\">\u8fd4\u56de\u6e90\u6765\u9875</a><br/>" +
			"<a href=\"/h/bbs/friendlist_del.aspx?action=delall&amp;siteid=1000&amp;classid=9&amp;friendtype=0&amp;backurl=E{back?x=1&y=2}&amp;page=3\">\u6e05\u7a7a\u6211\u7684\u597d\u53cb</a><br/>" +
			"<a href=\"/h/wapindex.aspx?siteid=1000&amp;classid=0\">\u8fd4\u56de\u9996\u9875</a><VS></p>",
		"2": "<div class=\"subtitle\">\u6211\u7684\u597d\u53cb</div><div class=\"content\">" +
			"<form name=\"f\" action=\"/h/bbs/friendlist.aspx\" method=\"post\">" +
			"\u8f93\u5165\u4f1a\u5458ID:<input type=\"text\" name=\"key\" value=\"H{0042&}\" size=\"8\"/>" +
			"<input type=\"hidden\" name=\"action\" value=\"class\" /><input type=\"hidden\" name=\"siteid\" value=\"1000\" />" +
			"<input type=\"hidden\" name=\"classid\" value=\"9\" /><input type=\"hidden\" name=\"backurl\" value=\"H{back?x=1&y=2}\" />" +
			"<input type=\"hidden\" name=\"friendtype\" value=\"0\" /><input type=\"hidden\" name=\"sid\" value=\"SID\" />" +
			"<input type=\"submit\" name=\"g\" value=\"\u641c\u7d22\"/></form></div><PAGE_TOP>" +
			"<div class=\"tip\">\u6ca1\u6709\u6211\u7684\u597d\u53cb</div><PAGE_BOTTOM>" +
			"<div class=\"btBox\"><div class=\"bt1\"><a href=\"/h/back?x=1&y=2\">\u8fd4\u56de\u6e90\u6765\u9875</a> " +
			"<a href=\"/h/bbs/friendlist_del.aspx?action=delall&amp;siteid=1000&amp;classid=9&amp;friendtype=0&amp;backurl=E{back?x=1&y=2}&amp;page=3\">\u6e05\u7a7a\u6211\u7684\u597d\u53cb</a> " +
			"<a href=\"/h/wapindex.aspx?siteid=1000&amp;classid=0\">\u8fd4\u56de\u9996\u9875</a></div></div>",
	}
	for _, ver := range []string{"1", "2"} {
		t.Run(ver, func(t *testing.T) {
			f := newFriendListRenderFixture(ver)
			if renderFriendListFixture(t, f) {
				t.Fatal("ordinary body ended response")
			}
			wantBody := wants[ver]
			if f.s.StrHTML.String() != wantBody {
				t.Fatalf("body\ngot: %s\nwant: %s", f.s.StrHTML.String(), wantBody)
			}
			wantWrites := []string{"\r\n", "<TOP>", wantBody, "<ERROR>", "<DOWN>", "\r\n\r\n\r\n"}
			if !slices.Equal(f.writes, wantWrites) {
				t.Fatalf("write boundaries: got %q want %q", f.writes, wantWrites)
			}
			if strings.Contains(f.output.String(), "C{") {
				t.Fatal("normal body was converted")
			}
		})
	}
}

func TestWAPReferenceFriendListRenderTypesRowsAndNil(t *testing.T) {
	labels := map[string]string{"0": "\u6211\u7684\u597d\u53cb", "1": "\u6211\u7684\u9ed1\u540d\u5355", "2": "\u6211\u7684\u8ffd\u6c42", "4": "\u8ffd\u6c42\u6211\u7684\u4eba", "5": "\u6211\u63a8\u8350\u7684\u4eba", "04": ""}
	for _, ver := range []string{"1", "2", "other"} {
		for _, typ := range []string{"0", "1", "2", "4", "5", "04"} {
			t.Run(ver+"/"+typ, func(t *testing.T) {
				f := newFriendListRenderFixture(ver)
				f.s.FriendType = legacy.TextFromString(typ)
				f.s.List = friendListRenderRows()
				f.s.Index = 20
				renderFriendListFixture(t, f)
				body := f.s.StrHTML.String()
				if f.s.Index != 22 || !strings.Contains(body, "21.<a") || !strings.Contains(body, "22.<a") {
					t.Fatalf("index/body: %d %s", f.s.Index, body)
				}
				if !slices.ContainsFunc(f.events, func(e friendListRenderEvent) bool { return e.name == "top:"+labels[typ] }) {
					t.Fatal("wrong title")
				}
				if ver != "1" && (!strings.Contains(body, "<div class=\"line1\">21.") || !strings.Contains(body, "<div class=\"line2\">22.")) {
					t.Fatal("alternating HTML rows")
				}
				if !strings.Contains(body, "DATE101") || !strings.Contains(body, "DATE202") {
					t.Fatal("row date conversion")
				}
				profileBack := "encode:bbs/friendlist.aspx?siteid=1000&amp;classid=9&amp;friendtype=" + typ + "&amp;key=0042&"
				messageBack := "encode:bbs/friendlist.aspx?siteid=1000&amp;classid=9&friendtype=" + typ
				for _, name := range []string{profileBack, messageBack} {
					if !slices.ContainsFunc(f.events, func(e friendListRenderEvent) bool { return e.name == name }) {
						t.Fatalf("missing original nested return %q", name)
					}
				}
				if link, err := friendListRenderSIDLink(body); err != nil || link != "" {
					t.Fatalf("ordinary link has SID or invalid encoding: %q, %v", link, err)
				}
				if typ == "4" {
					if !strings.Contains(body, "&amp;touserid=42&amp;backurl=") || !strings.Contains(body, "H{sender<42>}") || strings.Contains(body, "recipient<&>") || strings.Contains(body, "action=del&amp;") || strings.Contains(body, "friendlist_mod.aspx") || strings.Contains(body, "\u5907\u6ce8:") {
						t.Fatal("incoming row target/actions")
					}
					if strings.Contains(body, "action=delall") != (ver == "1") {
						t.Fatal("type4 clear-link WML/HTML distinction")
					}
				} else {
					for _, part := range []string{"&amp;touserid=73&amp;backurl=", "H{recipient<&>}", "<br/>\u5907\u6ce8:H{remark<&>}", "friendlist_del.aspx?action=del&amp;siteid=1000&amp;classid=9&amp;id=11", "friendlist_mod.aspx?action=&amp;siteid=1000&amp;classid=9&amp;id=11"} {
						if !strings.Contains(body, part) {
							t.Fatalf("missing %q", part)
						}
					}
				}
				if strings.Contains(body, "\u4ee5\u4e0b\u7528\u6237") != (typ == "1") {
					t.Fatal("blacklist note")
				}
			})
		}
		for _, list := range []struct {
			name string
			rows []*auth.WAPReferenceFriendListItem
		}{{"nil", nil}, {"empty", []*auth.WAPReferenceFriendListItem{}}} {
			t.Run(ver+"/"+list.name, func(t *testing.T) {
				f := newFriendListRenderFixture(ver)
				f.s.List = list.rows
				renderFriendListFixture(t, f)
				if strings.Contains(f.s.StrHTML.String(), "\u6ca1\u6709\u6211\u7684\u597d\u53cb") != (list.rows == nil) {
					t.Fatal("nil and allocated empty conflated")
				}
			})
		}
	}
}

func TestWAPReferenceFriendListRenderInfoAndConfirm(t *testing.T) {
	labels := map[string]string{
		"OK": "\u64cd\u4f5c\u6210\u529f\uff01", "MY": "\u4e0d\u80fd\u52a0\u81ea\u5df1\uff01", "NOTUSER": "\u5bf9\u65b9\u4e0d\u5b58\uff01", "HASEXIST": "\u5df2\u7ecf\u5b58\u5728\u4e86\uff01",
		"MAX":  "\u62b1\u6b49\uff0c\u4e00\u5929\u53ea\u80fd\u52a010\u4e2a\u597d\u53cb\uff0c\u8bf7\u660e\u5929\u518d\u6765\uff01",
		"LOCK": "\u62b1\u6b49\uff0c\u60a8\u5df2\u7ecf\u88ab\u52a0\u5165\u9ed1\u540d\u5355\uff0c\u8bf7\u6ce8\u610f\u53d1\u5e16\u89c4\u5219\uff01", "INVALID": "Invalid action request.", "CONFIRM": "\u786e\u8ba4\u6dfb\u52a0\u6b64\u4f1a\u5458\uff1f", "ok": "",
	}
	for _, ver := range []string{"1", "2"} {
		for _, info := range []string{"OK", "MY", "NOTUSER", "HASEXIST", "MAX", "LOCK", "INVALID", "CONFIRM", "ok"} {
			t.Run(ver+"/"+info, func(t *testing.T) {
				f := newFriendListRenderFixture(ver)
				f.s.INFO = legacy.TextFromString(info)
				renderFriendListFixture(t, f)
				body := f.s.StrHTML.String()
				if labels[info] != "" && !strings.Contains(body, "<b>"+labels[info]+"</b>") {
					t.Fatalf("INFO %s not rendered", info)
				}
				if info != "CONFIRM" {
					if strings.Contains(body, "actiontoken") || slices.ContainsFunc(f.events, func(e friendListRenderEvent) bool { return e.name == "token" }) {
						t.Fatal("token outside confirmation")
					}
					return
				}
				prefix, ending := "<input type=\"hidden\" name=\"", "\"/>"
				if ver == "1" {
					prefix, ending = "<postfield name=\"", "\" />"
				}
				fields := []struct{ name, value string }{{"action", "addfriend"}, {"siteid", "1000"}, {"classid", "9"}, {"touserid", "73"}, {"friendtype", "0"}, {"backurl", "H{back?x=1&y=2}"}, {"sid", "SID"}, {"actiontoken", "TOKEN"}}
				want := ""
				for _, field := range fields {
					want += prefix + field.name + "\" value=\"" + field.value + ending
				}
				if !strings.Contains(body, want) {
					t.Fatalf("confirmation field order/escaping: %s", body)
				}
				if ver == "1" && !strings.Contains(body, "method=\"post\" accept-charset=\"utf-8\">") || ver != "1" && !strings.Contains(body, "class=\"btn\" value=\"\u786e\u5b9a\u6dfb\u52a0\"/>") {
					t.Fatal("confirmation method/submit")
				}
			})
		}
	}
}

func TestWAPReferenceFriendListRenderRemarkNullAndWhitespace(t *testing.T) {
	for _, remark := range []legacy.Text{nil, legacy.TextFromString(""), legacy.TextFromString(" ")} {
		f := newFriendListRenderFixture("2")
		f.s.List = friendListRenderRows()[:1]
		f.s.List[0].FriendUsername = remark
		renderFriendListFixture(t, f)
		want := remark == nil || len(remark) > 0
		if strings.Contains(f.s.StrHTML.String(), "<br/>\u5907\u6ce8:H{") != want {
			t.Fatalf("remark null/empty/whitespace %v", remark)
		}
	}
}

func TestWAPReferenceFriendListRenderWEBOrder(t *testing.T) {
	f := newFriendListRenderFixture("2")
	f.web = legacy.TextFromString("WEB[view]|[view]")
	f.s.List = friendListRenderRows()[:1]
	if !renderFriendListFixture(t, f) {
		t.Fatal("WEB did not end")
	}
	body := f.s.StrHTML.String()
	if got, want := f.output.String(), "C{WEB"+body+"|"+body+"}"; got != want {
		t.Fatalf("WEB convert-before-raw-replace\ngot %s\nwant %s", got, want)
	}
	if strings.Contains(body, "btBox") || strings.Contains(f.output.String(), "<ERROR>") || strings.Contains(f.output.String(), "<DOWN>") || strings.HasSuffix(f.output.String(), "\r\n") {
		t.Fatal("WEB rendered post-End footer or tail")
	}
	names := []string{}
	for _, e := range f.events {
		if e.name == "response" || e.name == "clear" || e.name == "end" || strings.HasPrefix(e.name, "web:") || strings.HasPrefix(e.name, "convert:") || strings.HasPrefix(e.name, "write:") {
			names = append(names, e.name)
		}
	}
	want := []string{"response", "write:\r\n", "response", "write:<TOP>", "web:9", "response", "clear", "response", "convert:WEB[view]|[view]", "write:" + f.output.String(), "response", "end"}
	if !slices.Equal(names, want) {
		t.Fatalf("WEB receiver/order got %q want %q", names, want)
	}
	wml := newFriendListRenderFixture("1")
	wml.web = legacy.TextFromString("WEB[view]")
	if renderFriendListFixture(t, wml) || slices.ContainsFunc(wml.events, func(e friendListRenderEvent) bool { return strings.HasPrefix(e.name, "web:") }) {
		t.Fatal("WML must not query WEB")
	}
}

func TestWAPReferenceFriendListRenderPrefixCaptureAndReReads(t *testing.T) {
	f := newFriendListRenderFixture("2")
	f.s.FriendType = legacy.TextFromString("4")
	f.s.List = friendListRenderRows()[:1]
	base := f.p.URLEncode
	f.p.URLEncode = func(value legacy.Text) (legacy.Text, error) {
		if strings.Contains(value.String(), "&amp;key=") {
			f.s.HTTPStart = legacy.TextFromString("/changed/")
			f.s.SiteID = legacy.TextFromString("2000")
			f.s.List[0].UserID = 88
		}
		return base(value)
	}
	renderFriendListFixture(t, f)
	body := f.s.StrHTML.String()
	if !strings.Contains(body, "<a href=\"/h/bbs/userinfo.aspx?siteid=1000&amp;classid=9&amp;touserid=42") || !strings.Contains(body, "H{sender<88>}") || !strings.Contains(body, "<a href=\"/changed/bbs/messagelist_add.aspx?siteid=2000&amp;classid=9&amp;types=0&amp;touserid=88") {
		t.Fatal("prefix was re-read late or later row target was captured early")
	}
	if !slices.ContainsFunc(f.events, func(e friendListRenderEvent) bool { return e.name == "nickname:2000:88" }) {
		t.Fatal("nickname arguments not read after URL encoding")
	}
}

func TestWAPReferenceFriendListRenderFailureAtEachCallback(t *testing.T) {
	for _, profile := range []struct{ ver, typ, web string }{{"1", "0", ""}, {"2", "4", ""}, {"2", "0", "WEB[view]"}} {
		makeFixture := func() *friendListRenderFixture {
			f := newFriendListRenderFixture(profile.ver)
			f.s.INFO = legacy.TextFromString("CONFIRM")
			f.s.FriendType = legacy.TextFromString(profile.typ)
			f.s.List = friendListRenderRows()[:1]
			f.web = legacy.TextFromString(profile.web)
			return f
		}
		baseline := makeFixture()
		renderFriendListFixture(t, baseline)
		for stop, event := range baseline.events {
			t.Run(fmt.Sprintf("%s/%s/%s/%d", profile.ver, profile.typ, profile.web, stop), func(t *testing.T) {
				f := makeFixture()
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
				_, err := RenderWAPReferenceFriendList(f.s, f.p)
				if !errors.Is(err, sentinel) || len(f.events) != stop+1 {
					t.Fatalf("error/order got %v events %d want %d", err, len(f.events), stop+1)
				}
				if f.output.String() != event.output || f.s.StrHTML.String() != event.body {
					t.Fatalf("failed callback committed later output/body: %s", event.name)
				}
			})
		}
	}
}

func TestWAPReferenceFriendListRenderMissingDependenciesAndNull(t *testing.T) {
	for _, setup := range []struct {
		name string
		set  func(*friendListRenderFixture)
	}{{"state", func(f *friendListRenderFixture) { f.s = nil }}, {"base", func(f *friendListRenderFixture) { f.s.WAPLoadBodyState = nil }}, {"sid state", func(f *friendListRenderFixture) { f.s.SIDReadState = nil }}, {"row", func(f *friendListRenderFixture) { f.s.List = []*auth.WAPReferenceFriendListItem{nil} }}} {
		t.Run(setup.name, func(t *testing.T) {
			f := newFriendListRenderFixture("2")
			setup.set(f)
			_, err := RenderWAPReferenceFriendList(f.s, f.p)
			var null *WAPPersonalRenderError
			if !errors.As(err, &null) || null.CLRType() != "System.NullReferenceException" {
				t.Fatalf("got %v", err)
			}
		})
	}
	for _, setup := range []struct {
		name string
		set  func(*friendListRenderFixture)
	}{{"html", func(f *friendListRenderFixture) { f.p.HTMLText = nil }}, {"encode", func(f *friendListRenderFixture) { f.p.URLEncode = nil }}, {"web", func(f *friendListRenderFixture) { f.p.WEB = nil }}, {"token", func(f *friendListRenderFixture) {
		f.s.INFO = legacy.TextFromString("CONFIRM")
		f.p.GetAddFriendActionToken = nil
	}}, {"date", func(f *friendListRenderFixture) { f.s.List = friendListRenderRows(); f.p.DateTimeText = nil }}, {"nickname", func(f *friendListRenderFixture) {
		f.s.List = friendListRenderRows()
		f.s.FriendType = legacy.TextFromString("4")
		f.p.GetNickNameFromID = nil
	}}, {"vs", func(f *friendListRenderFixture) { f.s.Ver = legacy.TextFromString("1"); f.p.GetVS = nil }}} {
		t.Run(setup.name, func(t *testing.T) {
			f := newFriendListRenderFixture("2")
			setup.set(f)
			_, err := RenderWAPReferenceFriendList(f.s, f.p)
			if !errors.Is(err, auth.ErrWAPReferenceFriendListPending) {
				t.Fatalf("missing dependency got %v", err)
			}
		})
	}
}

func TestWAPReferenceFriendListRenderNullResponseStillEvaluatesArgument(t *testing.T) {
	f := newFriendListRenderFixture("2")
	response := f.p.Response
	calls := 0
	f.p.Response = func() (func(legacy.Text) error, error) {
		calls++
		if calls == 2 {
			return nil, nil
		}
		return response()
	}
	_, err := RenderWAPReferenceFriendList(f.s, f.p)
	var null *WAPPersonalRenderError
	if !errors.As(err, &null) || f.output.String() != "\r\n" || !slices.ContainsFunc(f.events, func(e friendListRenderEvent) bool { return strings.HasPrefix(e.name, "top:") }) {
		t.Fatalf("null receiver evaluation: %v output %q", err, f.output.String())
	}
}
