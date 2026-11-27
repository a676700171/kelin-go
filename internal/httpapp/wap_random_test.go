package httpapp

import (
	"context"
	"errors"
	"reflect"
	"strconv"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPDefaultRandomAssemblyIsLazyAndPerConstructor(t *testing.T) {
	reads := 0
	flow := LegacyFlow{TickCount: func() (int32, error) { reads++; return -2147483648, nil }, Now: func() time.Time { t.Fatal("default Random used business wall clock"); return time.Time{} }}
	stale := auth.WAPHomepageSteps{Input: auth.WAPLoadInputSteps{NewRandom: func() (auth.WAPChromeRandom, error) {
		t.Fatal("stale fixture Random survived production assembly")
		return nil, nil
	}}}
	p := flow.homepageSteps(context.Background(), stale, auth.WAPLiveIndexWebSteps{})
	if reads != 0 || p.Input.NewRandom == nil {
		t.Fatal("assembly eagerly read uptime or omitted factory")
	}
	first, err := p.Input.NewRandom()
	if err != nil {
		t.Fatal(err)
	}
	second, err := p.Input.NewRandom()
	if err != nil || first == second || reads != 2 {
		t.Fatal("independent constructors shared state or reread seed", err)
	}
	want := legacy.NewFrameworkRandom(-2147483648)
	for range 10 {
		expected, _ := want.NextRange(5000, 99999)
		a, err := first.NextRange(5000, 99999)
		if err != nil || a != expected {
			t.Fatal("default constructor negative seed differs", err)
		}
		b, err := second.NextRange(5000, 99999)
		if err != nil || b != expected {
			t.Fatal("second independent constructor stream differs", err)
		}
	}
	if reads != 2 {
		t.Fatal("Next reread TickCount instead of using the initialized seed")
	}
}

func TestWAPDefaultRandomSeedFailureStaysTerminal(t *testing.T) {
	failure := errors.New("bounded native uptime failure")
	reads := 0
	flow := LegacyFlow{TickCount: func() (int32, error) { reads++; return 999, failure }}
	p := flow.homepageSteps(context.Background(), auth.WAPHomepageSteps{}, auth.WAPLiveIndexWebSteps{})
	if value, err := p.Input.NewRandom(); !errors.Is(err, failure) || !authNullRandom(value) || reads != 1 {
		t.Fatal("missing TickCount became a usable Random or retried", err)
	}
}

func authNullRandom(value auth.WAPChromeRandom) bool {
	if value == nil {
		return true
	}
	r, ok := value.(*legacy.FrameworkRandom)
	return ok && r == nil
}

func TestWAPDefaultRandomRunsAfterOriginalCacheClears(t *testing.T) {
	for _, failed := range []bool{false, true} {
		t.Run(strconv.FormatBool(failed), func(t *testing.T) {
			text := legacy.TextFromString
			events := []string{}
			runtime := &auth.WAPCacheRuntime{
				Config: func(name legacy.Text) (legacy.Text, error) {
					if name.String() == "KL_OpenCache" || name.String() == "KL_OpenCacheTime" {
						return text("1"), nil
					}
					return text(""), nil
				},
				Connection: func(legacy.Text) (auth.WAPToolConnection, error) { return nil, nil },
				Clock:      func() (time.Time, error) { return time.Date(2026, 10, 30, 9, 0, 0, 0, legacy.Shanghai()), nil },
			}
			if err := runtime.Ensure(); err != nil {
				t.Fatal(err)
			}
			runtime.Clock = func() (time.Time, error) {
				events = append(events, "now")
				return time.Date(2026, 10, 30, 10, 0, 0, 0, legacy.Shanghai()), nil
			}
			key := text("1000/key")
			for _, add := range []func() error{
				func() error { return runtime.Temp.Load().Add(key, text("value")) },
				func() error { return runtime.Article.Load().Add(key, nil) },
				func() error { return runtime.BBS.Load().Add(key, nil) },
				func() error { return runtime.BBSRe.Load().Add(key, nil) },
				func() error { return runtime.Classes.Load().Add(key, nil) },
			} {
				if err := add(); err != nil {
					t.Fatal(err)
				}
			}
			failure, stop := errors.New("bounded default Random failure"), errors.New("bounded exit at TJ after initialized Random")
			flow := LegacyFlow{TickCount: func() (int32, error) {
				events = append(events, "tick")
				if failed {
					return 0, failure
				}
				return 12345, nil
			}}
			source := auth.WAPLoadSourceSteps{
				RequestValue: func(name legacy.Text) (legacy.Text, error) {
					if name.String() == "TJ" {
						events = append(events, "TJ")
						return nil, stop
					}
					return text(map[string]string{"siteid": "1000", "classid": "7", "sid": "-3-0-0-0-320"}[name.String()]), nil
				},
				Request: func() (*auth.WAPLoadInputRequest, error) {
					return &auth.WAPLoadInputRequest{ServerVariables: func() (*auth.WAPLoadInputVariables, error) {
						return &auth.WAPLoadInputVariables{Get: func(legacy.Text) (legacy.Text, error) { return text("wap.site.test"), nil }}, nil
					}}, nil
				},
				IndexOf: func(legacy.Text, legacy.Text) (int, error) { return -1, nil },
			}
			p := runtime.BindHomepage(auth.WAPHomepageSteps{Input: auth.WAPLoadInputSteps{Source: source, NewRandom: flow.newWAPRandom}}).Input
			clear := p.Prelude.ClearCache
			p.Prelude.ClearCache = func(kind auth.SIDCacheKind, key string) error {
				events = append(events, string(kind)+":"+key)
				return clear(kind, key)
			}
			s := auth.NewWAPHomepageState()
			s.R, s.FID = text("old-r"), text("old-fid")
			old := legacy.NewFrameworkRandom(1)
			s.Random = old
			err := auth.LoadWAPInput(s, p)
			want := []string{"now", "now", "ClearDataTemp:0", "ClearDataArticle:0", "ClearDataBBS:0", "ClearDataBBSRe:0", "ClearDataClass:0", "tick"}
			if failed {
				if !errors.Is(err, failure) || s.Random != old || s.R.String() != "old-r" || s.FID.String() != "old-fid" {
					t.Fatal("failed ctor overwrote the original local/R/FID or continued", err)
				}
			} else {
				want = append(want, "TJ")
				if !errors.Is(err, stop) || s.Random == old || s.R.String() != "11340" || s.FID.String() != "11340" {
					t.Fatal("original seed12345 nonce or constructor assignment differs", err)
				}
			}
			hour, err := runtime.Fields().Hour()
			if err != nil || hour != 10 || !reflect.DeepEqual(events, want) || runtime.Temp.Load().Count() != 0 || runtime.Article.Load().Count() != 0 || runtime.BBS.Load().Count() != 0 || runtime.BBSRe.Load().Count() != 0 || runtime.Classes.Load().Count() != 0 {
				t.Fatal("original pre-constructor cache/clock partial effects differ", err, events)
			}
		})
	}
}
