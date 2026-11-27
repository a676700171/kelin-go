package render

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func bookAddRenderState(t *testing.T, ver string) *auth.WAPBookAddState {
	t.Helper()
	x := legacy.TextFromString
	s, err := auth.NewWAPBookAddState(func(legacy.Text) (legacy.Text, error) { return x("0"), nil })
	if err != nil {
		t.Fatal(err)
	}
	s.Ver, s.Lang, s.SiteID, s.ClassID, s.SID = x(ver), x("0"), x("1000"), x("42"), x("sid")
	s.HTTPStart, s.Page, s.R = x("http://wap.test/"), x("2"), x("77")
	s.BookTitle, s.BookContent = x("TITLE"), x("CONTENT")
	s.ReShow, s.SendMoney, s.ViewType, s.ViewMoney = x("3"), x("4"), x("6"), x("5")
	s.GetID, s.GetMoney, s.GetExpr = 123, x("7"), x("8")
	s.TitleMax, s.ContentMax, s.CheckBBSCount = x("2"), x("3"), x("10")
	site, user := auth.NewWAPUserModel(), auth.NewWAPUserModel()
	site.SiteMoneyName, site.IsCheck, user.Money = x("COIN"), 1, 99
	s.Site, s.User = site, user
	return s
}

func bookAddRenderSteps(output *legacy.Text, events *[]string) WAPBookAddRenderSteps {
	x := legacy.TextFromString
	event := func(name string) {
		if events != nil {
			*events = append(*events, name)
		}
	}
	return WAPBookAddRenderSteps{
		Top:           func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { event("top"); return x("TOP"), nil },
		Down:          func(*auth.WAPWMLContext) (legacy.Text, error) { event("down"); return x("DOWN"), nil },
		GetVS:         func(*auth.WAPWMLContext) (legacy.Text, error) { event("vs"); return x("VS"), nil },
		SiteMoneyName: auth.WAPSiteMoneyName,
		WEB:           func(legacy.Text) (legacy.Text, error) { event("web"); return x(""), nil },
		Convert: func(v legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) {
			event("convert")
			return slices.Clone(v), nil
		},
		Write: func(v legacy.Text) error { event("write"); *output = append(*output, v...); return nil },
		Clear: func() error { event("clear"); *output = legacy.Text{}; return nil },
		End:   func() error { event("end"); return nil },
	}
}

func bookAddExpectedOptions() string {
	return "<option value=\"0\">0_\u7279\u6b8a\u8d34\u2193</option><option value=\"1\">1_\u767b\u5f55\u53ef\u89c1</option>" +
		"<option value=\"2\">2_\u624b\u673a\u53ef\u89c1</option><option value=\"3\">3_\u56de\u590d\u53ef\u89c1</option>" +
		"<option value=\"4\">4_\u91d1\u94b1\u53ef\u89c1\u9700\u8981</option><option value=\"5\">5_\u7ecf\u9a8c\u53ef\u89c1\u9700\u8981</option>" +
		"<option value=\"6\">6_\u4ed8\u8d39COIN\u53ef\u89c1\u9700\u8981</option><option value=\"7\">7_\u4ed8\u8d39RMB\u53ef\u89c1\u9700\u8981</option>"
}

func bookAddExpectedExplanation() string {
	return "\u8bf4\u660e:\u4e0b\u62c9\u64cd\u4f5c\u7684\u7279\u6b8a\u8d34\u63a7\u5236\u5f00\u59cb[go]\uff0c\u81ea\u5b9a\u4e49\u5206\u9875[next]\u3002\u4e5f\u53ef\u4ee5\u5b8c\u5168\u7528UBB\u7279\u6b8a\u8d34\u6765\u5b9e\u73b0\uff0c\u8bf7\u67e5\u770bUBB\u65b9\u6cd5\u3002<br/>"
}

func bookAddExpectedOtherLinks(wml bool) string {
	s := "<a href=\"http://wap.test/bbs/book_view_sendmoney.aspx?action=class&amp;classid=42&amp;siteid=1000&amp;sid=sid\">\u53d1\u8868\u6d3e\u5e01\u8d34</a><br/>" +
		"<a href=\"http://wap.test/bbs/book_view_add.aspx?action=friends&amp;classid=42&amp;siteid=1000&amp;sid=sid\">\u53d1\u8868\u4ea4\u53cb\u8d34</a><br/>" +
		"<a href=\"http://wap.test/bbs/book_view_addvote.aspx?action=class&amp;siteid=1000&amp;classid=42&amp;page=2&amp;sid=sid\">\u53d1\u8868\u6295\u7968\u8d34</a><br/>" +
		"<a href=\"http://wap.test/bbs/book_view_addfile.aspx?action=class&amp;siteid=1000&amp;classid=42&amp;page=2&amp;sid=sid\">\u53d1\u8868\u6587\u4ef6\u8d34</a><br/>" +
		"<a href=\"http://wap.test/bbs/book_view_ubb.aspx?action=class&amp;siteid=1000&amp;classid=42&amp;page=2&amp;sid=sid&amp;backurl=bbs%2fbook_view_add.aspx%3fsiteid%3d1000%26classid%3d42\">\u67e5\u770bUBB\u65b9\u6cd5</a>"
	if wml {
		s += "<br/><br/>"
	}
	return s
}

