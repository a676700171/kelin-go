package frontend

import (
	"bytes"
	"net/url"
	"strings"
	"testing"
)

func TestMemberAlbumNativeShellAllFourteenKindsAndVariants(t *testing.T) {
	for _, kind := range memberAlbumFixtureKinds {
		for _, variant := range []string{"HTML", "TEXT"} {
			t.Run(string(kind)+"/"+variant, func(t *testing.T) {
				var b bytes.Buffer
				if err := RenderMemberAlbum(&b, memberAlbumFixture(kind, variant)); err != nil {
					t.Fatal(err)
				}
				body := b.String()
				for _, marker := range []string{"<!doctype html>", "<head>", "<body", "</body>", "</html>", `data-native-slot="header"`, `data-native-slot="body"`, `data-native-slot="footer"`} {
					if strings.Count(body, marker) != 1 {
						t.Fatal("native album shell slot count differs", marker)
					}
				}
				if !strings.Contains(body, `data-album-kind="`+string(kind)+`"`) || !strings.Contains(body, `data-album-variant="`+variant+`"`) || strings.Contains(body, ".aspx") {
					t.Fatal("native body lost actual original kind/variant")
				}
			})
		}
	}
}

func TestMemberAlbumNativeBodyExecutesOnlyDirectDataRoot(t *testing.T) {
	if memberAlbumTemplate.Lookup("native-page-body") == nil || memberAlbumTemplate.Lookup("page-content") != nil || memberAlbumTemplate.Lookup("layout") != nil {
		t.Fatal("album body retained an unavailable generic layout ABI")
	}
	for _, kind := range memberAlbumFixtureKinds {
		for _, variant := range []string{"HTML", "TEXT"} {
			data, err := memberAlbumPrepare(memberAlbumFixture(kind, variant))
			if err != nil {
				t.Fatal(err)
			}
			var b bytes.Buffer
			compiled, err := memberAlbumTemplate.Clone()
			if err != nil {
				t.Fatal("pristine album template clone failed", err)
			}
			if err := compiled.ExecuteTemplate(&b, "native-page-body", data); err != nil {
				t.Fatal("native body expected wrong root", kind, variant, err)
			}
			if strings.Count(b.String(), `data-native-slot="body"`) != 1 || !strings.Contains(b.String(), `data-album-kind="`+string(kind)+`"`) {
				t.Fatal("direct body slot is missing or duplicated")
			}
		}
	}
}

func memberAlbumNativeWiringCustomLayout(bodyArgument string) *NativePageLayout {
	return &NativePageLayout{Template: `<!doctype html><html lang="{{.Layout.HTMLLang}}" data-kelin-unified="1"><head>{{template "native-page-head" .}}</head><body class="kl-native kl-native-reference">{{template "native-header" .Layout}}{{template "native-page-body" ` + bodyArgument + `}}{{template "native-footer" .Layout}}</body></html>`}
}

func TestMemberAlbumCustomNativeSlotsReceiveIdenticalOriginalBody(t *testing.T) {
	for _, kind := range memberAlbumFixtureKinds {
		for _, variant := range []string{"HTML", "TEXT"} {
			v := memberAlbumFixture(kind, variant)
			v.CustomLayout = memberAlbumNativeWiringCustomLayout(".Page")
			var b bytes.Buffer
			if err := RenderMemberAlbum(&b, v); err != nil {
				t.Fatal("custom native album .Page root failed", kind, variant, err)
			}
			if strings.Count(b.String(), `data-native-slot="body"`) != 1 || !strings.Contains(b.String(), `data-album-kind="`+string(kind)+`"`) {
				t.Fatal("custom body differs from original required slot")
			}
		}
	}
}

func TestMemberAlbumCustomWrongNativeBodyArgumentFailsAtomically(t *testing.T) {
	for _, argument := range []string{".", ".Page.View"} {
		v := memberAlbumFixture(MemberAlbumDetail, "HTML")
		v.CustomLayout = memberAlbumNativeWiringCustomLayout(argument)
		var b bytes.Buffer
		if err := RenderMemberAlbum(&b, v); err == nil || b.Len() != 0 {
			t.Fatal("wrong custom native slot argument produced partial album", argument)
		}
	}
}

