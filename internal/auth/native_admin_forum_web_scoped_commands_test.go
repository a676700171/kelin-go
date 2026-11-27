package auth

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

type nativeWebScopedTestAuthorizer struct{}

func (*nativeWebScopedTestAuthorizer) AuthorizeNativeAdminForumWebScopedCommandBatch(context.Context, NativeAdminForumWebScopedCommandRequest) (NativeAdminForumWebScopedCommandAdmission, error) {
	return NativeAdminForumWebScopedCommandAdmission{}, nil
}
func (*nativeWebScopedTestAuthorizer) AuthorizeNativeAdminForumWebScopedCommandItem(context.Context, int, int64, int64) (NativeAdminForumWebScopedCommandAdmission, error) {
	return NativeAdminForumWebScopedCommandAdmission{}, nil
}
func (*nativeWebScopedTestAuthorizer) RevalidateNativeAdminForumWebScopedCommand(context.Context, NativeAdminForumWebScopedCommandAdmission) error {
	return nil
}

type nativeWebScopedTestLease struct {
	items      []NativeAdminForumWebScopedCommandEntry
	failAt     int
	closeError error
	closed     int
	mutate     func(NativeAdminForumWebScopedCommandEntry) NativeAdminForumWebScopedCommandEntry
}

func (l *nativeWebScopedTestLease) Apply(_ context.Context, i int, id, value int64) (NativeAdminForumWebScopedCommandEntry, error) {
	e := NativeAdminForumWebScopedCommandEntry{Index: i, PostID: id, Value: value, Matched: 1, Attempted: true, Confirmed: true}
	if i == l.failAt {
		e.Confirmed = false
		l.items = append(l.items, e)
		return e, errors.New("injected later item failure")
	}
	if l.mutate != nil {
		e = l.mutate(e)
	}
	l.items = append(l.items, e)
	return e, nil
}
func (l *nativeWebScopedTestLease) Close() error { l.closed++; return l.closeError }

type nativeWebScopedTestWriter struct {
	lease      *nativeWebScopedTestLease
	opens      int
	request    NativeAdminForumWebScopedCommandRequest
	authorizer NativeAdminForumWebScopedCommandAuthorizer
	openError  error
}

func (w *nativeWebScopedTestWriter) OpenNativeAdminForumWebScopedCommand(_ context.Context, r NativeAdminForumWebScopedCommandRequest, a NativeAdminForumWebScopedCommandAuthorizer) (NativeAdminForumWebScopedCommandLease, error) {
	w.opens++
	w.request, w.authorizer = r, a
	return w.lease, w.openError
}
func nativeWebScopedRun(selection string) (NativeAdminForumWebScopedCommandResult, *nativeWebScopedTestWriter, error) {
	w := &nativeWebScopedTestWriter{lease: &nativeWebScopedTestLease{failAt: -1}}
	out, err := ApplyNativeAdminForumWebScopedCommand(context.Background(), NativeAdminForumWebScopedCommandRequest{Command: "top", Selection: selection, Value: 1}, w, &nativeWebScopedTestAuthorizer{})
	return out, w, err
}

func TestNativeAdminForumWebScopedCommandSixOriginalActions(t *testing.T) {
	for _, r := range []NativeAdminForumWebScopedCommandRequest{{Command: "top", Value: 1}, {Command: "canceltop", Value: 0}, {Command: "good", Value: 1}, {Command: "cancelgood", Value: 0}, {Command: "myitem", Value: 9223372036854775807}, {Command: "mytopic", Value: 0}} {
		if !r.Valid() {
			t.Fatal(r)
		}
	}
	for _, r := range []NativeAdminForumWebScopedCommandRequest{{Command: "check", Value: 0}, {Command: "uncheck", Value: 1}, {Command: "del"}, {Command: "TOP", Value: 1}, {Command: "top", Value: 2}, {Command: "canceltop", Value: 1}, {Command: "myitem", Value: 0}, {Command: "mytopic", Value: -1}} {
		if r.Valid() {
			t.Fatal("unowned or invalid action admitted", r)
		}
	}
}

