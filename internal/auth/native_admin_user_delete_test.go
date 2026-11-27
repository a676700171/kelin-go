package auth

import (
	"context"
	"errors"
	"slices"
	"testing"
)

type nativeUserDeleteAuthorityFixture struct {
	seen []string
	role string
}

func (f *nativeUserDeleteAuthorityFixture) AuthorizeNativeAdminUserDelete(_ context.Context, index int, raw string, id int64) (NativeAdminUserDeleteAdmission, error) {
	f.seen = append(f.seen, raw)
	a := NativeAdminUserDeleteAdmission{ScopeSiteID: 1000, ActorID: 1001, ActorSiteID: 1000, OwnerID: 1000, ActorRole: f.role, Index: index, UserID: id, RawUserID: raw}
	if !a.Valid() {
		return a, ErrNativeAdminUserDeleteDenied
	}
	return a, nil
}
func (*nativeUserDeleteAuthorityFixture) RevalidateNativeAdminUserDelete(context.Context, NativeAdminUserDeleteAdmission) error {
	return nil
}
func (*nativeUserDeleteAuthorityFixture) FreezeNativeAdminUserDeleteBatch(context.Context, NativeAdminUserDeleteAdmission) error {
	return nil
}

type nativeUserDeleteWriterFixture struct {
	seen  []string
	write func(NativeAdminUserDeleteAdmission) (NativeAdminUserDeleteItem, error)
}

func (f *nativeUserDeleteWriterFixture) ApplyNativeAdminUserDeleteItem(_ context.Context, a NativeAdminUserDeleteAdmission) (NativeAdminUserDeleteItem, error) {
	f.seen = append(f.seen, a.RawUserID)
	return f.write(a)
}

func nativeUserDeleteConfirmedFixture(a NativeAdminUserDeleteAdmission) (NativeAdminUserDeleteItem, error) {
	item := NativeAdminUserDeleteItem{Index: a.Index, UserID: a.UserID, SiteID: 2000, Outcome: NativeAdminUserDeleteConfirmed, FailedStep: -1, WriteAttempted: true, Deleted: true}
	for _, table := range []string{"wap_oauth", "user", "favdetail", "favsubject", "wap_album", "wap_albumsubject", "wap_bbs", "wap_card", "wap_friends", "wap_mailaddress", "wap_mailsubject", "wap_message"} {
		item.Steps = append(item.Steps, NativeAdminUserDeleteStep{Table: table, WriteAttempted: true, Confirmed: true, RowsAffected: 1})
	}
	return item, nil
}

func TestNativeAdminUserDeletePreservesRawOrderedPrefixBeforeBadID(t *testing.T) {
	authority := &nativeUserDeleteAuthorityFixture{role: "00"}
	writer := &nativeUserDeleteWriterFixture{write: nativeUserDeleteConfirmedFixture}
	service, err := NewNativeAdminUserDeletes(authority, writer)
	if err != nil {
		t.Fatal(err)
	}
	result, err := service.Apply(context.Background(), NativeAdminUserDeleteRequest{Command: NativeAdminUserDeleteCommand, Selection: "0012,+13,bad,14"})
	if !errors.Is(err, ErrNativeAdminUserDeleteInput) || result.Complete || result.Unconfirmed || len(result.Entries) != 2 || result.FailedIndex != 2 || !result.WriteAttempted {
		t.Fatal(result, err)
	}
	if !slices.Equal(authority.seen, []string{"0012", "+13"}) || !slices.Equal(writer.seen, authority.seen) {
		t.Fatal("raw spelling/order changed", authority.seen, writer.seen)
	}
}