func bookAddExpectedBackLinks() string {
	return "<a href=\"http://wap.test/bbs/book_list.aspx?action=class&amp;siteid=1000&amp;classid=42&amp;page=2&amp;sid=sid\">\u8fd4\u56de\u5217\u8868</a> " +
		"<a href=\"http://wap.test/wapindex.aspx?siteid=1000&amp;classid=0&amp;sid=sid\">\u8fd4\u56de\u9996\u9875</a> "
}

// Fixed output copied from the UTF8-BOM ASPX expressions, not from the Go
// renderer. Both complete form surfaces include all eight visibility choices.
func bookAddExpectedForm(wml bool) string {
	s := "<select name=\"face\"><option value=\"\">\u8868\u60c5</option></select><select name=\"stype\"><option value=\"\">\u7c7b\u522b</option></select><br/>\u6807\u9898*:<br/>"
	if wml {
		s += "<input type=\"text\" name=\"book_title77\" value=\"TITLE\"/><br/>\u5185\u5bb9*:<br/><input type=\"text\"  name=\"book_content77\" value=\"CONTENT\" /><br/>"
	} else {
		s = "<form name=\"f\" action=\"http://wap.test/bbs/book_view_add.aspx\" method=\"post\">" + s
		s += "<input type=\"text\" name=\"book_title\" value=\"TITLE\"/><br/>\u5185\u5bb9*:<br/><textarea name=\"book_content\" rows=\"5\" style=\"width:100%\">CONTENT</textarea><br/>"
	}
	s += "\u60ac\u8d4f\u5e01:<input type=\"text\" format=\"*N\" name=\"sendmoney\" value=\"4\" size=\"4\" /><br/><select name=\"viewtype\" value=\"6\">" + bookAddExpectedOptions() +
		"</select><br/>\u9700\u8981:<input type=\"text\" format=\"*N\" name=\"viewmoney\" value=\"5\" size=\"4\" /><br/>"
	if wml {
		s += "<anchor><go href=\"http://wap.test/bbs/book_view_add.aspx\" method=\"post\" accept-charset=\"utf-8\">" +
			"<postfield name=\"action\" value=\"gomod\"/><postfield name=\"classid\" value=\"42\"/><postfield name=\"siteid\" value=\"1000\"/><postfield name=\"page\" value=\"2\"/>" +
			"<postfield name=\"book_title\" value=\"$(book_title77)\"/><postfield name=\"book_content\" value=\"$(book_content77)\"/><postfield name=\"face\" value=\"$(face)\"/>" +
			"<postfield name=\"stype\" value=\"$(stype)\"/><postfield name=\"viewtype\" value=\"$(viewtype)\"/><postfield name=\"viewmoney\" value=\"$(viewmoney)\"/>" +
			"<postfield name=\"sendmoney\" value=\"$(sendmoney)\"/><postfield name=\"sid\" value=\"sid\"/></go>\u53d1 \u8868</anchor><br/><br/>"
	} else {
		s += "<input type=\"hidden\" name=\"action\" value=\"gomod\"/><input type=\"hidden\" name=\"classid\" value=\"42\"/><input type=\"hidden\" name=\"siteid\" value=\"1000\"/>" +
			"<input type=\"hidden\" name=\"page\" value=\"2\"/><input type=\"hidden\" name=\"sid\" value=\"sid\"/><input type=\"submit\" name=\"g\" value=\"\u53d1\u8868\u65b0\u8d34\u5b50\"/></form><br/>"
	}
	return s
}

