package render

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Root bbs/Book_View.aspx lines 508-656 are the literal/ordering reference.
// SHA256: 221E67151C9D6BDA6F7FBF9DEDB8D973DB7F8DC13E7E2F3274ABF025DD052A5F.
func referenceActionsFixture() (*auth.WAPBookViewState, WAPReferenceBookViewActionsSteps, *referenceAuthorHarness) {
	s, _, h := referenceAuthorFixture()
	text := legacy.TextFromString
	s.Book.ID, s.Book.Suport, s.Book.IsLock = 700, 8, 0
	s.ID, s.LPage, s.SID, s.UserID = text("9"), text("4"), text("SID"), text("0")
	s.CurrentPage = 3
	s.Class = &auth.WAPClassModel{Admin: text("admins")}
	s.ReplyShowInfo = text("<reply<&>>")
	nav := text("<NAV>")
	s.PreNextTitle = &nav
	p := WAPReferenceBookViewActionsSteps{
		Common: WAPBookViewUpperRenderSteps{
			Query: func() (legacy.Text, error) { return h.result("Query", "QUERY") },
			URLEncode: func(value legacy.Text) (legacy.Text, error) {
				return h.result("URLEncode", "ENC", value)
			},
		},
		CheckManager: func(levels, admin legacy.Text) (bool, error) {
			_, err := h.result("CheckManager", "", levels, admin)
			return true, err
		},
		IsNeedSecret: func(state *auth.WAPBookViewState) (bool, error) {
			_, err := h.result("IsNeedSecret", "", state)
			return true, err
		},
		ReplyActionToken: func(state *auth.WAPBookViewState) (legacy.Text, error) {
			return h.result("ReplyActionToken", "TOKEN", state)
		},
		ShowAjax: func(state *auth.WAPBookViewState) (legacy.Text, error) {
			return h.result("ShowAjax", "0", state)
		},
		ReplyBeforeLogin: func(state *auth.WAPBookViewState) (legacy.Text, error) {
			return h.result("ReplyBeforeLogin", "0", state)
		},
	}
	return s, p, h
}

const referenceActionsBeforeManager = `<seed><div class="share-area"><a href="javascript:;" onclick="getgood('bbs700','/bbs/ajax.aspx?type=good&id=700')" class="share-total" id="share-area"><span class="active" id="bbs700">8</span></a>` +
	`<script type="text/javascript" src="/Template/default/js/cookies.js"></script>` +
	"<script type=\"text/javascript\">\n" +
	"function getgood(messageid,gourl){\n" +
	"var ck='KL_'+messageid;\n" +
	"var s=getCookie(ck);\n" +
	"if(s!=null){showBox('\u5df2\u8d5e');return;}\n" +
	"myajax('GET',gourl,messageid);\n" +
	"}\n" +
	"function fnTrue(num,messageid){\n" +
	"if(messageid=='bbsface') {\n" +
	"if(num.indexOf(\"SmohanFaceBox\") > 0){ document.getElementById('showfacelist').innerHTML = num; }\n" +
	"}else if(messageid=='bbsre'){\n" +
	"document.getElementById('submit').disabled = ''; document.getElementById('submit').value='\u5feb\u901f\u56de\u590d'; " +
	"\n var st1 = num.indexOf('<!--listX-->');\n var et1 = num.indexOf('<!--listY-->');" +
	"\n var st = num.indexOf('<!--listS-->');\n var et = num.indexOf('<!--listE-->');" +
	"\n if(st1 < 0 || et1 < 0){}else{showBox(num.substring(st1 + 12,et1)); } " +
	"\n if(st < 0 || et < 0){}else{document.getElementById('bbsrelist').innerHTML = num.substring(st + 12,et); } " +
	"}else{\n" +
	"if(num.length > 0){\n" +
	"  setCookie2('KL_'+messageid, 'wxcs', 's3600');  document.getElementById(messageid).innerHTML = num;  showBox('  +1  ');}else{\n" +
	"showBox('\u7f51\u7edc\u95ee\u9898\uff0c\u63d0\u4ea4\u5931\u8d25\uff01');}\n" +
	"}\n" +
	"}\n" +
	"function fnFalse(messageid){showBox('\u7f51\u7edc\u95ee\u9898\uff0c\u63d0\u4ea4\u5931\u8d25\uff01');if(messageid=='bbsre'){document.getElementById('submit').disabled = ''; document.getElementById('submit').value='\u5feb\u901f\u56de\u590d';} }\n" +
	"</script>\n" +
	`<a href="/root/bbs/Share.aspx?action=fav&amp;siteid=S&amp;classid=C&amp;id=9&amp;vpage=3&amp;lpage=4" class="fav-link add">` + "\u6536\u85cf" + `</a>` +
	`<div class="bbs-data" id="bbsviewdata"> </div><div class="bbs-more" id="myfilejb"> </div></div><div class="listcd" id="Money">`

