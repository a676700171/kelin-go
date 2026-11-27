package httpapp

import (
	"context"
	"errors"
	"math"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// Test callbacks model receipts and sequencing only, not real Count SQL.
type nativeVisitCountFunc func(NativeMemberVisitBinding, NativeMemberCountFrame) (NativeMemberVisitResult, error)

func (f nativeVisitCountFunc) ExecuteNativeMemberCount(_ context.Context, b NativeMemberVisitBinding, frame NativeMemberCountFrame) (NativeMemberVisitResult, error) {
	return f(b, frame)
}

type nativeVisitOnlineFunc func(NativeMemberVisitBinding, repository.NativeMemberOnlineVisitInput) (NativeMemberVisitResult, error)

func (f nativeVisitOnlineFunc) ExecuteNativeMemberOnline(_ context.Context, b NativeMemberVisitBinding, frame repository.NativeMemberOnlineVisitInput) (NativeMemberVisitResult, error) {
	return f(b, frame)
}

func nativeVisitConfirmed(stage string) NativeMemberVisitResult {
	return NativeMemberVisitResult{Returned: true, Receipts: []NativeMemberVisitReceipt{{Stage: stage, Attempted: true, Confirmed: true, Affected: 1}}}
}

func nativeVisitTestFrame(t *testing.T) NativeMemberVisitFrame {
	t.Helper()
	now := time.Date(2026, 11, 15, 21, 0, 0, 0, legacy.Shanghai())
	store, err := NewASPNETSessionStore(time.Hour, func() time.Time { return now }, func() (string, error) { return strings.Repeat("c", 24), nil })
	if err != nil {
		t.Fatal(err)
	}
	session, _, err := store.Open(nil)
	if err != nil {
		t.Fatal(err)
	}
	return NativeMemberVisitFrame{
		SiteID: 1000, UserID: 0, SiteText: legacy.TextFromString("1000"), ClassText: legacy.TextFromString("0"),
		Owner: legacy.TextFromString("owner"), Nickname: legacy.TextFromString("guest12345"), Rule: legacy.TextFromString("0"), Action: legacy.TextFromString("action'quote"),
		URL: legacy.TextFromString("http://reference.example.invalid/waplogin.html"), Referer: legacy.TextFromString("http://ref.example/"),
		Host: legacy.TextFromString("reference.example.invalid"), UA: legacy.TextFromString("fixture-UA"), IP: legacy.TextFromString("127.0.0.1"),
		GUID: legacy.TextFromString("abcdef1521000000"), City: legacy.Text{}, ClassName: legacy.Text{}, Title: legacy.TextFromString("title"),
		FilteredQR: legacy.Text{}, PageClose: legacy.TextFromString("0"), PageDetail: legacy.TextFromString("0"), CloseLogInfo: legacy.TextFromString("1"),
		Session: session, Application: &auth.WAPApplicationState{},
	}
}

func nativeVisitTestExecutor(t *testing.T, count nativeVisitCountFunc, online nativeVisitOnlineFunc) *NativeMemberVisitExecutor {
	t.Helper()
	if count == nil {
		count = func(NativeMemberVisitBinding, NativeMemberCountFrame) (NativeMemberVisitResult, error) {
			return nativeVisitConfirmed("daily"), nil
		}
	}
	if online == nil {
		online = func(NativeMemberVisitBinding, repository.NativeMemberOnlineVisitInput) (NativeMemberVisitResult, error) {
			return nativeVisitConfirmed("online"), nil
		}
	}
	s, err := NewNativeMemberVisitExecutor(NativeMemberVisitBinding{"fixture-server", "fixture-db", "fixture-actor"}, count, online,
		func() time.Time { return time.Date(2026, 11, 15, 21, 0, 0, 0, legacy.Shanghai()) })
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestNativeMemberVisitPhoneLatestSixBitTransform(t *testing.T) {
	for _, tt := range []struct{ input, want string }{
		{"baaaaa", "1"}, {"aaaaab", "1073741824"}, {"ZZZZZZ", "68719476735"}, {"??????", "0"}, {"baaaaaignored", "1"},
		{".aaaaa", "26"}, {"0aaaaa", "27"}, {"-aaaaa", "37"}, {"Aaaaaa", "38"},
	} {
		t.Run(tt.input, func(t *testing.T) {
			got, err := decodeNativeMemberPhone(legacy.TextFromString(tt.input))
			if err != nil || got.String() != tt.want {
				t.Fatalf("%q != %q: %v", got.String(), tt.want, err)
			}
		})
	}
	if _, err := decodeNativeMemberPhone(legacy.TextFromString("short")); err == nil {
		t.Fatal("short phone silently decoded")
	}
}

func TestNativeMemberVisitQueryMissingEmptyAndSessionPrefix(t *testing.T) {
	for _, tt := range []struct {
		name         string
		query        legacy.Text
		header, want string
	}{
		{"missing-falls-back", nil, "header", "1"}, {"empty-no-fallback", legacy.Text{}, "1234567890123", "34567890123"},
		{"short-falls-back-header", legacy.TextFromString("short"), "123", "123"},
		{"unknown-mapping-zero-not-empty", legacy.TextFromString("??????"), "123", "0"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			frame := nativeVisitTestFrame(t)
			frame.QueryK, frame.CallingLine = tt.query, legacy.TextFromString(tt.header)
			frame.Session.SetString("_K", "baaaaa")
			frame.Session.SetString("_QR", "session-qr")
			frame.Application.Set(legacy.TextFromString("KLCOUNT1000"), "7")
			frame.URL = legacy.TextFromString(strings.Repeat("u", 305))
			calls := 0
			s := nativeVisitTestExecutor(t, func(b NativeMemberVisitBinding, input NativeMemberCountFrame) (NativeMemberVisitResult, error) {
				calls++
				if b.Schema != "fixture-db" || input.SiteID != 1000 || input.UserID != 0 || input.Mobile.String() != tt.want ||
					input.OtherPageCount != 7 || len(input.URL) != 300 || input.WelcomeURL.String() != "_QR=session-qr" || len(input.UserStartTime) != 0 || input.GUID.String() != frame.GUID.String() {
					t.Fatalf("wrong source prefix: %#v", input)
				}
				if _, found := frame.Session.GetString("userStartTime"); !found {
					t.Fatal("start not persisted before Count")
				}
				return nativeVisitConfirmed("daily"), nil
			}, func(_ NativeMemberVisitBinding, input repository.NativeMemberOnlineVisitInput) (NativeMemberVisitResult, error) {
				if calls != 1 || input.UserID != 0 || input.Nickname.String() != "guest12345" || input.Action.String() != "action'quote" {
					t.Fatal("online did not retain incoming identity/order")
				}
				value, _, _ := frame.Application.Get(legacy.TextFromString("KLCOUNT1000"))
				if value != "0" {
					t.Fatalf("Count return did not reset to string zero: %#v", value)
				}
				return nativeVisitConfirmed("online"), nil
			})
			if out, err := s.ExecuteVisit(context.Background(), frame); err != nil || !out.Returned || out.RetryForbidden {
				t.Fatalf("complete prefix failed: %#v %v", out, err)
			}
		})
	}
}

func TestNativeMemberVisitCountFailureKeepsPartialPrefix(t *testing.T) {
	frame := nativeVisitTestFrame(t)
	frame.QueryK = legacy.TextFromString("baaaaa")
	frame.FilteredQR = legacy.TextFromString("request-qr")
	frame.Session.SetString("_QR", "old-qr")
	frame.Session.SetString("userStartTime", "old-start")
	frame.Application.Set(legacy.TextFromString("KLCOUNT1000"), int64(9))
	private := errors.New("private database text")
	s := nativeVisitTestExecutor(t, func(_ NativeMemberVisitBinding, in NativeMemberCountFrame) (NativeMemberVisitResult, error) {
		if in.UserStartTime.String() != "old-start" || in.WelcomeURL.String() != "_QR=request-qr" {
			t.Fatal("existing start/request QR lost")
		}
		return NativeMemberVisitResult{Receipts: []NativeMemberVisitReceipt{{Stage: "daily", Attempted: true}}}, private
	}, func(NativeMemberVisitBinding, repository.NativeMemberOnlineVisitInput) (NativeMemberVisitResult, error) {
		t.Fatal("online ran after Count failure")
		return NativeMemberVisitResult{}, nil
	})
	out, err := s.ExecuteVisit(context.Background(), frame)
	if out.Returned || !out.RetryForbidden || !errors.Is(err, private) || strings.Contains(err.Error(), "database text") {
		t.Fatalf("partial/error boundary lost: %#v %v", out, err)
	}
	value, _, _ := frame.Application.Get(legacy.TextFromString("KLCOUNT1000"))
	k, _ := frame.Session.GetString("_K")
	if value != int64(9) || k != "baaaaa" {
		t.Fatal("Count failure rolled back prefix or cleared accumulated pages")
	}
}

func TestNativeMemberVisitAccumulationSerialAndExactClassText(t *testing.T) {
	frame := nativeVisitTestFrame(t)
	frame.ClassText = legacy.TextFromString("00")
	s := nativeVisitTestExecutor(t, func(NativeMemberVisitBinding, NativeMemberCountFrame) (NativeMemberVisitResult, error) {
		t.Error("noncanonical zero class must not select source exact-zero Count")
		return NativeMemberVisitResult{}, nil
	}, nil)
	var wg sync.WaitGroup
	for range 24 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if out, err := s.ExecuteVisit(context.Background(), frame); err != nil || !out.Returned {
				t.Errorf("accumulation: %#v %v", out, err)
			}
		}()
	}
	wg.Wait()
	got, _, _ := frame.Application.Get(legacy.TextFromString("KLCOUNT1000"))
	if got != int64(23) {
		t.Fatalf("first zero or atomic accumulation lost: %#v", got)
	}
	if _, found := frame.Session.GetString("userStartTime"); found {
		t.Fatal("non-count path changed start")
	}
}

