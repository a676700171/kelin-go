package frontend

import (
	"bytes"
	"net/url"
	"strings"
	"testing"
)

func TestMemberAlbumOriginalConfirmationsRemainGETLinks(t *testing.T) {
	for _, kind := range []MemberAlbumKind{MemberAlbumDelete, MemberAlbumCategoryDelete, MemberAlbumDetail} {
		view := memberAlbumFixture(kind, "HTML")
		var body bytes.Buffer
		if e := RenderMemberAlbum(&body, view); e != nil {
			t.Fatal(kind, e)
		}
		if strings.Contains(body.String(), "kl-album-confirmation") || strings.Contains(body.String(), `name="csrf"`) {
			t.Fatal("invented confirmation form or mutation token", kind)
		}
		operation := "godel"
		if kind == MemberAlbumDetail {
			operation = "addhead"
		}
		if !strings.Contains(body.String(), "action="+operation) {
			t.Fatal("missing original GET link", kind)
		}
	}
}
func TestMemberAlbumMoveUsesActualMemberWithoutInventedOwner(t *testing.T) {
	view := memberAlbumFixture(MemberAlbumMove, "HTML")
	view.Admission.Owner = false
	view.Admission.TargetUserID = "43"
	if e := RenderMemberAlbum(&bytes.Buffer{}, view); e != nil {
		t.Fatal(e)
	}
	if view.Admission.Owner {
		t.Fatal("renderer invented ownership")
	}
	view.Admission.ActorUserID = ""
	if e := RenderMemberAlbum(&bytes.Buffer{}, view); e == nil {
		t.Fatal("original IsLogin requirement lost")
	}
}
func TestMemberAlbumOriginalSignedNumAndZeroForm(t *testing.T) {
	for _, num := range []string{"-1", "0", "1025"} {
		view := memberAlbumFixture(MemberAlbumUpload, "HTML")
		slots := 0
		if num == "1025" {
			slots = 1025
		}
		view.Editor.FileSlots = slots
		view.Editor.NumberForm.Fields[0].Value = num
		view.Editor.Form.Fields = view.Editor.Form.Fields[:7]
		for i := 0; i < slots; i++ {
			view.Editor.Form.Fields = append(view.Editor.Form.Fields, MemberAlbumField{Name: "book_file", Kind: "file"})
		}
		for i := range view.Editor.Form.HiddenFields {
			if view.Editor.Form.HiddenFields[i].Name == "num" {
				view.Editor.Form.HiddenFields[i].Value = num
			}
		}
		if e := RenderMemberAlbum(&bytes.Buffer{}, view); e != nil {
			t.Fatal(num, e)
		}
	}
}

func TestMemberAlbumOriginalConfirmationActionIncludesEmptyAndNoOpBranches(t *testing.T) {
	for _, kind := range []MemberAlbumKind{MemberAlbumDelete, MemberAlbumCategoryDelete} {
		for _, action := range []string{"", "del", "delall", "godelall"} {
			view := memberAlbumFixture(kind, "HTML")
			view.RecordID = "0"
			view.Confirmation.SourceAction = action
			for i := range view.Confirmation.HiddenFields {
				switch view.Confirmation.HiddenFields[i].Name {
				case "action":
					view.Confirmation.HiddenFields[i].Value = "go" + action
				case "id":
					view.Confirmation.HiddenFields[i].Value = "0"
				}
			}
			prepared, e := memberAlbumPrepare(view)
			if e != nil {
				t.Fatal(kind, action, e)
			}
			u, e := url.Parse(prepared.View.Confirmation.LinkURL)
			if e != nil || u.Query().Get("action") != "go"+action || u.Query().Has("csrf") {
				t.Fatal(u, e)
			}
		}
	}
}

func TestMemberAlbumMoveGetKeepsEmptyAndNonnumericRecordContext(t *testing.T) {
	for _, id := range []string{"", "not-a-number", "0007"} {
		view := memberAlbumFixture(MemberAlbumMove, "HTML")
		view.RecordID = id
		view.Admission.Owner = false
		view.Admission.TargetUserID = ""
		for i := range view.Editor.Form.HiddenFields {
			if view.Editor.Form.HiddenFields[i].Name == "id" {
				view.Editor.Form.HiddenFields[i].Value = id
			}
		}
		if e := RenderMemberAlbum(&bytes.Buffer{}, view); e != nil {
			t.Fatal(id, e)
		}
	}
}
