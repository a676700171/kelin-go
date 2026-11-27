package httpapp

import (
	"regexp"
	"strings"
	"testing"
)

func TestNativeMessageTailPreservesSourceWrapperPasses(t *testing.T) {
	in := nativeMessageContentTestInput("")
	source := `[div=outer][span2=inner]x[/span2][/div]`
	got, e := nativeMessageContentTail(source, in)
	if e != nil || got != `<div class="outer"><span class="inner">x</span></div>` {
		t.Fatalf("%q %v", got, e)
	}
	in.Ver = "1"
	got, e = nativeMessageContentTail(source, in)
	if e != nil || got != "x" {
		t.Fatalf("%q %v", got, e)
	}
}

func TestNativeMessageTailPreservesVersionAndLoginBranches(t *testing.T) {
	in := nativeMessageContentTestInput("")
	in.UserID = "1001"
	got, e := nativeMessageContentTail(`[wap1]one[/wap1][wap2]two[/wap2][wap4]four[/wap4][logins]yes[/logins][nologins]no[/nologins][wap=-0]bad[/wap]`, in)
	if e != nil || got != "fouryes{\u683c\u5f0f\u9519\u8bef}" {
		t.Fatalf("%q %v", got, e)
	}
}

func TestNativeMessageTailSwitchKeepsStickyPreviousReplacement(t *testing.T) {
	in := nativeMessageContentTestInput("")
	got, e := nativeMessageContentTail(`[switch=first]{case=first}chosen{default}default[/switch][switch=missing]no matching case[/switch]`, in)
	if e != nil || got != "chosenchosen" {
		t.Fatalf("%q %v", got, e)
	}
}

func TestNativeMessageTailUsesOriginalCLRReplacementGroupNumbers(t *testing.T) {
	pattern := regexp.MustCompile(`(\[switch=([\s\S]*?)\])([\s\S]*?)(\[/switch\])`)
	got, e := nativeMessageContentReplaceFirst(`before[switch=selector]body[/switch]after`, pattern, `$2|$3|$$|$+|${2}|$10`)
	if e != nil || got != `beforeselector|body|$|[/switch]|selector|$10after` {
		t.Fatalf("%q %v", got, e)
	}
}

func TestNativeMessageTailRetainsActualTalbeSourceTypo(t *testing.T) {
	got, e := nativeMessageContentTail(`[table=source][tr][td]x[/td][/tr][/table]`, nativeMessageContentTestInput(""))
	if e != nil || !strings.Contains(got, `<talbe class="source">`) {
		t.Fatalf("%q %v", got, e)
	}
}

func TestNativeMessageTailShowKeepsSiteVIPAndScopeDecision(t *testing.T) {
	in := nativeMessageContentTestInput("")
	in.SiteVIP = "1"
	got, e := nativeMessageContentTail(`[show=bbs_1]visible[/show][noshow=bbs_1]hidden[/noshow][show=unrelated_0]none[/show]`, in)
	if e != nil || got != "visible" {
		t.Fatalf("%q %v", got, e)
	}
}
