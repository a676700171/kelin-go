package auth

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"
)

type nativeAdminForumReviewTrace struct {
	events []string
	failIndex, bindFailAt int
	openErr, closeErr error
	binds int
	malformed bool
	emptyBinding bool
}

func (f *nativeAdminForumReviewTrace) OpenNativeAdminForumReview(_ context.Context, request NativeAdminForumReviewRequest, desired int64) (NativeAdminForumReviewLease, error) {
	f.events = append(f.events, "open")
	if f.openErr != nil { return nil, f.openErr }
	return f, nil
}

func (f *nativeAdminForumReviewTrace) Apply(_ context.Context, index int, id, desired int64) (NativeAdminForumReviewEntry, error) {
	f.events = append(f.events, fmt.Sprintf("item:%d:%d:%d", index, id, desired))
	entry := NativeAdminForumReviewEntry{Index: index, PostID: id, Desired: desired, WriteAttempted: true, Confirmed: true, Matched: true, Changed: true}
	if f.malformed { entry.PostID++ }
	if index == f.failIndex { entry.Confirmed = false; return entry, errors.New("DML transport interrupted") }
	return entry, nil
}

func (f *nativeAdminForumReviewTrace) Close() error { f.events = append(f.events, "close"); return f.closeErr }
func (f *nativeAdminForumReviewTrace) BindNativeAdminForumReview(context.Context) (NativeAdminForumReviewBinding, error) {
	f.binds++; f.events = append(f.events, "bind")
	if f.binds == f.bindFailAt { return NativeAdminForumReviewBinding{}, errors.New("view query failed") }
	if f.emptyBinding { return NativeAdminForumReviewBinding{}, nil }
	return NativeAdminForumReviewBinding{Total: 20, Page: 1, PageSize: 15, Pages: 2, ReturnedRows: 15, OrderField: "id", OrderType: 1}, nil
}

func nativeAdminForumReviewFixture(t *testing.T) (*NativeAdminForumReview, *nativeAdminForumReviewTrace) {
	t.Helper(); f := &nativeAdminForumReviewTrace{failIndex: -1, bindFailAt: -1}
	s, err := NewNativeAdminForumReview(f, f); if err != nil { t.Fatal(err) }
	return s, f
}

func TestNativeAdminForumReviewCheckPreservesCSVOrderDuplicatesAndOneFinalRefresh(t *testing.T) {
	s, f := nativeAdminForumReviewFixture(t)
	out, err := s.Apply(context.Background(), NativeAdminForumReviewRequest{Command: "Check", Selection: "7,71,7, 0012"})
	want := []string{"open", "item:0:7:0", "item:1:71:0", "item:2:7:0", "item:3:12:0", "close", "bind"}
	if err != nil || !out.Complete || len(out.Entries) != 4 || out.Refreshes != 1 || out.Unconfirmed || !reflect.DeepEqual(f.events, want) { t.Fatal(out, err, f.events) }
}

func TestNativeAdminForumReviewUnCheckRefreshesAfterEveryConfirmedItem(t *testing.T) {
	s, f := nativeAdminForumReviewFixture(t)
	out, err := s.Apply(context.Background(), NativeAdminForumReviewRequest{Command: "UnCheck", Selection: "71,72"})
	want := []string{"open", "item:0:71:1", "bind", "item:1:72:1", "bind", "close"}
	if err != nil || !out.Complete || out.Refreshes != 2 || !reflect.DeepEqual(f.events, want) { t.Fatal(out, err, f.events) }
}

func TestNativeAdminForumReviewCheckFirstFailureKeepsPrefixAndStillRefreshes(t *testing.T) {
	s, f := nativeAdminForumReviewFixture(t); f.failIndex = 1
	out, err := s.Apply(context.Background(), NativeAdminForumReviewRequest{Command: "check", Selection: "71,72,73"})
	want := []string{"open", "item:0:71:0", "item:1:72:0", "close", "bind"}
	if err == nil || out.Complete || !out.Unconfirmed || out.FailedIndex != 1 || len(out.Entries) != 1 || !out.Entries[0].Confirmed || out.FailedEntry == nil || !reflect.DeepEqual(f.events, want) { t.Fatal(out, err, f.events) }
}

func TestNativeAdminForumReviewUnCheckRefreshFailureStopsAfterConfirmedCurrentItem(t *testing.T) {
	s, f := nativeAdminForumReviewFixture(t); f.bindFailAt = 1
	out, err := s.Apply(context.Background(), NativeAdminForumReviewRequest{Command: "uncheck", Selection: "71,72"})
	if err == nil || out.Unconfirmed || out.Complete || out.FailedIndex != 0 || out.FailureStage != "refresh" || len(out.Entries) != 1 || !out.Entries[0].Confirmed || !reflect.DeepEqual(f.events, []string{"open", "item:0:71:1", "bind", "close"}) { t.Fatal(out, err, f.events) }
}

