package auth

import (
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

// S PageWap.cs:1740-1762: separate Application reads, a five-minute
// comparison, and a success-only stamp inside the original local catch.
type referenceDelOnlineProbe struct {
	t           *testing.T
	s           *WAPLoadBodyState
	p           WAPReferenceDelOnlineSteps
	trace       []string
	getValues   []any
	getKeys     []legacy.Text
	getCount    int
	nowValues   []legacy.CLRDateTimeValue
	nowCount    int
	prior       legacy.CLRDateTimeValue
	stringValue any
	text        legacy.Text
	parsed      legacy.Text
	formatted   legacy.CLRDateTimeValue
	stamp       legacy.Text
	setKey      legacy.Text
	setValue    any
	deleteOwner any
	deleteSite  legacy.Text
	deleteTime  legacy.Text
	fail        string
	failure     error
	mutate      func(string)
}

func referenceDelOnlineDate(t *testing.T, minute int) legacy.CLRDateTimeValue {
	t.Helper()
	v, err := legacy.CLRBusinessDateTime(time.Date(2026, 11, 10, 18, minute, 0, 0, legacy.Shanghai()), 2)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func (q *referenceDelOnlineProbe) step(name string) error {
	q.trace = append(q.trace, name)
	if q.mutate != nil {
		q.mutate(name)
	}
	if q.fail == name {
		return q.failure
	}
	return nil
}

func referenceDelOnlineFixture(t *testing.T, stamped bool) *referenceDelOnlineProbe {
	t.Helper()
	x := legacy.TextFromString
	q := &referenceDelOnlineProbe{
		t: t, s: NewWAPHomepageState(), prior: referenceDelOnlineDate(t, 0),
		text: x("2026/11/10 18:00:00"), stamp: x("2026/11/10 18:07:00"),
	}
	q.s.SiteID, q.s.DeleteOnlineInterval, q.s.BLL = x("1000"), x("245"), new(int)
	if stamped {
		q.getValues = []any{new(int), new(int)}
		q.nowValues = []legacy.CLRDateTimeValue{referenceDelOnlineDate(t, 5), referenceDelOnlineDate(t, 7)}
	} else {
		q.getValues = []any{nil}
		q.nowValues = []legacy.CLRDateTimeValue{referenceDelOnlineDate(t, 3)}
	}
	q.p = WAPReferenceDelOnlineSteps{
		Get: func(key legacy.Text) (any, error) {
			q.getKeys = append(q.getKeys, key)
			q.getCount++
			if err := q.step(fmt.Sprintf("get#%d", q.getCount)); err != nil {
				return nil, err
			}
			if q.getCount > len(q.getValues) {
				t.Fatal("unexpected Application read", q.trace)
			}
			return q.getValues[q.getCount-1], nil
		},
		ToString: func(value any) (legacy.Text, error) {
			q.stringValue = value
			return q.text, q.step("string")
		},
		Parse: func(value legacy.Text) (legacy.CLRDateTimeValue, error) {
			q.parsed = value
			return q.prior, q.step("parse")
		},
		Now: func() (legacy.CLRDateTimeValue, error) {
			q.nowCount++
			if err := q.step(fmt.Sprintf("now#%d", q.nowCount)); err != nil {
				return legacy.CLRDateTimeValue{}, err
			}
			if q.nowCount > len(q.nowValues) {
				t.Fatal("unexpected clock read", q.trace)
			}
			return q.nowValues[q.nowCount-1], nil
		},
		Delete: func(owner any, site, interval legacy.Text) error {
			q.deleteOwner, q.deleteSite, q.deleteTime = owner, site, interval
			return q.step("delete")
		},
		Format: func(value legacy.CLRDateTimeValue) (legacy.Text, error) {
			q.formatted = value
			return q.stamp, q.step("format")
		},
		Set: func(key legacy.Text, value any) error {
			q.setKey, q.setValue = key, value
			return q.step("set")
		},
	}
	return q
}

func (q *referenceDelOnlineProbe) wantTrace(want ...string) {
	q.t.Helper()
	if !reflect.DeepEqual(q.trace, want) {
		q.t.Fatalf("original call order: got %v, want %v", q.trace, want)
	}
}

func TestWAPReferenceDelOnlineExactZeroAndStaticOwner(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct {
		name     string
		local    legacy.Text
		statics  *WAPPageStaticValues
		disabled bool
		want     legacy.Text
	}{
		{"local-zero", x("0"), nil, true, nil},
		{"static-zero-wins", x("245"), &WAPPageStaticValues{DelOnlineTime: x("0")}, true, nil},
		{"static-nonzero-wins", x("0"), &WAPPageStaticValues{DelOnlineTime: x("245")}, false, x("245")},
		{"double-zero", x("00"), nil, false, x("00")},
		{"zero-space", x("0 "), nil, false, x("0 ")},
		{"empty", x(""), nil, false, x("")},
		{"null", nil, nil, false, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q := referenceDelOnlineFixture(t, false)
			q.s.DeleteOnlineInterval, q.s.PageStatics = tc.local, tc.statics
			if tc.disabled {
				q.s.BLL = nil
				q.p = WAPReferenceDelOnlineSteps{IsPending: func(error) bool {
					t.Fatal("exact zero entered the try/catch")
					return false
				}}
			}
			if err := RunWAPReferenceDelOnlineIfDue(q.s, q.p); err != nil {
				t.Fatal(err)
			}
			if tc.disabled {
				q.wantTrace()
				return
			}
			q.wantTrace("get#1", "delete", "now#1", "format", "set")
			if !reflect.DeepEqual(q.deleteTime, tc.want) {
				t.Fatal("interval was trimmed, normalized or read from the wrong owner", q.deleteTime)
			}
		})
	}
	for _, state := range []*WAPLoadBodyState{nil, {}} {
		if err := RunWAPReferenceDelOnlineIfDue(state, WAPReferenceDelOnlineSteps{}); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal("invalid frame was swallowed by the maintenance catch", err)
		}
	}
}

