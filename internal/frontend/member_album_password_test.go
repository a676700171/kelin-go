package frontend

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

var memberAlbumPasswordFixtureKinds = []MemberAlbumKind{MemberAlbumEdit, MemberAlbumMove, MemberAlbumDelete, MemberAlbumCategories, MemberAlbumCategoryEdit, MemberAlbumCategoryDelete}

func memberAlbumPasswordFixture(kind MemberAlbumKind, outcome MemberAlbumOutcome, variant string) MemberAlbumView {
	v := memberAlbumFixture(kind, variant)
	v.Outcome, v.Info, v.Message = outcome, "", ""
	v.Admission, v.Receipt, v.Overview, v.List, v.Detail, v.Editor, v.Categories, v.Replies, v.Confirmation = nil, nil, nil, nil, nil, nil, nil, nil, nil
	v.TopAd, v.BottomAd, v.CustomLayout = nil, nil, nil
	if kind == MemberAlbumCategories {
		v.RecordID = ""
	}
	hidden := []NativeHiddenField{
		{Name: "siteid", Value: v.SiteID}, {Name: "classid", Value: v.ClassID}, {Name: "sid", Value: v.SID},
		{Name: "csrf", Value: strings.Repeat("b", 64)}, {Name: "action", Value: "resume"}, {Name: "continuation", Value: strings.Repeat("a", 64)},
	}
	path, _ := MemberAlbumPath(kind)
	v.PasswordPrompt = &MemberPasswordPrompt{FormActionURL: path, HiddenFields: hidden, ClientIP: "192.0.2.1", ShowDisableHint: true}
	return v
}

func TestMemberAlbumPasswordGateAllOriginalSixKindsAndBothVariants(t *testing.T) {
	for _, kind := range memberAlbumPasswordFixtureKinds {
		for _, outcome := range []MemberAlbumOutcome{MemberAlbumPasswordRequired, MemberAlbumPasswordRejected} {
			for _, variant := range []string{"HTML", "TEXT"} {
				v := memberAlbumPasswordFixture(kind, outcome, variant)
				before, _ := json.Marshal(v)
				var b bytes.Buffer
				if err := RenderMemberAlbum(&b, v); err != nil {
					t.Fatal(kind, outcome, variant, err)
				}
				body := b.String()
				if strings.Count(body, `name="needpassword"`) != 1 || strings.Count(body, `name="go"`) != 2 || !strings.Contains(body, `method="post"`) || !strings.Contains(body, `value="" autocomplete="off"`) || !strings.Contains(body, `data-native-slot="body"`) {
					t.Fatal("original password gate controls or native shell missing", kind, outcome, variant)
				}
				want := memberPasswordLabelsFor(v.Lang).Required
				if outcome == MemberAlbumPasswordRejected {
					want = memberPasswordLabelsFor(v.Lang).Rejected
				}
				if !strings.Contains(body, want) || !strings.Contains(body, "192.0.2.1") {
					t.Fatal("actual required/rejected prompt or client IP was lost")
				}
				after, _ := json.Marshal(v)
				if !bytes.Equal(before, after) {
					t.Fatal("password gate changed producer DTO")
				}
			}
		}
	}
}

func TestMemberAlbumPasswordPromptRetainsOriginalHiddenOrderAndNoEditorBody(t *testing.T) {
	v := memberAlbumPasswordFixture(MemberAlbumEdit, MemberAlbumPasswordRequired, "HTML")
	var b bytes.Buffer
	if err := RenderMemberAlbum(&b, v); err != nil {
		t.Fatal(err)
	}
	last := strings.Index(b.String(), `name="needpassword"`)
	for _, field := range v.PasswordPrompt.HiddenFields {
		i := strings.Index(b.String(), `name="`+field.Name+`"`)
		if i <= last {
			t.Fatal("password original query hidden order was altered", field.Name)
		}
		last = i
	}
	if strings.LastIndex(b.String(), `name="go"`) <= last {
		t.Fatal("original password submit was moved before query context")
	}
	for _, name := range []string{"book_title", "book_content", "book_file", "toclassid", "subjectname", "ordernum", "tosmalltypeid"} {
		if strings.Contains(b.String(), `name="`+name+`"`) {
			t.Fatal("gate resumed or leaked a suspended editor form", name)
		}
	}
}