const referenceActionsReward = ` <a href="/root/bbs/SendMoney_freeMain.aspx?action=sendmoney&amp;classid=C&amp;id=9&amp;touserid=P&amp;siteid=S">` + "\u6253\u8d4f" + `</a> `
const referenceActionsBackTop = ` <a href="#">` + "\u56de\u9876" + `</a>`
const referenceActionsBeforeFollow = referenceActionsBeforeManager + referenceActionsReward + `<a href="/root/bbs/Report_add.aspx?siteid=S&amp;classid=C&amp;page=4&amp;id=9">` + "\u4e3e\u62a5" + `</a>`
const referenceActionsLocked = referenceActionsBeforeFollow + `<a href="/bbs/FriendList.aspx?action=addfriend&friendtype=0&siteid=S&touserid=41&backurl=ENC">` + "\u5173\u6ce8" + `</a>` +
	`<a href="/root/bbs/Book_View_admin.aspx?siteid=S&amp;classid=C&amp;id=9&amp;lpage=4">` + "\u7ba1\u7406" + `</a></div><NAV></div>`
const referenceActionsBeforeSecret = referenceActionsLocked + `<div class="pj"><div id="comments"><div class="comment-post" id="comment-post">` +
	`<h3 style="margin-bottom:-20px; padding-top:5px;">` + "\u53d1\u8868\u56de\u590d" + `</h3><form name="f" action="/root/bbs/book_re.aspx" method="post"><p class="num">&nbsp; &nbsp;</p>` +
	`<textarea name="content" id="content"  onselect="storeCaret();" onclick="storeCaret();" onkeyup="storeCaret();" rows="5" class="KL_textarea" style="width:99%; color:#999;"><reply<&>></textarea><br/>`
