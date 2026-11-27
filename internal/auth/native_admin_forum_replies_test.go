package auth

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

func TestNativeAdminForumRepliesOriginalPermissionMatrix(t *testing.T) {
	for _, global := range []bool{false, true} {
		for _, role := range []string{"00", "01", "02", "03", "04", "05", ""} {
			a := NativeAdminForumRepliesAdmission{Global: global, SiteID: 1000, ActorID: 1001, ActorSiteID: 1000, OwnerID: 1000, Role: role}
			read := role == "00" || !global && (role == "01" || role == "03" || role == "04")
			if a.ReadAllowed() != read {
				t.Fatal(global, role, "read")
			}
			for _, command := range []string{"del", "check", "uncheck"} {
				a.Command = command
				want := read && (command == "del" || role == "00" || !global && role == "01")
				if (a.CommandAllowed() == nil) != want {
					t.Fatal(global, role, command, a.CommandAllowed())
				}
			}
		}
	}
}

func TestNativeAdminForumRepliesSiteApprovalUsesExactRawOne(t *testing.T) {
	a := NativeAdminForumRepliesAdmission{SiteID: 1000, ActorID: 1001, ActorSiteID: 1000, OwnerID: 1000, Role: "01", IsCheckSite: "1", Command: "check"}
	if !errors.Is(a.CommandAllowed(), ErrNativeAdminForumRepliesSiteReview) {
		t.Fatal(a.CommandAllowed())
	}
	a.Role = "00"
	if err := a.CommandAllowed(); err != nil {
		t.Fatal("00 incorrectly blocked", err)
	}
	a.Role, a.Command = "04", "del"
	if err := a.CommandAllowed(); err != nil {
		t.Fatal("04 deletion incorrectly given 01 gate", err)
	}
	a.Role, a.Command, a.IsCheckSite = "01", "check", "01"
	if err := a.CommandAllowed(); err != nil {
		t.Fatal("raw lexical isCheckSite branch changed", err)
	}
}

type nativeAdminForumRepliesTestAdapter struct {
	command                 string
	global                  bool
	ids                     []int64
	indices                 []int
	closed, binds, opened   int
	failIndex               int
	fail, closeErr, bindErr error
	badReceipt              bool
}

func (f *nativeAdminForumRepliesTestAdapter) OpenNativeAdminForumReplies(_ context.Context, req NativeAdminForumRepliesRequest) (NativeAdminForumRepliesLease, error) {
	f.command, f.global, f.opened = req.Command, req.Global, f.opened+1
	return f, nil
}

func (f *nativeAdminForumRepliesTestAdapter) Apply(_ context.Context, index int, id int64) (NativeAdminForumRepliesEntry, error) {
	f.ids, f.indices = append(f.ids, id), append(f.indices, index)
	entry := NativeAdminForumRepliesEntry{Index: index, ReplyID: id, Command: f.command, DatabaseAttempted: true, Confirmed: true, Matched: true, Changed: true, Stage: "confirmed"}
	if f.command == "del" {
		entry.Files = NativeAdminForumDeleteFilesReceipt{Attempted: true, Confirmed: true, Deleted: 1}
		entry.AttachmentRows, entry.ReplyRows = 1, 1
	}
	if f.badReceipt {
		entry.ReplyID++
	}
	if f.fail != nil && index == f.failIndex {
		entry.Confirmed, entry.Stage = false, "counter"
		return entry, f.fail
	}
	return entry, nil
}

func (f *nativeAdminForumRepliesTestAdapter) Close() error { f.closed++; return f.closeErr }

func (f *nativeAdminForumRepliesTestAdapter) BindNativeAdminForumReplies(context.Context) (NativeAdminForumRepliesBinding, error) {
	f.binds++
	return NativeAdminForumRepliesBinding{Total: 3, Page: 1, PageSize: 25, Pages: 1, ReturnedRows: 3, OrderField: "id", OrderType: 1}, f.bindErr
}

func TestNativeAdminForumRepliesAllActionsOrderedDuplicatesAndOneRebind(t *testing.T) {
	for _, command := range []string{"Check", "UnCheck", "Del"} {
		fake := &nativeAdminForumRepliesTestAdapter{}
		service, err := NewNativeAdminForumReplies(fake, fake)
		if err != nil {
			t.Fatal(err)
		}
		result, err := service.Apply(context.Background(), NativeAdminForumRepliesRequest{Global: true, Command: command, Selection: "9,9,10"})
		if err != nil || !result.Complete || !result.Attempted || result.Unconfirmed || len(result.Entries) != 3 || result.Refreshes != 1 || fake.closed != 1 || fake.binds != 1 || !fake.global || !reflect.DeepEqual(fake.ids, []int64{9, 9, 10}) || !reflect.DeepEqual(fake.indices, []int{0, 1, 2}) {
			t.Fatal(command, result, fake, err)
		}
	}
}

