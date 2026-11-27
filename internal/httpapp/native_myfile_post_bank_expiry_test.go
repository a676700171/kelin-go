package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type nativeMyFileExpiryTestStore struct {
	f        *nativeMyFileFixture
	snapshot auth.NativeMemberIdentityExpirySnapshot
	failure  string
}

func (s *nativeMyFileExpiryTestStore) OpenIdentityExpiry(_ context.Context, p auth.NativeMemberIdentityExpiryPlan) (auth.NativeMemberIdentityExpiryOperation, error) {
	s.f.trace = append(s.f.trace, "expiry-open")
	if !reflect.DeepEqual(s.snapshot, p.Input.Expected) {
		return nil, errors.New("unexpected expiry snapshot")
	}
	return s, nil
}
func (s *nativeMyFileExpiryTestStore) ReadBefore(context.Context) (auth.NativeMemberIdentityExpirySnapshot, error) {
	s.f.trace = append(s.f.trace, "expiry-before")
	return s.snapshot, nil
}
func (s *nativeMyFileExpiryTestStore) ClearIdentity(context.Context) (auth.NativeMemberIdentityExpiryReceipt, error) {
	s.f.trace = append(s.f.trace, "expiry-clear")
	r := auth.NativeMemberIdentityExpiryReceipt{Stage: auth.NativeMemberIdentityExpiryClear, Attempted: true, Write: true}
	if s.failure == "clear" {
		return r, errors.New("controlled expiry write error")
	}
	s.snapshot.SessionTimeout, s.snapshot.EndTime = 0, nil
	r.Confirmed, r.Affected = true, 1
	return r, nil
}
func (s *nativeMyFileExpiryTestStore) ReadAfter(context.Context) (auth.NativeMemberIdentityExpirySnapshot, error) {
	s.f.trace = append(s.f.trace, "expiry-after")
	return s.snapshot, nil
}
func (s *nativeMyFileExpiryTestStore) Close() error {
	s.f.trace = append(s.f.trace, "expiry-close")
	return nil
}

func nativeMyFileExpiryTestService(t *testing.T, remaining time.Duration) (NativeMyFileService, *nativeMyFileFixture, *nativeMyFileExpiryTestStore) {
	t.Helper()
	s, f := nativeMyFileTestService(t, "0")
	f.page.User.EndTime = f.now.Add(remaining)
	f.page.User.SessionTimeout, f.page.User.IDName = 9, "VIP"
	f.page.User.Username, f.page.User.Nickname = "member", "Member"
	rmb, err := legacy.ParseDecimal("0")
	if err != nil {
		t.Fatal(err)
	}
	f.page.User.RMB = rmb
	f.page.User.Days = 0
	f.page.Site.LvlNumer = "-1_starter_1"
	s.Views = NativeMyFilePresentation{ClassAdminsText: &nativePresentationTextClasses{}, HTTPStart: "/", Now: func() time.Time { return f.now }}
	end, err := legacy.CLRBusinessDateTime(f.page.User.EndTime, 2)
	if err != nil {
		t.Fatal(err)
	}
	store := &nativeMyFileExpiryTestStore{f: f, snapshot: auth.NativeMemberIdentityExpirySnapshot{
		SiteID: 1000, UserID: 1001, SessionTimeout: 9, EndTime: &end}}
	s.Expiry = auth.NativeMemberIdentityExpiryService{Store: store, Now: func() (legacy.CLRDateTimeValue, error) {
		f.trace = append(f.trace, "expiry-clock")
		return legacy.CLRBusinessDateTime(f.now, 2)
	}}
	return s, f, store
}

func TestNativeMyFilePostBankExpiryRealServicesOrder(t *testing.T) {
	s, f, store := nativeMyFileExpiryTestService(t, -48*time.Hour)
	before := *f.page.User
	r, err := s.LoadMyFilePage(context.Background(), httptest.NewRequest(http.MethodGet, "/myfile.html?siteid=1000", nil))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"pages", "counts", "bank", "expiry-clock", "expiry-open", "expiry-before", "expiry-clear", "expiry-after", "expiry-close"}
	if !reflect.DeepEqual(f.trace, want) || store.snapshot.EndTime != nil || store.snapshot.SessionTimeout != 0 || *f.page.User != before ||
		r.Status != http.StatusOK || r.View.Member.Identity != "" || r.View.Member.IdentityImage == nil ||
		r.View.Member.IdentityImage.Alt != "\u5df2\u8fc7\u671f-2\u5929" {
		t.Fatalf("post-bank order/state mismatch: %v %#v %#v", f.trace, store.snapshot, r)
	}
}

func TestNativeMyFilePostBankExpiryFutureCrossesBoundary(t *testing.T) {
	s, f, store := nativeMyFileExpiryTestService(t, 48*time.Hour)
	f.onBank = func() { f.now = f.now.Add(72 * time.Hour) }
	r, err := s.LoadMyFilePage(context.Background(), httptest.NewRequest(http.MethodGet, "/myfile.html?siteid=1000", nil))
	if err != nil || store.snapshot.EndTime != nil || r.View.Member.IdentityImage == nil ||
		r.View.Member.IdentityImage.Alt != "\u5df2\u8fc7\u671f-1\u5929" {
		t.Fatalf("post-bank time was not sampled: %#v %#v %v", r, store.snapshot, err)
	}
}

func TestNativeMyFilePostBankExpiryPreflightAndFailure(t *testing.T) {
	for _, stage := range []string{"missing", "clock", "bank", "clear"} {
		t.Run(stage, func(t *testing.T) {
			s, f, store := nativeMyFileExpiryTestService(t, -48*time.Hour)
			switch stage {
			case "missing":
				s.Expiry = nil
			case "clock":
				s.Expiry = auth.NativeMemberIdentityExpiryService{Store: store}
			case "bank":
				f.failAt = "bank"
			case "clear":
				store.failure = "clear"
			}
			r, err := s.LoadMyFilePage(context.Background(), httptest.NewRequest(http.MethodGet, "/myfile.html?siteid=1000", nil))
			if err == nil || r.View.Member.UserID != "" {
				t.Fatalf("failure returned ready view: %#v %v", r, err)
			}
			var progress *NativeMyFileError
			if !errors.As(err, &progress) {
				t.Fatal(err)
			}
			if stage == "missing" || stage == "clock" {
				if !reflect.DeepEqual(f.trace, []string{"pages", "counts"}) {
					t.Fatalf("preflight wrote bank: %v", f.trace)
				}
			}
			if stage == "bank" && !reflect.DeepEqual(f.trace, []string{"pages", "counts", "bank"}) {
				t.Fatalf("expiry ran after failed bank: %v", f.trace)
			}
			if stage == "clear" && (!progress.RetryForbidden || progress.IdentityExpiry == nil || store.snapshot.EndTime == nil) {
				t.Fatalf("partial failure lost: %#v", progress)
			}
		})
	}
}
