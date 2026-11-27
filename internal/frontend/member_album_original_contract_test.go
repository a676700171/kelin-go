package frontend

import (
	"bytes"
	"strings"
	"testing"
)

// Fixtures retain the actual current/default/full-list shape, not English
// placeholder defaults that the original pages never emit.
func TestAlbumProposedOriginalDuplicateSelectOrderAndBlankPrefix(t *testing.T) {
	for _, kind := range []MemberAlbumKind{MemberAlbumUpload, MemberAlbumEdit, MemberAlbumMove} {
		view := memberAlbumFixture(kind, "HTML")
		memberAlbumOriginalSelectPopulate(&view, "0")
		var body bytes.Buffer
		if err := RenderMemberAlbum(&body, view); err != nil {
			t.Fatal(kind, err)
		}
		if strings.Count(body.String(), `value="0"`) < 2 {
			t.Fatal("original duplicate options disappeared", kind)
		}
	}
	view := memberAlbumFixture(MemberAlbumMove, "HTML")
	field := &view.Editor.Form.Fields[1]
	*field = memberAlbumOriginalSelectField(MemberAlbumMove, "toclassid", "")
	var body bytes.Buffer
	if err := RenderMemberAlbum(&body, view); err != nil {
		t.Fatal("original empty current class prefix rejected", err)
	}
}

func TestAlbumProposedSelectStillRejectsAmbiguousOrInventedDuplicates(t *testing.T) {
	for _, bad := range []string{"third-current", "duplicate-tail", "two-selected"} {
		view := memberAlbumFixture(MemberAlbumEdit, "HTML")
		field := memberAlbumOriginalSelectField(MemberAlbumEdit, "smalltypeid", "0")
		switch bad {
		case "third-current":
			field.Options = append(field.Options, MemberAlbumOption{Value: "0", Label: "0_extra"})
		case "duplicate-tail":
			field.Options = append(field.Options, MemberAlbumOption{Value: "3", Label: "3_again"})
		case "two-selected":
			field.Options[1].Selected = true
		}
		view.Editor.Form.Fields[2] = field
		if err := RenderMemberAlbum(&bytes.Buffer{}, view); err == nil {
			t.Fatal("unproved duplicate accepted", bad)
		}
	}
}

func TestAlbumProposedEmptyFilenameSuccessRequiresActualInsertedReceipt(t *testing.T) {
	for _, slots := range []int{2, 0} {
		view := memberAlbumFixture(MemberAlbumUpload, "HTML")
		view.Outcome, view.Info, view.Message = MemberAlbumSuccess, "OK", "Upload succeeded"
		view.Receipt = &MemberAlbumReceipt{ActorUserID: "42", TargetUserID: "42", RecordID: "7", Operation: "gomod", Committed: true, ReadBackVerified: true}
		view.Editor.UploadAddresses = nil
		if slots == 0 {
			view.Editor.FileSlots = 0
			view.Editor.Form.Fields = view.Editor.Form.Fields[:7]
			for i := range view.Editor.Form.HiddenFields {
				if view.Editor.Form.HiddenFields[i].Name == "num" {
					view.Editor.Form.HiddenFields[i].Value = "0"
				}
			}
			view.Editor.NumberForm.Fields[0].Value = "0"
		}
		var body bytes.Buffer
		if err := RenderMemberAlbum(&body, view); err != nil {
			t.Fatal(slots, err)
		}
		if strings.Contains(body.String(), "/album/upload/") {
			t.Fatal("empty-file success invented an address")
		}
		view.Receipt = nil
		if err := RenderMemberAlbum(&bytes.Buffer{}, view); err == nil {
			t.Fatal("uncommitted success accepted")
		}
	}
}
