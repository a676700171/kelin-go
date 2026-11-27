package auth

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPLoadDefaultsLatestSelectorPreservesFrameAndDisabledPaths(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct {
		name             string
		latest, selector bool
		fallback, want   string
		calls            int
	}{
		{"reference", true, true, "2", "3", 1},
		{"old-fixed2", true, false, "2", "2", 0},
		{"old-fixed5", true, false, "", "5", 0},
		{"disabled", false, true, "2", "3", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := NewWAPHomepageState()
			s.SiteID, s.Ver, s.UA = x("0"), x("3"), x("source-agent")
			s.SID1, s.CS, s.Lang, s.Width = x("identity"), x("266"), x("2"), x("390")
			before, frame := *s.SIDReadState, s.SIDReadState
			calls := 0
			p := WAPLoadDefaultsSteps{LatestLayoutOnly: tc.latest, LatestLayoutVersion: x(tc.fallback),
				AutoVersion: func(legacy.Text) (legacy.Text, error) { t.Fatal("explicit version ran auto"); return nil, nil }}
			if tc.selector {
				p.LatestLayoutSelector = func(version, ua, fallback legacy.Text) (legacy.Text, error) {
					calls++
					if version.String() != "3" || ua.String() != "source-agent" || fallback.String() != "2" || s.Ver.String() != "3" {
						t.Fatal("selector did not receive the original current frame", version, ua, fallback)
					}
					return version, nil
				}
			}
			if err := LoadWAPDefaults(s, p); err != nil {
				t.Fatal(err)
			}
			before.Ver = x(tc.want)
			if calls != tc.calls || s.SIDReadState != frame || !reflect.DeepEqual(before, *s.SIDReadState) {
				t.Fatal("selector changed identity or the old path", calls, s.SIDReadState)
			}
		})
	}
}

func TestWAPLoadDefaultsLatestSelectorErrorKeepsResolvedVersion(t *testing.T) {
	x := legacy.TextFromString
	s := NewWAPHomepageState()
	s.SiteID, s.Ver, s.UA = x("0"), x("0"), x("source-agent")
	before := *s.SIDReadState
	stop := errors.New("version dependency failed")
	err := LoadWAPDefaults(s, WAPLoadDefaultsSteps{LatestLayoutOnly: true, LatestLayoutVersion: x("2"),
		LatestLayoutSelector: func(version, ua, fallback legacy.Text) (legacy.Text, error) { return nil, stop }})
	if err != stop || !reflect.DeepEqual(before, *s.SIDReadState) {
		t.Fatal("selector failure became a fallback or changed the frame", err, s.SIDReadState)
	}
}

func TestWAPLoadDefaultsLatestSelectorFollowsOriginalSiteFailure(t *testing.T) {
	x := legacy.TextFromString
	s := NewWAPHomepageState()
	s.SiteID, s.Ver, s.BLL = x("1000"), x(""), &struct{}{}
	stop := errors.New("site lookup failed")
	err := LoadWAPDefaults(s, WAPLoadDefaultsSteps{LatestLayoutOnly: true,
		LookupSite: func(any, legacy.Text) (any, error) { return nil, stop },
		LatestLayoutSelector: func(legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error) {
			t.Fatal("selector ran before site success")
			return nil, nil
		}})
	if err != stop || s.Ver.String() != "" {
		t.Fatal("source site failure changed", err, s.Ver)
	}
}
