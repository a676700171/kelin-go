package frontend

import (
	"bytes"
	"html"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func memberRulesFullBodyFixture() MemberLevelRulesView {
	v := memberRulesTestLevel()
	for i := range v.Rules.Rows {
		v.Rules.Rows[i].Title = nil
		v.Rules.Rows[i].Level = nil
	}
	f := &BookListFragment{Values: map[string]string{"text": "{{.Values.neverExecute}}"}}
	var body strings.Builder
	body.WriteString(`<div class="subtitle">ONE-CAPTURE</div><div class="content">{{.Values.text}}</div><div class="mylink">`)
	for i, link := range append(append([]RankRulesLink{}, v.Related...), v.Return) {
		key := "u" + strconv.Itoa(i)
		f.Values[key] = link.URL
		body.WriteString(`<a href="{{.Values.` + key + `}}" data-link-key="` + html.EscapeString(link.Key) + `">` + html.EscapeString(link.Label) + `</a>`)
	}
	body.WriteString(`</div>`)
	f.Template = body.String()
	v.FormattedBody = f
	return v
}

func TestMemberRulesFormattedLevelBodyReplacesOnlyTheProtectedBodyOnce(t *testing.T) {
	v := memberRulesFullBodyFixture()
	before := memberRulesCloneFragment(v.FormattedBody)
	var body bytes.Buffer
	if err := RenderMemberLevelRules(&body, v); err != nil {
		t.Fatal(err)
	}
	if strings.Count(body.String(), "ONE-CAPTURE") != 1 || !strings.Contains(body.String(), "{{.Values.neverExecute}}") ||
		strings.Contains(memberRulesTestMain(t, body.String()), "title-A") || !reflect.DeepEqual(before, v.FormattedBody) {
		t.Fatal("whole body duplicated, executed raw braces, or changed source")
	}
	for _, link := range append(append([]RankRulesLink{}, v.Related...), v.Return) {
		if memberRulesTestHref(t, body.String(), link.Key) != link.URL {
			t.Fatal("original native control lost", link)
		}
	}
}

func TestMemberRulesFormattedLevelBodyCannotEscapeItsOriginalBranch(t *testing.T) {
	for _, change := range []func(*MemberLevelRulesView){
		func(v *MemberLevelRulesView) { v.SourceVersion = "1"; v.VersionSwitch = memberRulesTestFragment("") },
		func(v *MemberLevelRulesView) { v.CustomLayout = &NativePageLayout{Template: "unused forbidden branch"} },
		func(v *MemberLevelRulesView) { v.Rules.Rows[0].Title = memberRulesTestFragment("duplicate raw column") },
	} {
		v := memberRulesFullBodyFixture()
		change(&v)
		var body bytes.Buffer
		if err := RenderMemberLevelRules(&body, v); err == nil || body.Len() != 0 {
			t.Fatal("invalid whole-body branch rendered", err)
		}
	}
	fixture := memberRulesFullBodyFixture()
	denied := MemberLevelRulesView{MemberRulesPage: MemberRulesPage{PageContext: fixture.PageContext, Outcome: RankRulesDenied, Message: "actual denied fixture"}, FormattedBody: fixture.FormattedBody}
	var body bytes.Buffer
	if err := RenderMemberLevelRules(&body, denied); err == nil || body.Len() != 0 {
		t.Fatal("denied whole body escaped", err)
	}
}

func TestMemberRulesFormattedLevelBodyRejectsProtectedControlsAndExecutableOutput(t *testing.T) {
	for _, change := range []func(*BookListFragment){
		func(f *BookListFragment) { f.Template += `<script>x</script>` },
		func(f *BookListFragment) { f.Template += `<img src="/x" onerror="x"/>` },
		func(f *BookListFragment) { f.Template += `<div data-native-slot="body">override</div>` },
		func(f *BookListFragment) { f.Template += `<b style="background:url(javascript:x)">x</b>` },
		func(f *BookListFragment) { f.Values["u0"] = "/myfile.html?siteid=1000" },
		func(f *BookListFragment) { f.Values["u0"] = "/bbs/totimeinfo.aspx?siteid=1000" },
		func(f *BookListFragment) {
			f.Template = strings.Replace(f.Template, `data-link-key="return"`, `data-link-key="time"`, 1)
		},
		func(f *BookListFragment) {
			f.Template = strings.Replace(f.Template, `data-link-key="return"`, `data-unprotected="return"`, 1)
		},
	} {
		v := memberRulesFullBodyFixture()
		change(v.FormattedBody)
		var body bytes.Buffer
		if err := RenderMemberLevelRules(&body, v); err == nil || body.Len() != 0 {
			t.Fatal("unsafe complete body rendered", err)
		}
	}
}

func TestMemberRulesFormattedLevelBodyPreservesExplicitPendingControls(t *testing.T) {
	v := memberRulesFullBodyFixture()
	link := &v.Related[0]
	link.URL, link.PendingReason = "", "actual capability not installed"
	v.FormattedBody.Template = strings.Replace(v.FormattedBody.Template, `<a href="{{.Values.u0}}" data-link-key="`+link.Key+`">`+link.Label+`</a>`, `<span data-link-key="`+link.Key+`" aria-disabled="true">`+link.Label+`</span>`, 1)
	var body bytes.Buffer
	if err := RenderMemberLevelRules(&body, v); err != nil {
		t.Fatal(err)
	}
	if memberRulesTestHref(t, body.String(), link.Key) != "" {
		t.Fatal("pending target activated")
	}
}
