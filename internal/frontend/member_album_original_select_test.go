package frontend

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

var memberAlbumOriginalSelectCases = []struct {
	kind MemberAlbumKind
	name string
}{
	{MemberAlbumUpload, "smalltypeid"}, {MemberAlbumUpload, "toclassid"},
	{MemberAlbumEdit, "smalltypeid"}, {MemberAlbumEdit, "toclassid"}, {MemberAlbumEdit, "ishidden"},
	{MemberAlbumMove, "tosmalltypeid"}, {MemberAlbumMove, "toclassid"},
}

func memberAlbumOriginalSelectOptions(kind MemberAlbumKind, name, current string) []MemberAlbumOption {
	zero := "0_\u9ed8\u8ba4"
	if kind == MemberAlbumMove && name == "tosmalltypeid" {
		zero = "0_\u7cfb\u7edf\u5206\u7c7b\u6240\u6709"
	}
	options := []MemberAlbumOption{{Value: current, Label: current, Selected: true}, {Value: "0", Label: zero}}
	if name == "ishidden" {
		options[1].Label = "0_\u662f"
		return append(options, MemberAlbumOption{Value: "1", Label: "1_\u5426"})
	}
	return append(options, MemberAlbumOption{Value: "3", Label: "3_Original <category>"}, MemberAlbumOption{Value: "5", Label: "5_Original second category"})
}

func memberAlbumOriginalSelectField(kind MemberAlbumKind, name, current string) MemberAlbumField {
	return MemberAlbumField{Name: name, Kind: "select", Label: name, Value: current, Options: memberAlbumOriginalSelectOptions(kind, name, current)}
}

func memberAlbumOriginalSelectPrepare(view MemberAlbumView, field MemberAlbumField, target string) (*MemberAlbumForm, error) {
	specs := []memberAlbumFieldSpec{{field.Name, "select", 0, 0, 0}}
	order := []string{"action", "siteid", "classid", "sid"}
	form := memberAlbumFixtureForm(view, target, "post", "", "gomod", specs, order, nil, false)
	form.Fields[0] = field
	return memberAlbumFormPrepare(form, view, target, "post", "", specs, order, map[string]string{"action": "gomod"}, false)
}

func memberAlbumOriginalSelectPopulate(view *MemberAlbumView, current string) {
	for index := range view.Editor.Form.Fields {
		field := &view.Editor.Form.Fields[index]
		allowed := false
		for _, item := range memberAlbumOriginalSelectCases {
			if item.kind == view.Kind && item.name == field.Name {
				allowed = true
			}
		}
		if allowed {
			field.Value = current
			if field.Name == "ishidden" && current != "0" {
				field.Value = "1"
			}
			field.Options = memberAlbumOriginalSelectOptions(view.Kind, field.Name, field.Value)
		}
	}
}

func TestMemberAlbumOriginalSelectAllSevenHTMLFieldKindsKeepCurrentRepeats(t *testing.T) {
	for _, item := range memberAlbumOriginalSelectCases {
		for _, current := range []string{"0", "3"} {
			if item.name == "ishidden" && current == "3" {
				current = "1"
			}
			view := memberAlbumFixture(item.kind, "HTML")
			field := memberAlbumOriginalSelectField(item.kind, item.name, current)
			target, _ := MemberAlbumPath(item.kind)
			form, err := memberAlbumOriginalSelectPrepare(view, field, target)
			if err != nil {
				t.Fatal(item.kind, item.name, current, err)
			}
			if !reflect.DeepEqual(field.Options, form.Fields[0].Options) {
				t.Fatal("original option labels/order/repeated current was changed", item.kind, item.name, current)
			}
			count := 0
			for _, option := range form.Fields[0].Options {
				if option.Value == current {
					count++
				}
			}
			if count != 2 || !form.Fields[0].Options[0].Selected {
				t.Fatal("current prefix or full-list repeat was removed", item.kind, item.name, current)
			}
		}
	}
}