func TestWAPReferenceDelOnlineFiveMinuteBoundary(t *testing.T) {
	const fiveMinutes int64 = 3000000000
	for _, tc := range []struct {
		name  string
		delta int64
		due   bool
	}{
		{"future", -600000000, false},
		{"equal", 0, false},
		{"one-tick-before-five", fiveMinutes - 1, false},
		{"exactly-five", fiveMinutes, true},
		{"one-tick-after-five", fiveMinutes + 1, true},
		{"one-day", 864000000000, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q := referenceDelOnlineFixture(t, true)
			q.nowValues[0] = legacy.CLRDateTimeValue{Ticks: q.prior.Ticks + tc.delta, Kind: 0}
			if err := RunWAPReferenceDelOnlineIfDue(q.s, q.p); err != nil {
				t.Fatal(err)
			}
			want := []string{"get#1", "get#2", "string", "parse", "now#1"}
			if tc.due {
				want = append(want, "delete", "now#2", "format", "set")
				if q.formatted != q.nowValues[1] || !reflect.DeepEqual(q.setValue, q.stamp) {
					t.Fatal("stamp reused the comparison clock or skipped formatting")
				}
			}
			q.wantTrace(want...)
			if q.stringValue != q.getValues[1] || !reflect.DeepEqual(q.parsed, q.text) {
				t.Fatal("DateTime.Parse did not use the second Application object's ToString")
			}
		})
	}
}

func TestWAPReferenceDelOnlineApplicationNullAndEmpty(t *testing.T) {
	for _, tc := range []struct {
		name   string
		first  any
		second any
		want   []string
	}{
		{"first-null", nil, nil, []string{"get#1", "delete", "now#1", "format", "set"}},
		{"first-typed-null", (*int)(nil), nil, []string{"get#1", "delete", "now#1", "format", "set"}},
		{"second-null", new(int), nil, []string{"get#1", "get#2"}},
		{"second-typed-null", new(int), (*int)(nil), []string{"get#1", "get#2"}},
		{"empty-string-object", "", "", []string{"get#1", "get#2", "string", "parse", "now#1", "delete", "now#2", "format", "set"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q := referenceDelOnlineFixture(t, true)
			q.getValues = []any{tc.first, tc.second}
			if err := RunWAPReferenceDelOnlineIfDue(q.s, q.p); err != nil {
				t.Fatal("local null dereference was not caught", err)
			}
			q.wantTrace(tc.want...)
		})
	}
	for _, tc := range []struct {
		name string
		text legacy.Text
	}{{"ToString-null", nil}, {"ToString-empty", legacy.TextFromString("")}} {
		t.Run(tc.name, func(t *testing.T) {
			q := referenceDelOnlineFixture(t, true)
			q.text, q.fail, q.failure = tc.text, "parse", errors.New("original Parse failure")
			if err := RunWAPReferenceDelOnlineIfDue(q.s, q.p); err != nil {
				t.Fatal(err)
			}
			q.wantTrace("get#1", "get#2", "string", "parse")
			if !reflect.DeepEqual(q.parsed, tc.text) {
				t.Fatal("null and empty ToString results were conflated")
			}
		})
	}
}

