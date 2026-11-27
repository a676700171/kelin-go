package frontend

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestMemberAlbumOriginalRequestSelectKeepsRawCurrentAndExactTail(t *testing.T) {
	for _, item := range []struct {
		kind     MemberAlbumKind
		name     string
		currents []string
	}{
		{MemberAlbumMove, "toclassid", []string{"", "0007", "not-a-number", "-1"}},
		{MemberAlbumMove, "tosmalltypeid", []string{"", "0007", "not-a-number", "-1"}},
		{MemberAlbumUpload, "smalltypeid", []string{"0007", "not-a-number", "-1"}},
		{MemberAlbumEdit, "ishidden", []string{"0", "1", "2", "-1"}},
	} {
		for _, current := range item.currents {
			view := memberAlbumFixture(item.kind, "HTML")
			field := memberAlbumOriginalSelectField(item.kind, item.name, current)
			before, _ := json.Marshal(field)
			target, _ := MemberAlbumPath(item.kind)
			form, err := memberAlbumOriginalSelectPrepare(view, field, target)
			if err != nil {
				t.Fatal(item.kind, item.name, current, err)
			}
			if !reflect.DeepEqual(field.Options, form.Fields[0].Options) || form.Fields[0].Value != current {
				t.Fatal("raw current was normalized or original list changed")
			}
			after, _ := json.Marshal(field)
			if !bytes.Equal(before, after) {
				t.Fatal("source current/default/list was mutated")
			}
		}
	}
}

func TestMemberAlbumOriginalRequestSelectRejectsWrongDefaultEvenWithoutRepeat(t *testing.T) {
	for _, item := range memberAlbumOriginalSelectCases {
		current := "9"
		if item.name == "ishidden" {
			current = "2"
		}
		view := memberAlbumFixture(item.kind, "HTML")
		field := memberAlbumOriginalSelectField(item.kind, item.name, current)
		field.Options[1].Label = "0_default"
		target, _ := MemberAlbumPath(item.kind)
		if _, err := memberAlbumOriginalSelectPrepare(view, field, target); err == nil {
			t.Fatal("raw current prefix admitted with invented default", item)
		}
		field.Options[1].Label = memberAlbumOriginalSelectOptions(item.kind, item.name, current)[1].Label
		field.Options = append(field.Options[:1], field.Options[2:]...)
		if _, err := memberAlbumOriginalSelectPrepare(view, field, target); err == nil {
			t.Fatal("raw current prefix admitted without original default", item)
		}
	}
}

func TestMemberAlbumOriginalRequestOrdinaryFormsKeepExactNoCSRFContext(t *testing.T) {
	for _, kind := range []MemberAlbumKind{MemberAlbumUpload, MemberAlbumEdit, MemberAlbumMove} {
		view := memberAlbumFixture(kind, "HTML")
		memberAlbumOriginalSelectPopulate(&view, "0")
		before, _ := json.Marshal(view.Editor.Form.HiddenFields)
		var body bytes.Buffer
		if err := RenderMemberAlbum(&body, view); err != nil {
			t.Fatal(kind, err)
		}
		if strings.Contains(body.String(), `name="csrf"`) {
			t.Fatal("ordinary original form gained an invented mutation CSRF")
		}
		after, _ := json.Marshal(view.Editor.Form.HiddenFields)
		if !bytes.Equal(before, after) {
			t.Fatal("rendering rewrote original hidden context")
		}
		view.Editor.Form.HiddenFields = append(view.Editor.Form.HiddenFields, NativeHiddenField{Name: "csrf", Value: "invented-mutation-token"})
		body.Reset()
		if err := RenderMemberAlbum(&body, view); err == nil || body.Len() != 0 {
			t.Fatal("shadow mutation field was silently admitted", kind)
		}
	}
}

func TestMemberAlbumOriginalRequestPasswordContinuationCSRFStaysIndependent(t *testing.T) {
	for _, kind := range []MemberAlbumKind{MemberAlbumEdit, MemberAlbumMove} {
		for _, value := range []string{"", "member-cookie-sid"} {
			view := memberAlbumPasswordFixture(kind, MemberAlbumPasswordRequired, "HTML")
			for i := range view.PasswordPrompt.HiddenFields {
				if view.PasswordPrompt.HiddenFields[i].Name == "csrf" {
					view.PasswordPrompt.HiddenFields[i].Value = value
				}
			}
			var body bytes.Buffer
			if err := RenderMemberAlbum(&body, view); err == nil || body.Len() != 0 {
				t.Fatal("password continuation lost independent CSRF", kind, value)
			}
		}
	}
}
