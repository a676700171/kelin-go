package httpapp

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// These model operation boundaries; real parameterized SQL has separate
// repository tests. There is no production fixed-success Count implementation.
type nativeCountFixture struct {
	trace     []string
	row       *repository.NativeMemberCountDailyRecord
	saved     repository.NativeMemberCountDaily
	detail    repository.NativeMemberCountDetail
	first     bool
	pages     int64
	fail      string
	detailErr error
	closed    bool
}

func (f *nativeCountFixture) OpenNativeMemberCount(_ context.Context, b repository.NativeMemberCountBinding) (repository.NativeMemberCountOperation, error) {
	f.trace = append(f.trace, "open")
	if b.Schema != "owned" {
		return nil, errors.New("wrong binding")
	}
	return f, nil
}
func (f *nativeCountFixture) ReadDaily(site, types int64) (*repository.NativeMemberCountDailyRecord, repository.NativeMemberCountReceipt, error) {
	f.trace = append(f.trace, "read")
	if site != 1000 || types != 0 {
		return nil, repository.NativeMemberCountReceipt{}, errors.New("wrong daily scope")
	}
	return f.row, repository.NativeMemberCountReceipt{Stage: "cleanup", Attempted: true, Confirmed: true}, nil
}
func (f *nativeCountFixture) SaveDaily(_ *repository.NativeMemberCountDailyRecord, row repository.NativeMemberCountDaily) (int64, repository.NativeMemberCountReceipt, error) {
	f.trace = append(f.trace, "save")
	f.saved = row
	r := repository.NativeMemberCountReceipt{Stage: "save", Attempted: true, Confirmed: f.fail != "save", Affected: 1}
	if f.fail == "save" {
		return 0, r, errors.New("private save error")
	}
	return 7, r, nil
}
func (f *nativeCountFixture) AddSiteTotals(owner legacy.Text, pages int64, first bool) (repository.NativeMemberCountReceipt, error) {
	f.trace = append(f.trace, "totals")
	f.first, f.pages = first, pages
	r := repository.NativeMemberCountReceipt{Stage: "totals", Attempted: true, Confirmed: f.fail != "totals", Affected: 1}
	if owner.String() != "owner" {
		return r, errors.New("wrong owner")
	}
	if f.fail == "totals" {
		return r, errors.New("private totals error")
	}
	return r, nil
}
func (f *nativeCountFixture) InsertDetail(row repository.NativeMemberCountDetail) (repository.NativeMemberCountReceipt, error) {
	f.trace = append(f.trace, "detail")
	f.detail = row
	return repository.NativeMemberCountReceipt{Stage: "detail", Attempted: true, Confirmed: f.detailErr == nil, Affected: 1}, f.detailErr
}
func (f *nativeCountFixture) Close() error {
	f.trace = append(f.trace, "close")
	f.closed = true
	if f.fail == "close" {
		return errors.New("close error")
	}
	return nil
}

func nativeCountServiceTest(t *testing.T, close, detail string) (*NativeMemberCountService, *nativeCountFixture, NativeMemberCountFrame) {
	t.Helper()
	settings, err := legacy.NewAppSettings(map[string]*string{"KL_VisiteCount_Close": &close, "KL_VisiteCount_Detail": &detail})
	if err != nil {
		t.Fatal(err)
	}
	f := &nativeCountFixture{}
	matching := auth.WAPCultureSteps{IndexOf: func(s, v legacy.Text) (int, error) { return strings.Index(s.String(), v.String()), nil }, StartsWith: func(s, v legacy.Text) (bool, error) { return strings.HasPrefix(s.String(), v.String()), nil }}
	s, err := NewNativeMemberCountService(f, NativeMemberVisitBinding{"server", "owned", "actor"}, settings, matching, func() time.Time { return time.Date(2026, 11, 15, 21, 0, 0, 0, legacy.Shanghai()) })
	if err != nil {
		t.Fatal(err)
	}
	frame := NativeMemberCountFrame{SiteID: 1000, UserID: 0, Owner: legacy.TextFromString("owner"), URL: legacy.TextFromString("http://reference.example.invalid/waplogin.html"), WelcomeURL: legacy.Text{}, UA: legacy.Text{}, IP: legacy.TextFromString("127.0.0.1"), UserStartTime: legacy.Text{}, Host: legacy.TextFromString("reference.example.invalid"), Mobile: legacy.Text{}, GUID: legacy.TextFromString("0000000000000000"), City: legacy.Text{}, ClassName: legacy.Text{}, Title: legacy.Text{}}
	return s, f, frame
}