func TestMemberAlbumOriginalSelectRenderPreservesLabelsOrderAndOnlyFirstSelected(t *testing.T) {
	for _, kind := range []MemberAlbumKind{MemberAlbumUpload, MemberAlbumEdit, MemberAlbumMove} {
		view := memberAlbumFixture(kind, "HTML")
		memberAlbumOriginalSelectPopulate(&view, "0")
		var out bytes.Buffer
		if err := RenderMemberAlbum(&out, view); err != nil {
			t.Fatal(kind, err)
		}
		body := out.String()
		for _, field := range view.Editor.Form.Fields {
			if field.Kind != "select" || field.Name == "ishidden" && kind == MemberAlbumUpload {
				continue
			}
			start := strings.Index(body, "<select name=\""+field.Name+"\"")
			if start < 0 {
				t.Fatal("original select missing", kind, field.Name)
			}
			end := strings.Index(body[start:], "</select>")
			if end < 0 {
				t.Fatal("select closing element missing")
			}
			part := body[start : start+end]
			if strings.Count(part, " selected") != 1 || strings.Count(part, "<option value=\"0\"") != 2 {
				t.Fatal("deduplicated current/default or ambiguous selection", kind, field.Name)
			}
			last := -1
			for _, option := range field.Options {
				wanted := "<option value=\"" + option.Value + "\""
				if option.Selected {
					wanted += " selected"
				}
				label := strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(option.Label, "&", "&amp;"), "<", "&lt;"), ">", "&gt;")
				wanted += ">" + label + "</option>"
				at := strings.Index(part[last+1:], wanted)
				if at < 0 {
					t.Fatal("option label/order missing", kind, field.Name, option.Label)
				}
				last += at + 1
			}
		}
	}
}

func TestMemberAlbumOriginalSelectCurrentOutsideActualListIsNotInventedOrDeduplicated(t *testing.T) {
	for _, item := range memberAlbumOriginalSelectCases {
		if item.name == "ishidden" {
			continue
		}
		view := memberAlbumFixture(item.kind, "HTML")
		field := memberAlbumOriginalSelectField(item.kind, item.name, "9")
		target, _ := MemberAlbumPath(item.kind)
		form, err := memberAlbumOriginalSelectPrepare(view, field, target)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(field.Options, form.Fields[0].Options) || len(form.Fields[0].Options) != 4 {
			t.Fatal("invented list member or removed original current prefix")
		}
	}
}

func TestMemberAlbumOriginalSelectRejectsArbitraryRepeatsAndNonFirstSelection(t *testing.T) {
	for _, item := range memberAlbumOriginalSelectCases {
		for _, bad := range []string{"third-current", "duplicate-tail", "extra-zero", "first-unselected", "tail-selected", "only-tail-selected", "wrong-first-value", "wrong-first-label", "wrong-zero-label", "zero-out-of-order"} {
			view := memberAlbumFixture(item.kind, "HTML")
			field := memberAlbumOriginalSelectField(item.kind, item.name, "0")
			switch bad {
			case "third-current":
				field.Options = append(field.Options, MemberAlbumOption{Value: "0", Label: "0_Again"})
			case "duplicate-tail":
				value, label := "3", "3_Repeat"
				if item.name == "ishidden" {
					value, label = "1", "1_\u5426"
				}
				field.Options = append(field.Options, MemberAlbumOption{Value: value, Label: label})
			case "extra-zero":
				field.Options = append(field.Options, MemberAlbumOption{Value: "0", Label: field.Options[1].Label})
			case "first-unselected":
				field.Options[0].Selected = false
			case "tail-selected":
				field.Options[1].Selected = true
			case "only-tail-selected":
				field.Options[0].Selected = false
				field.Options[1].Selected = true
			case "wrong-first-value":
				field.Value = "1"
			case "wrong-first-label":
				field.Options[0].Label = "invented current label"
			case "wrong-zero-label":
				field.Options[1].Label = "invented default"
			case "zero-out-of-order":
				field.Options[1], field.Options[2] = field.Options[2], field.Options[1]
			}
			target, _ := MemberAlbumPath(item.kind)
			if _, err := memberAlbumOriginalSelectPrepare(view, field, target); err == nil {
				t.Fatal("non-original repeated/selection shape accepted", item.kind, item.name, bad)
			}
		}
	}
}

