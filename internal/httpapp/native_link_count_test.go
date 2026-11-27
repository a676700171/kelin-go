package httpapp

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// This fixture checks service call order and process-static behavior only.
// Real SQL/CAS/identity/readback tests live in repository/native_link_count_test.
type nativeLinkCountFixture struct {
	rows                   map[int64]repository.NativeMemberCountDaily
	readTypes, detailTypes []int64
	saved                  []repository.NativeMemberCountDaily
	detail                 []repository.NativeMemberCountDetail
	trace                  []string
	currentType            int64
	detailErr              error
	fail                   string
	closed                 int
}

func (f *nativeLinkCountFixture) OpenNativeMemberCount(_ context.Context, b repository.NativeMemberCountBinding) (repository.NativeMemberCountOperation, error) {
	f.trace = append(f.trace, "open")
	if b.Schema != "owned" {
		return nil, errors.New("test binding mismatch")
	}
	return f, nil
}
func (f *nativeLinkCountFixture) ReadDaily(site, types int64) (*repository.NativeMemberCountDailyRecord, repository.NativeMemberCountReceipt, error) {
	f.trace = append(f.trace, fmt.Sprint("read:", types))
	f.readTypes = append(f.readTypes, types)
	f.currentType = types
	if site != 1000 {
		return nil, repository.NativeMemberCountReceipt{}, errors.New("test site mismatch")
	}
	r := repository.NativeMemberCountReceipt{Stage: "cleanup", Attempted: true, Confirmed: true}
	if row, ok := f.rows[types]; ok {
		return &repository.NativeMemberCountDailyRecord{Model: row}, r, nil
	}
	return nil, r, nil
}
func (f *nativeLinkCountFixture) SaveDaily(_ *repository.NativeMemberCountDailyRecord, row repository.NativeMemberCountDaily) (int64, repository.NativeMemberCountReceipt, error) {
	f.trace = append(f.trace, fmt.Sprint("save:", row.Types))
	f.saved = append(f.saved, row)
	r := repository.NativeMemberCountReceipt{Stage: "save", Attempted: true, Confirmed: f.fail != "save", Affected: 1}
	if f.fail == "save" {
		return 0, r, errors.New("injected daily save failure")
	}
	if row.Types != f.currentType || row.SiteID != 1000 {
		return 0, r, errors.New("test daily type changed")
	}
	if row.ID == 0 {
		row.ID = 100 + row.Types
	}
	f.rows[row.Types] = row
	return row.ID, r, nil
}
func (f *nativeLinkCountFixture) AddSiteTotals(owner legacy.Text, pages int64, first bool) (repository.NativeMemberCountReceipt, error) {
	f.trace = append(f.trace, "totals:"+owner.String())
	r := repository.NativeMemberCountReceipt{Stage: "totals", Attempted: true, Confirmed: f.fail != "totals", Affected: 1}
	if pages != 1 || owner.String() != "wap" && owner.String() != "owner" {
		return r, errors.New("test totals input changed")
	}
	if f.fail == "totals" {
		return r, errors.New("injected totals failure")
	}
	return r, nil
}
func (f *nativeLinkCountFixture) InsertDetail(row repository.NativeMemberCountDetail) (repository.NativeMemberCountReceipt, error) {
	f.trace = append(f.trace, fmt.Sprint("detail:", row.Types))
	f.detailTypes = append(f.detailTypes, row.Types)
	f.detail = append(f.detail, row)
	return repository.NativeMemberCountReceipt{Stage: "detail", Attempted: true, Confirmed: f.detailErr == nil, Affected: 1}, f.detailErr
}
func (f *nativeLinkCountFixture) Close() error {
	f.trace = append(f.trace, "close")
	f.closed++
	return nil
}

func nativeLinkCountServiceTest(t *testing.T, close, detail string) (*NativeMemberCountService, *nativeLinkCountFixture, NativeLinkCountFrame) {
	t.Helper()
	service, _, member := nativeCountServiceTest(t, close, detail)
	f := &nativeLinkCountFixture{rows: make(map[int64]repository.NativeMemberCountDaily)}
	service.store = f
	return service, f, NativeLinkCountFrame{SiteID: member.SiteID, LinkID: 73, ClassID: 8,
		URL: member.URL, WelcomeURL: member.WelcomeURL, UA: member.UA, IP: member.IP, UserStartTime: member.UserStartTime,
		Host: member.Host, Mobile: member.Mobile, GUID: member.GUID, City: member.City, Title: legacy.TextFromString("link title")}
}