func TestNativeMemberCountServiceCompleteLatestClassificationAndDetail(t *testing.T) {
	s, f, frame := nativeCountServiceTest(t, "0", "1")
	frame.OtherPageCount = 3
	frame.UserID = 1001
	frame.WelcomeURL = legacy.TextFromString("http://google.test/soso/baidu/sogou/yahoo/bing/youdao/gougou")
	frame.City = legacy.TextFromString("\u5317\u4eac\u4e0a\u6d77\u5e7f\u5dde\u6df1\u5733\u7535\u4fe1\u79fb\u52a8\u8054\u901a\u94c1\u901a\u7f51\u901a")
	frame.UA = legacy.TextFromString("Chrome Safari QQ UC window")
	frame.ClassName = legacy.TextFromString(strings.Repeat("x", 60))
	frame.Title = legacy.TextFromString(strings.Repeat("y", 60))
	out, err := s.ExecuteNativeMemberCount(context.Background(), s.binding, frame)
	if err != nil || !out.Returned || out.RetryForbidden {
		t.Fatalf("Count completion: %#v %v", out, err)
	}
	if !slices.Equal(f.trace, []string{"open", "read", "save", "totals", "detail", "close"}) {
		t.Fatalf("source order: %#v", f.trace)
	}
	if f.saved.Counters[0] != 4 || f.saved.Counters[1] != 1 || f.saved.Counters[2] != 1 || f.saved.Counters[3] != 1 || !f.first || f.pages != 4 {
		t.Fatal("PV/first UV/VV/IP/totals wrong")
	}
	for n := 4; n <= 19; n++ {
		if f.saved.Counters[n] != 1 {
			t.Fatalf("independent category %d missing", n)
		}
	}
	for n := 20; n < 25; n++ {
		if f.saved.Counters[n] != 0 {
			t.Fatalf("browser else-if order changed: %d", n)
		}
	}
	if f.detail.Search.String() != "\u72d7\u72d7" || f.detail.Browser.String() != "safari" || f.detail.Network.String() != "\u7f51\u901a" || f.detail.From.String() != "\u641c\u7d22\u5f15\u64ce" || f.detail.BookID != 7 || f.detail.UserID != 1001 || len(f.detail.ClassName) != 50 || len(f.detail.Title) != 50 || f.detail.GUID.String() != frame.GUID.String() {
		t.Fatalf("full detail: %#v", f.detail)
	}
	if s.state.bookID != 0 || s.state.search != "\u5176\u5b83" || s.state.ip["1000"] == "" {
		t.Fatal("classification reset incorrectly cleared IP cache")
	}
}

func TestNativeMemberCountServiceExistingMinuteComponentAndIPState(t *testing.T) {
	for _, tt := range []struct {
		start string
		vv    int64
	}{{"2026/11/15 19:25:00", 5}, {"2026/11/15 20:29:00", 1}, {"2026/11/15 21:05:00", 0}, {"not-a-date", 0}} {
		t.Run(tt.start, func(t *testing.T) {
			s, f, frame := nativeCountServiceTest(t, "0", "0")
			frame.UserStartTime = legacy.TextFromString(tt.start)
			for range 2 {
				if out, err := s.ExecuteNativeMemberCount(context.Background(), s.binding, frame); err != nil || !out.Returned {
					t.Fatal(err)
				}
			}
			if f.saved.Counters[1] != 0 || f.saved.Counters[2] != tt.vv || f.saved.Counters[3] != 0 || f.first || f.pages != 1 {
				t.Fatalf("TimeSpan.Minutes/IP domain: %#v", f.saved)
			}
			if frame.UserStartTime.String() != tt.start {
				t.Fatal("source local start update changed request or Session")
			}
			if strings.Contains(strings.Join(f.trace, ","), "detail") {
				t.Fatal("Count.Detail=0 inserted detail")
			}
		})
	}
}