const referenceActionsSecret = "\u672c\u7248\u6697\u53f7*:" + `<input type="text" name="secret" value="" size="10" /><br/>`
const referenceActionsBeforeToken = referenceActionsBeforeSecret + referenceActionsSecret + `<input type="hidden" name="action" value="add"/>`
const referenceActionsToken = `<input type="hidden" name="actiontoken" value="TOKEN"/>`
const referenceActionsBeforeAjax = referenceActionsBeforeToken + referenceActionsToken +
	`<input type="hidden"  name="id" value="9"/><input type="hidden"  name="siteid" value="S"/><input type="hidden"  name="lpage" value="4"/><input type="hidden"  name="classid" value="C"/><input type="hidden"  name="sid" value="SID"/><div class="gdpl">` +
	`<span id="showfacelist"></span><a href="javascript:showface();" class="bbsface" title="` + "\u8868\u60c5" + `"></a>&nbsp;&nbsp;<input type="checkbox" value="0" onclick="this.value=(this.value==0)?1:0" style="top:0px;width:14px; height: 14px;" name="sendmsg"><y style="font-size: 12px;color:#777;">` + "\u901a\u77e5\u697c\u4e3b" + `</y>` +
	"\n<script type=\"text/javascript\"> var closes = 1;" +
	"\n function showface() { " +
	"\nvar obj = document.createElement('div');" +
	"\nobj.id = \"faceRe\";" +
	"\nobj.style.cssText = 'position:fixed; top:0px; right:0px; bottom:0px; left:0px; z-index:98;';" +
	"\nobj.onclick = function() {" +
	"\n\tdocument.getElementById(\"SmohanFaceBox\").style['dis'+'play'] = \"none\";" +
	"\n\tdocument.body.removeChild(this);" +
	"\n}" +
	"\ndocument.body.appendChild(obj);" +
	"\nif (document.getElementById(\"SmohanFaceBox\")) {" +
	"\n\tdocument.getElementById(\"SmohanFaceBox\").style['dis'+'play'] = \"block\";" +
	"\n} else {" +
	"\n var strhtml =\"<div id='SmohanFaceBox' onClick='hiddenface(1)'><span class='Corner'></span><div class='Content'><h3><span>\u5e38\u7528\u8868\u60c5</span><a class='close' href='javascript:hiddenface(1);' title='\u5173\u95ed'></a></h3><ul><img src='/Template/default/img/loads.gif' alt='.'/>\u6b63\u5728\u52a0\u8f7d\u4e2d...</ul></div></div>\" ;\n  document.getElementById('showfacelist').innerHTML = strhtml; closes = 0; myajax('GET','/bbs/ajax.aspx?type=face&siteid=S&classid=C','bbsface');" +
	"\ndocument.getElementById(\"faceLoad\").style['dis'+'play'] = 'none';" +
	"\n}" +
	"\n}" +
	"\n function hiddenface(a) { if(a==1){ document.getElementById('SmohanFaceBox').style['dis'+'play'] = 'none'; closes = 1 ;}else {document.getElementById('SmohanFaceBox').style['dis'+'play'] = 'block'; closes = 0 ;} }" +
	"\n function storeCaret() { \n var textEl = f.content; \n if (textEl.createTextRange) \n textEl.caretPos = document.selection.createRange().duplicate(); \n }" +
	"\n function addubb(ubb) {" +
	"\nvar textEl = f.content;" +
	"\nvar text = ubb;" +
	"\nif (textEl.createTextRange && textEl.caretPos) {" +
	"\n   var caretPos = textEl.caretPos;" +
	"\n   caretPos.text = caretPos.text.charAt(caretPos.text.length - 1) == ' ' ? text + ' ' : text;" +
	"\n }" +
	"\n else {" +
	"\n   textEl.value = textEl.value + text; }" +
	"\n} " +
	"\n</script>\n"

const referenceActionsSubmit = `<input type="submit" name="g" class="open2" id="submit" value="` + "\u5feb\u901f\u56de\u590d" + `"/>`
const referenceActionsButton = `<input type="button" name="g" class="open2" id="submit" onClick="gosubmit();" value="` + "\u5feb\u901f\u56de\u590d" + `"/>`
const referenceActionsBeforeLogin = referenceActionsBeforeAjax + referenceActionsSubmit +
	`<div class="fujian" id="reset"><a href="/root/bbs/book_re_addfile.aspx?action=class&amp;siteid=S&amp;classid=C&amp;id=9&amp;lpage=4">` + "\u9644\u4ef6" + `</a></div></div></form></div></div></div>`
const referenceActionsExpected = referenceActionsBeforeLogin +
	"\n<script type=\"text/javascript\"> \n function gosubmit() \n{ \n if('0'=='0' && '0'=='0'){showBox('\u8bf7\u5148\u767b\u5f55\u7f51\u7ad9\uff01');return;}; if(document.getElementById('content').value==''){showBox('\u56de\u590d\u4e0d\u80fd\u4e3a\u7a7a\uff01');return;}; document.getElementById('submit').disabled = 'disabled'; document.getElementById('submit').value='\u63d0\u4ea4\u4e2d...'; \n myajax('POST',getFormUrl(f),'bbsre'); \n}  \n" +
	"\n</script>\n"

