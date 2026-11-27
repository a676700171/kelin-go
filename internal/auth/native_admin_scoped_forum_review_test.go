package auth

import (
	"context"
	"errors"
	"testing"
)

type nativeScopedReviewTestLease struct {
	calls    []int64
	failAt   int
	closeErr error
}

func (l *nativeScopedReviewTestLease) Apply(_ context.Context, index int, id, desired int64) (NativeAdminForumReviewEntry, error) {
	l.calls = append(l.calls, id)
	entry := NativeAdminForumReviewEntry{Index: index, PostID: id, Desired: desired, WriteAttempted: true, Confirmed: true, Matched: true, Changed: true}
	if index == l.failAt {
		entry.Confirmed = false
		return entry, errors.New("controlled write failure")
	}
	return entry, nil
}
func (l *nativeScopedReviewTestLease) Close() error { return l.closeErr }

type nativeScopedReviewTestWriter struct {
	calls int
	lease *nativeScopedReviewTestLease
}

func (w *nativeScopedReviewTestWriter) OpenNativeAdminScopedForumReview(context.Context, NativeAdminForumReviewRequest, int64) (NativeAdminForumReviewLease, error) {
	w.calls++
	return w.lease, nil
}

func TestNativeAdminScopedForumReviewAdmissionNeverSubstitutesGlobalOrForumRole(t *testing.T) {
	a := NativeAdminScopedForumReviewAdmission{SiteID: 1000, ActorID: 1001, OwnerID: 1000, Role: "01", Index: 0, PostID: 71, Desired: 0}
	if !a.Valid() {
		t.Fatal(a)
	}
	for _, role := range []string{"00", "02", "03", "04", "01 "} {
		wrong := a
		wrong.Role = role
		if wrong.ScopeValid() {
			t.Fatal("non01 scope admitted", role)
		}
	}
	a.OwnerID = 1007
	if a.Valid() {
		t.Fatal("different site owner admitted")
	}
}

func TestNativeAdminScopedForumReviewRejectsTypedNilAndUnknownAction(t *testing.T) {
	var writer *nativeScopedReviewTestWriter
	if _, err := NewNativeAdminScopedForumReview(writer); err == nil {
		t.Fatal("typed nil writer admitted")
	}
	operation, err := NewNativeAdminScopedForumReview(&nativeScopedReviewTestWriter{lease: &nativeScopedReviewTestLease{failAt: -1}})
	if err != nil {
		t.Fatal(err)
	}
	for _, command := range []string{"gocheckall", "checkall", "delete", "top"} {
		if result, err := operation.Apply(context.Background(), NativeAdminForumReviewRequest{Command: command, Selection: "71"}); err == nil || result.WriteAttempted {
			t.Fatal(command, result, err)
		}
	}
}

func TestNativeAdminScopedForumReviewPreservesOrderedConfirmedPrefix(t *testing.T) {
	lease := &nativeScopedReviewTestLease{failAt: 1}
	operation, err := NewNativeAdminScopedForumReview(&nativeScopedReviewTestWriter{lease: lease})
	if err != nil {
		t.Fatal(err)
	}
	result, err := operation.Apply(context.Background(), NativeAdminForumReviewRequest{Command: "check", Selection: "71,72,73"})
	if err == nil || result.Complete || !result.Unconfirmed || len(result.Entries) != 1 || result.FailedIndex != 1 || len(lease.calls) != 2 {
		t.Fatal(result, lease.calls, err)
	}
}

func TestNativeAdminScopedForumReviewDoesNotPreparsePastOriginalPrefix(t *testing.T) {
	lease := &nativeScopedReviewTestLease{failAt: -1}
	operation, err := NewNativeAdminScopedForumReview(&nativeScopedReviewTestWriter{lease: lease})
	if err != nil {
		t.Fatal(err)
	}
	result, err := operation.Apply(context.Background(), NativeAdminForumReviewRequest{Command: "uncheck", Selection: "71,invalid,73"})
	if err == nil || result.Unconfirmed || len(result.Entries) != 1 || result.FailedIndex != 1 || len(lease.calls) != 1 || result.Entries[0].Desired != 1 {
		t.Fatal(result, lease.calls, err)
	}
}

func TestNativeAdminScopedForumReviewEmptyAndCleanupDoNotFabricateSuccess(t *testing.T) {
	writer := &nativeScopedReviewTestWriter{lease: &nativeScopedReviewTestLease{failAt: -1, closeErr: errors.New("controlled close failure")}}
	operation, err := NewNativeAdminScopedForumReview(writer)
	if err != nil {
		t.Fatal(err)
	}
	result, err := operation.Apply(context.Background(), NativeAdminForumReviewRequest{Command: "check"})
	if err != nil || !result.Complete || writer.calls != 0 {
		t.Fatal(result, writer.calls, err)
	}
	result, err = operation.Apply(context.Background(), NativeAdminForumReviewRequest{Command: "check", Selection: "71"})
	if err == nil || result.Complete || len(result.Entries) != 1 || !result.Entries[0].Confirmed || result.FailureStage != "close" {
		t.Fatal(result, err)
	}
}
