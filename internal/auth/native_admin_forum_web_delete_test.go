package auth

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

type webDeleteTestAuthorizer struct{}

func (*webDeleteTestAuthorizer) AuthorizeNativeAdminForumWebDeleteBatch(context.Context, NativeAdminForumWebDeleteRequest) (NativeAdminForumWebDeleteAdmission, error) {
	return NativeAdminForumWebDeleteAdmission{}, nil
}
func (*webDeleteTestAuthorizer) AuthorizeNativeAdminForumWebDeleteItem(context.Context, int, int64) (NativeAdminForumWebDeleteAdmission, error) {
	return NativeAdminForumWebDeleteAdmission{}, nil
}
func (*webDeleteTestAuthorizer) RevalidateNativeAdminForumWebDelete(context.Context, NativeAdminForumWebDeleteAdmission) error {
	return nil
}

type webDeleteTestWriter struct {
	events                *[]string
	opened, closed        int
	ids                   []int64
	failIndex             int
	openError, closeError error
	mutate                func(*NativeAdminForumWebDeleteEntry)
}

func (w *webDeleteTestWriter) OpenNativeAdminForumWebDelete(context.Context, NativeAdminForumWebDeleteRequest, NativeAdminForumWebDeleteAuthorizer) (NativeAdminForumWebDeleteLease, error) {
	w.opened++
	*w.events = append(*w.events, "open")
	if w.openError != nil {
		return nil, w.openError
	}
	return w, nil
}
func (w *webDeleteTestWriter) Close() error {
	w.closed++
	*w.events = append(*w.events, "close")
	return w.closeError
}
func (w *webDeleteTestWriter) Apply(_ context.Context, index int, id int64) (NativeAdminForumWebDeleteEntry, error) {
	w.ids = append(w.ids, id)
	*w.events = append(*w.events, "apply")
	entry := NativeAdminForumWebDeleteEntry{Index: index, PostID: id, Stage: "complete", Confirmed: true, DatabaseAttempted: true, Files: NativeAdminForumDeleteFilesReceipt{Confirmed: true}}
	if index == w.failIndex {
		entry.Stage, entry.Confirmed, entry.Posts = "replies", false, 1
		return entry, errors.New("reply delete failed after post autocommit")
	}
	if w.mutate != nil {
		w.mutate(&entry)
	}
	return entry, nil
}

type webDeleteTestBinder struct {
	events  *[]string
	calls   int
	global  bool
	err     error
	invalid bool
}

func (b *webDeleteTestBinder) BindNativeAdminForumWebDelete(context.Context) (NativeAdminForumWebDeleteRefresh, error) {
	b.calls++
	*b.events = append(*b.events, "bind")
	out := NativeAdminForumWebDeleteRefresh{Global: b.global, Total: 0, Page: 1, PageSize: 10, Pages: 1}
	if b.invalid {
		out.Pages = 2
	}
	return out, b.err
}

func webDeleteTestService(t *testing.T, global bool) (*NativeAdminForumWebDelete, *webDeleteTestWriter, *webDeleteTestBinder, *[]string) {
	t.Helper()
	events := []string{}
	w := &webDeleteTestWriter{events: &events, failIndex: -1}
	b := &webDeleteTestBinder{events: &events, global: global}
	s, err := NewNativeAdminForumWebDelete(w, b, &webDeleteTestAuthorizer{})
	if err != nil {
		t.Fatal(err)
	}
	return s, w, b, &events
}