func TestWAPReferenceBookViewActionsLiteralAndCallOrder(t *testing.T) {
	s, p, h := referenceActionsFixture()
	if err := AppendWAPReferenceBookViewActions(s, p); err != nil {
		t.Fatal(err)
	}
	if got := s.HTML.String(); got != referenceActionsExpected {
		t.Fatalf("literal body or LF mismatch\ngot:  %q\nwant: %q", got, referenceActionsExpected)
	}
	want := []referenceAuthorCall{
		{"CheckManager", []any{"|00|01|03|04|", "admins"}},
		{"Query", []any{}}, {"URLEncode", []any{"QUERY"}},
		{"IsNeedSecret", []any{s}}, {"ReplyActionToken", []any{s}},
		{"ShowAjax", []any{s}}, {"ReplyBeforeLogin", []any{s}},
	}
	if !reflect.DeepEqual(h.calls, want) {
		t.Fatalf("helper trace mismatch\ngot: %#v\nwant: %#v", h.calls, want)
	}
	if strings.Contains(s.HTML.String(), `<select name="face">`) {
		t.Fatal("commented face select was executed")
	}
}

func TestWAPReferenceBookViewActionsBranches(t *testing.T) {
	for _, c := range []struct {
		name, ajax      string
		lock            int64
		manager, secret bool
	}{
		{"all-original-branches", "0", 0, true, true},
		{"manager-false", "0", 0, false, true}, {"secret-false", "0", 0, true, false},
		{"ajax-one", "1", 0, true, true}, {"ajax-double-zero", "00", 0, true, true},
		{"ajax-empty", "", 0, true, true},
		{"locked-one", "0", 1, true, true}, {"locked-minus-one", "0", -1, false, false},
		{"locked-two", "0", 2, true, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, p, h := referenceActionsFixture()
			s.Book.IsLock = c.lock
			p.CheckManager = func(levels, admin legacy.Text) (bool, error) {
				_, err := h.result("CheckManager", "", levels, admin)
				return c.manager, err
			}
			p.IsNeedSecret = func(state *auth.WAPBookViewState) (bool, error) {
				_, err := h.result("IsNeedSecret", "", state)
				return c.secret, err
			}
			p.ShowAjax = func(state *auth.WAPBookViewState) (legacy.Text, error) {
				return h.result("ShowAjax", c.ajax, state)
			}
			if err := AppendWAPReferenceBookViewActions(s, p); err != nil {
				t.Fatal(err)
			}
			want, getterCount := referenceActionsExpected, 1
			if c.lock != 0 {
				want, getterCount = referenceActionsLocked, 0
			} else {
				if !c.secret {
					want = strings.Replace(want, referenceActionsSecret, "", 1)
				}
				if c.ajax != "0" {
					want = strings.Replace(want, referenceActionsSubmit, referenceActionsButton, 1)
				}
			}
			if !c.manager {
				want = strings.Replace(want, referenceActionsReward, referenceActionsBackTop, 1)
			}
			if s.HTML.String() != want {
				t.Fatalf("branch output mismatch\ngot: %q\nwant: %q", s.HTML.String(), want)
			}
			for _, name := range []string{"IsNeedSecret", "ReplyActionToken", "ShowAjax", "ReplyBeforeLogin"} {
				if h.count(name) != getterCount {
					t.Fatalf("wrong reached-only %s count: %#v", name, h.calls)
				}
			}
		})
	}
}

func TestWAPReferenceBookViewActionsLockedSkipsMissingReplyGetters(t *testing.T) {
	s, p, h := referenceActionsFixture()
	s.Book.IsLock = 1
	p.IsNeedSecret, p.ReplyActionToken, p.ShowAjax, p.ReplyBeforeLogin = nil, nil, nil, nil
	if err := AppendWAPReferenceBookViewActions(s, p); err != nil {
		t.Fatal(err)
	}
	if s.HTML.String() != referenceActionsLocked || len(h.calls) != 3 {
		t.Fatalf("locked post reached reply dependencies: body=%s calls=%#v", s.HTML.String(), h.calls)
	}
}