func TestMemberAlbumPasswordGateNeverReflectsCredentialOrSuspendedRequest(t *testing.T) {
	for _, key := range []string{"needpassword", "password", "logpass", "n", "go", "g", "book_title", "book_content", "ishidden", "book_file", "path"} {
		v := memberAlbumPasswordFixture(MemberAlbumMove, MemberAlbumPasswordRejected, "HTML")
		v.PasswordPrompt.HiddenFields = append(v.PasswordPrompt.HiddenFields, NativeHiddenField{Name: key, Value: "suspended-secret-not-for-display"})
		var b bytes.Buffer
		if err := RenderMemberAlbum(&b, v); err == nil || b.Len() != 0 {
			t.Fatal("password gate reflected a credential/submit/body field", key)
		}
	}
}

func TestMemberAlbumPasswordGateMissingMemberCSRFOrScopeFailsAtomically(t *testing.T) {
	cases := []func(*MemberAlbumView){
		func(v *MemberAlbumView) { v.Navigation = nil },
		func(v *MemberAlbumView) { v.PasswordPrompt = nil },
		func(v *MemberAlbumView) { v.PasswordPrompt.ClientIP = "" },
		func(v *MemberAlbumView) { v.PasswordPrompt.FormActionURL = MemberAlbumMovePath },
		func(v *MemberAlbumView) { v.PasswordPrompt.FormActionURL += "?siteid=1000" },
		func(v *MemberAlbumView) { v.PasswordPrompt.HiddenFields[0].Value = "1001" },
		func(v *MemberAlbumView) { v.PasswordPrompt.HiddenFields[1].Value = "99" },
		func(v *MemberAlbumView) { v.PasswordPrompt.HiddenFields[3].Value = "" },
		func(v *MemberAlbumView) { v.PasswordPrompt.HiddenFields[3].Value = v.SID },
		func(v *MemberAlbumView) {
			v.PasswordPrompt.HiddenFields = v.PasswordPrompt.HiddenFields[:len(v.PasswordPrompt.HiddenFields)-1]
		},
		func(v *MemberAlbumView) {
			v.PasswordPrompt.HiddenFields = append(v.PasswordPrompt.HiddenFields, NativeHiddenField{Name: "SID", Value: v.SID})
		},
		func(v *MemberAlbumView) {
			v.Navigation.State, v.Navigation.MyFileURL, v.Navigation.LogoutURL = NativeAccountGuest, "", ""
			v.SID = ""
		},
	}
	for _, mutate := range cases {
		v := memberAlbumPasswordFixture(MemberAlbumEdit, MemberAlbumPasswordRequired, "HTML")
		mutate(&v)
		var b bytes.Buffer
		if err := RenderMemberAlbum(&b, v); err == nil || b.Len() != 0 {
			t.Fatal("password gate without original session/record/independent CSRF leaked output")
		}
	}
}

func TestMemberAlbumPasswordGateDoesNotInventOwnerGrantOrWriteReceipt(t *testing.T) {
	cases := []func(*MemberAlbumView){
		func(v *MemberAlbumView) {
			v.Admission = &MemberAlbumAdmission{ActorUserID: "42", TargetUserID: "42", Owner: true, Granted: true}
		},
		func(v *MemberAlbumView) {
			v.Receipt = &MemberAlbumReceipt{ActorUserID: "42", TargetUserID: "42", RecordID: "7", Operation: "gomod", Committed: true, ReadBackVerified: true}
		},
		func(v *MemberAlbumView) { v.Editor = memberAlbumFixture(MemberAlbumEdit, "HTML").Editor },
		func(v *MemberAlbumView) { v.Info = "OK" },
		func(v *MemberAlbumView) { v.Message = "captured-owner-body" },
		func(v *MemberAlbumView) { v.CustomLayout = &NativePageLayout{Template: "captured-owner-layout"} },
	}
	for _, mutate := range cases {
		v := memberAlbumPasswordFixture(MemberAlbumEdit, MemberAlbumPasswordRequired, "HTML")
		mutate(&v)
		var b bytes.Buffer
		if err := RenderMemberAlbum(&b, v); err == nil || b.Len() != 0 {
			t.Fatal("gate became an admitted editor or fabricated write")
		}
	}
}

