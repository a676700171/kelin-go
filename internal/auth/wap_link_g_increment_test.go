package auth

import (
	"errors"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

// This fixture isolates Page_Load ordering; it is not a native culture oracle.
func wapLinkGIncrementSteps(raw legacy.Text, events *[]string) WAPLinkGoSteps {
	return WAPLinkGoSteps{
		QueryString: func() (legacy.Text, error) {
			*events = append(*events, "query")
			return raw, nil
		},
		IndexOf: func(source, value legacy.Text) (int, error) {
			*events = append(*events, "index")
			if source == nil {
				return 0, legacy.ErrCLRNullString
			}
			if !slices.Equal(value, legacy.TextFromString("&")) {
				return 0, errors.New("unexpected IndexOf operand")
			}
			for i, unit := range source {
				if unit == '&' {
					return i, nil
				}
			}
			return -1, nil
		},
		Trim: func(v legacy.Text) (legacy.Text, error) {
			*events = append(*events, "trim")
			return TrimWAPLinkListText(v)
		},
		URLtoWAP: func(v legacy.Text) (legacy.Text, error) {
			*events = append(*events, "urltowap")
			return AdminLayoutURLtoWAP(v)
		},
	}
}

func TestWAPLinkGPageIncrement(t *testing.T) {
	x := legacy.TextFromString
	t.Run("raw-query-first-ampersand-utf16", func(t *testing.T) {
		for _, tc := range []struct {
			name      string
			raw, want legacy.Text
		}{
			{"normal", x("siteid=1000&url=http://external/a?x=1&y=2"), x("http://external/a?x=1&amp;y=2")},
			{"no-decoding", x("s&url= http://external/%26?q=a+b&z=%2526 \r\n"), x("http://external/%26?q=a+b&amp;z=%2526")},
			{"first-amp-not-url-parameter", x("siteid=1000&sid=X&url=destination"), x("X&amp;url=destination")},
			{"no-amp-start-four", x("0123destination"), x("destination")},
			{"empty-at-four", x("0123"), x("")},
			{"empty-after-url", x("s&url="), x("")},
			{"placeholder-collision", x("s&url=x\uff3ey&amp;z&k"), x("x&amp;y&amp;z&amp;k")},
			{"surrogate-unit-cut", legacy.Text{'0', '1', '2', 0xd83d, 0xde00, 'x'}, legacy.Text{0xde00, 'x'}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				s := NewWAPLinkGoState()
				buffer := s.HTML
				var events []string
				if err := LoadWAPLinkGoPage(s, wapLinkGIncrementSteps(tc.raw, &events)); err != nil {
					t.Fatal(err)
				}
				if !slices.Equal(s.URL, tc.want) || (s.URL == nil) != (tc.want == nil) {
					t.Fatalf("URL units = %04x, want %04x", []uint16(s.URL), []uint16(tc.want))
				}
				if !slices.Equal(events, []string{"query", "index", "trim", "urltowap"}) {
					t.Fatalf("events = %v", events)
				}
				if s.HTML != buffer || buffer == nil || buffer.Text == nil || len(buffer.Text) != 0 {
					t.Fatal("Page_Load replaced or wrote the initialized StringBuilder")
				}
			})
		}
	})
	t.Run("null-and-substring-range", func(t *testing.T) {
		for _, tc := range []struct {
			name       string
			raw        legacy.Text
			wantEvents []string
			null       bool
		}{
			{"null", nil, []string{"query"}, true},
			{"empty", x(""), []string{"query", "index"}, false},
			{"short", x("abc"), []string{"query", "index"}, false},
			{"short-after-amp", x("a&u"), []string{"query", "index"}, false},
		} {
			t.Run(tc.name, func(t *testing.T) {
				s := NewWAPLinkGoState()
				var events []string
				err := LoadWAPLinkGoPage(s, wapLinkGIncrementSteps(tc.raw, &events))
				var rangeErr *WAPLinkGoRangeError
				if tc.null && !errors.Is(err, legacy.ErrCLRNullString) || !tc.null && !errors.As(err, &rangeErr) {
					t.Fatalf("unexpected failure: %v", err)
				}
				if !slices.Equal(events, tc.wantEvents) || !slices.Equal(s.URL, tc.raw) || (s.URL == nil) != (tc.raw == nil) {
					t.Fatalf("events/state = %v/%04x", events, []uint16(s.URL))
				}
			})
		}
	})
	t.Run("callback-failure-preserves-last-assignment", func(t *testing.T) {
		fault := errors.New("selected g callback failure")
		raw := x("s&url= destination&x ")
		for _, stage := range []string{"query", "index", "trim", "urltowap"} {
			t.Run(stage, func(t *testing.T) {
				s := NewWAPLinkGoState()
				s.URL = x("before")
				var events []string
				p := wapLinkGIncrementSteps(raw, &events)
				want, wantEvents := raw, []string{"query", "index", "trim"}
				switch stage {
				case "query":
					p.QueryString = func() (legacy.Text, error) { events = append(events, "query"); return nil, fault }
					want, wantEvents = x("before"), []string{"query"}
				case "index":
					p.IndexOf = func(legacy.Text, legacy.Text) (int, error) { events = append(events, "index"); return 0, fault }
					wantEvents = []string{"query", "index"}
				case "trim":
					p.Trim = func(legacy.Text) (legacy.Text, error) { events = append(events, "trim"); return nil, fault }
				case "urltowap":
					p.URLtoWAP = func(legacy.Text) (legacy.Text, error) { events = append(events, "urltowap"); return nil, fault }
					want, wantEvents = x("destination&x"), []string{"query", "index", "trim", "urltowap"}
				}
				if err := LoadWAPLinkGoPage(s, p); !errors.Is(err, fault) {
					t.Fatalf("error = %v", err)
				}
				if !slices.Equal(s.URL, want) || !slices.Equal(events, wantEvents) {
					t.Fatalf("events/state = %v/%q", events, s.URL.String())
				}
			})
		}
	})
	t.Run("unicode-edge-trim-explicitly-pending", func(t *testing.T) {
		raw := x("s&url=\u00a0destination")
		s := NewWAPLinkGoState()
		var events []string
		if err := LoadWAPLinkGoPage(s, wapLinkGIncrementSteps(raw, &events)); !errors.Is(err, ErrWAPLinkPending) {
			t.Fatalf("error = %v", err)
		}
		if !slices.Equal(s.URL, raw) || !slices.Equal(events, []string{"query", "index", "trim"}) {
			t.Fatalf("events/state = %v/%q", events, s.URL.String())
		}
	})
	t.Run("missing-dependency-at-reached-boundary", func(t *testing.T) {
		s := NewWAPLinkGoState()
		raw := x("s&url=destination")
		p := WAPLinkGoSteps{QueryString: func() (legacy.Text, error) { return raw, nil }}
		if err := LoadWAPLinkGoPage(s, p); !errors.Is(err, ErrWAPLinkPending) || !slices.Equal(s.URL, raw) {
			t.Fatalf("error/state = %v/%q", err, s.URL.String())
		}
	})
}
