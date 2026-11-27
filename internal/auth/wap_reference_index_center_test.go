package auth

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

// SOURCE-derived from second-package WapIndex.cs:35-76 and 188-194. The
// instrumented callbacks run through the retained live index/core, not HTTP.
func referenceIndexCenterJoin(parts ...legacy.Text) legacy.Text {
	out := legacy.Text{}
	for _, part := range parts {
		out = append(out, part...)
	}
	return out
}

func referenceIndexCenterFixture(t *testing.T, center legacy.Text) (*WAPLoadBodyState, *WAPLiveIndexSteps, *[]string, *int, *WAPClassList) {
	t.Helper()
	x := legacy.TextFromString
	// Same full-model/list initialization as the retained live index fixtures.
	column := NewWAPClassModel()
	column.SiteImg, column.Name, column.Introduce, column.DownTip = x("NetImages/no.gif"), x("column"), x(""), x("")
	rows := &WAPClassList{}
	body := x("OLD-BODY")
	s := &WAPLoadBodyState{
		SIDReadState: &SIDReadState{SiteID: x("1000"), Ver: x("3"), UserID: x("1000")},
		HTTPStart:    x("http://site.test/"), ClassID: x("7"), Class: column,
		Children: &WAPClassList{}, Body: &body, WML: &WAPWMLContext{}, Output: x("OLD-OUTPUT"),
	}
	events, visits := []string{}, 0
	p := &WAPLiveIndexSteps{}
	p.OpenCache = func() (legacy.Text, error) { events = append(events, "open"); return x("0"), nil }
	p.Children = func(site, class int64) (*WAPClassList, error) {
		if site != 1000 || class != 7 {
			t.Fatal("child lookup scope changed", site, class)
		}
		events = append(events, "children")
		return rows, nil
	}
	p.ReferenceCenter = func() (bool, error) {
		if s.Children != rows {
			t.Fatal("center ran before the real child list was assigned")
		}
		events = append(events, "center")
		return RenderWAPReferenceIndexCenter(s, center, *p)
	}
	p.Template = func() (legacy.Text, error) { t.Fatal("center reached default template"); return nil, nil }
	p.Top = func(title legacy.Text, w *WAPWMLContext) (legacy.Text, error) {
		if w != s.WML || !slices.Equal(title, column.Name) {
			t.Fatal("center Top copied WML or changed the class title", title)
		}
		events = append(events, "top")
		return x("TOP"), nil
	}
	p.Convert = func(value legacy.Text, w *WAPWMLContext) (legacy.Text, error) {
		if w != s.WML || (value == nil) != (center == nil) || !slices.Equal(value, center) || !slices.Equal(s.Output, x("TOP")) {
			t.Fatal("center converter did not receive the original text/frame", value, s.Output)
		}
		events = append(events, "convert")
		return referenceIndexCenterJoin(x("C"), value), nil
	}
	p.Down = func(w *WAPWMLContext) (legacy.Text, error) {
		if w != s.WML || !slices.Equal(s.Output, referenceIndexCenterJoin(x("TOPC"), center)) {
			t.Fatal("center Down lost its completed output prefix", s.Output)
		}
		events = append(events, "down")
		return x("DOWN"), nil
	}
	p.Query = func() (legacy.Text, error) {
		events = append(events, "query")
		return x("wapindex.aspx?siteid=1000&classid=7"), nil
	}
	p.Visit = func(value legacy.Text) error {
		want := x("\u6b63\u5728\u6d4f\u89c8:<a href=\"http://site.test/wapindex.aspx?siteid=1000&classid=7&amp;sid=[sid]\">column</a>")
		if !slices.Equal(value, want) {
			t.Fatal("reference center changed the retained Visit format", value, want)
		}
		events = append(events, "visit")
		visits++
		return nil
	}
	return s, p, &events, &visits, rows
}

