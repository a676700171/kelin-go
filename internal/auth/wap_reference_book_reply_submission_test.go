package auth

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func referenceReplySubmissionFixture(t *testing.T) (*WAPBookReplyState, WAPReferenceBookReplySubmissionSteps, *replyAddContractProbe, *legacy.Text) {
	t.Helper()
	s, business, probe := replyAddContractFixture(t)
	x := legacy.TextFromString
	saved := x("old-token")
	p := WAPReferenceBookReplySubmissionSteps{
		Method:   func() (legacy.Text, error) { return x("pOsT"), nil },
		Request:  WAPReferenceActionTokenRequestSteps{Form: func(legacy.Text) (legacy.Text, error) { return x("old-token"), nil }},
		Business: business, ShowClass: business.ShowClass,
		Token: WAPReferenceActionTokenSteps{
			Get: func(key legacy.Text) (any, error) {
				if key.String() != "ActionToken:bbs_reply_add:101:1000:42" {
					t.Fatal("wrong token object", key)
				}
				return saved, nil
			},
			ToString: func(value any) (legacy.Text, error) { return value.(legacy.Text), nil },
			NewToken: func() (legacy.Text, error) { probe.order = append(probe.order, "guid"); return x("new-token"), nil },
			Set: func(key legacy.Text, value any) error {
				if key.String() != "ActionToken:bbs_reply_add:101:1000:42" {
					t.Fatal("reset object changed", key)
				}
				saved = value.(legacy.Text)
				probe.order = append(probe.order, "reset")
				return nil
			},
		},
	}
	return s, p, probe, &saved
}

func TestWAPReferenceReplySubmissionMethodAndInvalidTokenShortCircuit(t *testing.T) {
	for _, method := range []string{"GET", "POST ", "", "DELETE", "POST"} {
		t.Run(method, func(t *testing.T) {
			s, p, probe, saved := referenceReplySubmissionFixture(t)
			p.Method = func() (legacy.Text, error) { return legacy.TextFromString(method), nil }
			reads := 0
			p.Token.Get = func(legacy.Text) (any, error) { reads++; return legacy.TextFromString("different"), nil }
			if err := LoadWAPReferenceBookReplySubmission(s, p); err != nil {
				t.Fatal(err)
			}
			wantReads := 0
			if method == "POST" {
				wantReads = 1
			}
			if reads != wantReads || !reflect.DeepEqual(probe.order, []string{"showclass"}) || probe.model != nil || saved.String() != "old-token" || s.ERROR.String() != "Invalid action request." {
				t.Fatal(reads, probe.order, saved, s.ERROR)
			}
		})
	}
}

func TestWAPReferenceReplySubmissionRotatesAfterRetainedBusiness(t *testing.T) {
	s, p, probe, saved := referenceReplySubmissionFixture(t)
	if err := LoadWAPReferenceBookReplySubmission(s, p); err != nil {
		t.Fatal(err)
	}
	want := []string{"insert", "post", "user", "cache", "visit", "showclass", "guid", "reset"}
	if !reflect.DeepEqual(probe.order, want) || saved.String() != "new-token" || s.INFO.String() != "OK" {
		t.Fatal(probe.order, saved, s.INFO)
	}
	probe.order = nil
	if err := LoadWAPReferenceBookReplySubmission(s, p); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(probe.order, []string{"showclass"}) || s.ERROR.String() != "Invalid action request." {
		t.Fatal("stale token reentered writer", probe.order, s.ERROR)
	}
}

func TestWAPReferenceReplySubmissionResetsRefusalsAndHandledErrors(t *testing.T) {
	for _, kind := range []string{"empty", "repeat", "waiting", "catch"} {
		t.Run(kind, func(t *testing.T) {
			s, p, probe, saved := referenceReplySubmissionFixture(t)
			switch kind {
			case "empty":
				s.Class.SmallImg = legacy.TextFromString(strings.Repeat("0|", 26) + "2")
				p.Business.RequestValue = func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString(""), nil }
			case "repeat":
				probe.session = legacy.TextFromString("reply")
			case "waiting":
				s.CheckIPTime = legacy.TextFromString("1")
				p.Business.IPTime = func(int64) (bool, error) { return true, nil }
			case "catch":
				p.Business.RequestValue = func(legacy.Text) (legacy.Text, error) { return nil, errors.New("handled") }
			}
			if err := LoadWAPReferenceBookReplySubmission(s, p); err != nil {
				t.Fatal(err)
			}
			want := []string{"visit", "showclass", "guid", "reset"}
			if kind == "waiting" {
				want = []string{"visit", "showclass", "guid", "reset", "visit"}
			}
			if kind == "catch" {
				want = []string{"catch", "guid", "reset"}
			}
			if !reflect.DeepEqual(probe.order, want) || saved.String() != "new-token" || probe.model != nil {
				t.Fatal(probe.order, saved, s.INFO, s.ERROR)
			}
		})
	}
}

func TestWAPReferenceReplySubmissionPendingAndResetFailureKeepBoundary(t *testing.T) {
	s, p, probe, saved := referenceReplySubmissionFixture(t)
	p.Business.RequestValue = func(legacy.Text) (legacy.Text, error) { return nil, ErrWAPBookReplyPending }
	if err := LoadWAPReferenceBookReplySubmission(s, p); !errors.Is(err, ErrWAPBookReplyPending) || len(probe.order) != 0 || saved.String() != "old-token" {
		t.Fatal(err, probe.order, saved)
	}
	s, p, probe, saved = referenceReplySubmissionFixture(t)
	s.CheckIPTime = legacy.TextFromString("1")
	p.Business.IPTime = func(int64) (bool, error) { return true, nil }
	failure := errors.New("session write failed")
	p.Token.Set = func(legacy.Text, any) error { return failure }
	if err := LoadWAPReferenceBookReplySubmission(s, p); !errors.Is(err, failure) || !reflect.DeepEqual(probe.order, []string{"visit", "showclass", "guid"}) || saved.String() != "old-token" {
		t.Fatal(err, probe.order, saved)
	}
}