func TestWAPBookAddRenderFixedOriginalFormsAndMessages(t *testing.T) {
	x := legacy.TextFromString
	for _, ver := range []string{"1", "2", "3", "4"} {
		for _, info := range []string{"", "OK", "NULL", "ERR_FORMAT", "REPEAT", "PWERROR", "MAX", "SENDMONEY", "LOCK", "UNKNOWN"} {
			t.Run(ver+"/"+info, func(t *testing.T) {
				s := bookAddRenderState(t, ver)
				s.INFO, s.ERROR = x(info), x("ERROR")
				var output legacy.Text
				p := bookAddRenderSteps(&output, nil)
				p.Convert = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) {
					t.Fatal("normal original body was unexpectedly converted")
					return nil, nil
				}
				ended, err := RenderWAPBookAdd(s, p)
				status := map[string]string{
					"NULL":       "<b>\u6807\u9898\u6700\u5c112\u5b57\uff0c\u5185\u5bb9\u6700\u5c113\u5b57\uff01</b><br/>",
					"ERR_FORMAT": "<b>\u53d6\u5230\u975e\u6cd5\u503c:\u201c$$(\u201d\u8bf7\u66f4\u6362\u624b\u673a\u6d4f\u89c8\u5668\u6216\u91cd\u65b0\u7f16\u8f91\uff01</b><br/>",
					"REPEAT":     "<b>\u8bf7\u4e0d\u8981\u53d1\u91cd\u590d\u5185\u5bb9\uff01</b><br/>",
					"PWERROR":    "<b>\u5bc6\u7801\u9519\u8bef\uff0c\u8bf7\u91cd\u65b0\u5f55\u5165\u6211\u7684\u5bc6\u7801\uff01</b><br/>",
					"MAX":        "<b>\u4eca\u5929\u4f60\u5df2\u8d85\u8fc7\u53d1\u8d34\u9650\u5236\uff1a10 \u4e2a\u8d34\u5b50\u4e86\uff0c\u8bf7\u660e\u5929\u518d\u6765\uff01</b><br/>",
					"SENDMONEY":  "<b>\u4f60\u5f53\u524d\u7684\u53ea\u6709:99\u4e2a\uff0c\u6240\u4ee5\u4f60\u60ac\u8d4f\u503c\u53ea\u80fd\u5c0f\u4e8e\u6216\u7b49\u4e8e99\u4e2a</b><br/>",
					"LOCK":       "<b>\u62b1\u6b49\uff0c\u60a8\u5df2\u7ecf\u88ab\u52a0\u5165\u9ed1\u540d\u5355\uff0c\u8bf7\u6ce8\u610f\u53d1\u8d34\u89c4\u5219\uff01</b><br/>",
				}[info]
				if info == "OK" {
					status = "<b>\u53d1\u8868\u4e3b\u9898\u6210\u529f\uff01</b> <b>\u5ba1\u6838\u540e\u663e\u793a\uff01</b> \u83b7\u5f97COIN:7\uff0c\u83b7\u5f97\u7ecf\u9a8c:8<br/> " +
						"<a href=\"http://wap.test/bbs/book_view.aspx?siteid=1000&amp;classid=42&amp;id=123&amp;sid=sid\">\u81ea\u52a8\u8fd4\u56de\u4e3b\u9898</a><br/>"
					if s.WML.Timer.String() != "3" || s.WML.URL.String() != "bbs/book_view.aspx?siteid=1000&amp;classid=42&amp;id=123" {
						t.Fatal("success timer/link differs", s.WML.Timer, s.WML.URL)
					}
				}
				form, explanation := "", ""
				if info != "OK" {
					form, explanation = bookAddExpectedForm(ver == "1"), bookAddExpectedExplanation()
				}
				body := "<p>ERROR" + status + form + bookAddExpectedExplanation() + bookAddExpectedOtherLinks(true) + bookAddExpectedBackLinks() + "VS</p>"
				if ver != "1" {
					body = "<div class=\"title\">\u53d1\u8868\u4e3b\u9898</div>ERROR<div class=\"tip\">" + status + "</div><div class=\"content\">" + form + explanation +
						"</div><div class=\"content\">" + bookAddExpectedOtherLinks(false) + "</div><div class=\"mylink\">" + bookAddExpectedBackLinks() + "VS</div>"
				}
				if ended || err != nil || output.String() != "TOP"+body+"DOWN\r\n\r\n\r\n" || s.HTML.String() != body {
					t.Fatalf("fixed ASPX output differs: ended=%v err=%v\nactual=%s\nexpected=%s", ended, err, output.String(), "TOP"+body+"DOWN\r\n\r\n\r\n")
				}
			})
		}
	}
}