func TestMemberAlbumPasswordGateNotInventedOnOriginalUngatedKinds(t *testing.T) {
	for _, kind := range []MemberAlbumKind{MemberAlbumOverview, MemberAlbumList, MemberAlbumPublicList, MemberAlbumSearch, MemberAlbumDetail, MemberAlbumUpload, MemberAlbumReplies, MemberAlbumResize} {
		v := memberAlbumPasswordFixture(kind, MemberAlbumPasswordRequired, "HTML")
		var b bytes.Buffer
		if err := RenderMemberAlbum(&b, v); err == nil || b.Len() != 0 {
			t.Fatal("password gate widened beyond original six entry kinds", kind)
		}
	}
}

func TestMemberAlbumAdmittedEditorAndSuccessMustNotCarryStalePasswordGate(t *testing.T) {
	for _, outcome := range []MemberAlbumOutcome{MemberAlbumReady, MemberAlbumSuccess, MemberAlbumDenied} {
		v := memberAlbumFixture(MemberAlbumEdit, "HTML")
		if outcome == MemberAlbumSuccess {
			v = memberAlbumFixtureSuccess(MemberAlbumEdit)
		}
		if outcome == MemberAlbumDenied {
			v.Outcome, v.Message, v.Admission, v.Editor = MemberAlbumDenied, "Actual denied", nil, nil
		}
		v.PasswordPrompt = memberAlbumPasswordFixture(MemberAlbumEdit, MemberAlbumPasswordRequired, "HTML").PasswordPrompt
		var b bytes.Buffer
		if err := RenderMemberAlbum(&b, v); err == nil || b.Len() != 0 {
			t.Fatal("non-gate result carried stale password input", outcome)
		}
	}
	v := memberAlbumFixture(MemberAlbumEdit, "HTML")
	var b bytes.Buffer
	if err := RenderMemberAlbum(&b, v); err != nil {
		t.Fatal("real granted editor was lost after the password phase", err)
	}
	if strings.Contains(b.String(), `name="needpassword"`) || !strings.Contains(b.String(), `name="book_title"`) {
		t.Fatal("ordinary editor used password gate instead of real body")
	}
	v.Admission.Owner = false
	b.Reset()
	if err := RenderMemberAlbum(&b, v); err == nil || b.Len() != 0 {
		t.Fatal("password phase weakened real owner admission")
	}
}

func TestMemberAlbumPasswordGateOriginalClearContextAndActionCannotCrossKind(t *testing.T) {
	for _, kind := range []MemberAlbumKind{MemberAlbumDelete, MemberAlbumCategoryDelete} {
		v := memberAlbumPasswordFixture(kind, MemberAlbumPasswordRequired, "HTML")
		v.RecordID = "0"
		var b bytes.Buffer
		if err := RenderMemberAlbum(&b, v); err != nil {
			t.Fatal("actual session-held clear-all password context was lost", kind, err)
		}
		v.PasswordPrompt.HiddenFields[4].Value = "gomod"
		b.Reset()
		if err := RenderMemberAlbum(&b, v); err == nil || b.Len() != 0 {
			t.Fatal("password continuation accepted an original mutation instead of resume")
		}
	}
}

type memberAlbumPasswordTestService struct {
	result         MemberAlbumResult
	request        *http.Request
	loads, submits int
}

func (s *memberAlbumPasswordTestService) LoadMemberAlbumPage(_ context.Context, r *http.Request, _ MemberAlbumKind) (MemberAlbumResult, error) {
	s.request = r
	s.loads++
	return s.result, nil
}
func (s *memberAlbumPasswordTestService) SubmitMemberAlbumPage(_ context.Context, r *http.Request, _ MemberAlbumKind) (MemberAlbumResult, error) {
	s.request = r
	s.submits++
	return s.result, nil
}