func TestNativeAdminForumReviewMalformedLateIDDoesNotPrevalidateOrRollback(t *testing.T) {
	for _, command := range []string{"check", "uncheck"} {
		s, f := nativeAdminForumReviewFixture(t)
		out, err := s.Apply(context.Background(), NativeAdminForumReviewRequest{Command: command, Selection: "71,bad,72"})
		if !errors.Is(err, ErrNativeAdminForumReviewInput) || out.FailedIndex != 1 || out.Complete || out.Unconfirmed || len(out.Entries) != 1 || !out.Entries[0].Confirmed || len(f.events) != 4 { t.Fatal(command, out, err, f.events) }
	}
}

func TestNativeAdminForumReviewEmptySelectionDoesNotOpenOrBind(t *testing.T) {
	s, f := nativeAdminForumReviewFixture(t)
	out, err := s.Apply(context.Background(), NativeAdminForumReviewRequest{Command: "check"})
	if err != nil || !out.Complete || out.WriteAttempted || len(f.events) != 0 { t.Fatal(out, err, f.events) }
}

func TestNativeAdminForumReviewOpenFailureDoesNotParseLaterOrRefresh(t *testing.T) {
	s, f := nativeAdminForumReviewFixture(t); f.openErr = errors.New("open failed")
	out, err := s.Apply(context.Background(), NativeAdminForumReviewRequest{Command: "check", Selection: "bad,71"})
	if err == nil || out.FailureStage != "open" || out.WriteAttempted || !reflect.DeepEqual(f.events, []string{"open"}) { t.Fatal(out, err, f.events) }
}

func TestNativeAdminForumReviewCloseFailureDoesNotTaintConfirmedPrefixOrRefresh(t *testing.T) {
	s, f := nativeAdminForumReviewFixture(t); f.closeErr = errors.New("close failed")
	out, err := s.Apply(context.Background(), NativeAdminForumReviewRequest{Command: "check", Selection: "71"})
	if err == nil || out.Complete || out.Unconfirmed || len(out.Entries) != 1 || !out.Entries[0].Confirmed || out.FailureStage != "close" || !reflect.DeepEqual(f.events, []string{"open", "item:0:71:0", "close"}) { t.Fatal(out, err, f.events) }
}

func TestNativeAdminForumReviewMismatchedReceiptCannotBecomeConfirmed(t *testing.T) {
	s, f := nativeAdminForumReviewFixture(t); f.malformed = true
	out, err := s.Apply(context.Background(), NativeAdminForumReviewRequest{Command: "check", Selection: "71,72"})
	if err == nil || out.Complete || !out.Unconfirmed || len(out.Entries) != 0 || out.FailedEntry == nil || out.FailedEntry.Confirmed { t.Fatal(out, err) }
}

func TestNativeAdminForumReviewRejectsTypedNilDependencies(t *testing.T) {
	var f *nativeAdminForumReviewTrace
	if _, err := NewNativeAdminForumReview(f, f); err == nil { t.Fatal("typed nil accepted") }
}

func TestNativeAdminForumReviewEmptyBinderReceiptCannotClaimCompletion(t *testing.T) {
	s, f := nativeAdminForumReviewFixture(t); f.emptyBinding = true
	out, err := s.Apply(context.Background(), NativeAdminForumReviewRequest{Command: "check", Selection: "71"})
	if err == nil || out.Complete || out.Refreshes != 0 || out.LastBinding != nil || len(out.Entries) != 1 || !out.Entries[0].Confirmed { t.Fatal(out, err) }
}

func TestNativeAdminForumReviewOnlyWEBCommandsAndGlobal00Admission(t *testing.T) {
	for _, command := range []string{"top", "good", "gocheck", "del", " Check "} {
		s, f := nativeAdminForumReviewFixture(t)
		if _, err := s.Apply(context.Background(), NativeAdminForumReviewRequest{Command: command, Selection: "71"}); !errors.Is(err, ErrNativeAdminForumReviewInput) || len(f.events) != 0 { t.Fatal(command, err, f.events) }
	}
	a := NativeAdminForumReviewAdmission{ScopeSiteID: 7, ActorID: 8, ActorSiteID: 9, OwnerID: 7, ActorRole: "00", Index: 0, PostID: 71, Desired: 0}
	if !a.Valid() { t.Fatal("00 cross-site actor context rejected") }
	for _, role := range []string{"01", "02", "03", "04", "classadmin"} { a.ActorRole = role; if a.Valid() { t.Fatal("WAP/site role promoted to WEB authority", role) } }
}