func TestNativeAdminForumWebScopedCommandInheritsPage04NotReview01(t *testing.T) {
	a := NativeAdminForumWebScopedCommandAdmission{SiteID: 7, ActorID: 8, ActorSiteID: 7, OwnerID: 7, Command: "top", Value: 1, Index: 0, PostID: 71}
	for _, role := range []string{"00", "01", "03", "04"} {
		a.Role = role
		if !a.Valid() {
			t.Fatal("original page role narrowed", role)
		}
	}
	a.ActorSiteID = 9
	a.Role = "00"
	if !a.Valid() {
		t.Fatal("cross-site 00 narrowed")
	}
	for _, role := range []string{"01", "03", "04", "02", "4", ""} {
		a.Role = role
		if a.Valid() {
			t.Fatal("foreign ordinary actor admitted", role)
		}
	}
	a.ActorSiteID = 7
	a.Role = "02"
	if a.Valid() {
		t.Fatal("unadmitted page role")
	}
}

func TestNativeAdminForumWebScopedCommandAdmissionExactScopeAndIdentity(t *testing.T) {
	a := NativeAdminForumWebScopedCommandAdmission{SiteID: 7, ActorID: 8, ActorSiteID: 7, OwnerID: 7, Role: "04", Command: "mytopic", Value: 0, Index: 0, PostID: 71}
	for _, mutate := range []func(*NativeAdminForumWebScopedCommandAdmission){func(a *NativeAdminForumWebScopedCommandAdmission) { a.SiteID = 0 }, func(a *NativeAdminForumWebScopedCommandAdmission) { a.OwnerID = 9 }, func(a *NativeAdminForumWebScopedCommandAdmission) { a.ActorID = 0 }, func(a *NativeAdminForumWebScopedCommandAdmission) { a.Index = -1 }, func(a *NativeAdminForumWebScopedCommandAdmission) { a.PostID = 0 }, func(a *NativeAdminForumWebScopedCommandAdmission) { a.Value = -1 }} {
		b := a
		mutate(&b)
		if b.Valid() {
			t.Fatal(b)
		}
	}
}

func TestNativeAdminForumWebScopedCommandPreservesDOMOrderAndDuplicates(t *testing.T) {
	out, w, err := nativeWebScopedRun(" 71 ,+9,00071")
	if err != nil || !out.Complete || out.Refreshes != 0 || w.opens != 1 || w.lease.closed != 1 {
		t.Fatal(out, w, err)
	}
	ids := []int64{}
	for i, e := range out.Entries {
		if e.Index != i || !e.Attempted || !e.Confirmed {
			t.Fatal(e)
		}
		ids = append(ids, e.PostID)
	}
	if !reflect.DeepEqual(ids, []int64{71, 9, 71}) {
		t.Fatal(ids)
	}
	if w.request.Selection != " 71 ,+9,00071" || w.authorizer == nil {
		t.Fatal("request or authority rewritten")
	}
}

func TestNativeAdminForumWebScopedCommandLaterMalformedItemKeepsAutocommitReceipt(t *testing.T) {
	for _, selection := range []string{"71,bad,9", "71,,9", "71,0,9", "71,9223372036854775808,9"} {
		out, w, err := nativeWebScopedRun(selection)
		if err == nil || out.Complete || out.FailureStage != "input" || len(out.Entries) != 1 || !out.Entries[0].Confirmed || len(w.lease.items) != 1 || w.lease.closed != 1 || out.Refreshes != 0 {
			t.Fatal(selection, out, err)
		}
	}
}

func TestNativeAdminForumWebScopedCommandFirstMalformedItemDoesNotWrite(t *testing.T) {
	for _, selection := range []string{"bad,71", "0,71", "-1,71", ",71", "   "} {
		out, w, err := nativeWebScopedRun(selection)
		if err == nil || len(out.Entries) != 0 || len(w.lease.items) != 0 || w.lease.closed != 1 {
			t.Fatal(selection, out, err)
		}
	}
}

func TestNativeAdminForumWebScopedCommandLaterUnconfirmedItemStopsWithoutRetry(t *testing.T) {
	w := &nativeWebScopedTestWriter{lease: &nativeWebScopedTestLease{failAt: 1}}
	out, err := ApplyNativeAdminForumWebScopedCommand(context.Background(), NativeAdminForumWebScopedCommandRequest{Command: "myitem", Value: 9, Selection: "71,72,73"}, w, &nativeWebScopedTestAuthorizer{})
	if err == nil || out.Complete || out.FailureStage != "item" || len(out.Entries) != 2 || !out.Entries[0].Confirmed || !out.Entries[1].Attempted || out.Entries[1].Confirmed || len(w.lease.items) != 2 || w.lease.closed != 1 {
		t.Fatal(out, err)
	}
}

func TestNativeAdminForumWebScopedCommandEmptySelectionNoLeaseNoRefresh(t *testing.T) {
	out, w, err := nativeWebScopedRun("")
	if err != nil || out.Complete || out.Refreshes != 0 || len(out.Entries) != 0 || w.opens != 0 || w.lease.closed != 0 {
		t.Fatal(out, err)
	}
}

