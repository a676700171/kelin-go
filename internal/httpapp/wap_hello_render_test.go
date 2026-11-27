package httpapp

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type wapHelloClockFailure struct{}

func (*wapHelloClockFailure) Error() string   { return "controlled render clock failure" }
func (*wapHelloClockFailure) CLRType() string { return "System.InvalidOperationException" }

func TestWAPHelloRenderOriginalBeforeFieldInitDirectCall(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_hello_cold.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "F4B674F13A70155A9F9E5F5C6CFE7BB2764FBF7632C683F790D437B9B31B4BF7" {
		t.Fatal("original direct IL initialization evidence changed", err)
	}
	var c struct {
		Assembly                 string `json:"assembly_sha256"`
		CLR                      string `json:"clr_sha256"`
		First, Second            legacy.Text
		FirstInitialization      []string `json:"first_initialization"`
		AfterFieldInitialization []string `json:"after_field_initialization"`
		FinalInitialization      []string `json:"final_initialization"`
		FirstClocks              int      `json:"first_clocks"`
		SecondClocks             int      `json:"second_clocks"`
	}
	if err := json.Unmarshal(raw, &c); err != nil || c.Assembly != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || c.CLR != "CBBA0B14D43901FF3D92CC44EFE6A79149BFCAA3006C08CA05E186B2A75B54B5" || len(c.FirstInitialization) != 0 || len(c.AfterFieldInitialization) != 9 || c.FirstClocks != 5 || c.SecondClocks != 5 {
		t.Fatal("incomplete original cold-direct evidence", err)
	}
	clocks := 0
	events := []string{}
	date := time.Date(2000, 1, 2, 3, 4, 5, 123000000, legacy.Shanghai())
	cache := &auth.WAPCacheRuntime{
		Config: func(name legacy.Text) (legacy.Text, error) {
			events = append(events, "config:"+name.String())
			return legacy.Text{}, nil
		},
		Connection: func(name legacy.Text) (auth.WAPToolConnection, error) {
			events = append(events, "connection:"+name.String())
			return nil, nil
		},
		Clock: func() (time.Time, error) { events = append(events, "initial-clock"); return date, nil },
	}
	f := LegacyFlow{WAPCache: cache, Now: func() time.Time { clocks++; return date }}
	p := f.wapRendering(context.Background())
	got, err := p.Extend.Hello()
	if err != nil || !reflect.DeepEqual(got, c.First) || clocks != c.FirstClocks || !reflect.DeepEqual(events, c.FirstInitialization) {
		t.Fatal("field-free direct Hello eagerly initialized WapTool", got, err, clocks, events)
	}
	if _, err := cache.InstanceName(); err != nil || !reflect.DeepEqual(events, c.AfterFieldInitialization) {
		t.Fatal("actual field access changed original initialization order", err, events)
	}
	clocks = 0
	got, err = p.Extend.Hello()
	if err != nil || !reflect.DeepEqual(got, c.Second) || clocks != c.SecondClocks || !reflect.DeepEqual(events, c.FinalInitialization) {
		t.Fatal("warm direct Hello repeated initializer or changed clocks", got, err, clocks, events)
	}
}

