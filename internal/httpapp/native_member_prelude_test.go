package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

type nativeCommonTestStore struct {
	stages        []string
	before, after []legacy.Text
	fail          string
}

func (s *nativeCommonTestStore) receipt(stage string) (NativeMemberCommonReceipt, error) {
	s.stages = append(s.stages, stage)
	receipt := NativeMemberCommonReceipt{Stage: stage, Attempted: true, Affected: 1, Confirmed: stage != s.fail}
	if stage == s.fail {
		return receipt, errors.New("controlled effect failure")
	}
	return receipt, nil
}
func (s *nativeCommonTestStore) ApplyMedal(_ context.Context, _ NativeMemberCommonBinding, _, _ int64, before, after legacy.Text, stage string) (NativeMemberCommonReceipt, error) {
	s.before = append(s.before, slices.Clone(before))
	s.after = append(s.after, slices.Clone(after))
	return s.receipt(stage)
}
func (s *nativeCommonTestStore) IncrementClass(context.Context, NativeMemberCommonBinding, int64, int64) (NativeMemberCommonReceipt, error) {
	return s.receipt("class-hits")
}
func (s *nativeCommonTestStore) DeleteOnline(context.Context, NativeMemberCommonBinding, *legacy.WAPDelOnlineParameters) (NativeMemberCommonReceipt, error) {
	return s.receipt("del-online")
}
func nativeCommonTestPrelude(store *nativeCommonTestStore) *NativeMemberPreludeExecutor {
	return &NativeMemberPreludeExecutor{Binding: NativeMemberCommonBinding{"server", "owned", "actor"}, Store: store, IndexOf: func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil }}
}
func nativeMedalVersion() legacy.Text {
	version := make([]string, 68)
	version[0], version[1], version[2] = "1", "0", "invalid"
	version[42], version[43], version[44], version[45] = "0,10", "bronze,gold", "0,10", "small,big"
	return legacy.TextFromString(strings.Join(version, "|"))
}
func TestNativeMemberGUIDExistingAndGenerated(t *testing.T) {
	now := time.Date(2026, 11, 15, 10, 20, 30, 450000000, legacy.Shanghai())
	existing, err := PlanNativeMemberGUID(legacy.TextFromString("abcdefghijklmnopREST"), now)
	if err != nil || existing.Value.String() != "abcdefghijklmnop" || existing.Cookie != "" {
		t.Fatalf("existing=%+v err=%v", existing, err)
	}
	generated, err := PlanNativeMemberGUID(nil, now)
	if err != nil || len(generated.Value) != 16 || !strings.HasSuffix(generated.Value.String(), "1510203045") {
		t.Fatalf("generated=%+v err=%v", generated, err)
	}
	response := httptest.NewRecorder()
	response.Header().Add("Set-Cookie", generated.Cookie)
	cookies := response.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != "GUID" || cookies[0].Path != "/" || cookies[0].Expires.Year() != 2027 {
		t.Fatal("missing one-year GUID cookie")
	}
}
func TestNativeMemberMedalThresholdsAndBadConfiguration(t *testing.T) {
	for _, test := range []struct {
		thresholds, images string
		score              int64
		want               string
	}{{"0,10", "a,b", 10, "a"}, {"0,10", "a,b", 11, "b"}, {"bad,10", "a,b", 11, "b"}, {"0,bad", "a,b", 11, ""}, {"0,2147483648", "a,b", 100, ""}, {"0,10", "a", 11, ""}} {
		got := selectNativeMemberMedal(legacy.TextFromString(test.thresholds), legacy.TextFromString(test.images), test.score)
		if got.String() != test.want {
			t.Fatalf("%+v got=%q", test, got.String())
		}
	}
}
func TestNativeMemberMedalIndependentStagesRetainPartialMemory(t *testing.T) {
	for _, failure := range []string{"money-medal", "experience-medal", ""} {
		store := &nativeCommonTestStore{fail: failure}
		executor := nativeCommonTestPrelude(store)
		out, err := executor.ExecuteAutoMedals(context.Background(), NativeMemberMedalFrame{SiteID: 1000, UserID: 1001, Money: 11, Expr: 11, MoneyName: legacy.TextFromString("old"), Version: nativeMedalVersion()})
		want := "old|gold|big"
		if failure == "money-medal" {
			want = "old|gold"
		}
		if out.MoneyName.String() != want || (err != nil) != (failure != "") || !out.RetryForbidden {
			t.Fatalf("fail=%q out=%+v err=%v", failure, out, err)
		}
		if failure == "money-medal" && len(store.stages) != 1 {
			t.Fatal("second medal ran after first failure")
		}
		if len(store.before) > 1 && store.before[1].String() != "old|gold" {
			t.Fatal("second stage ignored updated first medal")
		}
	}
}
func TestNativeMemberMedalRawCandidateDeduplication(t *testing.T) {
	store := &nativeCommonTestStore{}
	executor := nativeCommonTestPrelude(store)
	out, err := executor.ExecuteAutoMedals(context.Background(), NativeMemberMedalFrame{SiteID: 1000, UserID: 1001, Money: 11, Expr: 11, MoneyName: legacy.TextFromString("gold|big"), Version: nativeMedalVersion()})
	if err != nil || len(store.stages) != 0 || out.MoneyName.String() != "gold|big" {
		t.Fatal("existing medal duplicated")
	}
}
func TestNativeMemberClassTailSameCatchAndNoThrottle(t *testing.T) {
	for _, failure := range []string{"class-hits", "del-online", ""} {
		store := &nativeCommonTestStore{fail: failure}
		executor := nativeCommonTestPrelude(store)
		frame := NativeMemberClassTailFrame{SiteID: 1000, ClassModelID: 7, SiteText: legacy.TextFromString("1000"), ClassText: legacy.TextFromString("0"), PathInfo: legacy.TextFromString("/wapindex.html"), Interval: legacy.TextFromString("20")}
		out, err := executor.ExecuteClassTail(context.Background(), frame)
		if err != nil || (len(out.Diagnostics) != 0) != (failure != "") {
			t.Fatalf("out=%+v err=%v", out, err)
		}
		if failure == "class-hits" && !slices.Equal(store.stages, []string{"class-hits"}) {
			t.Fatal("class failure did not skip DelOnline")
		}
		if failure == "" {
			_, err = executor.ExecuteClassTail(context.Background(), frame)
			if err != nil || len(store.stages) != 4 {
				t.Fatal("unexpected Session/cache throttling")
			}
		}
	}
	store := &nativeCommonTestStore{}
	executor := nativeCommonTestPrelude(store)
	_, err := executor.ExecuteClassTail(context.Background(), NativeMemberClassTailFrame{SiteID: 1000, ClassModelID: 7, SiteText: legacy.TextFromString("1000"), ClassText: legacy.TextFromString("00"), PathInfo: legacy.TextFromString("wapindex.html"), Interval: legacy.TextFromString("20")})
	if err != nil || len(store.stages) != 0 {
		t.Fatal("IndexOf zero/exact class text lost")
	}
}
func TestNativeMemberCheckInputConfiguredTokens(t *testing.T) {
	r := httptest.NewRequest("GET", "http://example.test/", nil)
	r.AddCookie(&http.Cookie{Name: "x", Value: "prefixDELETE"})
	blocked, err := nativeMemberCheckInput(r, legacy.RequestValues{}, legacy.TextFromString("delete"))
	if err != nil || !blocked {
		t.Fatal("cookie lower check missing")
	}
	blocked, err = nativeMemberCheckInput(r, legacy.RequestValues{}, legacy.TextFromString("DELETE"))
	if err != nil || blocked {
		t.Fatal("configured tokens must not be lowercased")
	}
}
func TestNativeMemberPagesCommonOrderingAndVisitFrame(t *testing.T) {
	s, f, _, session := nativePageTestSource(t)
	store := &nativeCommonTestStore{}
	s.Prelude = nativeCommonTestPrelude(store)
	s.Application = &auth.WAPApplicationState{}
	s.Settings = nativePageTestSettings(t, map[string]string{"KL_DelOnlineTime": "20"})
	f.envelope.site.Version = nativeMedalVersion().String()
	f.profile.Money, f.profile.Expr = 11, 11
	r, values := nativePageRequest(t, frontend.GeneralLoginPath, true, "&_K=&_QR=scan")
	r.AddCookie(&http.Cookie{Name: "GUID", Value: "abcdefghijklmnop"})
	login, err := s.PrepareNativeMemberLoginPage(context.Background(), r, values, session)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(store.stages, []string{"money-medal", "experience-medal", "del-online"}) || login.VisitFrame == nil {
		t.Fatalf("stages=%v frame=%+v", store.stages, login.VisitFrame)
	}
	frame := login.VisitFrame
	if frame.UserID != 1001 || frame.Nickname.String() != f.profile.Nickname || frame.Session != session || frame.Application != s.Application || frame.GUID.String() != "abcdefghijklmnop" || frame.QueryK == nil || len(frame.QueryK) != 0 || frame.FilteredQR.String() != "scan" {
		t.Fatalf("frame=%+v", frame)
	}
	if f.profile.MoneyName != "" {
		t.Fatal("profile reader snapshot mutated")
	}
}