func TestWAPBookAddRenderAdminFriendsFacesTypesAndRawUTF16(t *testing.T) {
	x := legacy.TextFromString
	for _, ver := range []string{"1", "2"} {
		s := bookAddRenderState(t, ver)
		s.IsAdmin, s.Action, s.NeedPasswordFlag, s.NeedPassword = true, x("friends"), x("1"), x("PW")
		s.Faces, s.FaceImages, s.Types = []legacy.Text{x("FACE<&>")}, []legacy.Text{x("IMG<&>")}, []legacy.Text{x("TYPE<&>")}
		s.BookTitle, s.BookContent = legacy.Text{0xd800, '<', '&'}, legacy.Text{0xdc00, '<', '&'}
		*s.HTML = legacy.Text{0xdfff}
		var output legacy.Text
		ended, err := RenderWAPBookAdd(s, bookAddRenderSteps(&output, nil))
		if err != nil || ended || !slices.Contains(output, uint16(0xd800)) || !slices.Contains(output, uint16(0xdc00)) || !slices.Contains(output, uint16(0xdfff)) {
			t.Fatal("raw UTF16 was normalized or lost", ver, err)
		}
		for _, required := range []string{"<option value=\"IMG<&>\">FACE<&></option>", "<option value=\"TYPE<&>\">TYPE<&></option>", "name=\"reshow\" value=\"3\"", "name=\"needpw\" value=\"PW\"", "bbs/ModifyUserFriends.aspx?siteid=1000&amp;sid=sid"} {
			if !strings.Contains(output.String(), required) {
				t.Fatal("original form feature missing/escaped", ver, required)
			}
		}
		if ver == "1" && (!strings.Contains(output.String(), "<postfield name=\"reshow\" value=\"$(reshow)\"/>") || !strings.Contains(output.String(), "<postfield name=\"needpw\" value=\"$(needpw)\"/>")) {
			t.Fatal("admin/password WML postfields disappeared")
		}
	}
}

func TestWAPBookAddRenderCustomReplacesBeforeConvertAndEnds(t *testing.T) {
	s := bookAddRenderState(t, "2")
	var output legacy.Text
	var events []string
	p := bookAddRenderSteps(&output, &events)
	web := append(legacy.Text{0xd800}, legacy.TextFromString("A[view]B[view]C")...)
	p.WEB = func(legacy.Text) (legacy.Text, error) { events = append(events, "web"); return web, nil }
	p.Convert = func(value legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
		events = append(events, "convert")
		if w != s.WML || strings.Contains(value.String(), "[view]") || !slices.Contains(value, uint16(0xd800)) || strings.Count(value.String(), "<div class=\"title\">") != 2 || strings.Contains(value.String(), "class=\"mylink\"") {
			t.Fatal("custom conversion lost raw units, replacement order or pre-tail builder")
		}
		return value, nil
	}
	ended, err := RenderWAPBookAdd(s, p)
	if err != nil || !ended || !reflect.DeepEqual(events, []string{"top", "write", "web", "clear", "convert", "write", "end"}) || strings.Contains(output.String(), "TOP") || strings.Contains(output.String(), "DOWN") {
		t.Fatal("custom Clear/Replace/Convert/Write/End differs", ended, err, events)
	}
}

func TestWAPBookAddRenderFailurePrefixesAndGetterOrder(t *testing.T) {
	for _, ver := range []string{"1", "2"} {
		s := bookAddRenderState(t, ver)
		s.Faces, s.FaceImages = []legacy.Text{legacy.TextFromString("FACE")}, nil
		var output legacy.Text
		ended, err := RenderWAPBookAdd(s, bookAddRenderSteps(&output, nil))
		var original *WAPBookAddRenderError
		if ended || !errors.As(err, &original) || original.Kind != "System.NullReferenceException" || output.String() != "TOP" || !strings.HasSuffix(s.HTML.String(), "<option value=\"\">\u8868\u60c5</option>") {
			t.Fatal("array failure changed partial builder/output", ver, ended, err, output.String(), s.HTML.String())
		}
	}
	s := bookAddRenderState(t, "2")
	var output legacy.Text
	var events []string
	p := bookAddRenderSteps(&output, &events)
	p.Response = func() (func(legacy.Text) error, error) { events = append(events, "response"); return nil, nil }
	p.GetLang = func(value legacy.Text) (legacy.Text, error) { events = append(events, "lang"); return value, nil }
	_, err := RenderWAPBookAdd(s, p)
	var original *WAPBookAddRenderError
	if !errors.As(err, &original) || !reflect.DeepEqual(events, []string{"response", "lang", "top"}) || len(*s.HTML) != 0 {
		t.Fatal("Response receiver was not captured before Top arguments", err, events)
	}
}