func TestMemberAlbumOriginalSelectExceptionCannotCrossVariantKindNameOrNativeTarget(t *testing.T) {
	for _, item := range memberAlbumOriginalSelectCases {
		target, _ := MemberAlbumPath(item.kind)
		for _, scope := range []string{"TEXT", "wrong-kind", "unknown-select", "wrong-target"} {
			view := memberAlbumFixture(item.kind, "HTML")
			field := memberAlbumOriginalSelectField(item.kind, item.name, "0")
			path := target
			switch scope {
			case "TEXT":
				view.Variant = "TEXT"
			case "wrong-kind":
				view.Kind = MemberAlbumSearch
			case "unknown-select":
				field.Name = "unknown-select"
			case "wrong-target":
				path = MemberAlbumCategoriesPath
			}
			if _, err := memberAlbumOriginalSelectPrepare(view, field, path); err == nil {
				t.Fatal("original duplicate exception crossed scope", item.kind, item.name, scope)
			}
		}
	}
}

func TestMemberAlbumOriginalSelectUploadHiddenStaysUniqueAndEditHiddenExact(t *testing.T) {
	upload := memberAlbumFixture(MemberAlbumUpload, "HTML")
	target, _ := MemberAlbumPath(MemberAlbumUpload)
	duplicate := memberAlbumOriginalSelectField(MemberAlbumUpload, "ishidden", "0")
	if _, err := memberAlbumOriginalSelectPrepare(upload, duplicate, target); err == nil {
		t.Fatal("upload ishidden gained a non-original current prefix")
	}
	unique := duplicate
	unique.Options = []MemberAlbumOption{{Value: "0", Label: "0_\u662f", Selected: true}, {Value: "1", Label: "1_\u5426"}}
	if _, err := memberAlbumOriginalSelectPrepare(upload, unique, target); err != nil {
		t.Fatal("original unique upload hidden select was changed", err)
	}
	edit := memberAlbumFixture(MemberAlbumEdit, "HTML")
	target, _ = MemberAlbumPath(MemberAlbumEdit)
	for _, invalid := range []string{"extra-enum", "wrong-one-label", "out-of-range-current"} {
		field := memberAlbumOriginalSelectField(MemberAlbumEdit, "ishidden", "0")
		switch invalid {
		case "extra-enum":
			field.Options = append(field.Options, MemberAlbumOption{Value: "2", Label: "2_invented"})
		case "wrong-one-label":
			field.Options[2].Label = "1_invented"
		case "out-of-range-current":
			field.Value = "2"
			field.Options[0].Value = "2"
			field.Options[0].Label = "2"
			field.Options = append(field.Options, MemberAlbumOption{Value: "2", Label: "2_invented"})
		}
		if _, err := memberAlbumOriginalSelectPrepare(edit, field, target); err == nil {
			t.Fatal("edit hidden enum widened", invalid)
		}
	}
}

// Ordinary forms reject invented CSRF fields; independent password-continuation
// CSRF remains covered separately by the retained password-gate tests.
func TestMemberAlbumOriginalSelectDoesNotBypassOwnerIndependentCSRFOrReceipt(t *testing.T) {
	for _, kind := range []MemberAlbumKind{MemberAlbumUpload, MemberAlbumEdit, MemberAlbumMove} {
		for _, missing := range []string{"admission", "grant", "context", "shadow-csrf", "receipt"} {
			view := memberAlbumFixture(kind, "HTML")
			if missing == "receipt" {
				view = memberAlbumFixtureSuccess(kind)
			}
			memberAlbumOriginalSelectPopulate(&view, "0")
			switch missing {
			case "admission":
				view.Admission = nil
			case "grant":
				view.Admission.Granted = false
			case "context":
				for index := range view.Editor.Form.HiddenFields {
					if view.Editor.Form.HiddenFields[index].Name == "sid" {
						view.Editor.Form.HiddenFields[index].Value = "another-unadmitted-sid"
					}
				}
			case "shadow-csrf":
				view.Editor.Form.HiddenFields = append(view.Editor.Form.HiddenFields, NativeHiddenField{Name: "csrf", Value: view.SID})
			case "receipt":
				view.Receipt = nil
			}
			var out bytes.Buffer
			if err := RenderMemberAlbum(&out, view); err == nil || out.Len() != 0 {
				t.Fatal("select exception widened guarded editor", kind, missing)
			}
		}
		view := memberAlbumFixture(kind, "HTML")
		memberAlbumOriginalSelectPopulate(&view, "0")
		view.Admission.Owner = false
		var out bytes.Buffer
		err := RenderMemberAlbum(&out, view)
		if kind == MemberAlbumUpload || kind == MemberAlbumMove {
			if err != nil || view.Admission.Owner {
				t.Fatal("original granted upload/move now required fabricated Owner", err)
			}
		} else if err == nil || out.Len() != 0 {
			t.Fatal("another owner's select editor was admitted", kind)
		}
	}
}

