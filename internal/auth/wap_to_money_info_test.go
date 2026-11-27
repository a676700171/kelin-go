package auth

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPToMoneyInfoConstructorAndRawBackURLFallback(t *testing.T) {
	x := legacy.TextFromString
	raw := append(x("q='raw'&amp;a=1&b=2\uff3e%2526"), 0xd800)
	wapRaw := append(x("q='raw'&amp;a=1&amp;b=2&amp;%2526"), 0xd800)
	for _, tc := range []struct {
		name        string
		query, form legacy.Text
		want        legacy.Text
		formRead    bool
	}{
		{"raw-query", raw, x("ignored"), wapRaw, false},
		{"space-query", x(" "), x("ignored"), x(" "), false},
		{"null-query", nil, x("form&raw"), x("form&amp;raw"), true},
		{"empty-query", x(""), x("form&raw"), x("form&amp;raw"), true},
		{"null-default", nil, nil, x("myfile.aspx?siteid=late-site&amp;raw"), true},
		{"empty-default", x(""), x(""), x("myfile.aspx?siteid=late-site&amp;raw"), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := NewWAPToMoneyInfoState()
			if s.WAPLoadBodyState == nil || s.SIDReadState == nil || s.INFO == nil || s.ERROR == nil || s.BackURL == nil || len(s.INFO)+len(s.ERROR)+len(s.BackURL) != 0 {
				t.Fatal("original empty fields or shared base missing", s)
			}
			s.SiteID, s.UserID, s.User = x("early-site"), x("0"), nil
			s.INFO, s.ERROR = x("CLOSE"), x("MASTERNO")
			var events []string
			p := WAPToMoneyInfoPageSteps{
				Query: func(name legacy.Text) (legacy.Text, error) {
					events = append(events, "query")
					if name.String() != "backurl" {
						t.Fatal("invented page input", name)
					}
					return tc.query, nil
				},
				Form: func(name legacy.Text) (legacy.Text, error) {
					events = append(events, "form")
					if name.String() != "backurl" || !tc.formRead || !reflect.DeepEqual(s.BackURL, tc.query) {
						t.Fatal("query priority or assignment changed", name, s.BackURL)
					}
					s.SiteID = x("late-site&raw")
					return tc.form, nil
				},
				URLDecode: func(value legacy.Text) (legacy.Text, error) {
					events = append(events, "decode")
					want := tc.query
					if tc.formRead {
						want = tc.form
					}
					if want == nil || len(want) == 0 {
						want = x("myfile.aspx?siteid=late-site&raw")
					}
					if !reflect.DeepEqual(value, want) || !reflect.DeepEqual(s.BackURL, want) {
						t.Fatal("input normalized before original URLDecode", value, want, s.BackURL)
					}
					return value, nil
				},
				URLToWAP: func(value legacy.Text) (legacy.Text, error) {
					events = append(events, "wap")
					return AdminLayoutURLtoWAP(value)
				},
			}
			wantEvents := []string{"query", "decode", "wap"}
			if tc.formRead {
				wantEvents = []string{"query", "form", "decode", "wap"}
			}
			if err := LoadWAPToMoneyInfoPage(s, p); err != nil || !slices.Equal(events, wantEvents) || !reflect.DeepEqual(s.BackURL, tc.want) || s.User != nil || s.INFO.String() != "CLOSE" || s.ERROR.String() != "MASTERNO" {
				t.Fatal("original backurl flow or guest access changed", s, events, err)
			}
		})
	}
}

func TestWAPToMoneyInfoPageFailurePrefixes(t *testing.T) {
	x := legacy.TextFromString
	cause := errors.New("controlled money info dependency failure")
	stages := []string{"query", "form", "decode", "wap"}
	for stop, stage := range stages {
		for _, missing := range []bool{false, true} {
			name := stage + "/error"
			if missing {
				name = stage + "/missing"
			}
			t.Run(name, func(t *testing.T) {
				s := NewWAPToMoneyInfoState()
				s.BackURL, s.INFO, s.ERROR = x("prior"), x("old-info"), x("old-error")
				var events []string
				call := func(current string, result legacy.Text) (legacy.Text, error) {
					events = append(events, current)
					if current == stage {
						return x("must-not-assign"), cause
					}
					return result, nil
				}
				p := WAPToMoneyInfoPageSteps{
					Query:     func(legacy.Text) (legacy.Text, error) { return call("query", nil) },
					Form:      func(legacy.Text) (legacy.Text, error) { return call("form", x("form&raw")) },
					URLDecode: func(legacy.Text) (legacy.Text, error) { return call("decode", x("decoded&raw")) },
					URLToWAP:  func(legacy.Text) (legacy.Text, error) { return call("wap", x("done")) },
				}
				if missing {
					switch stage {
					case "query":
						p.Query = nil
					case "form":
						p.Form = nil
					case "decode":
						p.URLDecode = nil
					case "wap":
						p.URLToWAP = nil
					}
				}
				wantBack := []legacy.Text{x("prior"), nil, x("form&raw"), x("decoded&raw")}[stop]
				wantEvents, wantError := stages[:stop+1], cause
				if missing {
					wantEvents, wantError = stages[:stop], ErrWAPToMoneyInfoPending
				}
				if err := LoadWAPToMoneyInfoPage(s, p); !errors.Is(err, wantError) || !slices.Equal(events, wantEvents) || !reflect.DeepEqual(s.BackURL, wantBack) || s.INFO.String() != "old-info" || s.ERROR.String() != "old-error" {
					t.Fatal("failure caught, reassigned, or continued", err, events, s)
				}
			})
		}
	}
}

func TestWAPToMoneyInfoCommonLifecyclePrecedesPage(t *testing.T) {
	s := NewWAPToMoneyInfoState()
	var events []string
	base := WAPHomepageSteps{Bootstrap: WAPBootstrapSteps{CloseTip: func() (legacy.Text, error) {
		events = append(events, "tip")
		return legacy.TextFromString("closed"), nil
	}}, Body: WAPLoadBodySteps{Response: func() (*WAPPageResponse, error) {
		events = append(events, "response")
		return &WAPPageResponse{Set: func(WAPResponseProperty) error { events = append(events, "set"); return nil }, Write: func(legacy.Text) error { events = append(events, "write"); return nil }, End: func() error { events = append(events, "end"); return nil }}, nil
	}}}
	page := WAPToMoneyInfoPageSteps{Query: func(legacy.Text) (legacy.Text, error) {
		t.Fatal("closed shared lifecycle entered derived page")
		return nil, nil
	}}
	if err := LoadWAPToMoneyInfo(s, base, page); err != nil || !slices.Equal(events, []string{"tip", "response", "set", "response", "tip", "write", "response", "end"}) || s.BackURL == nil || len(s.BackURL) != 0 {
		t.Fatal(events, s.BackURL, err)
	}
	if err := LoadWAPToMoneyInfo(NewWAPToMoneyInfoState(), WAPHomepageSteps{}, page); !errors.Is(err, ErrWAPBootstrapPending) {
		t.Fatal("missing shared bootstrap skipped into derived page", err)
	}
	if err := LoadWAPToMoneyInfo(nil, base, page); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
	for _, invalid := range []*WAPToMoneyInfoState{nil, {}, {WAPLoadBodyState: &WAPLoadBodyState{}}} {
		if err := LoadWAPToMoneyInfoPage(invalid, page); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal("invalid base entered derived page", err)
		}
	}
}