func TestNativeLinkCountLatestTypesDailyDetailAndGourlConstants(t *testing.T) {
	s, f, frame := nativeLinkCountServiceTest(t, "0", "1")
	frame.URL, frame.WelcomeURL, frame.UA = legacy.TextFromString(strings.Repeat("u", 320)), legacy.TextFromString(strings.Repeat("r", 320)), legacy.TextFromString(strings.Repeat("a", 120))
	frame.Title = legacy.TextFromString(strings.Repeat("t", 60))
	out, err := s.ExecuteNativeLinkCount(context.Background(), s.binding, frame)
	if err != nil || !out.Returned || out.RetryForbidden {
		t.Fatal("typed link Count did not return normally", err)
	}
	if !slices.Equal(f.trace, []string{"open", "read:73", "save:73", "totals:wap", "detail:73", "close"}) || len(f.detail) != 1 {
		t.Fatal("link Count order/types differ")
	}
	daily, detail := f.rows[73], f.detail[0]
	if daily.Types != 73 || daily.Counters[0] != 1 || daily.Counters[1] != 1 || daily.Counters[2] != 1 || daily.Counters[3] != 1 || detail.Types != 73 || detail.BookID != 173 || detail.UserID != 0 || detail.ClassName.String() != "8" || len(detail.Title) != 50 || len(detail.URL) != 300 || len(detail.WelcomeURL) != 300 || len(detail.UA) != 100 {
		t.Fatal("gourl 17arg mapping/daily/detail incomplete")
	}
	if s.state.ip["1000"] != "127.0.0.1.73" || s.state.bookID != 0 {
		t.Fatal("link process needle or classification reset differs")
	}
}

func TestNativeLinkCountSameProcessMemberZeroAndPositiveLinkTypes(t *testing.T) {
	s, f, frame := nativeLinkCountServiceTest(t, "0", "1")
	_, _, member := nativeCountServiceTest(t, "0", "1")
	for _, types := range []int64{0, 73, 74, 73, 0} {
		var out NativeMemberVisitResult
		var err error
		if types == 0 {
			out, err = s.ExecuteNativeMemberCount(context.Background(), s.binding, member)
		} else {
			frame.LinkID = types
			out, err = s.ExecuteNativeLinkCount(context.Background(), s.binding, frame)
		}
		if err != nil || !out.Returned {
			t.Fatal("shared member/link process Count failed", err)
		}
	}
	if !slices.Equal(f.readTypes, []int64{0, 73, 74, 73, 0}) || !slices.Equal(f.detailTypes, f.readTypes) {
		t.Fatal("types dropped in daily/detail path")
	}
	if f.rows[0].Counters[0] != 2 || f.rows[0].Counters[3] != 1 || f.rows[73].Counters[0] != 2 || f.rows[73].Counters[3] != 1 || f.rows[74].Counters[3] != 1 {
		t.Fatal("member0/linkIP domains conflated")
	}
	if s.state.ip["1000"] != "127.0.0.1.0"+"127.0.0.1.73"+"127.0.0.1.74" {
		t.Fatal("source site-keyed concatenation changed")
	}
}

func TestNativeLinkCountSourceSubstringIPAndWeatherDayReset(t *testing.T) {
	s, f, frame := nativeLinkCountServiceTest(t, "0", "0")
	for _, id := range []int64{73, 7} {
		frame.LinkID = id
		if _, err := s.ExecuteNativeLinkCount(context.Background(), s.binding, frame); err != nil {
			t.Fatal(err)
		}
	}
	// The original IPArray contains/append has no delimiter: ".73" already
	// contains the ".7" needle. Do not replace it with a corrected set.
	if f.rows[7].Counters[3] != 0 {
		t.Fatal("source substring collision silently fixed")
	}
	now := s.now()
	s.now = func() time.Time { return now.Add(24 * time.Hour) }
	if _, err := s.ExecuteNativeLinkCount(context.Background(), s.binding, frame); err != nil {
		t.Fatal(err)
	}
	if f.rows[7].Counters[3] != 1 || s.state.ip["1000"] != "127.0.0.1.7" {
		t.Fatal("day reset omitted link domain")
	}
}

