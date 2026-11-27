package frontend

import (
	"bytes"
	"context"
	"reflect"
	"strings"
	"testing"
)

// Synthetic ordinary tests, AUTHORED_NOTRUN. They do not prove a real lease,
// authorization, model read, SQL freshness or original whole ToWML conversion.
func TestAdminLayoutClassWholeBodySourceMatchesRenderExactly(t *testing.T) {
	for _, ver := range []string{"1", "2", "4", "01", "other"} {
		v := adminLayoutTestView(AdminLayoutClassLayout, ver)
		before := CloneAdminLayoutClassPageView(v)
		raw, err := AdminLayoutClassWholeBodySource(v)
		if err != nil || raw == "" {
			t.Fatal("complete raw source required", err)
		}
		_, service := adminLayoutTestHTML(t, v)
		if service.raw != raw || service.convertCount != 1 || service.resolveCount != 0 {
			t.Fatal("render must use exactly the public source once without resolving")
		}
		if !reflect.DeepEqual(v, before) {
			t.Fatal("source construction mutated caller-owned view")
		}
		for _, shell := range []string{"<!doctype", "<html", "<head", "<body", `data-native-slot="body"`} {
			if strings.Contains(raw, shell) {
				t.Fatal("raw source acquired response shell", shell)
			}
		}
	}
}

func TestAdminLayoutClassWholeBodySourceRejectsNonLayoutAndNil(t *testing.T) {
	views := []AdminLayoutClassPageView{
		{},
		adminLayoutTestView(AdminLayoutClassAdd, "1"),
		adminLayoutTestView(AdminLayoutClassModify, "4"),
	}
	v := adminLayoutTestView(AdminLayoutClassLayout, "1")
	v.Layout = nil
	views = append(views, v)
	for _, view := range views {
		if raw, err := AdminLayoutClassWholeBodySource(view); err == nil || raw != "" {
			t.Fatal("non-layout or missing payload produced raw source")
		}
	}
}

func TestAdminLayoutClassWholeBodySourceRetainsCompleteValidation(t *testing.T) {
	mutations := []func(*AdminLayoutClassPageView){
		func(v *AdminLayoutClassPageView) { v.AdmissionConfirmed = false },
		func(v *AdminLayoutClassPageView) { v.DisplayConfirmed = false },
		func(v *AdminLayoutClassPageView) { v.SiteID = "9" },
		func(v *AdminLayoutClassPageView) { v.Layout.SelectedConfirmed = false },
		func(v *AdminLayoutClassPageView) { v.Layout.ChildrenConfirmed = false },
		func(v *AdminLayoutClassPageView) { v.Layout.CacheClearedConfirmed = false },
		func(v *AdminLayoutClassPageView) { v.Layout.WholeConversionConfirmed = false },
		func(v *AdminLayoutClassPageView) { v.SourceVersion = "1\n" },
		func(v *AdminLayoutClassPageView) { v.VersionSwitchConfirmed = false },
		func(v *AdminLayoutClassPageView) { v.VersionSwitch = &HomepageContent{Template: " "} },
		func(v *AdminLayoutClassPageView) { v.Add = adminLayoutTestView(AdminLayoutClassAdd, "1").Add },
		func(v *AdminLayoutClassPageView) { v.Layout.AddClass.URL += "&extra=1" },
		func(v *AdminLayoutClassPageView) { v.Layout.Selected.Introduce = adminLayoutTestString("\x00") },
	}
	for i, mutate := range mutations {
		v := adminLayoutTestView(AdminLayoutClassLayout, "1")
		mutate(&v)
		if raw, err := AdminLayoutClassWholeBodySource(v); err == nil || raw != "" {
			t.Fatal("invalid projection or partial raw escaped", i)
		}
		if i == 6 && v.Layout.WholeConversionConfirmed {
			t.Fatal("source seam must not invent conversion confirmation")
		}
	}
}