func TestWAPBookAddRenderLanguagesAndAppendReceiverMutation(t *testing.T) {
	x := legacy.TextFromString
	for _, ver := range []string{"1", "2"} {
		for _, language := range []string{"1", "2"} {
			s := bookAddRenderState(t, ver)
			s.Lang = x(language)
			var output legacy.Text
			p := bookAddRenderSteps(&output, nil)
			p.Top = func(title legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) {
				want := "\u767c\u8868\u4e3b\u984c"
				if language == "2" {
					want = "add subject"
				}
				if title.String() != want {
					t.Fatal("original top language differs", title, language)
				}
				return nil, nil
			}
			if _, err := RenderWAPBookAdd(s, p); err != nil {
				t.Fatal(err)
			}
			labels := []string{"\u6a19\u984c*:<br/>", "\u5167\u5bb9*:<br/>"}
			if language == "2" {
				labels = []string{"Title*:<br/>", "Content*:<br/>", "submit new subject", "view UBB fuction", "Back to list", "Back to index"}
			}
			for _, label := range labels {
				if !strings.Contains(output.String(), label) {
					t.Fatal("translated original form label missing", ver, language, label)
				}
			}
			if ver == "2" && !strings.Contains(output.String(), "<div class=\"title\">\u53d1\u8868\u4e3b\u9898</div>") {
				t.Fatal("original hardcoded HTML heading was translated")
			}
		}
	}
	s := bookAddRenderState(t, "2")
	s.Action = x("friends")
	old, replacement := s.HTML, x("REPLACEMENT")
	var output legacy.Text
	p := bookAddRenderSteps(&output, nil)
	p.GetLang = func(value legacy.Text) (legacy.Text, error) {
		if value.String() == "\u6807\u9898|\u6a19\u984c|Title" {
			s.HTML = &replacement
		}
		if value.String() == "\u5185\u5bb9|\u5167\u5bb9|Content" {
			s.Action = x("class")
		}
		return auth.GetWAPLang(value, s.Lang)
	}
	_, err := RenderWAPBookAdd(s, p)
	if err != nil || !strings.HasSuffix(old.String(), "\u6807\u9898*:<br/>") || !strings.Contains(replacement.String(), "bbs/ModifyUserFriends.aspx") || !strings.HasPrefix(replacement.String(), "REPLACEMENT<input type=\"text\" name=\"book_title\"") {
		t.Fatal("Append receiver capture or pre-helper friends branch changed", err, old.String(), replacement.String())
	}
}

func TestWAPBookAddRenderNilCustomAndEndFailure(t *testing.T) {
	for _, nilWeb := range []bool{false, true} {
		s := bookAddRenderState(t, "2")
		var output legacy.Text
		var events []string
		p := bookAddRenderSteps(&output, &events)
		p.WEB = func(legacy.Text) (legacy.Text, error) {
			events = append(events, "web")
			if nilWeb {
				return nil, nil
			}
			return legacy.TextFromString("[view]"), nil
		}
		failure := errors.New("terminal End")
		p.End = func() error { events = append(events, "end"); return failure }
		ended, err := RenderWAPBookAdd(s, p)
		if nilWeb {
			var original *WAPBookAddRenderError
			if ended || !errors.As(err, &original) || !reflect.DeepEqual(events, []string{"top", "write", "web", "clear"}) || len(output) != 0 {
				t.Fatal("null != empty custom did not Clear before the original failure", ended, err, events)
			}
		} else if !ended || !errors.Is(err, failure) || events[len(events)-1] != "end" || strings.Contains(output.String(), "DOWN") {
			t.Fatal("terminal End error did not preserve its end flag/output", ended, err, events)
		}
	}
}

func TestWAPBookAddRenderSourceBOMAndTailAreExplicit(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "reference", "legacy", "bbs", "Book_View_add.aspx"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(raw, []byte{0xef, 0xbb, 0xbf}) {
		t.Fatal("ASPX encoding changed; reread original before updating fixed outputs")
	}
	start := bytes.LastIndex(raw, []byte("%>"))
	if start < 0 || string(raw[start+2:]) != "\r\n\r\n\r\n" {
		t.Fatal("ASPX literal tail differs")
	}
	for _, required := range []string{"strhtml.Append(\"<option value=\\\"7\\\">7_\u4ed8\u8d39RMB\u53ef\u89c1\u9700\u8981</option>\");", "Response.Write(strhtml);", "isWebHtml.Replace(\"[view]\", strhtml.ToString())"} {
		if !strings.Contains(string(raw), required) {
			t.Fatal("fixed-output source boundary changed", required)
		}
	}
}