func TestWAPReferenceDelOnlineLiveArgumentsAndFrozenKey(t *testing.T) {
	x := legacy.TextFromString
	q := referenceDelOnlineFixture(t, true)
	initialKey := x("KL_LastDelOnline_1000")
	liveOwner := new(int)
	q.s.PageStatics = &WAPPageStaticValues{DelOnlineTime: x("245")}
	q.s.DeleteOnlineInterval = x("0")
	q.mutate = func(stage string) {
		switch stage {
		case "get#1":
			q.s.SiteID, q.s.BLL = x("2000"), new(int)
			q.s.PageStatics = &WAPPageStaticValues{DelOnlineTime: x("300")}
		case "get#2":
			q.s.SiteID, q.s.BLL = x("3000"), new(int)
			q.s.PageStatics.DelOnlineTime = x("400")
		case "now#1":
			q.s.SiteID, q.s.BLL = x("4000"), liveOwner
			q.s.PageStatics = &WAPPageStaticValues{DelOnlineTime: x("0")}
		case "delete":
			q.s.SiteID, q.s.BLL = x("5000"), new(int)
			q.s.PageStatics.DelOnlineTime = x("500")
		case "now#2":
			q.s.SiteID = x("6000")
		}
	}
	if err := RunWAPReferenceDelOnlineIfDue(q.s, q.p); err != nil {
		t.Fatal(err)
	}
	q.wantTrace("get#1", "get#2", "string", "parse", "now#1", "delete", "now#2", "format", "set")
	if q.deleteOwner != liveOwner || !reflect.DeepEqual(q.deleteSite, x("4000")) || !reflect.DeepEqual(q.deleteTime, x("0")) {
		t.Fatal("Delete did not capture live receiver/site/static interval after the comparison")
	}
	if !reflect.DeepEqual(q.getKeys, []legacy.Text{initialKey, initialKey}) || !reflect.DeepEqual(q.setKey, initialKey) {
		t.Fatal("Application key followed a later site mutation", q.getKeys, q.setKey)
	}
	if q.formatted != q.nowValues[1] || !reflect.DeepEqual(q.setValue, q.stamp) {
		t.Fatal("success stamp did not use the second clock and formatted value")
	}
	t.Run("null-site-concatenation", func(t *testing.T) {
		q := referenceDelOnlineFixture(t, false)
		q.s.SiteID = nil
		if err := RunWAPReferenceDelOnlineIfDue(q.s, q.p); err != nil {
			t.Fatal(err)
		}
		if q.getKeys[0].String() != "KL_LastDelOnline_" || q.setKey.String() != "KL_LastDelOnline_" || q.deleteSite != nil {
			t.Fatal("null site did not retain CLR concatenation and call argument semantics")
		}
	})
}

