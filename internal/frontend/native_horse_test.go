package frontend

import (
	"bytes"
	"context"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func horseTestRich(value string) *HomepageContent {
	return &HomepageContent{Template: `<span>{{index .Values "v"}}</span>`, Values: map[string]string{"v": value}}
}

func horseTestLink(path string, q url.Values) HorseLink {
	return HorseLink{HorseBinding: HorseBinding{Bound: true}, URL: path + "?" + q.Encode()}
}

func horseTestView(kind HorsePageKind, version string) HorsePageView {
	v := HorsePageView{
		PageContext: PageContext{SiteID: "1000", ClassID: "42", Lang: "0", SiteName: "horse fixture"},
		Kind:        kind, SourceVersion: version, UserID: "567", MoneyName: "\u91d1\u5e01", Position: "center",
		AdmissionConfirmed: true, DisplayConfirmed: true, Error: horseTestRich("source-error"),
	}
	if version == "1" || kind == HorseConfig {
		v.VersionSwitch = horseTestRich("source-vs")
		v.VersionSwitchConfirmed = true
	}
	link := func(k HorsePageKind, fields ...string) HorseLink {
		return horseTestLink(horsePath(k), horseQ(v, fields...))
	}
	center := horseTestLink(NativeGamesDirectoryPath, horseQ(v))
	home := horseTestLink("/wapindex.html", url.Values{"siteid": {v.SiteID}, "classid": {"0"}})
	switch kind {
	case HorseIndex:
		p := &HorseIndexPage{
			Balance: "00012", TodayTimes: "02", TodayMoney: "0034", PeriodID: "99", LeftTime: "formatted-time", Refresh: "raw-r",
			Odds: [6]string{"01", "02", "03", "04", "05", "06"}, PeriodBets: [6]string{"11", "12", "13", "14", "15", "16"},
			ShowChat: 1, ChatListConfirmed: true, ManagerConfirmed: true, ChatForm: HorseBinding{Bound: true},
			BankBackURL: horsePath(HorseIndex) + "?" + horseQ(v, "r", "bank-r").Encode(),
			AdTop:       horseTestRich("top-ad"), AdDown: horseTestRich("bottom-ad"),
			Mine: link(HorseBets, "touserid", v.UserID), History: link(HorseHistory), RefreshLink: link(HorseIndex, "r", "raw-r"),
			CurrentBets: link(HorseBets, "toid", "99"), Rules: link(HorseInfo), Center: center, Home: home,
		}
		p.Bank = horseTestLink("/bbs/banklist.html", horseQ(v, "key", v.UserID, "backurl", p.BankBackURL))
		for i := range p.Enter {
			p.Enter[i] = link(HorseDoit, "myhorse", string(rune('1'+i)), "id", "99")
		}
		p.WinnerRank = horseTestLink("/games/rank/book_list.html", horseQ(v, "nid", "horse", "type", "0"))
		p.MoneyRank = horseTestLink("/games/rank/book_list.html", horseQ(v, "nid", "horse", "type", "1"))
		v.Index = p
	case HorseDoit:
		v.Doit = &HorseDoitPage{Balance: "00012", LeftTime: "formatted-time", Choice: "3", PeriodID: "99", Min: "001", Max: "010", Percent: "098", WaitSeconds: "07", ChoiceConfirmed: true, Form: HorseBinding{Bound: true}, Return: link(HorseIndex), Home: horseTestLink("/wapindex.html", url.Values{"siteid": {v.SiteID}})}
	case HorseHistory:
		v.History = &HorseHistoryPage{ListConfirmed: true, Pagination: horseTestRich("actual-history-pager"), Return: link(HorseIndex), Center: center}
	case HorseBets:
		v.Bets = &HorseBetsPage{ToUserID: "00567", ToID: "0099", ToWin: "1", ListConfirmed: true, Pagination: horseTestRich("actual-bets-pager"), Form: HorseBinding{Bound: true}, Return: link(HorseIndex), Center: center}
	case HorseInfo:
		v.Info = &HorseInfoPage{Minutes: "0005", Percent: "098", Min: "0001", Max: "0010", TimesLimit: "0", MoneyLimit: "00", Return: link(HorseIndex), Home: home}
	case HorseConfig:
		p := &HorseConfigPage{BackType: "wap", Form: HorseBinding{Bound: true}, Return: link(HorseIndex)}
		for i := range p.Parameters {
			p.Parameters[i] = "00" + string(rune('A'+i))
		}
		if version == "1" {
			value := "captured-chkall"
			p.CheckAll = &value
		}
		v.Config = p
	}
	v.WholeSource = horseSyntheticWhole(v)
	return v
}

func horseTestRender(t *testing.T, v HorsePageView) string {
	t.Helper()
	v.WholeSource = horseSyntheticWhole(v)
	before := CloneHorsePageView(v)
	var out bytes.Buffer
	if err := RenderHorsePageWithWhole(&out, context.Background(), v, &horseTestService{}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, v) {
		t.Fatal("renderer mutated the source DTO")
	}
	return out.String()
}

func horseTestFindAll(t *testing.T, output, tag string) []*html.Node {
	t.Helper()
	root, err := html.Parse(strings.NewReader(output))
	if err != nil {
		t.Fatal(err)
	}
	var result []*html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == tag {
			result = append(result, n)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	return result
}

func horseTestContains(t *testing.T, output string, values ...string) {
	t.Helper()
	for _, value := range values {
		if !strings.Contains(output, value) {
			t.Fatalf("missing original display %q", value)
		}
	}
}

func TestHorseAllSixPagesRetainEveryOriginalVersion(t *testing.T) {
	for _, version := range []string{"1", "2", "3", "4", "original-next"} {
		for _, kind := range horseKinds {
			t.Run(version+"/"+string(kind), func(t *testing.T) {
				output := horseTestRender(t, horseTestView(kind, version))
				horseTestContains(t, output, `data-horse-version="`+version+`"`, `data-horse-page="`+string(kind)+`"`, `data-native-slot="body"`, `data-kelin-unified="1"`)
				if strings.Contains(output, ".aspx") || strings.Contains(output, "<postfield") || strings.Contains(output, "<anchor") || strings.Contains(output, "<go ") {
					t.Fatal("active compatibility transport leaked")
				}
				if got := strings.Contains(output, "source-vs"); got != (version == "1" || kind == HorseConfig) {
					t.Fatal("original GetVS branch changed")
				}
				if got := strings.Contains(output, "source-error"); got != (version == "1" || kind != HorseConfig) {
					t.Fatal("original ERROR visibility changed")
				}
			})
		}
	}
}

func TestHorseIndexSixChoicesLastDrawChatAndManager(t *testing.T) {
	for _, version := range []string{"1", "2"} {
		v := horseTestView(HorseIndex, version)
		p := v.Index
		p.Last = &HorseLastDraw{PeriodID: "98", Result: "displayed-result", Number: "4", WinAllMoney: "0009", Winners: horseTestLink(horsePath(HorseBets), horseQ(v, "towin", "1", "toid", "98"))}
		p.IsManager = true
		p.Config = horseTestLink(horsePath(HorseConfig), horseQ(v, "backtype", "wap"))
		p.Clear = horseTestLink(horsePath(HorseIndex), horseQ(v, "action", "del"))
		p.ChatRows = []HorseChatRow{{GameID: "horse", GameName: "game-name", UserID: "568", Time: "11-19 01:02", Nickname: horseTestRich("nick"), Content: horseTestRich("<escape&"), Game: horseTestLink(horsePath(HorseIndex), horseQ(v)), User: horseTestLink("/bbs/userinfo.html", horseQ(v, "touserid", "568"))}}
		p.ChatMore = horseTestLink("/games/chat/book_re.html", horseQ(v, "nid", "horse"))
		output := horseTestRender(t, v)
		horseTestContains(t, output, "00012", "formatted-time", "displayed-result", `/games/horse/4.gif`, "0009", "&lt;escape&amp;", "game-name", "11-19 01:02", "action=del", "backtype=wap", "nid=horse")
		count := 0
		for _, a := range horseTestFindAll(t, output, "a") {
			u, err := url.Parse(nodeAttr(a, "href"))
			if err == nil && u.Path == horsePath(HorseDoit) {
				count++
				q := u.Query()
				if q.Get("id") != "99" || q.Get("myhorse") != string(rune('0'+count)) {
					t.Fatal("six original choices changed")
				}
			}
		}
		if count != 6 {
			t.Fatalf("got %d wager links, want six", count)
		}
		if version == "1" {
			horseTestContains(t, output, `size="8" maxlength="200"`, "快速提交", "聊聊经验吧", "更多聊天...")
		} else {
			horseTestContains(t, output, `rows="5" class="KL_textarea" style="width:100%"`, `class="right"`, `class="urlbtn"`, "查看更多...")
		}
	}
}

func TestHorseListsPreserveNilVersusEmptyAndSourceIndex(t *testing.T) {
	for _, kind := range []HorsePageKind{HorseIndex, HorseHistory, HorseBets} {
		v := horseTestView(kind, "2")
		output := horseTestRender(t, v)
		if !strings.Contains(output, "\u6682\u65e0") {
			t.Fatal("nil source list lost original message")
		}
		switch kind {
		case HorseIndex:
			v.Index.ChatRows = []HorseChatRow{}
			v.Index.ChatMore = horseTestLink("/games/chat/book_re.html", horseQ(v, "nid", "horse"))
		case HorseHistory:
			v.History.Rows = []HorseHistoryRow{}
		case HorseBets:
			v.Bets.Rows = []HorseBetRow{}
		}
		clone := CloneHorsePageView(v)
		if !reflect.DeepEqual(clone, v) {
			t.Fatal("owned clone collapsed empty source list into nil")
		}
		if strings.Contains(horseTestRender(t, v), "\u6682\u65e0") {
			t.Fatal("nonnull empty source list gained a nil message")
		}
	}
	v := horseTestView(HorseHistory, "2")
	v.History.Rows = []HorseHistoryRow{{Result: ""}, {PeriodID: "87", Result: "source-winner", Number: "5", Record: horseTestLink(horsePath(HorseBets), horseQ(v, "toid", "87"))}}
	output := horseTestRender(t, v)
	horseTestContains(t, output, `class="line2"`, "source-winner", "/games/horse/5.gif", "actual-history-pager")
	for _, a := range horseTestFindAll(t, output, "a") {
		u, _ := url.Parse(nodeAttr(a, "href"))
		if u.Path == horsePath(HorseBets) && u.Query().Has("sid") {
			t.Fatal("horse history gained Apple-style SID")
		}
	}
}

func TestHorseDoitOriginalMessagesAndSuccessFormExclusion(t *testing.T) {
	for _, version := range []string{"1", "2"} {
		for _, info := range []string{"", "NULL", "REPEAT", "WAITING", "NUMBER", "NOMONEY", "OK", "original-unknown"} {
			v := horseTestView(HorseDoit, version)
			v.Doit.Info = info
			if info == "OK" {
				// A synthetic display fixture, not a real successful bet receipt.
				v.Doit.SuccessConfirmed = true
				v.Doit.Form = HorseBinding{}
				v.Doit.SuccessReturn = horseTestLink(horsePath(HorseIndex), horseQ(v))
			}
			output := horseTestRender(t, v)
			forms := horseTestFindAll(t, output, "form")
			if info == "OK" {
				if len(forms) != 0 || strings.Contains(output, `name="mymoney"`) {
					t.Fatal("success branch retained form")
				}
				horseTestContains(t, output, "\u538b\u6ce8\u6210\u529f")
			} else {
				horseTestContains(t, output, `name="mymoney" value="001" size="6"`, `type=""`, "formatted-time", "098%", "\u786e\u5b9a\u538b\u6ce8")
			}
			if info == "REPEAT" && strings.Contains(output, "\u8bf7\u4e0d\u8981\u53d1\u91cd\u590d\u5185\u5bb9") != (version == "1") {
				t.Fatal("modern REPEAT gained an unoriginal message")
			}
			if info == "WAITING" {
				horseTestContains(t, output, "07\u79d2\u540e\u64cd\u4f5c")
			}
		}
	}
}

func TestHorseDoitGetPreservesUnnormalizedSafeChoice(t *testing.T) {
	for _, choice := range []string{"", "0", "7", "raw-choice", "-1"} {
		v := horseTestView(HorseDoit, "2")
		v.Doit.Choice = choice
		output := horseTestRender(t, v)
		horseTestContains(t, output, `name="myhorse" value="`+choice+`"`, "/games/horse/"+choice+".gif")
	}
	for _, choice := range []string{"../escape", "x?query", "x#fragment", "x%2fescape"} {
		v := horseTestView(HorseDoit, "2")
		v.Doit.Choice = choice
		var out bytes.Buffer
		lease := &horseWholeLease{}
		if err := RenderHorsePageWithWhole(&out, context.Background(), v, lease); err == nil || out.Len() != 0 || lease.calls != 0 {
			t.Fatal("unsafe raw choice image escaped its native role")
		}
	}
}

func TestHorseBetsOriginalFiltersProfilesStateAndNumber(t *testing.T) {
	for _, version := range []string{"1", "2"} {
		v := horseTestView(HorseBets, version)
		v.SID = "synthetic-display-sid"
		other := url.Values{"siteid": {v.SiteID}, "touserid": {"00567"}}
		if version != "1" {
			other.Set("sid", v.SID)
		}
		v.Bets.Rows = []HorseBetRow{
			{Number: "009", PeriodID: "0087", UserID: v.UserID, TypesName: "3\u53f7\u9a6c", Money: "002", State: 1, GetMoney: "009"},
			{Number: "008", PeriodID: "0086", UserID: "00567", TypesName: "2\u53f7\u9a6c", Money: "001", State: 2, Nickname: horseTestRich("other"), User: horseTestLink("/bbs/userinfo.html", other)},
			{Number: "007", PeriodID: "0085", UserID: v.UserID, TypesName: "1\u53f7\u9a6c", Money: "003", State: -17},
		}
		output := horseTestRender(t, v)
		horseTestContains(t, output, `value="00567" size="8"`, `value="0099" size="8"`, "009.\u7b2c0087\u671f\u6211", "ID00567", "\u8d62009", "\u8f93\u5c40", "\u672a\u5f00", "actual-bets-pager")
		for _, a := range horseTestFindAll(t, output, "a") {
			u, _ := url.Parse(nodeAttr(a, "href"))
			if u.Path == "/bbs/userinfo.html" && (u.Query().Has("classid") || u.Query().Has("sid") != (version != "1")) {
				t.Fatal("original other-user query changed")
			}
		}
		forms := horseTestFindAll(t, output, "form")
		if len(forms) != 1 || nodeAttr(forms[0], "action") != horsePath(HorseBets) || nodeAttr(forms[0], "method") != "get" {
			t.Fatal("source aciont typo's same-page GET target changed")
		}
		if !horseBetsFilterDOMMatches(t, output, v) {
			t.Fatal("original filter option values, labels, order, or selection changed")
		}
	}
}

func TestHorseRulesRawLimitsAndConfigExactThirteenFields(t *testing.T) {
	output := horseTestRender(t, horseTestView(HorseInfo, "2"))
	horseTestContains(t, output, "0005\u5206\u949f", "0001-0010", "5.\u6bcf\u671f\u4e0d\u9650\u6b21\u6570", "6.\u6bcf\u671f\u6700\u591a\u629500")
	for _, version := range []string{"1", "2"} {
		v := horseTestView(HorseConfig, version)
		v.Lang = "2"
		v.Config.Info, v.Config.SuccessConfirmed = "OK", true
		output := horseTestRender(t, v)
		count := 0
		for _, input := range horseTestFindAll(t, output, "input") {
			name := nodeAttr(input, "name")
			if strings.HasPrefix(name, "par") {
				count++
			}
			if nodeAttr(input, "type") == "checkbox" {
				t.Fatal("invented chkall checkbox")
			}
		}
		if count != 13 || len(horseTestFindAll(t, output, "form")) != 1 {
			t.Fatal("config success lost full original thirteen-field form")
		}
		horseTestContains(t, output, "Successfully Update", "source-vs", `size="5"`, `size="8"`)
		if version == "1" {
			horseTestContains(t, output, `name="chkall" value="captured-chkall"`, `value="Save"`)
		} else {
			horseTestContains(t, output, `value="save"`)
			horseTestContains(t, output, "\u5206\u949f")
			if strings.Contains(output, `name="chkall"`) || strings.Contains(output, "source-error") {
				t.Fatal("modern config gained hidden source branches")
			}
		}
	}
}

func TestHorseInvalidViewDoesNotWritePartialOutput(t *testing.T) {
	for _, tc := range []struct {
		name    string
		prepare func(*HorsePageView)
		mutate  func(*HorsePageView)
		wantErr string
	}{
		{
			name:    "admission",
			mutate:  func(v *HorsePageView) { v.AdmissionConfirmed = false },
			wantErr: "horse original context/admission missing",
		},
		{
			name:    "display",
			mutate:  func(v *HorsePageView) { v.DisplayConfirmed = false },
			wantErr: "horse original context/admission missing",
		},
		{
			name:    "empty-version",
			mutate:  func(v *HorsePageView) { v.SourceVersion = "" },
			wantErr: "horse original context/admission missing",
		},
		{
			name:    "control-character-version",
			mutate:  func(v *HorsePageView) { v.SourceVersion = "2\n" },
			wantErr: "horse original context/admission missing",
		},
		{
			name:    "legacy-enter-url",
			mutate:  func(v *HorsePageView) { v.Index.Enter[0].URL = "/games/horse/doit.aspx" },
			wantErr: "frontend URL must be a local dynamic HTML page",
		},
		{
			name:    "bound-enter-with-pending-reason",
			mutate:  func(v *HorsePageView) { v.Index.Enter[0].PendingReason = HorseOwnerMissing },
			wantErr: "horse requires actual binding or explicit dependency",
		},
		{
			name:    "hidden-manager-link",
			mutate:  func(v *HorsePageView) { v.Index.Config = horseTestLink(horsePath(HorseConfig), horseQ(*v)) },
			wantErr: "horse hidden source link must be zero",
		},
		{
			name: "hidden-chat-more",
			prepare: func(v *HorsePageView) {
				v.Index.ChatRows = []HorseChatRow{}
				v.Index.ChatMore = horseTestLink("/games/chat/book_re.html", horseQ(*v, "nid", "horse"))
				v.WholeSource = horseSyntheticWhole(*v)
			},
			mutate:  func(v *HorsePageView) { v.Index.ShowChat = 0 },
			wantErr: "horse hidden source link must be zero",
		},
		{
			name:    "mixed-typed-pages",
			mutate:  func(v *HorsePageView) { v.Info = &HorseInfoPage{} },
			wantErr: "horse requires exactly one typed page",
		},
		{
			name:    "rich-document-metadata",
			prepare: func(v *HorsePageView) { v.Error.Template = `<script>fixture</script>` },
			mutate:  func(v *HorsePageView) { v.Error.Template = `<meta name="fixture" content="invalid">` },
			wantErr: "homepage content cannot replace document metadata",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := horseTestView(HorseIndex, "2")
			if tc.prepare != nil {
				tc.prepare(&v)
			}
			// Exercise the same capable synthetic service before the single mutation.
			service := &horseNarrowService{}
			var out bytes.Buffer
			if err := RenderHorsePageWithWhole(&out, context.Background(), v, service); err != nil {
				t.Fatalf("legal same-capability baseline failed: %v", err)
			}
			if service.wholeCalls != 1 || service.resolveCalls != 0 || out.Len() == 0 {
				t.Fatalf("legal baseline: whole=%d resolve=%d written=%d", service.wholeCalls, service.resolveCalls, out.Len())
			}
			service.wholeCalls = 0
			out.Reset()
			tc.mutate(&v)
			err := RenderHorsePageWithWhole(&out, context.Background(), v, service)
			if err == nil || err.Error() != tc.wantErr {
				t.Fatalf("validation error = %v, want %q", err, tc.wantErr)
			}
			if service.wholeCalls != 0 || service.resolveCalls != 0 || out.Len() != 0 {
				t.Fatalf("invalid DTO reached callback/output: whole=%d resolve=%d written=%d", service.wholeCalls, service.resolveCalls, out.Len())
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := RenderHorseHTML(ctx, horseTestView(HorseInfo, "2")); err == nil {
		t.Fatal("canceled renderer returned a page")
	}
}

func TestHorseCloneOwnsAllPointersAndPreservesEmptySlices(t *testing.T) {
	v := horseTestView(HorseIndex, "2")
	v.Index.ChatRows = []HorseChatRow{}
	clone := CloneHorsePageView(v)
	clone.Index.AdTop.Values["v"] = "changed"
	clone.Error.Values["v"] = "changed"
	if v.Index.AdTop.Values["v"] == "changed" || v.Error.Values["v"] == "changed" || clone.Index.ChatRows == nil {
		t.Fatal("owned clone shared mutable rich data or collapsed empty list")
	}
	c := horseTestView(HorseConfig, "1")
	cc := CloneHorsePageView(c)
	*cc.Config.CheckAll = "changed"
	if *c.Config.CheckAll == "changed" {
		t.Fatal("owned clone shared original chkall pointer")
	}
}

func horseBetsOptionText(option *html.Node) string {
	var text strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			text.WriteString(n.Data)
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(option)
	return text.String()
}

// The shared rich-content renderer serializes boolean selected as selected="".
// Compare original option semantics, not a spelling of equivalent HTML bytes.
func horseBetsFilterDOMMatches(t *testing.T, output string, v HorsePageView) bool {
	t.Helper()
	selects := horseTestFindAll(t, output, "select")
	if v.Bets == nil || len(selects) != 1 || nodeAttr(selects[0], "name") != "towin" {
		return false
	}
	compact := v.SourceVersion == "1"
	if compact && nodeAttr(selects[0], "value") != v.Bets.ToWin {
		return false
	}
	type expectedOption struct {
		value, label string
		selected     bool
	}
	var expected []expectedOption
	if compact {
		expected = []expectedOption{
			{"", "\u6240\u6709", v.Bets.ToWin == ""},
			{"1", "\u83b7\u80dc", v.Bets.ToWin == "1"},
			{"0", "\u5931\u8d25", v.Bets.ToWin == "0"},
		}
	} else {
		expected = []expectedOption{
			{v.Bets.ToWin, v.Bets.ToWin, false},
			{"", "\u6240\u6709", false},
			{"1", "1_\u83b7\u80dc", false},
			{"0", "0_\u5931\u8d25", false},
		}
	}
	var options []*html.Node
	for n := selects[0].FirstChild; n != nil; n = n.NextSibling {
		if n.Type == html.ElementNode {
			if n.Data != "option" {
				return false
			}
			options = append(options, n)
		}
	}
	if len(options) != len(expected) {
		return false
	}
	for i, want := range expected {
		selected := false
		for _, attr := range options[i].Attr {
			if attr.Key == "selected" {
				selected = true
			}
		}
		if nodeAttr(options[i], "value") != want.value || horseBetsOptionText(options[i]) != want.label || selected != want.selected {
			return false
		}
	}
	return true
}

func TestHorseBetsFilterDOMComparisonRetainsOriginalSelection(t *testing.T) {
	for _, version := range []string{"1", "2"} {
		for _, filter := range []string{"", "1", "0", "raw-filter"} {
			v := horseTestView(HorseBets, version)
			v.Bets.ToWin = filter
			output := horseTestRender(t, v)
			if !horseBetsFilterDOMMatches(t, output, v) {
				t.Fatal("legal original version/filter DOM baseline rejected")
			}
		}
	}
	v := horseTestView(HorseBets, "1")
	output := horseTestRender(t, v)
	if !horseBetsFilterDOMMatches(t, output, v) {
		t.Fatal("legal original selected winner baseline rejected")
	}
	for _, name := range []string{"missing-selected", "wrong-selected-option", "value", "label", "order"} {
		t.Run(name, func(t *testing.T) {
			selects := horseTestFindAll(t, output, "select")
			var options []*html.Node
			for n := selects[0].FirstChild; n != nil; n = n.NextSibling {
				if n.Type == html.ElementNode && n.Data == "option" {
					options = append(options, n)
				}
			}
			switch name {
			case "missing-selected":
				attrs := options[1].Attr[:0]
				for _, attr := range options[1].Attr {
					if attr.Key != "selected" {
						attrs = append(attrs, attr)
					}
				}
				options[1].Attr = attrs
			case "wrong-selected-option":
				options[2].Attr = append(options[2].Attr, html.Attribute{Key: "selected", Val: ""})
			case "value":
				for i := range options[1].Attr {
					if options[1].Attr[i].Key == "value" {
						options[1].Attr[i].Val = "9"
					}
				}
			case "label":
				options[1].FirstChild.Data = "changed-label"
			case "order":
				selects[0].RemoveChild(options[2])
				selects[0].InsertBefore(options[2], options[1])
			}
			if horseBetsFilterDOMMatches(t, renderHTMLNode(selects[0]), v) {
				t.Fatal("single option-selection/display mutation was ignored")
			}
		})
	}
}
