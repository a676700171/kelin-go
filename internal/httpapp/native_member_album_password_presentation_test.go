package httpapp

import (
	"bytes"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

// The existing source-chain fixture owns the real service/session and mocked
// storage. This test adds the actual producer-to-frontend seam, not a ready DTO.
func TestNativeMemberAlbumActualContinuationPromptRendersAndResumesOnce(t *testing.T) {
	service, store, _, session := nativeAlbumServiceChainSource(t)
	service.Gate.PasswordPromptDisabled = legacy.TextFromString("0")
	request := nativeAlbumServiceChainRequest(t, frontend.MemberAlbumCategories, http.MethodGet,
		url.Values{"action": {"goadd"}, "subjectname": {"suspended source category"}, "ordernum": {"3"}}, session)
	required, err := nativeAlbumChainRun(t, service, request, frontend.MemberAlbumCategories)
	if err != nil || required.View.Outcome != frontend.MemberAlbumPasswordRequired || required.View.PasswordPrompt == nil || len(store.stages) != 0 {
		t.Fatal("actual password prefix failed or ran suspended operation", err)
	}
	prompt := required.View.PasswordPrompt
	names := []string{"siteid", "classid", "sid", "csrf", "action", "continuation"}
	if len(prompt.HiddenFields) != len(names) {
		t.Fatal("actual issuer does not have six resume fields")
	}
	form := url.Values{"go": {"Confirm"}}
	for i, field := range prompt.HiddenFields {
		if field.Name != names[i] {
			t.Fatal("actual issuer field order changed")
		}
		form.Set(field.Name, field.Value)
	}
	if form.Get("action") != "resume" || len(form.Get("continuation")) != 64 {
		t.Fatal("actual issuer did not issue continuation")
	}
	render := func(view frontend.MemberAlbumView) {
		t.Helper()
		var body bytes.Buffer
		if err := frontend.RenderMemberAlbum(&body, view); err != nil {
			t.Fatal("actual service prompt was rejected by frontend", err)
		}
		if !strings.Contains(body.String(), `name="continuation"`) || !strings.Contains(body.String(), `value="resume"`) || strings.Contains(body.String(), "suspended source category") || strings.Contains(body.String(), `name="subjectname"`) {
			t.Fatal("actual prompt leaked or replaced suspended operation")
		}
	}
	render(required.View)
	resume := func(password string) (frontend.MemberAlbumResult, error) {
		fields := url.Values{}
		for key, values := range form {
			fields[key] = slices.Clone(values)
		}
		fields.Set("needpassword", password)
		request := nativeAlbumServiceChainRequest(t, frontend.MemberAlbumCategories, http.MethodPost, nil, session)
		request.URL.RawQuery = ""
		request.Body = ioNativeAlbumBody(fields.Encode())
		request.ContentLength = int64(len(fields.Encode()))
		return nativeAlbumChainRun(t, service, request, frontend.MemberAlbumCategories)
	}
	rejected, err := resume("wrong")
	if err != nil || rejected.View.Outcome != frontend.MemberAlbumPasswordRejected || rejected.View.PasswordPrompt == nil || len(store.stages) != 0 ||
		!slices.Equal(rejected.View.PasswordPrompt.HiddenFields, prompt.HiddenFields) {
		t.Fatal("rejection lost actual ticket or ran suspended operation", err)
	}
	render(rejected.View)
	accepted, err := resume("secret")
	if err != nil || accepted.View.Outcome != frontend.MemberAlbumSuccess || store.category.Name.String() != "suspended source category" {
		t.Fatal("actual session continuation did not restore original command", err)
	}
	count := len(store.stages)
	if _, err := resume("secret"); err == nil || len(store.stages) != count {
		t.Fatal("consumed actual continuation replayed storage")
	}
}
