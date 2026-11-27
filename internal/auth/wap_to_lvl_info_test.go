package auth

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPToLvlInfoConstructorAndRawBackURLFallback(t *testing.T) {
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
			s := NewWAPToLvlInfoState()
			if s.WAPLoadBodyState == nil || s.SIDReadState == nil || s.INFO == nil || s.ERROR == nil || s.BackURL == nil || len(s.INFO)+len(s.ERROR)+len(s.BackURL) != 0 || s.LvlMoney != 0 {
				t.Fatal("original empty fields or shared base missing", s)
			}
			s.SiteID, s.UserID, s.User = x("early-site"), x("0"), nil
			earlySite, lateSite := &WAPUserModel{LvlRegular: x("early")}, &WAPUserModel{LvlRegular: append(x("late&raw"), 0xd800)}
			s.Site = earlySite
			s.INFO, s.ERROR = x("CLOSE"), x("MASTERNO")
			var events []string
			p := WAPToLvlInfoPageSteps{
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
					s.Site = lateSite
					return AdminLayoutURLtoWAP(value)
				},
				SiteText: func(site any, name string) (legacy.Text, error) {
					events = append(events, "site")
					if site != lateSite || name != "lvlRegular" || !reflect.DeepEqual(s.BackURL, tc.want) {
						t.Fatal("stale site or premature getter", site, name, s.BackURL)
					}
					return lateSite.LvlRegular, nil
				},
				Regular: func(value legacy.Text, key int32) (int64, error) {
					events = append(events, "regular")
					if !reflect.DeepEqual(value, lateSite.LvlRegular) || key != 10 {
						t.Fatal("wrong regular input", value, key)
					}
					return -9223372036854775808, nil
				},
			}
			wantEvents := []string{"query", "decode", "wap", "site", "regular"}
			if tc.formRead {
				wantEvents = []string{"query", "form", "decode", "wap", "site", "regular"}
			}
			if err := LoadWAPToLvlInfoPage(s, p); err != nil || !slices.Equal(events, wantEvents) || !reflect.DeepEqual(s.BackURL, tc.want) || s.User != nil || s.INFO.String() != "CLOSE" || s.ERROR.String() != "MASTERNO" || s.LvlMoney != -9223372036854775808 {
				t.Fatal("original backurl flow or guest access changed", s, events, err)
			}
		})
	}
}

func TestWAPToLvlInfoPageFailurePrefixes(t *testing.T) {
	x := legacy.TextFromString
	cause := errors.New("controlled level info dependency failure")
	stages := []string{"query", "form", "decode", "wap", "site", "regular"}
	for stop, stage := range stages {
		for _, missing := range []bool{false, true} {
			name := stage + "/error"
			if missing {
				name = stage + "/missing"
			}
			t.Run(name, func(t *testing.T) {
				s := NewWAPToLvlInfoState()
				s.BackURL, s.INFO, s.ERROR = x("prior"), x("old-info"), x("old-error")
				s.LvlMoney = 93
				var events []string
				call := func(current string, result legacy.Text) (legacy.Text, error) {
					events = append(events, current)
					if current == stage {
						return x("must-not-assign"), cause
					}
					return result, nil
				}
				p := WAPToLvlInfoPageSteps{
					Query:     func(legacy.Text) (legacy.Text, error) { return call("query", nil) },
					Form:      func(legacy.Text) (legacy.Text, error) { return call("form", x("form&raw")) },
					URLDecode: func(legacy.Text) (legacy.Text, error) { return call("decode", x("decoded&raw")) },
					URLToWAP:  func(legacy.Text) (legacy.Text, error) { return call("wap", x("done")) },
					SiteText:  func(any, string) (legacy.Text, error) { return call("site", x("regular")) },
					Regular:   func(legacy.Text, int32) (int64, error) { _, err := call("regular", nil); return 314, err },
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
					case "site":
						p.SiteText = nil
					case "regular":
						p.Regular = nil
					}
				}
				wantBack := []legacy.Text{x("prior"), nil, x("form&raw"), x("decoded&raw"), x("done"), x("done")}[stop]
				wantEvents, wantError := stages[:stop+1], cause
				if missing {
					wantEvents, wantError = stages[:stop], ErrWAPToLvlInfoPending
				}
				if err := LoadWAPToLvlInfoPage(s, p); !errors.Is(err, wantError) || !slices.Equal(events, wantEvents) || !reflect.DeepEqual(s.BackURL, wantBack) || s.INFO.String() != "old-info" || s.ERROR.String() != "old-error" || s.LvlMoney != 93 {
					t.Fatal("failure caught, reassigned, or continued", err, events, s)
				}
			})
		}
	}
}