func TestNativeMemberCountServicePartialStateAndDetailCatch(t *testing.T) {
	for _, failure := range []string{"save", "totals", "ordinary-detail", "repair-detail", "unconfirmed-detail", "close"} {
		t.Run(failure, func(t *testing.T) {
			s, f, frame := nativeCountServiceTest(t, "0", "1")
			frame.WelcomeURL = legacy.TextFromString("google")
			frame.UA = legacy.TextFromString("safari")
			switch failure {
			case "ordinary-detail":
				f.detailErr = &repository.NativeMemberCountDetailError{Cause: errors.New("ordinary insert error")}
			case "repair-detail":
				f.detailErr = &repository.NativeMemberCountDetailError{RepairRequired: true, Cause: errors.New("unknown classname")}
			case "unconfirmed-detail":
				f.detailErr = repository.ErrNativeMemberCountUnconfirmed
			default:
				f.fail = failure
			}
			out, err := s.ExecuteNativeMemberCount(context.Background(), s.binding, frame)
			if failure == "ordinary-detail" {
				if err != nil || !out.Returned || out.RetryForbidden {
					t.Fatalf("source catch no longer returns: %#v %v", out, err)
				}
				found := false
				for _, r := range out.Receipts {
					found = found || r.Suppressed
				}
				if !found || s.state.bookID != 0 {
					t.Fatal("suppressed write receipt/reset missing")
				}
				return
			}
			if err == nil || out.Returned || !out.RetryForbidden {
				t.Fatalf("partial stage hidden: %#v %v", out, err)
			}
			if !f.closed || s.state.ip["1000"] == "" {
				t.Fatal("connection not closed or process IP side effect rolled back")
			}
			if failure != "close" && s.state.search != "\u8c37\u6b4c" {
				t.Fatal("failed source path unexpectedly reset classification")
			}
			if failure == "repair-detail" && !errors.Is(err, repository.ErrNativeMemberCountRepairUnavailable) {
				t.Fatal("unapproved Form_List repair hidden")
			}
			if failure == "save" && strings.Contains(strings.Join(f.trace, ","), "totals") {
				t.Fatal("totals ran after failed daily save")
			}
		})
	}
}

func TestNativeMemberCountServiceSourcePriorityAndProvinceRules(t *testing.T) {
	for _, tt := range []struct{ mobile, welcome, city, from, city1, city2 string }{
		{"12345678901", "", "", "\u4fe1\u606f\u4e0b\u884c", "\u5176\u5b83", "\u5176\u5b83"},
		{"", "", "\u5185\u8499\u53e4\u7701\u547c\u548c\u6d69\u7279\u5e02 \u7535\u4fe1", "\u76f4\u63a5\u8bbf\u95ee", "\u5185\u8499", "\u547c\u548c\u6d69\u7279"},
		{"", "_QR=google", "", "\u4e8c\u7ef4\u7801", "\u5176\u5b83", "\u5176\u5b83"},
		{"", "http://reference.example.invalid/home", "", "\u5916\u90e8\u94fe\u63a5", "\u5176\u5b83", "\u5176\u5b83"},
	} {
		s, f, frame := nativeCountServiceTest(t, "0", "1")
		frame.Mobile = legacy.TextFromString(tt.mobile)
		frame.WelcomeURL = legacy.TextFromString(tt.welcome)
		frame.City = legacy.TextFromString(tt.city)
		if _, err := s.ExecuteNativeMemberCount(context.Background(), s.binding, frame); err != nil {
			t.Fatal(err)
		}
		if f.detail.From.String() != tt.from || f.detail.City1.String() != tt.city1 || f.detail.City2.String() != tt.city2 {
			t.Fatalf("priority/province source changed: %#v", f.detail)
		}
	}
}

func TestNativeMemberCountServiceClosedBindingAndVisitIntegration(t *testing.T) {
	s, f, frame := nativeCountServiceTest(t, "1", "1")
	if out, err := s.ExecuteNativeMemberCount(context.Background(), s.binding, NativeMemberCountFrame{}); err != nil || !out.Returned || len(f.trace) != 0 {
		t.Fatal("Count.Close=1 touched database/state")
	}
	wrong := s.binding
	wrong.Actor = "other"
	if _, err := s.ExecuteNativeMemberCount(context.Background(), wrong, frame); err == nil {
		t.Fatal("cross-actor Count accepted")
	}
	s, f, frame = nativeCountServiceTest(t, "0", "0")
	visitFrame := nativeVisitTestFrame(t)
	visitFrame.Application.Set(legacy.TextFromString("KLCOUNT1000"), int64(3))
	visitFrame.GUID = frame.GUID
	visit, err := NewNativeMemberVisitExecutor(s.binding, s, nativeVisitOnlineFunc(func(_ NativeMemberVisitBinding, in repository.NativeMemberOnlineVisitInput) (NativeMemberVisitResult, error) {
		if in.UserID != 0 || f.saved.Counters[0] != 4 || !f.closed {
			t.Error("online ran before real Count service or changed incoming identity")
		}
		value, _, _ := visitFrame.Application.Get(legacy.TextFromString("KLCOUNT1000"))
		if value != "0" {
			t.Error("Application not reset after Count")
		}
		return nativeVisitConfirmed("online"), nil
	}), s.now)
	if err != nil {
		t.Fatal(err)
	}
	if out, err := visit.ExecuteVisit(context.Background(), visitFrame); err != nil || !out.Returned {
		t.Fatalf("Count service/Visit: %#v %v", out, err)
	}
}
