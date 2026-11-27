package httpapp

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

type nativeMemberFlagStorageSpy struct {
	ctx       context.Context
	key       NativeMemberLoginKey
	old, next legacy.Text
	read      legacy.Text
	confirmed bool
	err       error
	calls     int
}

func (s *nativeMemberFlagStorageSpy) ReadMemberLoginFlag(ctx context.Context, site, user int64, ip string) (legacy.Text, error) {
	s.ctx, s.key, s.calls = ctx, NativeMemberLoginKey{site, user, ip}, s.calls+1
	return s.read, s.err
}

func (s *nativeMemberFlagStorageSpy) CompareAndWriteMemberLoginFlag(ctx context.Context, site, user int64, ip string, old, next legacy.Text) (bool, error) {
	s.ctx, s.key, s.old, s.next, s.calls = ctx, NativeMemberLoginKey{site, user, ip}, old, next, s.calls+1
	return s.confirmed, s.err
}

func TestNativeMemberLoginAttemptsAdapterPreservesKeyAndProviderResult(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	key := NativeMemberLoginKey{SiteID: 1000, UserID: 0, IP: "ABCD::1 "}
	old := legacy.TextFromString("opaque~,CPASS12,")
	next := append(append(legacy.Text{}, old...), '~', ',')
	witness := errors.New("owned storage error")
	for _, providerErr := range []error{nil, witness} {
		for _, confirmed := range []bool{false, true} {
			storage := &nativeMemberFlagStorageSpy{read: old, confirmed: confirmed, err: providerErr}
			adapter := NativeMemberLoginAttemptsAdapter{Storage: storage}
			read, err := adapter.ReadMemberLoginFlag(ctx, key)
			if err != providerErr || !reflect.DeepEqual(read, old) || storage.ctx != ctx || storage.key != key || storage.calls != 1 {
				t.Fatal("read changed the anonymous key or provider result", read, err, storage)
			}
			got, err := adapter.CompareAndWriteMemberLoginFlag(ctx, key, old, next)
			if got != confirmed || err != providerErr || storage.ctx != ctx || storage.key != key || storage.calls != 2 || !reflect.DeepEqual(storage.old, old) || !reflect.DeepEqual(storage.next, next) {
				t.Fatal("CAS changed its input, retried, or promoted a provider result", got, err, storage)
			}
		}
	}
}

func TestNativeMemberLoginAttemptsAdapterMissingStorageCannotSucceed(t *testing.T) {
	var typedNil *nativeMemberFlagStorageSpy
	for _, storage := range []NativeMemberLoginFlagStorage{nil, typedNil} {
		adapter := NativeMemberLoginAttemptsAdapter{Storage: storage}
		if flag, err := adapter.ReadMemberLoginFlag(context.Background(), NativeMemberLoginKey{}); flag != nil || !errors.Is(err, ErrNativeMemberLoginDependencies) {
			t.Fatal("missing storage fabricated a readable flag", flag, err)
		}
		if confirmed, err := adapter.CompareAndWriteMemberLoginFlag(context.Background(), NativeMemberLoginKey{}, nil, nil); confirmed || !errors.Is(err, ErrNativeMemberLoginDependencies) {
			t.Fatal("missing storage fabricated CAS success", confirmed, err)
		}
	}
}