func TestAdminLayoutClassWholeBodySourcePreservesRawOrderAndNullableLists(t *testing.T) {
	for _, ver := range []string{"1", "4"} {
		v := adminLayoutTestView(AdminLayoutClassLayout, ver)
		raw, err := AdminLayoutClassWholeBodySource(v)
		if err != nil {
			t.Fatal(err)
		}
		last := -1
		for _, marker := range []string{"addtopwapall.html", "addtopwap.html", "<b>INTRO</b>", "[br]ROW5", "child5", "[br]ROW4", "child4", "adddownwap.html", "<b>DOWN</b>", "adddownwapall.html", "SWITCH"} {
			at := strings.Index(raw, marker)
			if at <= last {
				t.Fatal("whole source lost raw fragment or producer order", marker)
			}
			last = at
		}
		if strings.Contains(raw, "<br/>[br]ROW5") != (ver == "1") || strings.Contains(raw, "<br/>[br]ROW4") {
			t.Fatal("source changed first-child-only compact break")
		}
		v.Layout.Children = nil
		nullRaw, err := AdminLayoutClassWholeBodySource(v)
		if err != nil {
			t.Fatal(err)
		}
		v.Layout.Children = []AdminLayoutClassChild{}
		emptyRaw, err := AdminLayoutClassWholeBodySource(v)
		if err != nil {
			t.Fatal(err)
		}
		if nullRaw == emptyRaw || v.Layout.Children == nil {
			t.Fatal("nullable list source branch collapsed or caller mutated")
		}
	}
}

func TestAdminLayoutClassWholeBodySourceOwnsSnapshotAndPreservesNullableFields(t *testing.T) {
	v := adminLayoutTestView(AdminLayoutClassLayout, "4")
	v.Layout.Selected.Introduce = nil
	v.Layout.Selected.SiteDownTip = adminLayoutTestString("")
	v.Layout.Children[0].SiteRowRemark = nil
	before := CloneAdminLayoutClassPageView(v)
	raw, err := AdminLayoutClassWholeBodySource(v)
	if err != nil || !reflect.DeepEqual(v, before) {
		t.Fatal("nullable scalar projection changed", err)
	}
	v.Layout.Selected.Introduce = adminLayoutTestString("AFTER_SOURCE")
	v.Layout.Children[0].ClassName = "AFTER_CHILD"
	if strings.Contains(raw, "AFTER_SOURCE") || strings.Contains(raw, "AFTER_CHILD") {
		t.Fatal("returned source aliases a mutable projection")
	}
	newRaw, err := AdminLayoutClassWholeBodySource(v)
	if err != nil || newRaw == raw || !strings.Contains(newRaw, "AFTER_SOURCE") || !strings.Contains(newRaw, "AFTER_CHILD") {
		t.Fatal("later call reused previous request source", err)
	}
}

func TestAdminLayoutClassWholeBodySourceAcceptsFreshReadWithoutInventingClear(t *testing.T) {
	v := adminLayoutTestView(AdminLayoutClassLayout, "4")
	v.Layout.CacheClearedConfirmed = false
	v.Layout.CacheFreshReadConfirmed = true
	if raw, err := AdminLayoutClassWholeBodySource(v); err != nil || raw == "" || v.Layout.CacheClearedConfirmed {
		t.Fatal("actual fresh-read alternative changed", err)
	}
	v.Layout.CacheFreshReadConfirmed = false
	if raw, err := AdminLayoutClassWholeBodySource(v); err == nil || raw != "" {
		t.Fatal("missing both freshness receipts accepted")
	}
}

func TestAdminLayoutClassWholeBodySourceFailureStopsRenderBeforeConverter(t *testing.T) {
	v := adminLayoutTestView(AdminLayoutClassLayout, "4")
	v.Layout.ChildrenConfirmed = false
	service := &adminLayoutTestService{}
	var out bytes.Buffer
	if err := RenderAdminLayoutClassPage(&out, context.Background(), v, service); err == nil || out.Len() != 0 || service.resolveCount != 0 || service.convertCount != 0 {
		t.Fatal("invalid source rendered or called a provider/converter")
	}
}