func TestWAPReferenceBookViewActionsMissingHelperPending(t *testing.T) {
	for _, c := range []struct {
		name   string
		clear  func(*WAPReferenceBookViewActionsSteps)
		prefix string
	}{
		{"CheckManager", func(p *WAPReferenceBookViewActionsSteps) { p.CheckManager = nil }, referenceActionsBeforeManager},
		{"Query", func(p *WAPReferenceBookViewActionsSteps) { p.Common.Query = nil }, referenceActionsBeforeFollow},
		{"IsNeedSecret", func(p *WAPReferenceBookViewActionsSteps) { p.IsNeedSecret = nil }, referenceActionsBeforeSecret},
		{"ReplyActionToken", func(p *WAPReferenceBookViewActionsSteps) { p.ReplyActionToken = nil }, referenceActionsBeforeToken},
		{"ShowAjax", func(p *WAPReferenceBookViewActionsSteps) { p.ShowAjax = nil }, referenceActionsBeforeAjax},
		{"ReplyBeforeLogin", func(p *WAPReferenceBookViewActionsSteps) { p.ReplyBeforeLogin = nil }, referenceActionsBeforeLogin},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, p, _ := referenceActionsFixture()
			c.clear(&p)
			if err := AppendWAPReferenceBookViewActions(s, p); !errors.Is(err, auth.ErrWAPBookViewPending) {
				t.Fatalf("missing helper must remain Pending: %v", err)
			}
			if s.HTML.String() != c.prefix {
				t.Fatalf("missing helper changed prefix\ngot: %q\nwant: %q", s.HTML.String(), c.prefix)
			}
		})
	}
}

func TestWAPReferenceBookViewActionsHelperFailurePrefixes(t *testing.T) {
	failure := errors.New("actions-helper-failed")
	for _, c := range []struct{ name, prefix string }{
		{"CheckManager", referenceActionsBeforeManager}, {"Query", referenceActionsBeforeFollow},
		{"URLEncode", referenceActionsBeforeFollow}, {"IsNeedSecret", referenceActionsBeforeSecret},
		{"ReplyActionToken", referenceActionsBeforeToken}, {"ShowAjax", referenceActionsBeforeAjax},
		{"ReplyBeforeLogin", referenceActionsBeforeLogin},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, p, h := referenceActionsFixture()
			h.failName, h.failOccurrence, h.failure = c.name, 1, failure
			err := AppendWAPReferenceBookViewActions(s, p)
			if !errors.Is(err, failure) {
				t.Fatalf("callback failure lost: %v", err)
			}
			if s.HTML.String() != c.prefix || h.calls[len(h.calls)-1].name != c.name {
				t.Fatalf("failure changed Append prefix or continued: body=%q calls=%#v", s.HTML.String(), h.calls)
			}
		})
	}
}

func TestWAPReferenceBookViewActionsTokenReceiverAndLiveHiddenFields(t *testing.T) {
	s, p, h := referenceActionsFixture()
	old := s.HTML
	newBody := legacy.TextFromString("<new-owner>")
	h.before = func(name string, _ []any) {
		if name == "ReplyActionToken" {
			text := legacy.TextFromString
			s.HTML = &newBody
			s.HTTPStart, s.ID, s.SiteID = text("/token/"), text("99"), text("S9")
			s.ClassID, s.LPage, s.SID, s.UserID = text("C9"), text("44"), text("SID9"), text("77")
		}
	}
	if err := AppendWAPReferenceBookViewActions(s, p); err != nil {
		t.Fatal(err)
	}
	oldWant := referenceActionsBeforeToken + referenceActionsToken
	if old.String() != oldWant || s.HTML != &newBody {
		t.Fatalf("token Append did not retain old receiver: old=%q", old.String())
	}
	want := "<new-owner>" + strings.TrimPrefix(referenceActionsExpected, oldWant)
	want = strings.NewReplacer(
		`name="id" value="9"`, `name="id" value="99"`,
		`name="siteid" value="S"`, `name="siteid" value="S9"`,
		`name="lpage" value="4"`, `name="lpage" value="44"`,
		`name="classid" value="C"`, `name="classid" value="C9"`,
		`name="sid" value="SID"`, `name="sid" value="SID9"`,
		`&siteid=S&classid=C`, `&siteid=S9&classid=C9`,
		`/root/bbs/book_re_addfile.aspx?action=class&amp;siteid=S&amp;classid=C&amp;id=9&amp;lpage=4`, `/token/bbs/book_re_addfile.aspx?action=class&amp;siteid=S9&amp;classid=C9&amp;id=99&amp;lpage=44`,
		`if('0'=='0' && '0'=='0')`, `if('0'=='0' && '77'=='0')`,
	).Replace(want)
	if newBody.String() != want {
		t.Fatalf("post-token fields/receiver not live\ngot: %q\nwant: %q", newBody.String(), want)
	}
}