func TestNativeAdminForumRepliesLateBadTokenKeepsEarlierCommittedEntries(t *testing.T) {
	fake := &nativeAdminForumRepliesTestAdapter{}
	service, err := NewNativeAdminForumReplies(fake, fake)
	if err != nil {
		t.Fatal(err)
	}
	result, err := service.Apply(context.Background(), NativeAdminForumRepliesRequest{Command: "del", Selection: "9,9,bad,10"})
	if !errors.Is(err, ErrNativeAdminForumRepliesInput) || result.Complete || result.FailedIndex != 2 || len(result.Entries) != 2 || !reflect.DeepEqual(fake.ids, []int64{9, 9}) || fake.binds != 1 || fake.closed != 1 {
		t.Fatal(result, fake, err)
	}
}

func TestNativeAdminForumRepliesPartialDeleteFailureStopsAndPreservesReceipt(t *testing.T) {
	sentinel := errors.New("original counter failed")
	fake := &nativeAdminForumRepliesTestAdapter{failIndex: 1, fail: sentinel}
	service, err := NewNativeAdminForumReplies(fake, fake)
	if err != nil {
		t.Fatal(err)
	}
	result, err := service.Apply(context.Background(), NativeAdminForumRepliesRequest{Command: "del", Selection: "9,10,11"})
	if !errors.Is(err, sentinel) || result.Complete || !result.Unconfirmed || len(result.Entries) != 1 || result.FailedEntry == nil || result.FailedEntry.ReplyRows != 1 || result.FailedEntry.Files.Deleted != 1 || result.FailureStage != "counter" || fake.closed != 1 || fake.binds != 1 || !reflect.DeepEqual(fake.ids, []int64{9, 10}) {
		t.Fatal(result, fake, err)
	}
}

func TestNativeAdminForumRepliesRejectsLyingReceipt(t *testing.T) {
	fake := &nativeAdminForumRepliesTestAdapter{badReceipt: true}
	service, err := NewNativeAdminForumReplies(fake, fake)
	if err != nil {
		t.Fatal(err)
	}
	result, err := service.Apply(context.Background(), NativeAdminForumRepliesRequest{Command: "check", Selection: "9"})
	if !errors.Is(err, ErrNativeAdminForumRepliesPending) || result.Complete || !result.Unconfirmed || len(result.Entries) != 0 {
		t.Fatal(result, err)
	}
}

func TestNativeAdminForumRepliesEmptyAndUnknownCommandsHaveNoEffects(t *testing.T) {
	fake := &nativeAdminForumRepliesTestAdapter{}
	service, err := NewNativeAdminForumReplies(fake, fake)
	if err != nil {
		t.Fatal(err)
	}
	result, err := service.Apply(context.Background(), NativeAdminForumRepliesRequest{Command: "del"})
	if err != nil || !result.Complete || result.Attempted || fake.opened != 0 || fake.binds != 0 {
		t.Fatal(result, fake, err)
	}
	for _, command := range []string{"edit", "reback", " del"} {
		result, err = service.Apply(context.Background(), NativeAdminForumRepliesRequest{Command: command, Selection: "9"})
		if !errors.Is(err, ErrNativeAdminForumRepliesInput) || result.Attempted || fake.opened != 0 || fake.binds != 0 {
			t.Fatal(command, result, fake, err)
		}
	}
}

func TestNativeAdminForumRepliesCleanupAndRefreshFailureNeverClaimsComplete(t *testing.T) {
	closeErr, bindErr := errors.New("close failed"), errors.New("refresh failed")
	fake := &nativeAdminForumRepliesTestAdapter{closeErr: closeErr, bindErr: bindErr}
	service, err := NewNativeAdminForumReplies(fake, fake)
	if err != nil {
		t.Fatal(err)
	}
	result, err := service.Apply(context.Background(), NativeAdminForumRepliesRequest{Command: "check", Selection: "9"})
	if !errors.Is(err, closeErr) || !errors.Is(err, bindErr) || result.Complete || len(result.Entries) != 1 || !result.Entries[0].Confirmed || result.Refreshes != 0 || fake.closed != 1 || fake.binds != 1 {
		t.Fatal(result, fake, err)
	}
}

func TestNativeAdminForumRepliesTypedNilDependenciesRejected(t *testing.T) {
	var fake *nativeAdminForumRepliesTestAdapter
	if _, err := NewNativeAdminForumReplies(fake, fake); !errors.Is(err, ErrNativeAdminForumRepliesPending) {
		t.Fatal(err)
	}
}