func TestMemberAlbumOriginalSelectPasswordPromptAndOrdinarySuccessStaySeparate(t *testing.T) {
	for _, kind := range []MemberAlbumKind{MemberAlbumEdit, MemberAlbumMove} {
		gate := memberAlbumPasswordFixture(kind, MemberAlbumPasswordRequired, "HTML")
		var out bytes.Buffer
		if err := RenderMemberAlbum(&out, gate); err != nil {
			t.Fatal("original password phase changed", err)
		}
		if strings.Contains(out.String(), "<select") || !strings.Contains(out.String(), "name=\"needpassword\"") {
			t.Fatal("select leaked into password prompt")
		}
		editor := memberAlbumFixture(kind, "HTML")
		memberAlbumOriginalSelectPopulate(&editor, "0")
		gate.Editor = editor.Editor
		out.Reset()
		if err := RenderMemberAlbum(&out, gate); err == nil || out.Len() != 0 {
			t.Fatal("select exception let gate masquerade as admitted editor")
		}
		success := memberAlbumFixtureSuccess(kind)
		memberAlbumOriginalSelectPopulate(&success, "0")
		out.Reset()
		if err := RenderMemberAlbum(&out, success); err != nil {
			t.Fatal("real ordinary receipt plus original repeated current options rejected", err)
		}
	}
}

func TestMemberAlbumOriginalSelectUnknownUniqueControlsAndOldUniqueFixturesStayUnchanged(t *testing.T) {
	view := memberAlbumFixture(MemberAlbumSearch, "HTML")
	field := MemberAlbumField{Name: "unknown-select", Kind: "select", Label: "Actual unique control", Value: "title", Options: []MemberAlbumOption{{Value: "title", Label: "Title", Selected: true}, {Value: "author", Label: "Author"}}}
	target := MemberAlbumPublicListPath
	form, err := memberAlbumOriginalSelectPrepare(view, field, target)
	if err != nil || !reflect.DeepEqual(field.Options, form.Fields[0].Options) {
		t.Fatal("general unique select validation was changed", err)
	}
	field.Options = append(field.Options, MemberAlbumOption{Value: "title", Label: "Title"})
	if _, err := memberAlbumOriginalSelectPrepare(view, field, target); err == nil {
		t.Fatal("unknown select gained a duplicate exception")
	}
	for _, item := range memberAlbumOriginalSelectCases {
		fixture := memberAlbumFixture(item.kind, "HTML")
		path, _ := MemberAlbumPath(item.kind)
		old := MemberAlbumField{Name: item.name, Kind: "select", Label: item.name, Value: "0", Options: []MemberAlbumOption{{Value: "0", Label: "Original option", Selected: true}}}
		if _, err := memberAlbumOriginalSelectPrepare(fixture, old, path); err != nil {
			t.Fatal("pre-existing unique source-only fixture was broken", item.kind, item.name, err)
		}
	}
}

func TestMemberAlbumOriginalSelectCopiesOptionsWithoutMutatingProducerDTO(t *testing.T) {
	for _, item := range memberAlbumOriginalSelectCases {
		view := memberAlbumFixture(item.kind, "HTML")
		field := memberAlbumOriginalSelectField(item.kind, item.name, "0")
		before, _ := json.Marshal(field)
		path, _ := MemberAlbumPath(item.kind)
		form, err := memberAlbumOriginalSelectPrepare(view, field, path)
		if err != nil {
			t.Fatal(err)
		}
		after, _ := json.Marshal(field)
		if !bytes.Equal(before, after) {
			t.Fatal("producer current/default/list order mutated")
		}
		form.Fields[0].Options[0].Label = "changed prepared copy"
		after, _ = json.Marshal(field)
		if !bytes.Equal(before, after) {
			t.Fatal("prepared option list aliases producer options")
		}
	}
}
