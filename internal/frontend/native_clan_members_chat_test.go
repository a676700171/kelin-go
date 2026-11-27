package frontend

import (
	"bytes"
	"html"
	"regexp"
	"strings"
	"sync"
	"testing"
)

// Source-body tests only: they do not claim whole-body conversion, permissions,
// writes, header timers, runtime routing, HTTP or browser acceptance.
func clanMCTestText(s string) ClanSourceText { return ClanSourceText{Value: &s} }

func clanMCTestLink(path string) ClanLink {
	return ClanLink{URL: path + "?siteid=12&classid=34&id=56", Bound: true}
}

func clanMCTestView(kind ClanPageKind, version string) ClanPageView {
	ret, home := clanMCTestLink("/clan/my.html"), clanMCTestLink("/clan/main.html")
	form := ClanFormBinding{URL: "/clan/user_pk_chat.html", CSRF: "fixture-csrf", Bound: true}
	v := ClanPageView{
		PageContext: PageContext{SiteID: "12", ClassID: "34", SID: "fixture-sid", Lang: "0"},
		Kind:        kind, SourceVersion: version, ID: "56", WaitingSeconds: "17",
		Text:  &ClanTextDisplay{Position: "left", VariableSuffix: "987"},
		Error: clanMCTestText("<i>ERROR-MARKER</i>"), GetVS: clanMCTestText("<u>GETVS-MARKER</u>"),
	}
	switch kind {
	case ClanAdmins:
		v.Admins = &ClanAdministratorsPage{Return: ret, Home: home}
	case ClanMembers:
		v.Members = &ClanMembersPage{Type: "0", Title: "家族成员", Return: ret, Home: home, Pagination: clanMCTestText("PAGINATION")}
	case ClanRequests:
		v.Requests = &ClanRequestsPage{ApproveAll: clanMCTestLink("/clan/user_join_list.html"), Return: ret, Home: home, Pagination: clanMCTestText("PAGINATION")}
	case ClanArena:
		v.Arena = &ClanArenaPage{Form: form, More: clanMCTestLink("/clan/user_pk_chat.html"), ChangeGroup: clanMCTestLink("/clan/user_pk_list.html"), Return: ret, Home: home, ShowReturn: true, Pagination: clanMCTestText("PAGINATION")}
	case ClanArenaChat:
		v.ArenaChat = &ClanConversationPage{Form: form, Title: "争霸信息", Refresh: clanMCTestLink("/clan/user_pk_list.html"), Return: ret, Home: home, ShowReturn: true, ChatRob: clanMCTestText("CHATROB"), Pagination: clanMCTestText("PAGINATION")}
	case ClanChat:
		form.URL = "/clan/chat_list.html"
		v.Chat = &ClanConversationPage{Form: form, Title: "测试家族聊天室", Refresh: clanMCTestLink("/clan/chat_list.html"), Return: ret, Home: home, ShowReturn: true, ChatRob: clanMCTestText("CHATROB"), Pagination: clanMCTestText("PAGINATION")}
	case ClanPrivateChat:
		form.URL = "/clan/chat_list_add.html"
		v.PrivateChat = &ClanPrivateChatPage{Form: form, ToUserID: "78", ToNickname: "A&B\"<名字>", TargetName: clanMCTestText("TARGET"), Target: clanMCTestLink("/clan/myinfo.html"), BackChat: clanMCTestLink("/clan/chat_list.html"), Return: ret, Home: home, ShowReturn: true}
	}
	return v
}