func TestWAPReferenceIndexCenterSourceSelectionAndLiveOrder(t *testing.T) {
	x := legacy.TextFromString
	for _, c := range []struct {
		name   string
		center legacy.Text
	}{
		{"text", x("CENTER")}, {"whitespace_not_trimmed", x(" \t\r\n")}, {"null_not_empty", nil},
		{"utf16", legacy.Text{'A', 0xd800, 0, 0xdc00, 'B'}},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, p, events, visits, rows := referenceIndexCenterFixture(t, c.center)
			body, original := s.Body, slices.Clone(c.center)
			if err := LoadWAPLiveIndex(s, *p); err != nil || !slices.Equal(s.Output, referenceIndexCenterJoin(x("TOPC"), c.center, x("DOWN"))) ||
				!slices.Equal(*events, []string{"open", "children", "center", "top", "convert", "down", "query", "visit"}) || *visits != 1 ||
				s.Children != rows || s.Body != body || !slices.Equal(*body, x("OLD-BODY")) || !slices.Equal(c.center, original) {
				t.Fatal("live center order/state differs", err, s.Output, *events, *visits)
			}
		})
	}
	t.Run("empty_does_not_read_frame_or_callbacks", func(t *testing.T) {
		if handled, err := RenderWAPReferenceIndexCenter(nil, x(""), WAPLiveIndexSteps{}); handled || err != nil {
			t.Fatal("empty center was treated as selected", handled, err)
		}
	})
}

func TestWAPReferenceIndexCenterSourceNilSlotAndEmptyFallback(t *testing.T) {
	x := legacy.TextFromString
	for _, nilSlot := range []bool{false, true} {
		t.Run(fmt.Sprintf("nil_slot_%t", nilSlot), func(t *testing.T) {
			s, p, events, visits, _ := referenceIndexCenterFixture(t, x(""))
			if nilSlot {
				p.ReferenceCenter = nil
			}
			p.Template = func() (legacy.Text, error) { *events = append(*events, "template"); return x(""), nil }
			p.Convert = func(value legacy.Text, w *WAPWMLContext) (legacy.Text, error) {
				if w != s.WML || !slices.Equal(value, x("OLD-BODY")) {
					t.Fatal("empty center replaced the original builder", value)
				}
				*events = append(*events, "convert")
				return x("OLD-CONVERT"), nil
			}
			p.Down = func(w *WAPWMLContext) (legacy.Text, error) {
				if w != s.WML {
					t.Fatal("default Down copied the WML")
				}
				*events = append(*events, "down")
				return x("DOWN"), nil
			}
			wantEvents := []string{"open", "children", "center", "template", "top", "convert", "down", "query", "visit"}
			if nilSlot {
				wantEvents = []string{"open", "children", "template", "top", "convert", "down", "query", "visit"}
			}
			if err := LoadWAPLiveIndex(s, *p); err != nil || !slices.Equal(s.Output, x("TOPOLD-CONVERTDOWN")) || !slices.Equal(*events, wantEvents) || *visits != 1 {
				t.Fatal("nil/empty center weakened the old path", err, s.Output, *events, *visits)
			}
		})
	}
}

func TestWAPReferenceIndexCenterSourceAssignmentReceiverOrder(t *testing.T) {
	x := legacy.TextFromString
	s, p, events, visits, _ := referenceIndexCenterFixture(t, x("CENTER"))
	p.Convert = func(value legacy.Text, w *WAPWMLContext) (legacy.Text, error) {
		if w != s.WML || !slices.Equal(value, x("CENTER")) || !slices.Equal(s.Output, x("TOP")) {
			t.Fatal("wrong converter boundary")
		}
		*events = append(*events, "convert")
		s.Output = x("converter-mutated-field")
		return legacy.Text{0xd800}, nil
	}
	p.Down = func(w *WAPWMLContext) (legacy.Text, error) {
		if w != s.WML || !slices.Equal(s.Output, referenceIndexCenterJoin(x("TOP"), legacy.Text{0xd800})) {
			t.Fatal("+= captured its receiver after conversion", s.Output)
		}
		*events = append(*events, "down")
		s.Output = x("down-mutated-field")
		return legacy.Text{0xdc00}, nil
	}
	if err := LoadWAPLiveIndex(s, *p); err != nil || *visits != 1 || !slices.Equal(s.Output, referenceIndexCenterJoin(x("TOP"), legacy.Text{0xd800, 0xdc00})) {
		t.Fatal("completed prefixes or lone UTF16 changed", err, s.Output, *visits)
	}
}