func TestWAPHelloRenderOriginalCompletePipeline(t *testing.T) {
	f := runtimeWAPRender(t)
	raw, err := os.ReadFile("testdata/csharp_wap_hello_render.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "6F0A9255B31A1CF9FB949FEDADBAF9F8A6B78C47D7399A13490411BD3813A972" {
		t.Fatal("original complete Hello renderer evidence changed", err)
	}
	var fixture struct {
		Assembly string `json:"assembly_sha256"`
		Cases    []struct {
			wapCodeRenderCase
			Hours  []int
			FailAt int `json:"fail_at"`
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || len(fixture.Cases) != 6120 || fixture.Assembly != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" {
		t.Fatal("incomplete original full Hello pipeline corpus", err)
	}
	failed, normal := 0, 0
	for n, c := range fixture.Cases {
		if len(c.Hours) == 0 || len(c.Hours) > 21 {
			t.Fatal("invalid full renderer clock schedule", n)
		}
		calls := 0
		failure := &wapHelloClockFailure{}
		clock := func() (time.Time, error) {
			calls++
			if calls == c.FailAt {
				return time.Time{}, failure
			}
			at := calls - 1
			if at >= len(c.Hours) {
				at = len(c.Hours) - 1
			}
			return time.Date(2000, 1, 2, c.Hours[at], 4, 5, 123000000, legacy.Shanghai()), nil
		}
		flow := f
		flow.Now = func() time.Time {
			if c.FailAt != 0 {
				t.Fatal("controlled error test bypassed its error-valued clock", n)
			}
			d, err := clock()
			if err != nil {
				t.Fatal(err)
			}
			return d
		}
		var got wapRenderObserved
		if c.FailAt == 0 {
			got = observeRenderCase(t, flow, c.wapCodeRenderCase)
			if got.Clocks != calls {
				t.Fatal("production clock reads were not observed", n, got.Clocks, calls)
			}
			normal++
		} else {
			// Only the two existing clock boundaries are controlled, as in the CLR
			// oracle. The complete original orchestration/real helper still runs.
			got = observeRenderCase(t, flow, c.wapCodeRenderCase, func(p *auth.WAPRenderSteps) {
				p.Extend.Now = clock
				p.Extend.Hello = func() (legacy.Text, error) { return auth.GetWAPHello(clock) }
			})
			if got.Clocks != 0 || !errors.Is(got.Err, failure) || got.Text != nil || calls != c.FailAt {
				t.Fatal("original clock failure was swallowed, retried or became partial success", n, got.Err, calls)
			}
			got.Clocks = calls
			failed++
		}
		checkRenderCase(t, c.wapCodeRenderCase, got)
	}
	if normal != 5940 || failed != 180 {
		t.Fatal("original full pipeline corpus was narrowed", normal, failed)
	}
	t.Log("5940 original warm complete pipeline states and 180 controlled prelude/helper clock failures matched; actual production clock/model/culture/Random/Lunar/UBB/language binding, no HTTP/permissions/payment claim")
}

func TestWAPHelloRenderColdSharedOwnerAndStickyFailure(t *testing.T) {
	f := runtimeWAPRender(t)
	text := legacy.TextFromString
	clocks, configReads, providerReads := 0, 0, 0
	events := []string{}
	f.Now = func() time.Time {
		clocks++
		events = append(events, "clock")
		return time.Date(2000, 1, 2, 3, 4, 5, 123000000, legacy.Shanghai())
	}
	f.WAPCache = &auth.WAPCacheRuntime{
		Config: func(key legacy.Text) (legacy.Text, error) {
			configReads++
			events = append(events, "config:"+key.String())
			return f.WAPSettings.GetAppString(key)
		},
		Connection: func(legacy.Text) (auth.WAPToolConnection, error) {
			providerReads++
			events = append(events, "provider")
			return nil, nil
		},
		Clock:   func() (time.Time, error) { return f.Now(), nil },
		IndexOf: auth.NewWAPCultureSteps(f.Culture).IndexOf,
	}
	p := f.wapRendering(context.Background())
	p.Observe = func(name string) { events = append(events, name) }
	if clocks != 0 || configReads != 0 || providerReads != 0 {
		t.Fatal("render builder initialized WapTool eagerly")
	}
	w := &auth.WAPWMLContext{Ver: text("4"), CSS: text(""), HTTPStart: text("http://site.test/"), Lang: text("0"), DefaultLang: text("0")}
	for n, count := range []int{17, 32} {
		got, err := p.Convert(text("[hello]"), w)
		if err != nil || got.String() != "\u5348\u591c\u597d\uff01" || clocks != count || providerReads != 1 {
			t.Fatal("Hello did not share one lazy initializer or changed its fresh clock reads", n, got, err, clocks, providerReads)
		}
	}
	firstStage, initClocks, hellos := -1, 0, 0
	for n, event := range events {
		if event == "ToWML" && firstStage < 0 {
			firstStage = n
		}
		if firstStage < 0 && event == "clock" {
			initClocks++
		}
		if event == "GetHello" {
			hellos++
		}
	}
	if initClocks != 2 || hellos != 2 {
		t.Fatal("original initializer did not precede render stages", events)
	}
	f.WAPCache = &auth.WAPCacheRuntime{Config: f.WAPSettings.GetAppString,
		Connection: func(legacy.Text) (auth.WAPToolConnection, error) { providerReads++; return nil, nil },
		Clock:      func() (time.Time, error) { return f.Now(), nil }, IndexOf: auth.NewWAPCultureSteps(f.Culture).IndexOf}
	p = f.wapRendering(context.Background())
	// Original BeforeFieldInit allows the field-free direct IL call to run
	// without a cctor. The later whole-render call reaches static cache fields.
	got, err := p.Extend.Hello()
	if err != nil || got.String() != "\u5348\u591c\u597d\uff01" || clocks != 37 || providerReads != 1 {
		t.Fatal("direct Hello incorrectly forced field initialization", got, err, clocks, providerReads)
	}
	got, err = p.Convert(text("[hello]"), w)
	if err != nil || got.String() != "\u5348\u591c\u597d\uff01" || clocks != 54 || providerReads != 2 {
		t.Fatal("direct and render Hello did not share one owner", got, err, clocks, providerReads)
	}
	initialFailure := errors.New("controlled static configuration failure")
	configReads, clocks = 0, 0
	f.WAPCache = &auth.WAPCacheRuntime{Config: func(legacy.Text) (legacy.Text, error) { configReads++; return nil, initialFailure },
		Connection: func(legacy.Text) (auth.WAPToolConnection, error) {
			t.Fatal("provider ran after failed initializer")
			return nil, nil
		},
		Clock: func() (time.Time, error) { clocks++; return time.Time{}, nil }, IndexOf: auth.NewWAPCultureSteps(f.Culture).IndexOf}
	p = f.wapRendering(context.Background())
	stages := []string{}
	p.Observe = func(name string) { stages = append(stages, name) }
	for n := 0; n < 2; n++ {
		got, err := p.Convert(text("[hello]"), w)
		var init *auth.WAPToolInitializationError
		if got != nil || !errors.As(err, &init) || !errors.Is(err, initialFailure) {
			t.Fatal("Hello escaped sticky initialization failure", got, err)
		}
	}
	if configReads != 1 || clocks != 0 || len(stages) != 0 {
		t.Fatal("sticky initializer was retried or greeting/rendering ran", configReads, clocks, stages)
	}
	f = runtimeWAPRender(t)
	f.Now = nil
	got, err = f.wapRendering(context.Background()).Convert(text("[hello]"), w)
	if got != nil || !errors.Is(err, auth.ErrWAPExtendPending) || !strings.Contains(err.Error(), "DateTime.Now") {
		t.Fatal("missing clock became a fixed greeting", got, err)
	}
	if !reflect.DeepEqual(w.Ver, text("4")) {
		t.Fatal("conversion changed WML version")
	}
}
