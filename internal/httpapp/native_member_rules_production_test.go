package httpapp

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func TestNativeMemberRulesProductionRequiresRealConfiguredInputs(t *testing.T) {
	if _, err := NewNativeMemberRulesFormatting(repository.Users{}, NativeMemberPages{}, time.Now); err == nil {
		t.Fatal("missing configured inputs accepted")
	}
}

func TestNativeMemberRulesProductionRunsRealPlainAndContextConvertersWithoutSQL(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	empty, instance, disabled := "", "fixture", "0"
	settings, err := legacy.NewAppSettings(map[string]*string{"InstanceName": &instance, "KL_OpenCache": &disabled, "KL_URL_FILTER": &empty, "KL_IMG_FILTER": &empty})
	if err != nil {
		t.Fatal(err)
	}
	x := legacy.TextFromString
	matching := auth.WAPCultureSteps{IndexOf: func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil }, IndexOfFrom: func(a, b legacy.Text, start int) (int, error) {
		i := strings.Index(a[start:].String(), b.String())
		if i >= 0 {
			i += start
		}
		return i, nil
	}}
	now := func() time.Time { return time.Date(2026, 11, 19, 12, 0, 0, 0, legacy.Shanghai()) }
	f, err := NewNativeMemberRulesFormatting(repository.Users{DB: db, Timeout: time.Second}, NativeMemberPages{Settings: settings, Matching: matching}, now)
	if err != nil {
		t.Fatal(err)
	}
	site := auth.NewWAPUserModel()
	site.UserID, site.SiteID, site.Version, site.Username, site.SiteName = 1000, 1000, x("2|0"), x("fixture"), x("fixture")
	frame := NativeMemberRulesFrame{Site: site, Request: httptest.NewRequest("GET", "http://localhost/bbs/tolvlinfo.html?siteid=1000", nil), Page: frontend.PageContext{SiteID: "1000", ClassID: "0", Lang: "0"}, Display: auth.NativeMemberDisplay{Ver: x("2"), Lang: x("0"), Width: x("240")}}
	w, err := f.WML(context.Background(), frame)
	if err != nil {
		t.Fatal(err)
	}
	steps, err := f.StepBuilder(context.Background(), frame)
	if err != nil {
		t.Fatal(err)
	}
	result, err := auth.ToWAPWML(x(`<b>[year]:[nickname]</b>`), w, steps)
	if err != nil || result.String() != "<b>2026:\u6e38\u5ba2</b>" {
		t.Fatal(result.String(), err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestNativeMemberRulesProductionStepBuilderIsRequestBoundAndRunsOnce(t *testing.T) {
	s, page, values, _ := nativeRulesTestFrame(t, "2", "")
	steps, calls := s.Formatting.ToWML, 0
	s.Formatting.StepBuilder = func(ctx context.Context, frame NativeMemberRulesFrame) (auth.WAPToWMLSteps, error) {
		calls++
		if frame.Kind != "level" || ctx == nil {
			t.Fatal("wrong conversion request")
		}
		return steps, nil
	}
	if _, err := s.levelView(context.Background(), nil, page, values); err != nil || calls != 1 {
		t.Fatal(calls, err)
	}
}

func TestNativeMemberRulesProductionDiagnosticDoesNotInventTraceOrExposeValues(t *testing.T) {
	for _, cause := range []error{legacy.ErrCLRFormat, legacy.ErrCLROverflow, auth.ErrNativeMemberRulesSegment, legacy.ErrCLRNullString} {
		text, err := nativeMemberRulesConfigurationDiagnostic(&auth.NativeMemberRulesTail{Stage: "fixture", Row: 0, Cause: cause})
		if err != nil || !strings.HasPrefix(text.String(), "System.") || strings.Contains(text.String(), " at ") || strings.Contains(text.String(), "fixture") {
			t.Fatal(text.String(), err)
		}
	}
	if _, err := nativeMemberRulesConfigurationDiagnostic(&auth.NativeMemberRulesTail{Cause: errors.New("password=secret")}); err == nil {
		t.Fatal("unknown failure was disguised as original conversion error")
	}
}