func TestNativeAdminForumWebScopedCommandRejectsNilTypedNilAndCancelledDependencies(t *testing.T) {
	r := NativeAdminForumWebScopedCommandRequest{Command: "top", Value: 1, Selection: "71"}
	w := &nativeWebScopedTestWriter{lease: &nativeWebScopedTestLease{failAt: -1}}
	var nilWriter *nativeWebScopedTestWriter
	var nilAuthorizer *nativeWebScopedTestAuthorizer
	for _, pair := range []struct {
		w NativeAdminForumWebScopedCommandWriter
		a NativeAdminForumWebScopedCommandAuthorizer
	}{{nil, &nativeWebScopedTestAuthorizer{}}, {nilWriter, &nativeWebScopedTestAuthorizer{}}, {w, nil}, {w, nilAuthorizer}} {
		out, err := ApplyNativeAdminForumWebScopedCommand(context.Background(), r, pair.w, pair.a)
		if err == nil || out.FailureStage != "dependency" {
			t.Fatal(out, err)
		}
	}
	if _, err := ApplyNativeAdminForumWebScopedCommand(nil, r, w, &nativeWebScopedTestAuthorizer{}); err == nil {
		t.Fatal("nil context")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	out, err := ApplyNativeAdminForumWebScopedCommand(ctx, r, w, &nativeWebScopedTestAuthorizer{})
	if err == nil || out.FailureStage != "open" || w.opens != 0 {
		t.Fatal(out, err)
	}
}

func TestNativeAdminForumWebScopedCommandRejectsMalformedWriterReceipt(t *testing.T) {
	for _, mutate := range []func(NativeAdminForumWebScopedCommandEntry) NativeAdminForumWebScopedCommandEntry{func(e NativeAdminForumWebScopedCommandEntry) NativeAdminForumWebScopedCommandEntry {
		e.Index++
		return e
	}, func(e NativeAdminForumWebScopedCommandEntry) NativeAdminForumWebScopedCommandEntry {
		e.PostID++
		return e
	}, func(e NativeAdminForumWebScopedCommandEntry) NativeAdminForumWebScopedCommandEntry {
		e.Value++
		return e
	}, func(e NativeAdminForumWebScopedCommandEntry) NativeAdminForumWebScopedCommandEntry {
		e.Matched = 2
		return e
	}, func(e NativeAdminForumWebScopedCommandEntry) NativeAdminForumWebScopedCommandEntry {
		e.Attempted = false
		return e
	}} {
		w := &nativeWebScopedTestWriter{lease: &nativeWebScopedTestLease{failAt: -1, mutate: mutate}}
		out, err := ApplyNativeAdminForumWebScopedCommand(context.Background(), NativeAdminForumWebScopedCommandRequest{Command: "top", Value: 1, Selection: "71,72"}, w, &nativeWebScopedTestAuthorizer{})
		if err == nil || out.Complete || len(out.Entries) != 1 || out.Entries[0].Confirmed || len(w.lease.items) != 1 || w.lease.closed != 1 {
			t.Fatal(out, err)
		}
	}
}

func TestNativeAdminForumWebScopedCommandCloseFailureRetainsConfirmedWrites(t *testing.T) {
	w := &nativeWebScopedTestWriter{lease: &nativeWebScopedTestLease{failAt: -1, closeError: errors.New("close")}}
	out, err := ApplyNativeAdminForumWebScopedCommand(context.Background(), NativeAdminForumWebScopedCommandRequest{Command: "good", Value: 1, Selection: "71"}, w, &nativeWebScopedTestAuthorizer{})
	if err == nil || out.Complete || out.FailureStage != "close" || len(out.Entries) != 1 || !out.Entries[0].Confirmed || w.lease.closed != 1 {
		t.Fatal(out, err)
	}
}

func TestNativeAdminForumWebScopedCommandOpenFailureCannotClaimWrites(t *testing.T) {
	w := &nativeWebScopedTestWriter{openError: errors.New("open")}
	out, err := ApplyNativeAdminForumWebScopedCommand(context.Background(), NativeAdminForumWebScopedCommandRequest{Command: "good", Value: 1, Selection: "71"}, w, &nativeWebScopedTestAuthorizer{})
	if err == nil || out.Complete || out.FailureStage != "open" || len(out.Entries) != 0 {
		t.Fatal(out, err)
	}
}