func clanMCTestRender(t *testing.T, v ClanPageView) string {
	t.Helper()
	var b bytes.Buffer
	if err := renderClanMembersChatBody(&b, v); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func clanMCTestOrder(t *testing.T, got string, parts ...string) {
	t.Helper()
	start := 0
	for _, part := range parts {
		i := strings.Index(got[start:], part)
		if i < 0 {
			t.Fatalf("missing or out-of-order source fragment %q in %s", part, got)
		}
		start += i + len(part)
	}
}

func TestClanMembersChatSevenKindsAllSourceVersions(t *testing.T) {
	kinds := []ClanPageKind{ClanAdmins, ClanMembers, ClanRequests, ClanArena, ClanArenaChat, ClanChat, ClanPrivateChat}
	for _, kind := range kinds {
		for _, version := range []string{"1", "2", "3", "4"} {
			t.Run(string(kind)+"/"+version, func(t *testing.T) {
				v := clanMCTestView(kind, version)
				got := clanMCTestRender(t, v)
				if version == "1" {
					if !strings.HasPrefix(got, `<p align="left">`) || !strings.HasSuffix(got, "</p>") || !strings.Contains(got, "GETVS-MARKER") || strings.Contains(got, `class="btBox"`) {
						t.Fatalf("compact source branch lost: %s", got)
					}
				} else if strings.Contains(got, "GETVS-MARKER") || strings.Contains(got, "<p align=") || !strings.Contains(got, `class="btBox"`) {
					t.Fatalf("original else branch lost for ver=%s: %s", version, got)
				}
				if kind == ClanAdmins && strings.Contains(got, "ERROR-MARKER") {
					t.Fatal("showadmin ERROR belongs after the direct body")
				}
				if kind != ClanAdmins && !strings.Contains(got, "ERROR-MARKER") {
					t.Fatal("original in-body ERROR omitted")
				}
			})
		}
	}
}

func TestClanMembersChatMissingDataAndUnsupportedKind(t *testing.T) {
	for _, kind := range []ClanPageKind{ClanAdmins, ClanMembers, ClanRequests, ClanArena, ClanArenaChat, ClanChat, ClanPrivateChat, ClanMain} {
		var b bytes.Buffer
		if err := renderClanMembersChatBody(&b, ClanPageView{Kind: kind, SourceVersion: "2"}); err == nil || b.Len() != 0 {
			t.Fatalf("missing or foreign kind %s was rendered", kind)
		}
	}
	v := clanMCTestView(ClanMembers, "1")
	v.Text = nil
	var b bytes.Buffer
	if renderClanMembersChatBody(&b, v) == nil || b.Len() != 0 {
		t.Fatal("missing compact source context fabricated")
	}
	if renderClanMembersChatBody(nil, clanMCTestView(ClanMembers, "2")) == nil {
		t.Fatal("nil writer accepted")
	}
}

func TestClanMembersChatSourceInfoOrder(t *testing.T) {
	for _, version := range []string{"1", "2", "3", "4"} {
		arena := clanMCTestView(ClanArena, version)
		arena.Info, arena.InfoContent = "SOURCE-INFO", clanMCTestText("<b>SOURCE-INFO</b>")
		got := clanMCTestRender(t, arena)
		if version == "1" {
			clanMCTestOrder(t, got, "ERROR-MARKER", "SOURCE-INFO", "争霸信息")
		} else {
			clanMCTestOrder(t, got, "SOURCE-INFO", "ERROR-MARKER", "争霸信息")
		}
		requests := clanMCTestView(ClanRequests, version)
		requests.Info, requests.InfoContent = "SOURCE-INFO", clanMCTestText("SOURCE-INFO")
		got = clanMCTestRender(t, requests)
		if version == "1" {
			clanMCTestOrder(t, got, "ERROR-MARKER", "SOURCE-INFO", "一键批准所有")
		} else {
			clanMCTestOrder(t, got, "ERROR-MARKER", "审核加入", "SOURCE-INFO", "一键批准所有")
		}
		for _, kind := range []ClanPageKind{ClanArenaChat, ClanChat, ClanPrivateChat} {
			v := clanMCTestView(kind, version)
			v.Info = "NULL"
			got = clanMCTestRender(t, v)
			if version == "1" {
				clanMCTestOrder(t, got, "ERROR-MARKER", "内容不能为空！", "<form")
			} else if kind == ClanArenaChat {
				clanMCTestOrder(t, got, "ERROR-MARKER", "内容不能为空！", "争霸信息", "<form")
			} else if kind == ClanChat {
				clanMCTestOrder(t, got, "ERROR-MARKER", "测试家族聊天室", "内容不能为空！", "<form")
			} else {
				clanMCTestOrder(t, got, "ERROR-MARKER", "发言</div>", "内容不能为空！", "<form")
			}
		}
	}
}

func TestClanMembersChatOriginalInfoBranchesAndLocalization(t *testing.T) {
	for _, kind := range []ClanPageKind{ClanArenaChat, ClanChat, ClanPrivateChat} {
		for _, version := range []string{"1", "2"} {
			for info, text := range map[string]string{"OK": "发表成功！", "NULL": "内容不能为空！", "ERR_FORMAT": "取到非法值:“$$(”请更换手机浏览器或重新编辑！", "REPEAT": "请不要发重复内容！", "WAITING": "请再过17秒后操作！"} {
				v := clanMCTestView(kind, version)
				v.Info = info
				got := clanMCTestRender(t, v)
				if !strings.Contains(got, "<b>"+text+"</b>") {
					t.Fatalf("source INFO %s lost on %s/%s: %s", info, kind, version, got)
				}
				if version == "1" {
					end := "</b><br/>"
					if info == "OK" {
						end = "</b> <br/>"
					}
					if !strings.Contains(got, "<b>"+text+end) {
						t.Fatal("compact INFO break/space changed")
					}
				} else if info == "NULL" || info == "ERR_FORMAT" {
					if !strings.Contains(got, "<b>"+text+"</b><br/></div>") {
						t.Fatal("modern source INFO break omitted")
					}
				} else if info == "REPEAT" || info == "WAITING" {
					if !strings.Contains(got, "<b>"+text+"</b></div>") {
						t.Fatal("modern source INFO gained break")
					}
				}
			}
			v := clanMCTestView(kind, version)
			v.Info, v.InfoContent = "UNKNOWN-STATUS", clanMCTestText("UNKNOWN-CONTENT")
			if got := clanMCTestRender(t, v); strings.Contains(got, "UNKNOWN") || strings.Contains(got, "发表成功") {
				t.Fatal("unknown status converted into an invented tip")
			}
		}
	}
	for _, tc := range []struct{ lang, ok, empty string }{
		{"0", "发表成功！", "内容不能为空！"}, {"1", "发表成功！", "內容不能爲空！"}, {"2", "Successfully add", "The content can not be empty!"},
	} {
		v := clanMCTestView(ClanChat, "2")
		v.Lang, v.Info = tc.lang, "OK"
		if !strings.Contains(clanMCTestRender(t, v), tc.ok) {
			t.Fatal("original OK language branch lost")
		}
		v.Info = "NULL"
		if !strings.Contains(clanMCTestRender(t, v), tc.empty) {
			t.Fatal("original NULL language branch lost")
		}
	}
}

func TestClanMembersChatAdminsPartitionAndMemberTypes(t *testing.T) {
	for _, version := range []string{"1", "2"} {
		v := clanMCTestView(ClanAdmins, version)
		v.Admins.Founders = []ClanMemberRow{{Ordinal: "999", Nickname: clanMCTestText("FOUNDER"), Remark: clanMCTestText("<b>FOUNDER-SIGN</b>"), Profile: clanMCTestLink("/bbs/userinfo.html")}}
		v.Admins.Administrators = []ClanMemberRow{{Ordinal: "11", Nickname: clanMCTestText("ADMIN"), Remark: clanMCTestText("ADMIN-SIGN"), Profile: clanMCTestLink("/bbs/userinfo.html")}}
		got := clanMCTestRender(t, v)
		clanMCTestOrder(t, got, "FOUNDER", "签名:<b>FOUNDER-SIGN</b>", "家族管理员", "11.", "ADMIN-SIGN")
		if strings.Contains(got, "999.") || strings.Contains(got, "招募中") {
			t.Fatal("founder ordinal or missing-admin state invented")
		}
		v.Admins.Administrators = nil
		if strings.Contains(clanMCTestRender(t, v), "招募中") {
			t.Fatal("missing-admin state inferred from empty rows")
		}
		v.Admins.NoAdministrator = true
		if !strings.Contains(clanMCTestRender(t, v), "<b>管理员招募中...</b><br/>") {
			t.Fatal("source recruitment branch omitted")
		}
		for _, typ := range []string{"0", "1", "2", "other"} {
			m := clanMCTestView(ClanMembers, version)
			m.Members.Type = typ
			if typ == "1" {
				m.Members.Title = "成员排行"
			}
			m.Members.Rows = []ClanMemberRow{{Ordinal: "42", Nickname: clanMCTestText("NICK"), Mark: "876", Profile: clanMCTestLink("/clan/myinfo.html"), Delete: clanMCTestLink("/clan/user_del.html")}}
			got = clanMCTestRender(t, m)
			if !strings.Contains(got, "42.") || strings.Contains(got, "1.") {
				t.Fatal("source member ordinal changed")
			}
			if strings.Contains(got, "积分:876") != (typ == "1") || strings.Contains(got, ">删除</a>") != (typ != "0" && typ != "1") {
				t.Fatalf("source member type %s branch changed", typ)
			}
			if (typ == "2" || typ == "other") && strings.Contains(got, "成员管理") {
				t.Fatal("unreachable repeated type==1 title branch repaired")
			}
			if version != "1" && !strings.Contains(got, `<div class="subtitle">`+m.Members.Title+"</div>") {
				t.Fatal("projected source title lost")
			}
		}
	}
}

func TestClanMembersChatNullEmptyAndRawSourceSlots(t *testing.T) {
	for _, version := range []string{"1", "2"} {
		for _, kind := range []ClanPageKind{ClanMembers, ClanRequests, ClanArena, ClanArenaChat, ClanChat} {
			v := clanMCTestView(kind, version)
			if strings.Contains(clanMCTestRender(t, v), "暂无记录") {
				t.Fatal("nil Go slice inferred as source list null")
			}
			switch kind {
			case ClanMembers:
				v.Members.ListNull = true
			case ClanRequests:
				v.Requests.ListNull = true
			case ClanArena:
				v.Arena.ListNull = true
			case ClanArenaChat:
				v.ArenaChat.ListNull = true
			case ClanChat:
				v.Chat.ListNull = true
			}
			if !strings.Contains(clanMCTestRender(t, v), "暂无记录！") {
				t.Fatal("explicit source list-null branch lost")
			}
		}
		v := clanMCTestView(ClanRequests, version)
		v.Requests.Rows = []ClanMemberRow{{Ordinal: "52", Nickname: clanMCTestText("[b]RAW-NICK[/b]"), Profile: clanMCTestLink("/clan/myinfo.html"), RequestMessage: clanMCTestText("<em>[b]RAW-REQUEST[/b]&$(original)</em>"), RequestTime: "2026-11-16 04:05", Approve: clanMCTestLink("/clan/user_join_list.html"), Ignore: clanMCTestLink("/clan/user_join_list.html")}}
		got := clanMCTestRender(t, v)
		if !strings.Contains(got, "验证信息:<em>[b]RAW-REQUEST[/b]&$(original)</em>") {
			t.Fatal("pre-terminal request fragment escaped or pre-converted")
		}
		clanMCTestOrder(t, got, "52.", "RAW-NICK", "批准", "忽略", "验证信息:", "请求时间:2026-11-16 04:05")
		if version == "1" && !strings.Contains(got, "请求时间:2026-11-16 04:05<br/>") {
			t.Fatal("compact request final break omitted")
		}
		if version == "2" && !strings.Contains(got, "请求时间:2026-11-16 04:05</div>") {
			t.Fatal("modern request source gained final break")
		}
		v.Error = ClanSourceText{}
		nilOutput := clanMCTestRender(t, v)
		v.Error = clanMCTestText("")
		if clanMCTestRender(t, v) != nilOutput || v.Error.Value == nil || *v.Error.Value != "" {
			t.Fatal("empty source state mutated or fabricated")
		}
	}
}

func TestClanMembersChatMessageTypesTimesAndOrdinalContinuation(t *testing.T) {
	for _, version := range []string{"1", "2", "3", "4"} {
		for _, kind := range []ClanPageKind{ClanArena, ClanArenaChat, ClanChat} {
			for _, typ := range []int{1, 2, 3, 5, 99} {
				v := clanMCTestView(kind, version)
				row := ClanMessageRow{Type: typ, Ordinal: "73", Time: "12:34", ActorName: clanMCTestText("ACTOR"), TargetName: clanMCTestText("TARGET"), Content: clanMCTestText("<i>CONTENT</i>"), Actor: clanMCTestLink("/clan/myinfo.html"), Target: clanMCTestLink("/clan/myinfo.html"), Delete: clanMCTestLink("/clan/chat_list_del.html")}
				if kind == ClanChat {
					row.Time = "11-16 12:34"
				}
				switch kind {
				case ClanArena:
					v.Arena.Messages = []ClanMessageRow{row}
					v.Arena.Members = []ClanMemberRow{{Ordinal: "74", Nickname: clanMCTestText("PK-MEMBER"), Profile: clanMCTestLink("/clan/myinfo.html"), Attack: clanMCTestLink("/clan/attack.html")}}
				case ClanArenaChat:
					v.ArenaChat.Rows = []ClanMessageRow{row}
				case ClanChat:
					v.Chat.Rows, v.Chat.IsAdmin = []ClanMessageRow{row}, true
				}
				got := clanMCTestRender(t, v)
				if !strings.Contains(got, "73.") || !strings.Contains(got, "("+row.Time+")") {
					t.Fatal("source message ordinal/time changed")
				}
				known := typ == 1 || typ == 2 || typ == 3 || typ == 5
				if kind == ClanChat {
					known = typ == 3 || typ == 5
				}
				if strings.Contains(got, "CONTENT") != known {
					t.Fatalf("message content branch %s/%d invented or omitted", kind, typ)
				}
				if kind == ClanChat && typ == 3 {
					clanMCTestOrder(t, got, "ACTOR", "对", "TARGET", "说:", "CONTENT")
				}
				if kind != ClanChat && (typ == 1 || typ == 3) && (strings.Contains(got, "ACTOR") || !strings.Contains(got, "TARGET")) {
					t.Fatal("PK target-only branch changed")
				}
				if kind != ClanChat && typ == 2 {
					clanMCTestOrder(t, got, "ACTOR", "CONTENT", "TARGET")
				}
				if kind == ClanArena && (!strings.Contains(got, "74.") || !strings.Contains(got, "攻击")) {
					t.Fatal("online members ordinal did not continue source count")
				}
				if kind == ClanChat && strings.Count(got, "[删]") != 1 {
					t.Fatal("admin source delete label changed")
				}
				if kind == ClanChat {
					v.Chat.IsAdmin = false
					if strings.Contains(clanMCTestRender(t, v), "[删]") {
						t.Fatal("row delete exposed without source isAdmin")
					}
				}
			}
		}
	}
}

func TestClanMembersChatCanonicalFormsBoundAndUnavailable(t *testing.T) {
	formRE, inputRE := regexp.MustCompile(`(?s)<form\b[^>]*>.*?</form>`), regexp.MustCompile(`<input\b[^>]*>`)
	nameRE, valueRE := regexp.MustCompile(`name="([^"]*)"`), regexp.MustCompile(`value="([^"]*)"`)
	for _, kind := range []ClanPageKind{ClanArena, ClanArenaChat, ClanChat, ClanPrivateChat} {
		for _, version := range []string{"1", "2", "3", "4"} {
			v := clanMCTestView(kind, version)
			got := clanMCTestRender(t, v)
			forms := formRE.FindAllString(got, -1)
			if len(forms) != 1 {
				t.Fatalf("expected one real form on %s/%s", kind, version)
			}
			form := forms[0]
			path := "/clan/user_pk_chat.html"
			if kind == ClanChat {
				path = "/clan/chat_list.html"
			}
			if kind == ClanPrivateChat {
				path = "/clan/chat_list_add.html"
			}
			if !strings.Contains(form, `action="`+path+`"`) || !strings.Contains(form, `method="post"`) {
				t.Fatal("source action or method changed")
			}
			expected := map[string]string{"content": "", "action": "add", "id": "56", "siteid": "12", "classid": "34", "sid": "fixture-sid", "csrf": "fixture-csrf"}
			if kind == ClanPrivateChat {
				expected["touserid"], expected["tonickname"] = "78", v.PrivateChat.ToNickname
			}
			if version != "1" {
				expected["go"] = "发言"
			}
			seen := make(map[string]string)
			for _, tag := range inputRE.FindAllString(form, -1) {
				n, val := nameRE.FindStringSubmatch(tag), valueRE.FindStringSubmatch(tag)
				if len(n) != 2 || len(val) != 2 {
					t.Fatal("form input lacks canonical name or value")
				}
				if _, dup := seen[n[1]]; dup {
					t.Fatal("duplicate canonical form field")
				}
				seen[n[1]] = html.UnescapeString(val[1])
			}
			if len(seen) != len(expected) {
				t.Fatalf("unexpected canonical form fields: %#v", seen)
			}
			for name, value := range expected {
				if seen[name] != value {
					t.Fatalf("canonical field %s changed: %q", name, seen[name])
				}
			}
			if version == "1" {
				if !strings.Contains(form, `data-original-variable="con987tent"`) || !strings.Contains(form, `emptyok="true"`) || !strings.Contains(form, `maxlength="300"`) {
					t.Fatal("compact variable/input constraints lost")
				}
			} else if !strings.Contains(form, `name="re"`) || strings.Contains(form, "maxlength") || strings.Contains(form, "data-original-variable") {
				t.Fatal("modern original input constraints changed")
			}
			pending := ClanFormBinding{Bound: false, UnavailableReason: "actual-unavailable-reason", URL: "/must-not-submit", CSRF: "must-not-render"}
			switch kind {
			case ClanArena:
				v.Arena.Form = pending
			case ClanArenaChat:
				v.ArenaChat.Form = pending
			case ClanChat:
				v.Chat.Form = pending
			case ClanPrivateChat:
				v.PrivateChat.Form = pending
			}
			got = clanMCTestRender(t, v)
			if !strings.Contains(got, "actual-unavailable-reason") || strings.Count(got, `disabled="disabled"`) < 2 || strings.Contains(got, "must-not-submit") || strings.Contains(got, "must-not-render") || !strings.Contains(got, `name="content"`) {
				t.Fatal("unbound form hidden, enabled or using fabricated binding")
			}
		}
	}
}

func TestClanMembersChatOriginalFormFieldOrderAndCharset(t *testing.T) {
	formRE := regexp.MustCompile(`(?s)<form\b[^>]*>.*?</form>`)
	inputRE := regexp.MustCompile(`<input\b[^>]*>`)
	nameRE := regexp.MustCompile(`name="([^"]*)"`)
	for _, kind := range []ClanPageKind{ClanArena, ClanArenaChat, ClanChat, ClanPrivateChat} {
		for _, version := range []string{"1", "2", "3", "4"} {
			t.Run(string(kind)+"/"+version, func(t *testing.T) {
				v := clanMCTestView(kind, version)
				forms := formRE.FindAllString(clanMCTestRender(t, v), -1)
				if len(forms) != 1 {
					t.Fatal("expected one original form")
				}
				form := forms[0]
				var names []string
				for _, tag := range inputRE.FindAllString(form, -1) {
					name := nameRE.FindStringSubmatch(tag)
					if len(name) != 2 {
						t.Fatal("source form field lacks name")
					}
					names = append(names, name[1])
				}
				want := []string{"content", "action", "id", "siteid", "classid"}
				if version == "1" {
					want = []string{"action", "id", "siteid", "content", "classid"}
				}
				if kind == ClanPrivateChat {
					want = append(want, "touserid", "tonickname")
				}
				want = append(want, "sid", "csrf")
				if version != "1" {
					want = append(want, "go")
				}
				if strings.Join(names, ",") != strings.Join(want, ",") {
					t.Fatalf("original field order changed: got %v want %v", names, want)
				}
				if strings.Contains(form, `accept-charset="utf-8"`) != (version == "1") {
					t.Fatal("original compact/modern charset attribute branch changed")
				}
				if version != "1" && strings.Contains(form, "accept-charset") {
					t.Fatal("modern source gained a charset attribute")
				}
			})
		}
	}
}

func TestClanMembersChatPrivateSuccessReturnAndNoSyntheticTimer(t *testing.T) {
	for _, version := range []string{"1", "2", "3", "4"} {
		v := clanMCTestView(ClanPrivateChat, version)
		v.Info, v.PrivateChat.TimerSeconds, v.PrivateChat.TimerTarget = "OK", "3", v.PrivateChat.BackChat
		got := clanMCTestRender(t, v)
		if strings.Contains(got, "<form") || strings.Contains(got, "TARGET") || strings.Count(got, ">返回</a>") != 1 || strings.Contains(got, "setTimeout") || strings.Contains(got, "http-equiv") {
			t.Fatal("private OK form/return/timer source changed")
		}
		if version != "1" && !strings.Contains(got, `<div class="tip"><b>发表成功！</b>  `) {
			t.Fatal("private modern return escaped success tip")
		}
		if !strings.Contains(got, ">返回家族</a>-") {
			t.Fatal("private original modern hyphen omitted")
		}
		v.Info, v.PrivateChat.ShowReturn = "NULL", false
		got = clanMCTestRender(t, v)
		if !strings.Contains(got, "<form") || strings.Count(got, ">返回</a>") != 1 || strings.Contains(got, "返回家族") || !strings.Contains(got, "家族首页") {
			t.Fatal("private non-OK source return/form branch changed")
		}
	}
}

func TestClanMembersChatRepeatedAndConcurrentSourceRendering(t *testing.T) {
	v := clanMCTestView(ClanChat, "2")
	want := clanMCTestRender(t, v)
	for i := 0; i < 3; i++ {
		if got := clanMCTestRender(t, v); got != want {
			t.Fatal("repeated source render changed")
		}
	}
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	outputs := make(chan string, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var b bytes.Buffer
			if err := renderClanMembersChatBody(&b, v); err != nil {
				errs <- err
				return
			}
			outputs <- b.String()
		}()
	}
	wg.Wait()
	close(errs)
	close(outputs)
	for err := range errs {
		t.Fatal(err)
	}
	for got := range outputs {
		if got != want {
			t.Fatal("concurrent source render changed")
		}
	}
}