func TestNativeMemberVisitDependenciesCloseAndReceiptBoundaries(t *testing.T) {
	frame := nativeVisitTestFrame(t)
	s := nativeVisitTestExecutor(t, nil, nil)
	closed := NativeMemberVisitFrame{PageClose: legacy.TextFromString("1")}
	if out, err := s.ExecuteVisit(context.Background(), closed); err != nil || !out.Returned || len(out.Receipts) != 0 {
		t.Fatalf("closed Visit has effects: %#v %v", out, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if out, err := s.ExecuteVisit(ctx, frame); !errors.Is(err, context.Canceled) || out.RetryForbidden {
		t.Fatal("cancelled Visit ran prefix")
	}
	if _, err := (&NativeMemberVisitExecutor{}).ExecuteVisit(context.Background(), frame); !errors.Is(err, ErrNativeMemberVisitUnavailable) {
		t.Fatal("zero executor did not reject dependencies")
	}
	var missing nativeVisitCountFunc
	if _, err := NewNativeMemberVisitExecutor(s.binding, missing, s.online, s.now); !errors.Is(err, ErrNativeMemberVisitUnavailable) {
		t.Fatal("typed nil Count accepted")
	}
	for _, value := range []any{true, "bad-number"} {
		frame.ClassID, frame.ClassText = 9, legacy.TextFromString("9")
		frame.Application.Set(legacy.TextFromString("KLCOUNT1000"), value)
		if out, err := s.ExecuteVisit(context.Background(), frame); err == nil || out.Returned || out.RetryForbidden {
			t.Fatalf("invalid counter fabricated success: %#v %#v %v", value, out, err)
		}
	}
	frame.Application.Set(legacy.TextFromString("KLCOUNT1000"), int64(math.MaxInt64))
	if out, err := s.ExecuteVisit(context.Background(), frame); err != nil || !out.Returned {
		t.Fatalf("source unchecked counter addition failed: %#v %v", out, err)
	}
	if value, _, _ := frame.Application.Get(legacy.TextFromString("KLCOUNT1000")); value != int64(math.MinInt64) {
		t.Fatalf("unchecked signed Int64 wrap lost: %#v", value)
	}
	for _, ack := range []NativeMemberVisitResult{
		{Returned: true}, {Returned: true, Receipts: []NativeMemberVisitReceipt{{Stage: "online", Attempted: true}}},
		{Returned: true, Receipts: []NativeMemberVisitReceipt{{Stage: "online", Confirmed: true}}},
	} {
		frame = nativeVisitTestFrame(t)
		bad := nativeVisitTestExecutor(t, nil, func(NativeMemberVisitBinding, repository.NativeMemberOnlineVisitInput) (NativeMemberVisitResult, error) {
			return ack, nil
		})
		if out, err := bad.ExecuteVisit(context.Background(), frame); !errors.Is(err, ErrNativeMemberVisitUnconfirmed) || out.Returned || !out.RetryForbidden {
			t.Fatalf("bad online receipt accepted: %#v %v", out, err)
		}
	}
	// Source Count may return after its own Close or a suppressed detail error;
	// it must never accept an unsuppressed unconfirmed write as completion.
	for _, tt := range []struct {
		ack  NativeMemberVisitResult
		want bool
	}{
		{NativeMemberVisitResult{Returned: true}, true},
		{NativeMemberVisitResult{Returned: true, Receipts: []NativeMemberVisitReceipt{{Stage: "detail", Attempted: true, Suppressed: true}}}, true},
		{NativeMemberVisitResult{Returned: true, Receipts: []NativeMemberVisitReceipt{{Stage: "daily", Attempted: true}}}, false},
	} {
		if got := nativeMemberVisitReturned(tt.ack, false); got != tt.want {
			t.Fatalf("Count completion: %#v = %v", tt.ack, got)
		}
	}
}

func TestNativeMemberVisitOnlineAdapterUsesRealRepositoryAndBinding(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	binding := NativeMemberVisitBinding{"fixture-server", "fixture-db", "fixture-actor"}
	a := NativeMemberOnlineAdapter{Storage: repository.NativeMemberOnlineVisitRepository{
		DB: db, Timeout: time.Second, Binding: repository.NativeMemberOnlineVisitBinding{ServerUUID: binding.ServerUUID, Schema: binding.Schema, Actor: binding.Actor},
	}}
	wrong := binding
	wrong.Actor = "another-actor"
	if _, err := a.ExecuteNativeMemberOnline(context.Background(), wrong, repository.NativeMemberOnlineVisitInput{}); !errors.Is(err, ErrNativeMemberVisitUnavailable) {
		t.Fatal("cross-actor binding accepted")
	}
	frame := nativeVisitTestFrame(t)
	input := repository.NativeMemberOnlineVisitInput{SiteID: 1000, IP: frame.IP, Owner: frame.Owner, Nickname: frame.Nickname,
		Action: frame.Action, LevelRegular: frame.Rule, CloseLogInfo: frame.CloseLogInfo}
	private := errors.New("mock guard unavailable")
	mock.ExpectQuery("SELECT @@server_uuid,DATABASE").WillReturnError(private)
	got, err := a.ExecuteNativeMemberOnline(context.Background(), binding, input)
	if !errors.Is(err, private) || got.Returned || got.RetryForbidden || got.Stage != "binding/table guard" {
		t.Fatalf("actual repository failure lost: %#v %v", got, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
