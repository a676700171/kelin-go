package frontend

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
)

func memberAlbumAssertPristineTemplate(t *testing.T) {
	t.Helper()
	compiled, err := memberAlbumTemplate.Clone()
	if err != nil || compiled == nil || compiled == memberAlbumTemplate {
		t.Fatal("album parsed base was executed or reused as a render instance", err)
	}
}

func memberAlbumAssertRepeatRender(t *testing.T, view MemberAlbumView) {
	t.Helper()
	before, err := json.Marshal(view)
	if err != nil {
		t.Fatal(err)
	}
	var first, second bytes.Buffer
	if err := ValidateMemberAlbumView(view); err != nil {
		t.Fatal("valid view failed preflight", view.Kind, view.Variant, err)
	}
	if err := RenderMemberAlbum(&first, view); err != nil {
		t.Fatal("first render failed", view.Kind, view.Variant, err)
	}
	if err := RenderMemberAlbum(&second, view); err != nil {
		t.Fatal("second render failed", view.Kind, view.Variant, err)
	}
	if first.Len() == 0 || !bytes.Equal(first.Bytes(), second.Bytes()) {
		t.Fatal("repeat rendering lost or changed the original body", view.Kind, view.Variant)
	}
	after, err := json.Marshal(view)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("rendering mutated the producer view", err)
	}
	memberAlbumAssertPristineTemplate(t)
}

func TestMemberAlbumRepeatedDefaultAndCustomRenderKeepPristineBase(t *testing.T) {
	for _, kind := range memberAlbumFixtureKinds {
		for _, variant := range []string{"HTML", "TEXT"} {
			for _, custom := range []bool{false, true} {
				view := memberAlbumFixture(kind, variant)
				if custom {
					view.CustomLayout = memberAlbumNativeWiringCustomLayout(".Page")
				}
				memberAlbumAssertRepeatRender(t, view)
			}
		}
	}
}

func TestMemberAlbumRepeatedPasswordGateRenderKeepsPristineBase(t *testing.T) {
	for _, kind := range memberAlbumPasswordFixtureKinds {
		for _, outcome := range []MemberAlbumOutcome{MemberAlbumPasswordRequired, MemberAlbumPasswordRejected} {
			for _, variant := range []string{"HTML", "TEXT"} {
				memberAlbumAssertRepeatRender(t, memberAlbumPasswordFixture(kind, outcome, variant))
			}
		}
	}
}

func TestMemberAlbumConcurrentRenderKeepsIndependentCloneAndView(t *testing.T) {
	const workers = 28
	failures := make(chan error, workers)
	var wait sync.WaitGroup
	for index := 0; index < workers; index++ {
		wait.Add(1)
		go func(index int) {
			defer wait.Done()
			variant := "HTML"
			if index%2 != 0 {
				variant = "TEXT"
			}
			view := memberAlbumFixture(memberAlbumFixtureKinds[index%len(memberAlbumFixtureKinds)], variant)
			if index%3 == 0 {
				view = memberAlbumPasswordFixture(memberAlbumPasswordFixtureKinds[index%len(memberAlbumPasswordFixtureKinds)], MemberAlbumPasswordRequired, variant)
			} else if index%3 == 1 {
				view.CustomLayout = memberAlbumNativeWiringCustomLayout(".Page")
			}
			before, err := json.Marshal(view)
			if err != nil {
				failures <- err
				return
			}
			var first, second bytes.Buffer
			if err := RenderMemberAlbum(&first, view); err != nil {
				failures <- fmt.Errorf("worker %d first render: %w", index, err)
				return
			}
			if err := RenderMemberAlbum(&second, view); err != nil {
				failures <- fmt.Errorf("worker %d second render: %w", index, err)
				return
			}
			after, err := json.Marshal(view)
			if err != nil || first.Len() == 0 || !bytes.Equal(first.Bytes(), second.Bytes()) || !bytes.Equal(before, after) {
				failures <- fmt.Errorf("worker %d changed output or producer view", index)
			}
		}(index)
	}
	wait.Wait()
	close(failures)
	for err := range failures {
		t.Error(err)
	}
	memberAlbumAssertPristineTemplate(t)
}

