package auth

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

type nativeAdminBulkServiceAuthorityFixture struct { deniedIndex int }

func (f *nativeAdminBulkServiceAuthorityFixture) AuthorizeNativeAdminUserBulkLock(_ context.Context, index int, user, lock int64) (NativeAdminUserBulkLockAdmission, error) {
	if index == f.deniedIndex { return NativeAdminUserBulkLockAdmission{}, ErrNativeAdminUserBulkLockDenied }
	return NativeAdminUserBulkLockAdmission{ScopeSiteID: 7, ActorID: 7, ActorSiteID: 7, OwnerID: 7, ActorRole: "01", Index: index, UserID: user, Lock: lock}, nil
}
func (f *nativeAdminBulkServiceAuthorityFixture) RevalidateNativeAdminUserBulkLock(context.Context, NativeAdminUserBulkLockAdmission) error { return nil }
func (f *nativeAdminBulkServiceAuthorityFixture) FreezeNativeAdminUserBulkLockBatch(context.Context, NativeAdminUserBulkLockAdmission) error { return nil }

type nativeAdminBulkServiceWriterFixture struct {
	calls []int64
	states map[int64]int64
	failIndex int
	failure string
	cancel context.CancelFunc
}

func (f *nativeAdminBulkServiceWriterFixture) ApplyNativeAdminUserBulkLockItem(_ context.Context, a NativeAdminUserBulkLockAdmission) (NativeAdminUserBulkLockItem, error) {
	f.calls = append(f.calls, a.UserID)
	item := NativeAdminUserBulkLockItem{Index: a.Index, UserID: a.UserID, SiteID: 7, Lock: a.Lock, Matched: true, Outcome: NativeAdminUserBulkLockConfirmed}
	if a.Index == f.failIndex {
		switch f.failure {
		case "conflict": item.WriteAttempted, item.Outcome = true, NativeAdminUserBulkLockCASConflict; return item, ErrNativeAdminUserBulkLockConflict
		case "unknown": item.WriteAttempted, item.Outcome = true, NativeAdminUserBulkLockUnknown; return item, errors.New("transport failure")
		case "identity": item.UserID++; item.WriteAttempted, item.Changed = true, true; return item, nil
		case "scope": item.SiteID = 99; item.WriteAttempted, item.Changed = true, true; return item, nil
		case "empty": return NativeAdminUserBulkLockItem{}, nil
		default: return item, errors.New("read dependency failed before DML")
		}
	}
	if a.UserID <= 0 { item.SiteID, item.Matched, item.Outcome = 0, false, NativeAdminUserBulkLockNotMatched; return item, nil }
	before := f.states[a.UserID]
	item.BeforeLockValid = true
	if before == 1 { item.BeforeLock = "1" } else { item.BeforeLock = "0" }
	item.Changed, item.WriteAttempted = before != a.Lock, before != a.Lock
	f.states[a.UserID] = a.Lock
	if f.cancel != nil { f.cancel() }
	return item, nil
}

func nativeAdminBulkServiceFixture(t *testing.T) (*NativeAdminUserBulkLocks, *nativeAdminBulkServiceAuthorityFixture, *nativeAdminBulkServiceWriterFixture) {
	t.Helper()
	authority := &nativeAdminBulkServiceAuthorityFixture{deniedIndex: -1}
	writer := &nativeAdminBulkServiceWriterFixture{states: map[int64]int64{}, failIndex: -1}
	service, err := NewNativeAdminUserBulkLocks(authority, writer)
	if err != nil { t.Fatal(err) }
	return service, authority, writer
}

func TestNativeAdminUserBulkServiceOriginalOrderedSetNotToggle(t *testing.T) {
	for _, command := range []string{"Lock", "UnLock"} {
		t.Run(command, func(t *testing.T) {
			service, _, writer := nativeAdminBulkServiceFixture(t)
			if command == "UnLock" { writer.states[71], writer.states[72] = 1, 1 }
			result, err := service.Apply(context.Background(), NativeAdminUserBulkLockRequest{Command: command, Selection: "71,72,71"})
			if err != nil || !result.Complete || result.FailedIndex != -1 || len(result.Entries) != 3 || !reflect.DeepEqual(writer.calls, []int64{71, 72, 71}) || result.Entries[2].Changed || result.Entries[2].WriteAttempted {
				t.Fatal("selection reordered/deduplicated/toggled or duplicate did DML", result, writer.calls, err)
			}
			want := int64(1); if command == "UnLock" { want = 0 }
			if writer.states[71] != want || writer.states[72] != want { t.Fatal("command did not set fixed state", writer.states) }
		})
	}
}