func TestMemberAlbumNativeShellRetainsOriginalSuccessAndFields(t *testing.T) {
	for _, kind := range []MemberAlbumKind{MemberAlbumUpload, MemberAlbumEdit, MemberAlbumMove, MemberAlbumDelete, MemberAlbumCategories, MemberAlbumCategoryEdit, MemberAlbumCategoryDelete, MemberAlbumDetail, MemberAlbumReplies, MemberAlbumResize} {
		v := memberAlbumFixtureSuccess(kind)
		var b bytes.Buffer
		if err := RenderMemberAlbum(&b, v); err != nil {
			t.Fatal("actual original receipt/form branch failed", kind, err)
		}
		if strings.Count(b.String(), `data-native-slot="body"`) != 1 || !strings.Contains(b.String(), `data-album-outcome="SUCCESS"`) {
			t.Fatal("success branch moved outside required native body")
		}
	}
	v := memberAlbumFixture(MemberAlbumUpload, "HTML")
	var b bytes.Buffer
	if err := RenderMemberAlbum(&b, v); err != nil {
		t.Fatal(err)
	}
	if strings.Count(b.String(), `type="file" name="book_file"`) != 2 || !strings.Contains(b.String(), `enctype="multipart/form-data"`) {
		t.Fatal("template wiring altered original multipart fields")
	}
	v = memberAlbumFixture(MemberAlbumDetail, "TEXT")
	b.Reset()
	if err := RenderMemberAlbum(&b, v); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), `maxlength="200"`) {
		t.Fatal("native body lost original TEXT detail control")
	}
}

func TestMemberAlbumNativeShellSafeOutcomeNeverRestoresPrivateBody(t *testing.T) {
	v := memberAlbumFixture(MemberAlbumOverview, "HTML")
	v.Outcome, v.Message = MemberAlbumDenied, "Actual denied"
	v.Admission, v.Receipt, v.Overview = nil, nil, nil
	var b bytes.Buffer
	if err := RenderMemberAlbum(&b, v); err != nil {
		t.Fatal(err)
	}
	body := b.String()
	if !strings.Contains(body, "Actual denied") || strings.Count(body, `data-native-slot="body"`) != 1 || strings.Contains(body, "p7.jpg") || strings.Contains(body, "member-cookie-sid") {
		t.Fatal("native safe shell restored captured member body or SID")
	}
	v.Navigation = nil
	b.Reset()
	if err := RenderMemberAlbum(&b, v); err == nil || b.Len() != 0 {
		t.Fatal("missing real navigation admitted a partial shell")
	}
}
func TestMemberAlbumGrantedUploadUsesActualActorWithoutInventedOwner(t *testing.T) {
	for _, target := range []string{"", "42", "99"} {
		for _, variant := range []string{"HTML", "TEXT"} {
			v := memberAlbumFixture(MemberAlbumUpload, variant)
			v.Admission.Owner, v.Admission.TargetUserID = false, target
			var b bytes.Buffer
			if err := RenderMemberAlbum(&b, v); err != nil {
				t.Fatal("real granted upload wrongly required target owner", target, variant, err)
			}
			if !strings.Contains(b.String(), `data-album-kind="UPLOAD"`) || v.Admission.Owner {
				t.Fatal("upload renderer invented owner state")
			}
		}
		v := memberAlbumFixtureSuccess(MemberAlbumUpload)
		v.Admission.Owner, v.Admission.TargetUserID = false, target
		v.Receipt.TargetUserID = target
		var b bytes.Buffer
		if err := RenderMemberAlbum(&b, v); err != nil {
			t.Fatal("actual nonowner upload receipt was rejected", target, err)
		}
		if !strings.Contains(b.String(), `data-album-outcome="SUCCESS"`) || v.Admission.Owner {
			t.Fatal("actual upload receipt changed owner admission")
		}
	}
}

func TestMemberAlbumOriginalOwnerEditorsStillRejectNonowner(t *testing.T) {
	for _, kind := range []MemberAlbumKind{MemberAlbumEdit, MemberAlbumDelete, MemberAlbumCategoryEdit} {
		v := memberAlbumFixture(kind, "HTML")
		v.Admission.Owner = false
		var b bytes.Buffer
		if err := RenderMemberAlbum(&b, v); err == nil || b.Len() != 0 {
			t.Fatal("public upload fix widened another owner's editor", kind)
		}
	}
}