func TestNativeAdminUserDeleteDoesNotAuthorize01OrAlterCommand(t *testing.T) {
	for _, role := range []string{"01", "02", "04", ""} {
		authority := &nativeUserDeleteAuthorityFixture{role: role}
		writer := &nativeUserDeleteWriterFixture{write: nativeUserDeleteConfirmedFixture}
		service, _ := NewNativeAdminUserDeletes(authority, writer)
		result, err := service.Apply(context.Background(), NativeAdminUserDeleteRequest{Command: NativeAdminUserDeleteCommand, Selection: "12"})
		if !errors.Is(err, ErrNativeAdminUserDeleteDenied) || result.WriteAttempted || len(writer.seen) != 0 {
			t.Fatal(role, result, err)
		}
	}
	authority := &nativeUserDeleteAuthorityFixture{role: "00"}
	writer := &nativeUserDeleteWriterFixture{write: nativeUserDeleteConfirmedFixture}
	service, _ := NewNativeAdminUserDeletes(authority, writer)
	for _, command := range []string{"DelPeople", "userdelallpeople", "Lock", "UnLock", "UserDelAll"} {
		_, err := service.Apply(context.Background(), NativeAdminUserDeleteRequest{Command: command, Selection: "12"})
		if !errors.Is(err, ErrNativeAdminUserDeleteInput) || len(writer.seen) != 0 {
			t.Fatal(command, err)
		}
	}
}

func TestNativeAdminUserDeleteNoopsAreNotDeleted(t *testing.T) {
	authority := &nativeUserDeleteAuthorityFixture{role: "00"}
	writer := &nativeUserDeleteWriterFixture{write: func(a NativeAdminUserDeleteAdmission) (NativeAdminUserDeleteItem, error) {
		item := NativeAdminUserDeleteItem{Index: a.Index, UserID: a.UserID, Outcome: NativeAdminUserDeleteMissing, Steps: []NativeAdminUserDeleteStep{}, FailedStep: -1}
		if a.UserID == 1000 {
			item.Outcome, item.SiteID = NativeAdminUserDeleteSkipped, 1000
		}
		return item, nil
	}}
	service, _ := NewNativeAdminUserDeletes(authority, writer)
	result, err := service.Apply(context.Background(), NativeAdminUserDeleteRequest{Command: NativeAdminUserDeleteCommand, Selection: "1000,12"})
	if err != nil || !result.Complete || result.WriteAttempted || len(result.Entries) != 2 || result.Entries[0].Deleted || result.Entries[1].Deleted {
		t.Fatal(result, err)
	}
}

func TestNativeAdminUserDeleteStopsOnPartialEffectsAndRejectsFakeCompletion(t *testing.T) {
	for _, scenario := range []string{"partial", "zero_user", "wrong_table", "missing_step", "unconfirmed_step"} {
		t.Run(scenario, func(t *testing.T) {
			authority := &nativeUserDeleteAuthorityFixture{role: "00"}
			writer := &nativeUserDeleteWriterFixture{write: func(a NativeAdminUserDeleteAdmission) (NativeAdminUserDeleteItem, error) {
				item, _ := nativeUserDeleteConfirmedFixture(a)
				if a.Index == 0 {
					return item, nil
				}
				switch scenario {
				case "partial":
					item.Steps = item.Steps[:2]
					item.Outcome, item.Deleted, item.FailedStep = NativeAdminUserDeleteUnknown, false, 2
					return item, errors.New("third statement failed")
				case "zero_user":
					item.Steps[1].RowsAffected = 0
				case "wrong_table":
					item.Steps[4].Table = "attachments"
				case "missing_step":
					item.Steps = item.Steps[:11]
				case "unconfirmed_step":
					item.Steps[11].Confirmed = false
				}
				return item, nil
			}}
			service, _ := NewNativeAdminUserDeletes(authority, writer)
			result, err := service.Apply(context.Background(), NativeAdminUserDeleteRequest{Command: NativeAdminUserDeleteCommand, Selection: "12,13,14"})
			if !errors.Is(err, ErrNativeAdminUserDeleteUnconfirmed) || result.Complete || !result.Unconfirmed || len(result.Entries) != 1 || result.FailedIndex != 1 || result.FailedItem == nil || len(writer.seen) != 2 {
				t.Fatal(result, writer.seen, err)
			}
		})
	}
}