func TestNativeAdminForumWebDeleteOriginalEmptyGlobalSkipsLeaseAndBind(t *testing.T) {
	s, w, b, events := webDeleteTestService(t, true)
	r, err := s.Apply(context.Background(), NativeAdminForumWebDeleteRequest{Command: "del", Global: true})
	if err != nil || !r.Complete || r.Refreshes != 0 || w.opened != 0 || b.calls != 0 || len(*events) != 0 {
		t.Fatal(r, err, *events)
	}
}
func TestNativeAdminForumWebDeleteOriginalEmptyScopedBindsWithoutLease(t *testing.T) {
	s, w, b, events := webDeleteTestService(t, false)
	r, err := s.Apply(context.Background(), NativeAdminForumWebDeleteRequest{Command: "del"})
	if err != nil || !r.Complete || r.Refreshes != 1 || w.opened != 0 || b.calls != 1 || !reflect.DeepEqual(*events, []string{"bind"}) {
		t.Fatal(r, err, *events)
	}
}
func TestNativeAdminForumWebDeletePreservesCSVOrderAndDuplicateIDs(t *testing.T) {
	for _, global := range []bool{true, false} {
		s, w, b, events := webDeleteTestService(t, global)
		r, err := s.Apply(context.Background(), NativeAdminForumWebDeleteRequest{Command: "del", Selection: "71,72,71", Global: global})
		if err != nil || !r.Complete || len(r.Entries) != 3 || !reflect.DeepEqual(w.ids, []int64{71, 72, 71}) || w.closed != 1 || b.calls != 1 || !reflect.DeepEqual(*events, []string{"open", "apply", "apply", "apply", "close", "bind"}) {
			t.Fatal(r, err, *events)
		}
	}
}
func TestNativeAdminForumWebDeleteLaterInvalidIDDoesNotPreparseOrRollback(t *testing.T) {
	for _, selection := range []string{"71,,72", "71,x,72", "71,0,72", "71,9223372036854775808,72"} {
		s, w, b, _ := webDeleteTestService(t, false)
		r, err := s.Apply(context.Background(), NativeAdminForumWebDeleteRequest{Command: "del", Selection: selection})
		if err == nil || r.Complete || r.FailedIndex != 1 || r.FailureStage != "input" || len(r.Entries) != 1 || !reflect.DeepEqual(w.ids, []int64{71}) || w.closed != 1 || b.calls != 1 {
			t.Fatal(selection, r, err)
		}
	}
}
func TestNativeAdminForumWebDeleteFailureRetainsEarlierCommitsAndFailedStep(t *testing.T) {
	s, w, b, _ := webDeleteTestService(t, true)
	w.failIndex = 1
	r, err := s.Apply(context.Background(), NativeAdminForumWebDeleteRequest{Command: "del", Selection: "71,72,73", Global: true})
	if err == nil || r.Complete || !r.Attempted || !r.Unconfirmed || len(r.Entries) != 1 || r.FailedEntry == nil || r.FailedEntry.Posts != 1 || r.FailedEntry.Stage != "replies" || r.FailedIndex != 1 || !reflect.DeepEqual(w.ids, []int64{71, 72}) || w.closed != 1 || b.calls != 1 {
		t.Fatal(r, err)
	}
}
func TestNativeAdminForumWebDeleteOpenCloseAndBindFailuresAreNotSuccess(t *testing.T) {
	for _, stage := range []string{"open", "close", "bind", "binding-shape", "binding-scope"} {
		s, w, b, _ := webDeleteTestService(t, true)
		switch stage {
		case "open":
			w.openError = errors.New(stage)
		case "close":
			w.closeError = errors.New(stage)
		case "bind":
			b.err = errors.New(stage)
		case "binding-shape":
			b.invalid = true
		case "binding-scope":
			b.global = false
		}
		r, err := s.Apply(context.Background(), NativeAdminForumWebDeleteRequest{Command: "del", Selection: "71", Global: true})
		if err == nil || r.Complete || b.calls != 1 || stage == "open" && w.closed != 0 || stage != "open" && w.closed != 1 {
			t.Fatal(stage, r, err)
		}
	}
}
func TestNativeAdminForumWebDeleteRejectsForgedConfirmedReceipt(t *testing.T) {
	for _, shape := range []string{"id", "index", "negative", "posts", "stage", "files"} {
		s, w, _, _ := webDeleteTestService(t, false)
		w.mutate = func(e *NativeAdminForumWebDeleteEntry) {
			switch shape {
			case "id":
				e.PostID++
			case "index":
				e.Index++
			case "negative":
				e.Attachments = -1
			case "posts":
				e.Posts = 2
			case "stage":
				e.Stage = "post"
			case "files":
				e.Files.Confirmed = false
			}
		}
		r, err := s.Apply(context.Background(), NativeAdminForumWebDeleteRequest{Command: "del", Selection: "71"})
		if err == nil || r.Complete || r.FailedEntry == nil || r.FailedEntry.Confirmed {
			t.Fatal(shape, r, err)
		}
	}
}
func TestNativeAdminForumWebDeleteScopePreservesActualActorAndAllWEBRoles(t *testing.T) {
	for _, role := range []string{"00", "01", "03", "04", "02", "05", ""} {
		for _, global := range []bool{true, false} {
			a := NativeAdminForumWebDeleteAdmission{Global: global, ScopeSiteID: 1000, ActorID: 1001, ActorSiteID: 1002, OwnerID: 1000, Role: role, Index: 0, PostID: 71}
			want := role == "00" || !global && (role == "01" || role == "03" || role == "04")
			if a.Valid() != want {
				t.Fatal(a)
			}
			a.OwnerID++
			if a.Valid() {
				t.Fatal("nonowner admitted", a)
			}
		}
	}
}
func TestNativeAdminForumWebDeleteRejectsNilDependenciesBeforeOpening(t *testing.T) {
	s, w, b, _ := webDeleteTestService(t, false)
	var nilWriter *webDeleteTestWriter
	if _, err := NewNativeAdminForumWebDelete(nilWriter, b, &webDeleteTestAuthorizer{}); err == nil {
		t.Fatal("typed nil writer admitted")
	}
	if _, err := NewNativeAdminForumWebDelete(w, nil, &webDeleteTestAuthorizer{}); err == nil {
		t.Fatal("nil binder admitted")
	}
	if _, err := NewNativeAdminForumWebDelete(w, b, nil); err == nil {
		t.Fatal("nil authorizer admitted")
	}
	if r, err := s.Apply(context.Background(), NativeAdminForumWebDeleteRequest{Command: "check", Selection: "71"}); err == nil || r.Attempted || w.opened != 0 {
		t.Fatal(r, err)
	}
}