func TestWAPReferenceDelOnlineFailureStopsAndPendingEscapes(t *testing.T) {
	order := []string{"get#1", "get#2", "string", "parse", "now#1", "delete", "now#2", "format", "set"}
	for i, stage := range order {
		for _, mode := range []string{"business", "classified-pending", "own-pending"} {
			t.Run(stage+"/"+mode, func(t *testing.T) {
				q := referenceDelOnlineFixture(t, true)
				failure := errors.New("original callback exception")
				if mode == "own-pending" {
					failure = fmt.Errorf("wrapped: %w", ErrWAPReferenceDelOnlinePending)
				}
				q.fail, q.failure = stage, failure
				q.p.IsPending = func(err error) bool { return mode == "classified-pending" && errors.Is(err, failure) }
				err := RunWAPReferenceDelOnlineIfDue(q.s, q.p)
				if mode == "business" {
					if err != nil {
						t.Fatal("original local catch leaked a business exception", err)
					}
				} else if !errors.Is(err, failure) {
					t.Fatal("compatibility pending was swallowed", err)
				}
				if mode == "classified-pending" && !errors.Is(err, ErrWAPReferenceDelOnlinePending) {
					t.Fatal("classified gap would enter first-package tail recovery", err)
				}
				q.wantTrace(order[:i+1]...)
			})
		}
	}
}

func TestWAPReferenceDelOnlineMissingDependencies(t *testing.T) {
	for _, tc := range []struct {
		name    string
		stamped bool
		remove  func(*WAPReferenceDelOnlineSteps)
		want    []string
	}{
		{"get", true, func(p *WAPReferenceDelOnlineSteps) { p.Get = nil }, nil},
		{"string", true, func(p *WAPReferenceDelOnlineSteps) { p.ToString = nil }, []string{"get#1", "get#2"}},
		{"parse", true, func(p *WAPReferenceDelOnlineSteps) { p.Parse = nil }, []string{"get#1", "get#2", "string"}},
		{"comparison-clock", true, func(p *WAPReferenceDelOnlineSteps) { p.Now = nil }, []string{"get#1", "get#2", "string", "parse"}},
		{"delete", false, func(p *WAPReferenceDelOnlineSteps) { p.Delete = nil }, []string{"get#1"}},
		{"stamp-clock", false, func(p *WAPReferenceDelOnlineSteps) { p.Now = nil }, []string{"get#1", "delete"}},
		{"format", false, func(p *WAPReferenceDelOnlineSteps) { p.Format = nil }, []string{"get#1", "delete", "now#1"}},
		{"set", false, func(p *WAPReferenceDelOnlineSteps) { p.Set = nil }, []string{"get#1", "delete", "now#1", "format"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q := referenceDelOnlineFixture(t, tc.stamped)
			tc.remove(&q.p)
			if err := RunWAPReferenceDelOnlineIfDue(q.s, q.p); !errors.Is(err, ErrWAPReferenceDelOnlinePending) {
				t.Fatal("missing reached dependency was swallowed", err)
			}
			q.wantTrace(tc.want...)
		})
	}
	t.Run("not-due-does-not-demand-write-steps", func(t *testing.T) {
		q := referenceDelOnlineFixture(t, true)
		q.nowValues[0] = referenceDelOnlineDate(t, 4)
		q.p.Delete, q.p.Format, q.p.Set = nil, nil, nil
		if err := RunWAPReferenceDelOnlineIfDue(q.s, q.p); err != nil {
			t.Fatal(err)
		}
		q.wantTrace("get#1", "get#2", "string", "parse", "now#1")
	})
	t.Run("no-stamp-does-not-demand-reader-steps", func(t *testing.T) {
		q := referenceDelOnlineFixture(t, false)
		q.p.ToString, q.p.Parse = nil, nil
		if err := RunWAPReferenceDelOnlineIfDue(q.s, q.p); err != nil {
			t.Fatal(err)
		}
		q.wantTrace("get#1", "delete", "now#1", "format", "set")
		if q.formatted != referenceDelOnlineDate(t, 3) {
			t.Fatal("unthrottled cleanup acquired a quarter-hour clock gate")
		}
	})
}

func TestWAPReferenceDelOnlineNullReceiverInsideCatch(t *testing.T) {
	for _, tc := range []struct {
		name  string
		owner any
	}{{"null", nil}, {"typed-null", (*int)(nil)}} {
		t.Run(tc.name, func(t *testing.T) {
			q := referenceDelOnlineFixture(t, false)
			q.s.BLL = tc.owner
			q.p.Delete, q.p.Now, q.p.Format, q.p.Set = nil, nil, nil, nil
			if err := RunWAPReferenceDelOnlineIfDue(q.s, q.p); err != nil {
				t.Fatal("null receiver was not caught before unreachable dependencies", err)
			}
			q.wantTrace("get#1")
		})
	}
}
