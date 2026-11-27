package auth

import (
	"errors"
	"reflect"
	"testing"
)

type linkClassicGoURLFixture struct {
	t                       *testing.T
	events                  []string
	fail                    string
	failure                 error
	host, prefix, start, id *int
	state                   *LinkClassicGoURLState
	steps                   LinkClassicGoURLSteps
}

func newLinkClassicGoURLFixture(t *testing.T) *linkClassicGoURLFixture {
	f := &linkClassicGoURLFixture{
		t: t, failure: errors.New("Classic fixture boundary"),
		host: new(int), prefix: new(int), start: new(int), id: new(int),
		state: &LinkClassicGoURLState{HTTPStart: "old start", ID: "old id"},
	}
	record := func(event string) error {
		f.events = append(f.events, event)
		if f.fail == event {
			return f.failure
		}
		return nil
	}
	f.steps.ContentType = func(v string) error {
		if v != "text/vnd.wap.wml; charset=utf-8" {
			t.Fatalf("ContentType %q", v)
		}
		return record("contenttype")
	}
	f.steps.Expires = func(v int32) error {
		if v != -1 {
			t.Fatalf("Expires %d", v)
		}
		return record("expires")
	}
	f.steps.Buffer = func(v bool) error {
		if !v {
			t.Fatal("Buffer must retain true")
		}
		return record("buffer")
	}
	f.steps.CacheControl = func(v string) error {
		if v != "Private" {
			t.Fatalf("CacheControl %q", v)
		}
		return record("cachecontrol")
	}
	f.steps.ServerVariableDefault = func(key string) (any, error) {
		if key != "HTTP_HOST" {
			t.Fatalf("server key %q", key)
		}
		return f.host, record("host")
	}
	concatCalls := 0
	f.steps.Concat = func(left, right any) (any, error) {
		concatCalls++
		switch concatCalls {
		case 1:
			if left != "http://" || right != f.host {
				t.Fatal("first concatenation changed raw host or literal scheme")
			}
			return f.prefix, record("concat1")
		case 2:
			if left != f.prefix || right != "/" {
				t.Fatal("second concatenation lost intermediate Variant")
			}
			return f.start, record("concat2")
		default:
			t.Fatal("extra concatenation")
			return nil, nil
		}
	}
	f.steps.QueryStringDefault = func(key string) (any, error) {
		if key != "id" || f.state.HTTPStart != f.start {
			t.Fatal("query key or preceding assignment changed")
		}
		return f.id, record("query")
	}
	return f
}

func TestLinkClassicGoURLSourceIncrement(t *testing.T) {
	t.Run("ordered-properties-opaque-default-members-and-assignment", func(t *testing.T) {
		f := newLinkClassicGoURLFixture(t)
		if err := LoadLinkClassicGoURL(f.state, f.steps); err != nil {
			t.Fatal(err)
		}
		want := []string{"contenttype", "expires", "buffer", "cachecontrol", "host", "concat1", "concat2", "query"}
		if !reflect.DeepEqual(f.events, want) || f.state.HTTPStart != f.start || f.state.ID != f.id {
			t.Fatalf("events %v state %#v", f.events, f.state)
		}
	})
	t.Run("opaque-nil-query-result-is-not-normalized", func(t *testing.T) {
		f := newLinkClassicGoURLFixture(t)
		f.steps.QueryStringDefault = func(key string) (any, error) {
			if key != "id" {
				t.Fatal(key)
			}
			return nil, nil
		}
		if err := LoadLinkClassicGoURL(f.state, f.steps); err != nil || f.state.ID != nil {
			t.Fatalf("error %v id %#v", err, f.state.ID)
		}
	})
	t.Run("opaque-nil-host-is-forwarded-to-concat", func(t *testing.T) {
		f := newLinkClassicGoURLFixture(t)
		f.steps.ServerVariableDefault = func(string) (any, error) { return nil, nil }
		calls := 0
		f.steps.Concat = func(left, right any) (any, error) {
			calls++
			if calls == 1 {
				if left != "http://" || right != nil {
					t.Fatal("nil host transformed")
				}
				return f.prefix, nil
			}
			if calls != 2 || left != f.prefix || right != "/" {
				t.Fatal("concat sequence changed")
			}
			return f.start, nil
		}
		if err := LoadLinkClassicGoURL(f.state, f.steps); err != nil || calls != 2 || f.state.ID != f.id {
			t.Fatalf("error %v calls %d", err, calls)
		}
	})
}

func TestLinkClassicGoURLFailureIncrement(t *testing.T) {
	events := []string{"contenttype", "expires", "buffer", "cachecontrol", "host", "concat1", "concat2", "query"}
	for i, event := range events {
		t.Run(event, func(t *testing.T) {
			f := newLinkClassicGoURLFixture(t)
			f.fail = event
			err := LoadLinkClassicGoURL(f.state, f.steps)
			if err != f.failure || !reflect.DeepEqual(f.events, events[:i+1]) {
				t.Fatalf("error %v events %v", err, f.events)
			}
			wantStart := any("old start")
			if event == "query" {
				wantStart = f.start
			}
			if f.state.HTTPStart != wantStart || f.state.ID != "old id" {
				t.Fatalf("failed assignment changed state %#v", f.state)
			}
		})
	}
}

func TestLinkClassicGoURLPendingIncrement(t *testing.T) {
	cases := []struct {
		name  string
		clear func(*LinkClassicGoURLSteps)
		want  []string
	}{
		{"contenttype", func(p *LinkClassicGoURLSteps) { p.ContentType = nil }, nil},
		{"expires", func(p *LinkClassicGoURLSteps) { p.Expires = nil }, []string{"contenttype"}},
		{"buffer", func(p *LinkClassicGoURLSteps) { p.Buffer = nil }, []string{"contenttype", "expires"}},
		{"cachecontrol", func(p *LinkClassicGoURLSteps) { p.CacheControl = nil }, []string{"contenttype", "expires", "buffer"}},
		{"host", func(p *LinkClassicGoURLSteps) { p.ServerVariableDefault = nil }, []string{"contenttype", "expires", "buffer", "cachecontrol"}},
		{"concat", func(p *LinkClassicGoURLSteps) { p.Concat = nil }, []string{"contenttype", "expires", "buffer", "cachecontrol", "host"}},
		{"query", func(p *LinkClassicGoURLSteps) { p.QueryStringDefault = nil }, []string{"contenttype", "expires", "buffer", "cachecontrol", "host", "concat1", "concat2"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newLinkClassicGoURLFixture(t)
			tc.clear(&f.steps)
			err := LoadLinkClassicGoURL(f.state, f.steps)
			if !errors.Is(err, ErrLinkClassicGoURLPending) || !reflect.DeepEqual(f.events, tc.want) {
				t.Fatalf("error %v events %v", err, f.events)
			}
			wantStart := any("old start")
			if tc.name == "query" {
				wantStart = f.start
			}
			if f.state.HTTPStart != wantStart || f.state.ID != "old id" {
				t.Fatalf("pending changed assignment %#v", f.state)
			}
		})
	}
	t.Run("nil-state", func(t *testing.T) {
		if !errors.Is(LoadLinkClassicGoURL(nil, LinkClassicGoURLSteps{}), ErrLinkClassicGoURLPending) {
			t.Fatal("missing state was not pending")
		}
	})
}
