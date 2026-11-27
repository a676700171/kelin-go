package httpapp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

func TestNativeAlbumActionSnapshotOnlyInitialNative48Cache(t *testing.T) {
	if _, e := NativeMemberAlbumInitialActionSnapshot(nil); e == nil {
		t.Fatal("missing cache accepted")
	}
	user := &auth.UserInfo{ActionTime: time.Date(2026, 11, 18, 12, 1, 2, 0, legacy.Shanghai()), ActionState: "raw-state"}
	if _, e := NativeMemberAlbumInitialActionSnapshot(user); e == nil {
		t.Fatal("unproved 43-field cache accepted")
	}
	user.LatestProfileFieldsRead = true
	got, e := NativeMemberAlbumInitialActionSnapshot(user)
	if e != nil || got.Time != user.ActionTime || got.State != user.ActionState {
		t.Fatal(got, e)
	}
	if _, e := NewNativeMemberAlbumService(NativeMemberAlbumService{}); e == nil {
		t.Fatal("missing assembly dependencies accepted")
	}
}

func nativeAlbumContinuationFixture(t *testing.T) (nativeAlbumFrame, *http.Request, nativeAlbumContinuation) {
	t.Helper()
	store, e := NewASPNETSessionStore(20*time.Minute, func() time.Time { return time.Date(2026, 11, 18, 0, 0, 0, 0, legacy.Shanghai()) }, func() (string, error) { return "abcdefghijklmnopqrstuvwx", nil })
	if e != nil {
		t.Fatal(e)
	}
	session, _, e := store.Open(nil)
	if e != nil {
		t.Fatal(e)
	}
	nonce := strings.Repeat("a", 64)
	draft := nativeAlbumContinuation{Path: frontend.MemberAlbumEditPath, Method: http.MethodPost, RawQuery: "siteid=1", SiteID: "1", ClassID: "7", SID: "raw-sid", CSRF: "secret", Actor: 42, Values: legacy.RequestValues{Query: legacy.Values{{Name: legacy.TextFromString("siteid"), Value: legacy.TextFromString("1")}}, Form: legacy.Values{{Name: legacy.TextFromString("book_content"), Value: legacy.Text{'a', 0xd800, 'b'}}, {Name: legacy.TextFromString("action"), Value: legacy.TextFromString("gomod")}}}}
	encoded, e := json.Marshal(draft)
	if e != nil {
		t.Fatal(e)
	}
	if !session.SetString(nativeAlbumContinuationKey(nonce), string(encoded)) {
		t.Fatal("fixture session missing")
	}
	frame := nativeAlbumFrame{session: session, values: legacy.RequestValues{Form: legacy.Values{{Name: legacy.TextFromString("continuation"), Value: legacy.TextFromString(nonce)}, {Name: legacy.TextFromString("action"), Value: legacy.TextFromString("resume")}, {Name: legacy.TextFromString("siteid"), Value: legacy.TextFromString("1")}, {Name: legacy.TextFromString("classid"), Value: legacy.TextFromString("7")}, {Name: legacy.TextFromString("sid"), Value: legacy.TextFromString("raw-sid")}, {Name: legacy.TextFromString("csrf"), Value: legacy.TextFromString("secret")}, {Name: legacy.TextFromString("needpassword"), Value: legacy.TextFromString("typed-password")}}}}
	return frame, httptest.NewRequest(http.MethodPost, draft.Path, nil), draft
}

func TestNativeAlbumContinuationPreservesImmutableUTF16Mutation(t *testing.T) {
	frame, request, draft := nativeAlbumContinuationFixture(t)
	if e := nativeAlbumRestoreContinuation(request, &frame); e != nil {
		t.Fatal(e)
	}
	if request.Method != draft.Method || request.URL.RawQuery != draft.RawQuery || frame.continuationActor != 42 || !slices.Equal(frame.values.Form.Get("book_content"), legacy.Text{'a', 0xd800, 'b'}) || frame.values.Form.Get("action").String() != "gomod" || frame.values.Form.Get("needpassword").String() != "typed-password" {
		t.Fatal(frame.values)
	}
	// Rejected password retries retain the immutable draft until a grant.
	cached, ok := frame.session.GetString(nativeAlbumContinuationKey(frame.continuation))
	if !ok || cached == "" {
		t.Fatal("draft consumed before password grant")
	}
	if !frame.session.SetString(nativeAlbumContinuationKey(frame.continuation), "") {
		t.Fatal("cannot consume granted continuation")
	}
	again, request, _ := nativeAlbumContinuationFixture(t)
	again.session = frame.session
	if e := nativeAlbumRestoreContinuation(request, &again); e == nil {
		t.Fatal("consumed continuation replay accepted")
	}
}

func TestNativeAlbumContinuationRejectsChangedScopeAndDraftOverride(t *testing.T) {
	for _, name := range []string{"siteid", "classid", "sid", "csrf"} {
		frame, request, _ := nativeAlbumContinuationFixture(t)
		for i := range frame.values.Form {
			if frame.values.Form[i].Name.String() == name {
				frame.values.Form[i].Value = legacy.TextFromString("changed")
			}
		}
		if e := nativeAlbumRestoreContinuation(request, &frame); e == nil {
			t.Fatal("changed " + name + " accepted")
		}
	}
	frame, request, _ := nativeAlbumContinuationFixture(t)
	frame.values.Form = append(frame.values.Form, legacy.Parameter{Name: legacy.TextFromString("book_title"), Value: legacy.TextFromString("override")})
	if e := nativeAlbumRestoreContinuation(request, &frame); e == nil {
		t.Fatal("form override accepted")
	}
	frame, request, _ = nativeAlbumContinuationFixture(t)
	request.URL.RawQuery = "id=99"
	if e := nativeAlbumRestoreContinuation(request, &frame); e == nil {
		t.Fatal("query override accepted")
	}
}