func TestNativeAdminUserBulkServiceStopsOnlyAtBadCurrentCSVItem(t *testing.T) {
	for _, raw := range []string{"71,bad,72", "71,,72", "71,9223372036854775808,72", "71,", "71,2.5,72"} {
		t.Run(raw, func(t *testing.T) {
			service, _, writer := nativeAdminBulkServiceFixture(t)
			result, err := service.Apply(context.Background(), NativeAdminUserBulkLockRequest{Command: "lock", Selection: raw})
			if !errors.Is(err, ErrNativeAdminUserBulkLockInput) || result.Complete || result.FailedIndex != 1 || result.Unconfirmed || len(result.Entries) != 1 || !reflect.DeepEqual(writer.calls, []int64{71}) || writer.states[71] != 1 {
				t.Fatal("whole-list validation/rollback or execution after failure", result, writer.calls, err)
			}
		})
	}
}

func TestNativeAdminUserBulkServiceCLRNumbersAndMissingAreOrderedNoOps(t *testing.T) {
	service, _, writer := nativeAdminBulkServiceFixture(t)
	result, err := service.Apply(context.Background(), NativeAdminUserBulkLockRequest{Command: "lock", Selection: " +00071 ,0,-1,72"})
	if err != nil || !result.Complete || !reflect.DeepEqual(writer.calls, []int64{71, 0, -1, 72}) || len(result.Entries) != 4 || result.Entries[1].Outcome != NativeAdminUserBulkLockNotMatched || result.Entries[2].WriteAttempted {
		t.Fatal("canonical-only ID policy or missing-target batch stop", result, writer.calls, err)
	}
}

func TestNativeAdminUserBulkServiceFailurePreservesPrefixNeverRetries(t *testing.T) {
	for _, kind := range []string{"conflict", "unknown", "identity", "scope", "empty", "read"} {
		t.Run(kind, func(t *testing.T) {
			service, _, writer := nativeAdminBulkServiceFixture(t)
			writer.failIndex, writer.failure = 1, kind
			result, err := service.Apply(context.Background(), NativeAdminUserBulkLockRequest{Command: "lock", Selection: "71,72,73"})
			unknown := kind == "unknown" || kind == "identity" || kind == "scope"
			if err == nil || result.Complete || result.FailedIndex != 1 || len(result.Entries) != 1 || result.Unconfirmed != unknown || !reflect.DeepEqual(writer.calls, []int64{71, 72}) || writer.states[71] != 1 {
				t.Fatal("partial outcome/retry/prefix drift", result, writer.calls, err)
			}
		})
	}
}

func TestNativeAdminUserBulkServiceFreshAuthorityAndContextStopPrefix(t *testing.T) {
	service, authority, writer := nativeAdminBulkServiceFixture(t)
	authority.deniedIndex = 1
	result, err := service.Apply(context.Background(), NativeAdminUserBulkLockRequest{Command: "lock", Selection: "71,72,73"})
	if !errors.Is(err, ErrNativeAdminUserBulkLockDenied) || result.FailedIndex != 1 || len(result.Entries) != 1 || !reflect.DeepEqual(writer.calls, []int64{71}) { t.Fatal(result, writer.calls, err) }
	service, _, writer = nativeAdminBulkServiceFixture(t)
	ctx, cancel := context.WithCancel(context.Background()); defer cancel(); writer.cancel = cancel
	result, err = service.Apply(ctx, NativeAdminUserBulkLockRequest{Command: "lock", Selection: "71,72"})
	if !errors.Is(err, context.Canceled) || result.FailedIndex != 1 || len(result.Entries) != 1 || !reflect.DeepEqual(writer.calls, []int64{71}) { t.Fatal(result, writer.calls, err) }
}

func TestNativeAdminUserBulkServiceRejectsDependenciesAndWrongCommand(t *testing.T) {
	var typedNil *nativeAdminBulkServiceWriterFixture
	if _, err := NewNativeAdminUserBulkLocks(&nativeAdminBulkServiceAuthorityFixture{}, typedNil); !errors.Is(err, ErrNativeAdminUserBulkLockDependency) { t.Fatal("typed nil accepted", err) }
	service, _, writer := nativeAdminBulkServiceFixture(t)
	for _, command := range []string{"", "toggle", "role", " lock", "delete"} {
		if _, err := service.Apply(context.Background(), NativeAdminUserBulkLockRequest{Command: command, Selection: "71"}); !errors.Is(err, ErrNativeAdminUserBulkLockInput) || len(writer.calls) != 0 { t.Fatal(command, writer.calls, err) }
	}
	result, err := service.Apply(context.Background(), NativeAdminUserBulkLockRequest{Command: "lock", Selection: ""})
	if err != nil || !result.Complete || len(writer.calls) != 0 { t.Fatal("original empty-selection no-op changed", result, err) }
}