func TestWAPReferenceIndexCenterSourceFailurePrefixesAndNoVisit(t *testing.T) {
	x := legacy.TextFromString
	stop := errors.New("reference center source boundary")
	for _, c := range []struct {
		stage, output string
		events        []string
	}{
		{"children", "OLD-OUTPUT", []string{"open", "children"}},
		{"center", "OLD-OUTPUT", []string{"open", "children", "center"}},
		{"title", "OLD-OUTPUT", []string{"open", "children", "center", "title"}},
		{"top", "OLD-OUTPUT", []string{"open", "children", "center", "top"}},
		{"convert", "TOP", []string{"open", "children", "center", "top", "convert"}},
		{"down", "TOPCCENTER", []string{"open", "children", "center", "top", "convert", "down"}},
		{"query", "TOPCCENTERDOWN", []string{"open", "children", "center", "top", "convert", "down", "query"}},
	} {
		t.Run(c.stage, func(t *testing.T) {
			s, p, events, visits, _ := referenceIndexCenterFixture(t, x("CENTER"))
			fail := func() { *events = append(*events, c.stage) }
			switch c.stage {
			case "children":
				p.Children = func(int64, int64) (*WAPClassList, error) { fail(); return nil, stop }
			case "center":
				p.ReferenceCenter = func() (bool, error) { fail(); return true, stop }
			case "title":
				p.ClassText = func(*WAPClassModel, string) (legacy.Text, error) { fail(); return nil, stop }
			case "top":
				p.Top = func(legacy.Text, *WAPWMLContext) (legacy.Text, error) { fail(); return x("not assigned"), stop }
			case "convert":
				p.Convert = func(legacy.Text, *WAPWMLContext) (legacy.Text, error) { fail(); return x("not assigned"), stop }
			case "down":
				p.Down = func(*WAPWMLContext) (legacy.Text, error) { fail(); return x("not assigned"), stop }
			case "query":
				p.Query = func() (legacy.Text, error) { fail(); return nil, stop }
			}
			if err := LoadWAPLiveIndex(s, *p); err != stop || *visits != 0 || !slices.Equal(s.Output, x(c.output)) || !slices.Equal(*events, c.events) {
				t.Fatal("failed center advanced, swallowed failure or reset output", err, s.Output, *events, *visits)
			}
		})
	}
	t.Run("visit_failure_preserves_rendered_output", func(t *testing.T) {
		s, p, _, visits, _ := referenceIndexCenterFixture(t, x("CENTER"))
		old := p.Visit
		p.Visit = func(value legacy.Text) error { _ = old(value); return stop }
		if err := LoadWAPLiveIndex(s, *p); err != stop || *visits != 1 || !slices.Equal(s.Output, x("TOPCCENTERDOWN")) {
			t.Fatal(err, s.Output, *visits)
		}
	})
}