func TestMemberAlbumInvalidAtomicRenderDoesNotPoisonNextValidRender(t *testing.T) {
	for _, mutate := range []func(*MemberAlbumView){
		func(v *MemberAlbumView) { v.Admission = nil },
		func(v *MemberAlbumView) { v.Variant = "UNKNOWN" },
		func(v *MemberAlbumView) { v.CustomLayout = memberAlbumNativeWiringCustomLayout(".Page.View") },
		func(v *MemberAlbumView) { v.Stylesheets = []string{MemberAlbumStylesheetPath + "?sid=private"} },
	} {
		view := memberAlbumFixture(MemberAlbumOverview, "HTML")
		mutate(&view)
		var output bytes.Buffer
		output.WriteString("unchanged")
		if err := ValidateMemberAlbumView(view); err == nil {
			t.Fatal("invalid source was accepted by preflight")
		}
		if err := RenderMemberAlbum(&output, view); err == nil || output.String() != "unchanged" {
			t.Fatal("invalid source emitted partial output or hid its error", err)
		}
		memberAlbumAssertPristineTemplate(t)
		memberAlbumAssertRepeatRender(t, memberAlbumFixture(MemberAlbumOverview, "HTML"))
	}
}

type memberAlbumReuseFailedWriter struct{ cause error }

func (w memberAlbumReuseFailedWriter) Write([]byte) (int, error) { return 0, w.cause }

func TestMemberAlbumRenderWriterFailureIsNotSwallowedOrPoisoning(t *testing.T) {
	cause := errors.New("owned album writer failure")
	view := memberAlbumFixture(MemberAlbumOverview, "HTML")
	if err := RenderMemberAlbum(memberAlbumReuseFailedWriter{cause: cause}, view); !errors.Is(err, cause) {
		t.Fatal("render swallowed the output writer error", err)
	}
	memberAlbumAssertPristineTemplate(t)
	memberAlbumAssertRepeatRender(t, view)
}

func memberAlbumAssertOriginalRouteMatrix(t *testing.T, engine *gin.Engine) {
	t.Helper()
	if len(memberAlbumFixtureKinds) != 14 {
		t.Fatal("original fourteen album page kinds were changed")
	}
	expected := make(map[string]bool)
	for _, kind := range memberAlbumFixtureKinds {
		path, err := MemberAlbumPath(kind)
		if err != nil {
			t.Fatal(err)
		}
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			key := method + " " + path
			if expected[key] {
				t.Fatal("original page matrix contains a duplicate", key)
			}
			expected[key] = true
		}
	}
	for _, path := range []string{MemberAlbumStylesheetPath, MemberAlbumScriptPath, StylesheetPath, HeaderInteractionScriptPath, LoginLogoPath, LoginBackgroundPath} {
		expected[http.MethodGet+" "+path] = true
	}
	if len(expected) != 34 || len(engine.Routes()) != len(expected) {
		t.Fatal("original 28 page methods, two album assets and four shared GET assets differ", len(engine.Routes()))
	}
	for _, route := range engine.Routes() {
		key := route.Method + " " + route.Path
		if !expected[key] {
			t.Fatal("unexpected or duplicate registered route", key)
		}
		delete(expected, key)
	}
	if len(expected) != 0 {
		t.Fatal("original route matrix is incomplete", expected)
	}
}

func TestMemberAlbumRouteMatrixRetainsSixGETAssetsWithoutBusinessCalls(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &memberAlbumFixtureService{}
	front, err := NewMemberAlbumFrontend(service)
	if err != nil {
		t.Fatal(err)
	}
	engine := gin.New()
	if err := front.RegisterNativeRoutes(engine); err != nil {
		t.Fatal(err)
	}
	memberAlbumAssertOriginalRouteMatrix(t, engine)
	for _, asset := range []struct{ path, mime string }{
		{MemberAlbumStylesheetPath, "text/css"},
		{MemberAlbumScriptPath, "application/javascript"},
		{StylesheetPath, "text/css"},
		{HeaderInteractionScriptPath, "text/javascript"},
		{LoginLogoPath, "image/gif"},
		{LoginBackgroundPath, "image/jpeg"},
	} {
		output := httptest.NewRecorder()
		engine.ServeHTTP(output, httptest.NewRequest(http.MethodGet, asset.path, nil))
		if output.Code != http.StatusOK || output.Body.Len() == 0 || strings.Split(output.Header().Get("Content-Type"), ";")[0] != asset.mime || service.calls != 0 || output.Header().Get("Set-Cookie") != "" || output.Header().Get("Location") != "" {
			t.Fatal("exact GET asset ran business or changed its response", asset.path, output.Code)
		}
	}
}
