package auth

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

type fakeStore struct {
	id, name, admin *Account
	flag            string
	written         string
	findErr         error
	writeErr        error
	calls           []string
}

func (s *fakeStore) FindWAPByID(context.Context, int64, int64) (*Account, error) {
	s.calls = append(s.calls, "id")
	return s.id, s.findErr
}
func (s *fakeStore) FindWAPByName(context.Context, int64, string) (*Account, error) {
	s.calls = append(s.calls, "name")
	return s.name, s.findErr
}
func (s *fakeStore) FindAdminByName(context.Context, string) (*Account, error) {
	s.calls = append(s.calls, "admin")
	return s.admin, s.findErr
}
func (s *fakeStore) ReadFlag(context.Context, int64, int64, string) (string, error) {
	s.calls = append(s.calls, "read")
	return s.flag, nil
}
func (s *fakeStore) WriteFlag(_ context.Context, _, _ int64, _, flag string) error {
	s.calls = append(s.calls, "write")
	s.written = flag
	return s.writeErr
}

func TestWAPBranchOrder(t *testing.T) {
	a := &Account{UserID: 123, Password: legacy.MD5("pass")}
	for _, tt := range []struct {
		name, login, password, prior string
		limit                        int
		id, byName                   *Account
		want                         Info
		calls                        []string
	}{
		{"id hit", "123", "pass", "", 6, a, nil, OK, []string{"read", "write", "id"}},
		{"numeric fallback", "123", "pass", "", 6, nil, a, OK, []string{"read", "write", "id", "name"}},
		{"username", "member", "pass", "", 6, nil, a, OK, []string{"read", "write", "name"}},
		{"missing", "member", "pass", "", 6, nil, nil, NotExist, []string{"read", "write", "name"}},
		{"limit", "member", "pass", "~,~,", 2, nil, a, MaxLogin, []string{"read"}},
		{"empty overrides max", "", "pass", "~,~,", 2, nil, nil, IDNull, []string{"read"}},
		{"password overrides both", "", "", "~,~,", 2, nil, nil, PassNull, []string{"read"}},
		{"disabled still reads", "member", "pass", "", 0, nil, a, OK, []string{"read", "name"}},
		{"empty still counted", "", "pass", "", 6, nil, nil, IDNull, []string{"read", "write"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := &fakeStore{id: tt.id, name: tt.byName, flag: tt.prior}
			got, err := (Credentials{s, s}).CheckWAP(context.Background(), WAPInput{SiteID: 1000, LoginName: tt.login, Password: tt.password, LoginLimit: tt.limit})
			if err != nil || got.Info != tt.want || !reflect.DeepEqual(s.calls, tt.calls) {
				t.Fatalf("got %s %v %v", got.Info, err, s.calls)
			}
			if tt.limit > 0 && s.written != "" && s.written != tt.prior+"~," {
				t.Fatal("attempt flag altered")
			}
		})
	}
}

func TestLockPriorityDiffersByLoginPage(t *testing.T) {
	a := &Account{Password: legacy.MD5("pass"), LockUser: 1}
	s := &fakeStore{name: a, admin: a}
	service := Credentials{s, s}
	wap, _ := service.CheckWAP(context.Background(), WAPInput{LoginName: "member", Password: "wrong"})
	admin, _ := service.CheckAdmin(context.Background(), "admin", "wrong")
	if wap.Info != UserLock || admin.Info != PassErr {
		t.Fatal("original lock/password branch order changed")
	}
}

func TestDatabaseFailuresAreNotWrongPasswords(t *testing.T) {
	boom := errors.New("offline")
	s := &fakeStore{findErr: boom}
	if d, err := (Credentials{s, s}).CheckWAP(context.Background(), WAPInput{LoginName: "x", Password: "y"}); !errors.Is(err, boom) || d.Info != "" {
		t.Fatal("database failure reported as a business result")
	}
	s = &fakeStore{writeErr: boom}
	_, err := (Credentials{s, s}).CheckWAP(context.Background(), WAPInput{LoginName: "x", Password: "y", LoginLimit: 6})
	if !errors.Is(err, boom) || !reflect.DeepEqual(s.calls, []string{"read", "write"}) {
		t.Fatal("continued after attempt update failed")
	}
}