func TestWAPReferenceIndexCenterSourceNullAndMissingBoundaries(t *testing.T) {
	x := legacy.TextFromString
	for _, c := range []struct {
		name, output string
		null         bool
	}{
		{"null_class", "OLD-OUTPUT", true}, {"null_sid", "OLD-OUTPUT", true},
		{"top_missing", "OLD-OUTPUT", false}, {"top_returns_null", "OLD-OUTPUT", true},
		{"convert_missing", "TOP", false}, {"down_missing", "TOPCCENTER", false},
		{"null_center_conversion", "TOP", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			center := x("CENTER")
			if c.name == "null_center_conversion" {
				center = nil
			}
			s, p, _, visits, _ := referenceIndexCenterFixture(t, center)
			switch c.name {
			case "null_class":
				s.Class = nil
				p.ClassText = func(*WAPClassModel, string) (legacy.Text, error) {
					t.Fatal("null class reached custom getter")
					return x("bypass"), nil
				}
			case "null_sid":
				s.SIDReadState = nil
			case "top_missing":
				p.Top = nil
			case "top_returns_null":
				p.Top = func(legacy.Text, *WAPWMLContext) (legacy.Text, error) { return nil, nil }
			case "convert_missing":
				p.Convert = nil
			case "down_missing":
				p.Down = nil
			case "null_center_conversion":
				p.Convert = func(v legacy.Text, w *WAPWMLContext) (legacy.Text, error) {
					if v != nil || w != s.WML {
						t.Fatal("null center became empty or copied WML")
					}
					return nil, legacy.ErrCLRNullString
				}
			}
			err := LoadWAPLiveIndex(s, *p)
			want := ErrWAPIndexPending
			if c.null {
				want = legacy.ErrCLRNullString
			}
			if !errors.Is(err, want) || *visits != 0 || !slices.Equal(s.Output, x(c.output)) {
				t.Fatal("null/missing center boundary changed", err, s.Output, *visits)
			}
		})
	}
	t.Run("null_concat_results_are_empty_not_errors", func(t *testing.T) {
		s, p, _, visits, _ := referenceIndexCenterFixture(t, x("CENTER"))
		p.Convert = func(legacy.Text, *WAPWMLContext) (legacy.Text, error) { return nil, nil }
		p.Down = func(*WAPWMLContext) (legacy.Text, error) { return nil, nil }
		if err := LoadWAPLiveIndex(s, *p); err != nil || *visits != 1 || !slices.Equal(s.Output, x("TOP")) {
			t.Fatal("String.Concat null results no longer preserve the top", err, s.Output, *visits)
		}
	})
}

func TestWAPReferenceIndexCenterSourceCacheBeforeRendering(t *testing.T) {
	x := legacy.TextFromString
	for _, c := range []struct {
		name          string
		miss, pending bool
		addFailure    error
	}{
		{"hit", false, false, nil}, {"miss", true, false, nil},
		{"miss_runtime_add_swallowed", true, false, errors.New("cache Add runtime failure")},
		{"miss_pending_add_escapes", true, true, ErrWAPIndexPending},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, p, events, visits, rows := referenceIndexCenterFixture(t, x("CENTER"))
			p.OpenCache = func() (legacy.Text, error) { *events = append(*events, "open"); return x("1"), nil }
			cache := &WAPLiveIndexCache{
				Get: func(key legacy.Text, out **WAPClassList) error {
					if !slices.Equal(key, x("10007")) || out != &s.Children {
						t.Fatal("cache did not retain the live out field", key)
					}
					*events = append(*events, "get")
					*out = rows
					if c.miss {
						*out = nil
					}
					return nil
				},
				Add: func(key legacy.Text, got *WAPClassList) error {
					if !slices.Equal(key, x("10007")) || got != rows || s.Children != rows {
						t.Fatal("cache Add copied the child list")
					}
					*events = append(*events, "add")
					return c.addFailure
				},
			}
			p.Cache = func() (*WAPLiveIndexCache, error) { *events = append(*events, "cache"); return cache, nil }
			prefix := []string{"open", "cache", "get"}
			if c.miss {
				prefix = []string{"open", "cache", "get", "children", "cache", "add"}
			}
			err := LoadWAPLiveIndex(s, *p)
			if c.pending {
				if !errors.Is(err, ErrWAPIndexPending) || *visits != 0 || !slices.Equal(*events, prefix) || !slices.Equal(s.Output, x("OLD-OUTPUT")) {
					t.Fatal("pending cache failure reached center", err, *events, *visits)
				}
			} else {
				wantEvents := append(prefix, "center", "top", "convert", "down", "query", "visit")
				if err != nil || *visits != 1 || s.Children != rows || !slices.Equal(*events, wantEvents) || !slices.Equal(s.Output, x("TOPCCENTERDOWN")) {
					t.Fatal("center bypassed cache/children or altered old Add handling", err, *events, *visits)
				}
			}
		})
	}
}