func TestMemberAlbumUploadMissingActorAdmissionOriginalContextOrReadbackFailsAtomically(t *testing.T) {
	mutations := []func(*MemberAlbumView){
		func(v *MemberAlbumView) { v.Admission = nil },
		func(v *MemberAlbumView) { v.Admission.Granted = false },
		func(v *MemberAlbumView) { v.Admission.ActorUserID = "" },
		func(v *MemberAlbumView) { v.Admission.ActorUserID = "0" },
		func(v *MemberAlbumView) { v.Navigation = nil },
		func(v *MemberAlbumView) { v.Editor.Form.HiddenFields[len(v.Editor.Form.HiddenFields)-1].Value = "" },
		func(v *MemberAlbumView) {
			v.Editor.Form.HiddenFields[len(v.Editor.Form.HiddenFields)-1].Value = "different-sid"
		},
		func(v *MemberAlbumView) {
			v.Editor.Form.HiddenFields = v.Editor.Form.HiddenFields[:len(v.Editor.Form.HiddenFields)-1]
		},
	}
	for _, mutate := range mutations {
		v := memberAlbumFixture(MemberAlbumUpload, "HTML")
		v.Admission.Owner, v.Admission.TargetUserID = false, ""
		mutate(&v)
		var b bytes.Buffer
		if err := RenderMemberAlbum(&b, v); err == nil || b.Len() != 0 {
			t.Fatal("upload with missing actual admission or original context leaked a form")
		}
	}
	for _, missing := range []string{"receipt", "commit", "readback", "actor", "target"} {
		v := memberAlbumFixtureSuccess(MemberAlbumUpload)
		v.Admission.Owner, v.Admission.TargetUserID, v.Receipt.TargetUserID = false, "", ""
		switch missing {
		case "receipt":
			v.Receipt = nil
		case "commit":
			v.Receipt.Committed = false
		case "readback":
			v.Receipt.ReadBackVerified = false
		case "actor":
			v.Receipt.ActorUserID = "99"
		case "target":
			v.Receipt.TargetUserID = "99"
		}
		var b bytes.Buffer
		if err := RenderMemberAlbum(&b, v); err == nil || b.Len() != 0 {
			t.Fatal("upload success with unmatched actual receipt leaked success", missing)
		}
	}
}
func memberAlbumNativeWiringSafeFixture(outcome MemberAlbumOutcome) MemberAlbumView {
	v := memberAlbumFixture(MemberAlbumOverview, "HTML")
	v.Outcome, v.Message = outcome, "Actual unavailable"
	v.Admission, v.Receipt, v.Overview = nil, nil, nil
	return v
}

func memberAlbumNativeWiringNestedReturn(inner string) string {
	q := url.Values{"siteid": {"1000"}, "backurl": {inner}}
	return MyFilePath + "?" + q.Encode()
}

func TestMemberAlbumPublicSafeNestedReturnsPreserveRealOriginalMemberContext(t *testing.T) {
	for _, outcome := range []MemberAlbumOutcome{MemberAlbumDenied, MemberAlbumNotFound, MemberAlbumPending} {
		v := memberAlbumNativeWiringSafeFixture(outcome)
		inner := MyFilePath + "?siteid=1000"
		v.ReturnLinks[0].URL = memberAlbumNativeWiringNestedReturn(memberAlbumNativeWiringNestedReturn(inner))
		var b bytes.Buffer
		if err := RenderMemberAlbum(&b, v); err != nil {
			t.Fatal("actual public-safe nested return was lost", outcome, err)
		}
		if v.Navigation.State != NativeAccountMember || v.SID != "member-cookie-sid" {
			t.Fatal("public link projection altered original backend member context")
		}
		if strings.Contains(b.String(), "member-cookie-sid") || !strings.Contains(b.String(), "Actual unavailable") {
			t.Fatal("public-safe output restored the private member SID")
		}
	}
}

func TestMemberAlbumPublicUnavailableRejectsSIDAtEveryReturnLevel(t *testing.T) {
	for _, outcome := range []MemberAlbumOutcome{MemberAlbumDenied, MemberAlbumNotFound, MemberAlbumPending} {
		for _, keyValue := range []string{"sid=member-cookie-sid", "sid=", "SID=member-cookie-sid"} {
			private := MyFilePath + "?siteid=1000&" + keyValue
			for _, target := range []string{private, memberAlbumNativeWiringNestedReturn(private), memberAlbumNativeWiringNestedReturn(memberAlbumNativeWiringNestedReturn(private))} {
				v := memberAlbumNativeWiringSafeFixture(outcome)
				v.ReturnLinks[0].URL = target
				var b bytes.Buffer
				if err := RenderMemberAlbum(&b, v); err == nil || b.Len() != 0 {
					t.Fatal("public unavailable return emitted nested SID", outcome, target)
				}
				v = memberAlbumNativeWiringSafeFixture(outcome)
				v.BackURL = target
				b.Reset()
				if err := RenderMemberAlbum(&b, v); err == nil || b.Len() != 0 {
					t.Fatal("public unavailable backurl admitted nested SID", outcome, target)
				}
			}
		}
	}
}