func TestNativeLinkCountDetailFailureAndRepairRetainTypedPrefix(t *testing.T) {
	for _, kind := range []string{"ordinary", "repair", "unconfirmed", "save", "totals"} {
		t.Run(kind, func(t *testing.T) {
			s, f, frame := nativeLinkCountServiceTest(t, "0", "1")
			frame.WelcomeURL = legacy.TextFromString("google")
			switch kind {
			case "ordinary":
				f.detailErr = &repository.NativeMemberCountDetailError{Cause: errors.New("detail insert rejected")}
			case "repair":
				f.detailErr = &repository.NativeMemberCountDetailError{RepairRequired: true, Cause: errors.New("unknown classname")}
			case "unconfirmed":
				f.detailErr = repository.ErrNativeMemberCountUnconfirmed
			default:
				f.fail = kind
			}
			out, err := s.ExecuteNativeLinkCount(context.Background(), s.binding, frame)
			if kind == "ordinary" {
				if err != nil || !out.Returned || !out.Receipts[len(out.Receipts)-1].Suppressed || s.state.bookID != 0 {
					t.Fatal("ordinary detail suppression/reset changed")
				}
			} else {
				if err == nil || out.Returned || !out.RetryForbidden || s.state.search == "其它" {
					t.Fatal("typed partial prefix was hidden/reset")
				}
				if kind == "repair" && !errors.Is(err, repository.ErrNativeMemberCountRepairUnavailable) {
					t.Fatal("Form_List repair silently authorized")
				}
			}
			if f.closed != 1 || s.state.ip["1000"] != "127.0.0.1.73" || f.saved[0].Types != 73 {
				t.Fatal("failed Count lost cache/type/close prefix")
			}
			if len(f.detail) > 0 && (f.detail[0].Types != 73 || f.detail[0].UserID != 0) {
				t.Fatal("error detail not in link scope")
			}
		})
	}
}

func TestNativeLinkCountInvalidScopeBindingAndMemberEntryUnchanged(t *testing.T) {
	for _, kind := range []string{"zero", "negative", "class", "site", "binding", "cancel"} {
		t.Run(kind, func(t *testing.T) {
			s, f, frame := nativeLinkCountServiceTest(t, "0", "0")
			binding := s.binding
			ctx := context.Background()
			switch kind {
			case "zero":
				frame.LinkID = 0
			case "negative":
				frame.LinkID = -1
			case "class":
				frame.ClassID = -1
			case "site":
				frame.SiteID = 0
			case "binding":
				binding.Actor = "different"
			case "cancel":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			if _, err := s.ExecuteNativeLinkCount(ctx, binding, frame); err == nil || len(f.trace) != 0 {
				t.Fatal("invalid link type reached storage")
			}
		})
	}
	// Existing fixture enforces ReadDaily types=0 and the full member tests
	// remain applicable; the public member frame gained no caller-set types.
	s, f, member := nativeCountServiceTest(t, "0", "1")
	if out, err := s.ExecuteNativeMemberCount(context.Background(), s.binding, member); err != nil || !out.Returned || f.saved.Types != 0 || f.detail.Types != 0 {
		t.Fatal("retained member-zero facade changed")
	}
}

func TestNativeLinkCountCapturedGourlFrameMapsWithoutRequestIdentity(t *testing.T) {
	s, f, frame := nativeLinkCountServiceTest(t, "0", "1")
	// This is the exact narrow adapter contract: identities and text from one
	// captured model; transport/session values from the already-resolved request.
	frame.LinkID, frame.ClassID = 9223372036854775807, 9
	frame.URL = legacy.TextFromString("https://site.test/link/gourl.html?id=1000_9223372036854775807")
	frame.WelcomeURL = nil
	frame.UA = nil
	frame.IP = legacy.TextFromString("192.0.2.7")
	frame.GUID = legacy.TextFromString("server-guid-0001")
	frame.Title = legacy.TextFromString("captured latest title")
	f.rows[frame.LinkID] = repository.NativeMemberCountDaily{ID: 777, SiteID: 1000, Types: frame.LinkID}
	out, err := s.ExecuteNativeLinkCount(context.Background(), s.binding, frame)
	if err != nil || !out.Returned || len(f.detail) != 1 {
		t.Fatal("captured gourl Count frame failed", err)
	}
	detail := f.detail[0]
	if detail.Types != frame.LinkID || detail.BookID != 777 || detail.UserID != 0 || detail.ClassName.String() != "9" || detail.Title.String() != "captured latest title" || detail.URL.String() != frame.URL.String() || detail.IP.String() != "192.0.2.7" || detail.GUID.String() != "server-guid-0001" || detail.WelcomeURL == nil || detail.UA == nil {
		t.Fatal("gourl frame confused LinkID/daily ID/user or dropped captured data")
	}
	if f.trace[3] != "totals:wap" || s.state.ip["1000"] != "192.0.2.7.9223372036854775807" {
		t.Fatal("full-width link types/totals key changed")
	}
}