func TestMemberAlbumPasswordGateGETAndPOSTDelegateOriginalRequestOnce(t *testing.T) {
	for _, method := range []string{"GET", "POST"} {
		s := &memberAlbumPasswordTestService{result: MemberAlbumResult{Status: 200, View: memberAlbumPasswordFixture(MemberAlbumEdit, MemberAlbumPasswordRequired, "HTML")}}
		f, _ := NewMemberAlbumFrontend(s)
		r := gin.New()
		if err := f.RegisterNativeRoutes(r); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(method, MemberAlbumEditPath+"?siteid=1000&id=7", strings.NewReader("needpassword=test-only&go=Confirm"))
		req.Header.Set("Cookie", "actual=session")
		out := httptest.NewRecorder()
		r.ServeHTTP(out, req)
		if out.Code != 200 || s.request != req || s.request.Header.Get("Cookie") != "actual=session" || s.loads+s.submits != 1 || method == "GET" && s.loads != 1 || method == "POST" && s.submits != 1 {
			t.Fatal("password request was replaced/replayed or sent to wrong phase")
		}
		var body bytes.Buffer
		if _, err := body.ReadFrom(req.Body); err != nil {
			t.Fatal(err)
		}
		if body.String() != "needpassword=test-only&go=Confirm" || strings.Contains(out.Body.String(), "test-only") {
			t.Fatal("frontend consumed or reflected password request")
		}
	}
}

func TestMemberAlbumPasswordGateStatusCookiesAndWholeViewPreflightAreAtomic(t *testing.T) {
	if !memberAlbumStatusValid(MemberAlbumPasswordRequired, 200) || !memberAlbumStatusValid(MemberAlbumPasswordRejected, 200) || !memberAlbumStatusValid(MemberAlbumPasswordRejected, 400) || memberAlbumStatusValid(MemberAlbumPasswordRequired, 400) {
		t.Fatal("original password status mapping differs")
	}
	for _, bad := range []string{"cookie", "prompt", "status", "body"} {
		s := &memberAlbumPasswordTestService{result: MemberAlbumResult{Status: 200, View: memberAlbumPasswordFixture(MemberAlbumCategoryEdit, MemberAlbumPasswordRequired, "HTML"), SetCookies: []string{"actual=1; Path=/; HttpOnly"}}}
		switch bad {
		case "cookie":
			s.result.SetCookies = []string{"bad\r\nHeader: private"}
		case "prompt":
			s.result.View.PasswordPrompt.HiddenFields = append(s.result.View.PasswordPrompt.HiddenFields, NativeHiddenField{Name: "needpassword", Value: "private"})
		case "status":
			s.result.Status = 201
		case "body":
			s.result.View.Categories = memberAlbumFixture(MemberAlbumCategories, "HTML").Categories
		}
		f, _ := NewMemberAlbumFrontend(s)
		r := gin.New()
		if err := f.RegisterNativeRoutes(r); err != nil {
			t.Fatal(err)
		}
		out := httptest.NewRecorder()
		r.ServeHTTP(out, httptest.NewRequest("GET", MemberAlbumCategoryEditPath, nil))
		if out.Code != 503 || out.Header().Get("Set-Cookie") != "" || strings.Contains(out.Body.String(), `name="needpassword"`) {
			t.Fatal("invalid password result leaked cookie or body")
		}
	}
}
func TestMemberAlbumPasswordGateOriginalTipShapeLanguageAndEscapedIP(t *testing.T) {
	for _, lang := range []string{"0", "1", "2"} {
		for _, variant := range []string{"HTML", "TEXT"} {
			v := memberAlbumPasswordFixture(MemberAlbumCategories, MemberAlbumPasswordRequired, variant)
			v.Lang, v.PasswordPrompt.ClientIP, v.PasswordPrompt.ShowDisableHint = lang, "IP<display>", false
			var b bytes.Buffer
			if err := RenderMemberAlbum(&b, v); err != nil {
				t.Fatal(err)
			}
			body := b.String()
			if !strings.Contains(body, "IP&lt;display&gt;") || strings.Contains(body, "KL_WAPAdmin_NeedPassWord") {
				t.Fatal("gate IP was unescaped or hidden policy advice was invented")
			}
			tip := "温馨提示："
			if lang == "2" {
				tip = "Tips:"
			}
			if strings.Contains(body, tip) != (variant == "HTML") {
				t.Fatal("original HTML/TEXT password tip heading differs")
			}
		}
	}
}