func TestWAPToLvlInfoCommonLifecyclePrecedesPage(t *testing.T) {
	s := NewWAPToLvlInfoState()
	s.LvlMoney = 83
	var events []string
	base := WAPHomepageSteps{Bootstrap: WAPBootstrapSteps{CloseTip: func() (legacy.Text, error) {
		events = append(events, "tip")
		return legacy.TextFromString("closed"), nil
	}}, Body: WAPLoadBodySteps{Response: func() (*WAPPageResponse, error) {
		events = append(events, "response")
		return &WAPPageResponse{Set: func(WAPResponseProperty) error { events = append(events, "set"); return nil }, Write: func(legacy.Text) error { events = append(events, "write"); return nil }, End: func() error { events = append(events, "end"); return nil }}, nil
	}}}
	page := WAPToLvlInfoPageSteps{Query: func(legacy.Text) (legacy.Text, error) {
		t.Fatal("closed shared lifecycle entered derived page")
		return nil, nil
	}, SiteText: func(any, string) (legacy.Text, error) {
		t.Fatal("closed shared lifecycle entered site getter")
		return nil, nil
	}, Regular: func(legacy.Text, int32) (int64, error) {
		t.Fatal("closed shared lifecycle entered regular helper")
		return 0, nil
	}}
	if err := LoadWAPToLvlInfo(s, base, page); err != nil || !slices.Equal(events, []string{"tip", "response", "set", "response", "tip", "write", "response", "end"}) || s.BackURL == nil || len(s.BackURL) != 0 || s.LvlMoney != 83 {
		t.Fatal(events, s.BackURL, err)
	}
	if err := LoadWAPToLvlInfo(NewWAPToLvlInfoState(), WAPHomepageSteps{}, page); !errors.Is(err, ErrWAPBootstrapPending) {
		t.Fatal("missing shared bootstrap skipped into derived page", err)
	}
	if err := LoadWAPToLvlInfo(nil, base, page); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
	for _, invalid := range []*WAPToLvlInfoState{nil, {}, {WAPLoadBodyState: &WAPLoadBodyState{}}} {
		if err := LoadWAPToLvlInfoPage(invalid, page); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal("invalid base entered derived page", err)
		}
	}
}

func TestWAPToLvlInfoCurrentSiteAndRegularLeaf(t *testing.T) {
	x := legacy.TextFromString
	prefix := strings.Repeat("0|", 10)
	for _, tc := range []struct {
		name string
		site any
		want int64
		err  error
	}{
		{"nil-site", nil, 67, legacy.ErrCLRNullString},
		{"typed-nil-site", (*WAPUserModel)(nil), 67, legacy.ErrCLRNullString},
		{"null-regular", &WAPUserModel{}, 0, nil},
		{"missing-tenth", &WAPUserModel{LvlRegular: x("8|9")}, 0, nil},
		{"bad-number", &WAPUserModel{LvlRegular: x(prefix + "bad")}, 0, nil},
		{"overflow", &WAPUserModel{LvlRegular: x(prefix + "9223372036854775808")}, 0, nil},
		{"min-int64", &WAPUserModel{LvlRegular: x(prefix + " -9223372036854775808 ")}, -9223372036854775808, nil},
		{"ascii-padding", &WAPUserModel{LvlRegular: x(prefix + " +0009 ")}, 9, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := NewWAPToLvlInfoState()
			s.Site, s.LvlMoney = &WAPUserModel{LvlRegular: x(prefix + "100")}, 67
			regularCalls := 0
			p := WAPToLvlInfoPageSteps{
				Query:     func(legacy.Text) (legacy.Text, error) { return x("raw"), nil },
				URLDecode: func(v legacy.Text) (legacy.Text, error) { return v, nil },
				URLToWAP:  func(v legacy.Text) (legacy.Text, error) { s.Site = tc.site; return x("done"), nil },
				SiteText:  WAPUserModelAccessors().UserText,
				Regular: func(v legacy.Text, key int32) (int64, error) {
					regularCalls++
					if key != 10 {
						t.Fatal("wrong online reward index", key)
					}
					return legacy.CLRVisitLevelRegularZhCN(v, key), nil
				},
			}
			err := LoadWAPToLvlInfoPage(s, p)
			wantCalls := 1
			if tc.err != nil {
				wantCalls = 0
			}
			if !errors.Is(err, tc.err) || s.LvlMoney != tc.want || s.BackURL.String() != "done" || regularCalls != wantCalls {
				t.Fatal("getter exception and helper zero fallback conflated", err, s, regularCalls)
			}
			if tc.err == nil {
				s.Site = &WAPUserModel{LvlRegular: x(prefix + "31")}
				p.URLToWAP = func(v legacy.Text) (legacy.Text, error) { return v, nil }
				if err := LoadWAPToLvlInfoPage(s, p); err != nil || s.LvlMoney != 31 || regularCalls != 2 {
					t.Fatal("repeated page call reused cached regular", err, s.LvlMoney, regularCalls)
				}
			}
		})
	}
}
