package frontend

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

// Authored ordinary regression tests, NOTRUN. These reuse the pinned existing
// GroupInfo fixture; no provider, HTTP, account, mutation or live process.
func TestGroupInfoSource3UsesIdenticalModernMarkupAndKeepsVersion(t *testing.T) {
	original := groupInfoFixture()
	original.ClassID = "0"
	if original.BackURL != "/myfile.html?siteid=1000" || len(original.RuleLinks) != 4 {
		t.Fatal("pinned real-menu context fixture changed")
	}
	body2 := groupInfoHTML(t, original)
	modern := original
	modern.SourceVersion = "3"
	body3 := groupInfoHTML(t, modern)
	if !strings.Contains(body3, `data-group-info-version="3"`) || strings.Contains(body3, `data-group-info-version="2"`) {
		t.Fatal("backend-resolved version 3 was normalized instead of preserved")
	}
	if strings.Replace(body3, `data-group-info-version="3"`, `data-group-info-version="2"`, 1) != body2 {
		t.Fatal("source3 changed original modern markup or controls")
	}
	if modern.SourceVersion != "3" || original.SourceVersion != "2" || modern.ClassID != "0" || modern.BackURL != "/myfile.html?siteid=1000" {
		t.Fatal("render changed source version, effective class or original backurl")
	}
}

func TestGroupInfoSource3DoesNotBypassOriginalValidation(t *testing.T) {
	cases := []func(*GroupInfoView){
		func(v *GroupInfoView) { v.AdmissionConfirmed = false },
		func(v *GroupInfoView) { v.DisplayConfirmed = false },
		func(v *GroupInfoView) { v.FormattingConfirmed = false },
		func(v *GroupInfoView) { v.ManagerConfirmed = false },
		func(v *GroupInfoView) { v.Navigation = nil },
		func(v *GroupInfoView) { v.BackURL = "/myfile.html?siteid=2000" },
		func(v *GroupInfoView) { v.RuleLinks = v.RuleLinks[:3] },
		func(v *GroupInfoView) {
			v.Rows[0].Permission = GroupBuyControl{URL: "/bbs/togroupview.html?siteid=2000&classid=0&toid=102", Bound: true}
		},
	}
	for _, mutate := range cases {
		v := groupInfoFixture()
		v.SourceVersion = "3"
		mutate(&v)
		var out bytes.Buffer
		if err := RenderGroupInfoPage(&out, v); err == nil || out.Len() != 0 {
			t.Fatal("source3 relaxed a remaining admission/format/navigation/original-control gate")
		}
	}
}

func TestGroupInfoSource3DeniedStaysDeniedAndPrivateDataFails(t *testing.T) {
	v := GroupInfoView{PageContext: groupInfoFixture().PageContext, SourceVersion: "3", AdmissionConfirmed: true, DisplayConfirmed: true, FormattingConfirmed: true, ManagerConfirmed: true,
		Denied: true, Message: &HomepageContent{Template: `<span>{{index .Values "message"}}</span>`, Values: map[string]string{"message": "actual-source3-denial<&>"}}}
	body, err := RenderGroupInfoHTML(context.Background(), v)
	if err != nil || !strings.Contains(string(body), "actual-source3-denial&lt;&amp;&gt;") || !strings.Contains(string(body), `data-group-info-version="3"`) || strings.Contains(string(body), "actual-guest-identity") {
		t.Fatal("real source3 denial became ready or disappeared", err)
	}
	v.CurrentIdentity = groupInfoFixture().CurrentIdentity
	if body, err := RenderGroupInfoHTML(context.Background(), v); err == nil || body != nil {
		t.Fatal("source3 denial leaked a private ready formatter")
	}
}

func TestGroupInfoSource3DoesNotClaimTEXTOrUnknownVersions(t *testing.T) {
	for _, version := range []string{"", "1", "4", "11", " 3", "3 "} {
		v := groupInfoFixture()
		v.SourceVersion = version
		if body, err := RenderGroupInfoHTML(context.Background(), v); err == nil || body != nil {
			t.Fatal("unsupported TEXT/unknown source version silently accepted")
		}
	}
}
