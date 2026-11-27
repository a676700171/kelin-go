package auth

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

type forumDeleteTestWriter struct {
	events    *[]string
	ids       []int64
	fail      int
	openError bool
}

func (w *forumDeleteTestWriter) OpenNativeAdminForumDelete(context.Context, NativeAdminForumDeleteRequest) (NativeAdminForumDeleteLease, error) {
	*w.events = append(*w.events, "open")
	if w.openError {
		return nil, errors.New("open failure")
	}
	return w, nil
}
func (w *forumDeleteTestWriter) Apply(_ context.Context, index int, id int64) (NativeAdminForumDeleteEntry, error) {
	w.ids = append(w.ids, id)
	e := NativeAdminForumDeleteEntry{Index: index, PostID: id, Stage: "complete", Files: NativeAdminForumDeleteFilesReceipt{Confirmed: true}, DatabaseAttempted: true, Confirmed: true, Posts: 1}
	if index == w.fail {
		e.Stage = "files"
		e.Files.Attempted = true
		e.Files.Confirmed = false
		e.DatabaseAttempted = false
		e.Confirmed = false
		return e, errors.New("file failure")
	}
	return e, nil
}
func (w *forumDeleteTestWriter) Close() error { *w.events = append(*w.events, "close"); return nil }

type forumDeleteTestBinder struct{ events *[]string }

func (b forumDeleteTestBinder) BindNativeAdminForumDelete(context.Context) (NativeAdminForumDeleteBinding, error) {
	*b.events = append(*b.events, "bind")
	return NativeAdminForumDeleteBinding{Total: 1, Page: 1, PageSize: 25, Pages: 1, ReturnedRows: 1, OrderField: "id", OrderType: 1}, nil
}
func TestNativeAdminForumDeleteOrderedDuplicatesAndOneFinalBind(t *testing.T) {
	events := []string{}
	writer := &forumDeleteTestWriter{events: &events, fail: -1}
	s, err := NewNativeAdminForumDelete(writer, forumDeleteTestBinder{&events})
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.Apply(context.Background(), NativeAdminForumDeleteRequest{Command: "Del", Selection: "9,2,9"})
	if err != nil || !r.Complete || !reflect.DeepEqual(writer.ids, []int64{9, 2, 9}) || !reflect.DeepEqual(events, []string{"open", "close", "bind"}) || r.Refreshes != 1 {
		t.Fatal(r, err, writer.ids, events)
	}
}
func TestNativeAdminForumDeleteLateBadIDKeepsPriorMutationAndBinds(t *testing.T) {
	events := []string{}
	writer := &forumDeleteTestWriter{events: &events, fail: -1}
	s, _ := NewNativeAdminForumDelete(writer, forumDeleteTestBinder{&events})
	r, err := s.Apply(context.Background(), NativeAdminForumDeleteRequest{Command: "del", Selection: "9,bad,2"})
	if !errors.Is(err, ErrNativeAdminForumDeleteInput) || r.Complete || r.FailedIndex != 1 || len(r.Entries) != 1 || !reflect.DeepEqual(writer.ids, []int64{9}) || !reflect.DeepEqual(events, []string{"open", "close", "bind"}) {
		t.Fatal(r, err, events)
	}
}
func TestNativeAdminForumDeletePartialFileFailureStopsWithoutFakeSuccess(t *testing.T) {
	events := []string{}
	writer := &forumDeleteTestWriter{events: &events, fail: 1}
	s, _ := NewNativeAdminForumDelete(writer, forumDeleteTestBinder{&events})
	r, err := s.Apply(context.Background(), NativeAdminForumDeleteRequest{Command: "del", Selection: "9,2,7"})
	if err == nil || r.Complete || !r.Unconfirmed || r.FailedIndex != 1 || len(r.Entries) != 1 || r.FailedEntry == nil || !reflect.DeepEqual(writer.ids, []int64{9, 2}) || r.Refreshes != 1 {
		t.Fatal(r, err, events)
	}
}
func TestNativeAdminForumDeleteOpenFailureStillRunsOriginalFinalBind(t *testing.T) {
	events := []string{}
	writer := &forumDeleteTestWriter{events: &events, fail: -1, openError: true}
	s, _ := NewNativeAdminForumDelete(writer, forumDeleteTestBinder{&events})
	r, err := s.Apply(context.Background(), NativeAdminForumDeleteRequest{Command: "del", Selection: "9"})
	if err == nil || r.Complete || r.Refreshes != 1 || !reflect.DeepEqual(events, []string{"open", "bind"}) {
		t.Fatal(r, err, events)
	}
}
func TestNativeAdminForumDeleteEmptyAndNonDeleteCommandsDoNotOpen(t *testing.T) {
	for _, command := range []string{"del", "Check", "UnCheck", "godel"} {
		events := []string{}
		writer := &forumDeleteTestWriter{events: &events, fail: -1}
		s, _ := NewNativeAdminForumDelete(writer, forumDeleteTestBinder{&events})
		r, err := s.Apply(context.Background(), NativeAdminForumDeleteRequest{Command: command})
		if len(events) != 0 || command == "del" && (err != nil || !r.Complete) || command != "del" && !errors.Is(err, ErrNativeAdminForumDeleteInput) {
			t.Fatal(command, r, err, events)
		}
	}
}
