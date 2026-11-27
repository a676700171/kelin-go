package frontend

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
)

func TestMemberAlbumPasswordContinuationOnlyReturnsActualSixFields(t *testing.T) {
	for _, kind := range memberAlbumPasswordFixtureKinds {
		view := memberAlbumPasswordFixture(kind, MemberAlbumPasswordRequired, "HTML")
		expected := append([]NativeHiddenField(nil), view.PasswordPrompt.HiddenFields...)
		actual, err := memberAlbumPasswordPromptPrepare(view)
		if err != nil || actual == view.PasswordPrompt || !reflect.DeepEqual(actual.HiddenFields, expected) {
			t.Fatal("actual continuation was changed or not cloned", kind, err)
		}
		for i, name := range []string{"siteid", "classid", "sid", "csrf", "action", "continuation"} {
			if actual.HiddenFields[i].Name != name {
				t.Fatal("actual issuer order changed", kind, name)
			}
		}
		if actual.HiddenFields[4].Value != "resume" || actual.HiddenFields[5].Value != strings.Repeat("a", 64) {
			t.Fatal("frontend invented a resume/ticket")
		}
		actual.HiddenFields[5].Value = "changed clone"
		if !reflect.DeepEqual(view.PasswordPrompt.HiddenFields, expected) {
			t.Fatal("preparation mutated backend ticket")
		}
		var body bytes.Buffer
		if err := RenderMemberAlbum(&body, view); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"id", "page", "lpage", "backurl", "smalltypeid", "favtypeid", "touserid", "book_title", "book_content"} {
			if strings.Contains(body.String(), `name="`+name+`"`) {
				t.Fatal("session-held operation/context was reflected in resume form", name)
			}
		}
	}
}

func TestMemberAlbumPasswordContinuationRejectsMalformedOrUnissuedShapes(t *testing.T) {
	for _, value := range []string{"", "nonce", strings.Repeat("a", 63), strings.Repeat("a", 65), strings.Repeat("g", 64), strings.Repeat("A", 64)} {
		view := memberAlbumPasswordFixture(MemberAlbumEdit, MemberAlbumPasswordRequired, "HTML")
		view.PasswordPrompt.HiddenFields[5].Value = value
		var body bytes.Buffer
		if RenderMemberAlbum(&body, view) == nil || body.Len() != 0 {
			t.Fatal("unissued ticket shape produced HTML", value)
		}
	}
	for _, mutate := range []func(*MemberAlbumView){
		func(v *MemberAlbumView) { v.PasswordPrompt.HiddenFields[4].Value = "mod" },
		func(v *MemberAlbumView) { v.PasswordPrompt.HiddenFields[4].Value = "gomod" },
		func(v *MemberAlbumView) { v.PasswordPrompt.HiddenFields[4].Value = "delall" },
		func(v *MemberAlbumView) { v.PasswordPrompt.HiddenFields[5].Name = "Continuation" },
		func(v *MemberAlbumView) {
			v.PasswordPrompt.HiddenFields[4], v.PasswordPrompt.HiddenFields[5] = v.PasswordPrompt.HiddenFields[5], v.PasswordPrompt.HiddenFields[4]
		},
		func(v *MemberAlbumView) {
			v.PasswordPrompt.HiddenFields = append(v.PasswordPrompt.HiddenFields, NativeHiddenField{Name: "id", Value: v.RecordID})
		},
		func(v *MemberAlbumView) {
			v.PasswordPrompt.HiddenFields = append(v.PasswordPrompt.HiddenFields, NativeHiddenField{Name: "backurl", Value: v.BackURL})
		},
		func(v *MemberAlbumView) { v.PasswordPrompt.HiddenFields[2].Value = "foreign-session" },
	} {
		view := memberAlbumPasswordFixture(MemberAlbumEdit, MemberAlbumPasswordRequired, "HTML")
		mutate(&view)
		var body bytes.Buffer
		if RenderMemberAlbum(&body, view) == nil || body.Len() != 0 {
			t.Fatal("old operation, alias, widening or foreign scope produced resume HTML")
		}
	}
}

func TestMemberAlbumPasswordContinuationKeepsExistingRecordAndOwnerGuards(t *testing.T) {
	for _, kind := range []MemberAlbumKind{MemberAlbumEdit, MemberAlbumMove, MemberAlbumCategoryEdit} {
		for _, record := range []string{"", "0", "not-a-record"} {
			view := memberAlbumPasswordFixture(kind, MemberAlbumPasswordRequired, "HTML")
			view.RecordID = record
			if _, err := memberAlbumPasswordPromptPrepare(view); err == nil {
				t.Fatal("existing record presentation guard weakened", kind, record)
			}
		}
	}
	view := memberAlbumPasswordFixture(MemberAlbumCategories, MemberAlbumPasswordRequired, "HTML")
	view.PasswordPrompt.HiddenFields[3].Value = view.SID
	if _, err := memberAlbumPasswordPromptPrepare(view); err == nil {
		t.Fatal("independent CSRF guard weakened")
	}
	view = memberAlbumPasswordFixture(MemberAlbumCategories, MemberAlbumPasswordRequired, "HTML")
	view.Navigation.State = NativeAccountGuest
	if _, err := memberAlbumPasswordPromptPrepare(view); err == nil {
		t.Fatal("continuation syntax inferred member admission")
	}
}