func TestWAPReferenceBookViewActionsFollowPrefixBeforeQuery(t *testing.T) {
	s, p, h := referenceActionsFixture()
	h.before = func(name string, _ []any) {
		if name == "Query" {
			text := legacy.TextFromString
			s.SiteID, s.ClassID, s.ID, s.LPage, s.HTTPStart = text("S2"), text("C2"), text("22"), text("44"), text("/query/")
			u := *s.ToUser.(*auth.WAPUserModel)
			u.UserID = 99
			s.ToUser = &u
		}
	}
	if err := AppendWAPReferenceBookViewActions(s, p); err != nil {
		t.Fatal(err)
	}
	body := s.HTML.String()
	for _, want := range []string{
		`<a href="/bbs/FriendList.aspx?action=addfriend&friendtype=0&siteid=S&touserid=41&backurl=ENC">`,
		`<a href="/query/bbs/Book_View_admin.aspx?siteid=S2&amp;classid=C2&amp;id=22&amp;lpage=44">`,
		`<form name="f" action="/query/bbs/book_re.aspx" method="post">`,
		`name="siteid" value="S2"`, `name="classid" value="C2"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("follow-prefix/live-navigation mismatch: missing %q in %q", want, body)
		}
	}
	if !strings.HasPrefix(body, referenceActionsBeforeFollow) {
		t.Fatal("query callback retroactively changed preceding links")
	}
}

func TestWAPReferenceBookViewActionsLateGettersUseLiveFields(t *testing.T) {
	s, p, h := referenceActionsFixture()
	h.before = func(name string, _ []any) {
		text := legacy.TextFromString
		if name == "ShowAjax" {
			s.HTTPStart, s.SiteID, s.ClassID, s.ID, s.LPage = text("/ajax/"), text("A"), text("B"), text("33"), text("55")
		}
		if name == "ReplyBeforeLogin" {
			s.UserID = text("66")
		}
	}
	p.ReplyBeforeLogin = func(state *auth.WAPBookViewState) (legacy.Text, error) {
		return h.result("ReplyBeforeLogin", "REB", state)
	}
	if err := AppendWAPReferenceBookViewActions(s, p); err != nil {
		t.Fatal(err)
	}
	body := s.HTML.String()
	for _, want := range []string{
		referenceActionsSubmit,
		`<a href="/ajax/bbs/book_re_addfile.aspx?action=class&amp;siteid=A&amp;classid=B&amp;id=33&amp;lpage=55">`,
		`if('REB'=='0' && '66'=='0')`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("late getter did not preserve live evaluation: missing %q in %q", want, body)
		}
	}
	if !strings.Contains(body, `name="siteid" value="S"`) {
		t.Fatal("ShowAjax callback retroactively changed hidden fields")
	}
}

func TestWAPReferenceBookViewActionsNilNavigationAndRawReplyText(t *testing.T) {
	s, p, _ := referenceActionsFixture()
	s.PreNextTitle = nil
	s.ReplyShowInfo = legacy.TextFromString(`</textarea><raw>&"`)
	if err := AppendWAPReferenceBookViewActions(s, p); err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(referenceActionsExpected, "<NAV>", "", 1)
	want = strings.Replace(want, "<reply<&>>", `</textarea><raw>&"`, 1)
	if s.HTML.String() != want {
		t.Fatalf("nil StringBuilder or prepared text changed\ngot: %q\nwant: %q", s.HTML.String(), want)
	}
}
