package auth

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

type preludeCacheFixture struct {
	Enabled, Interval *string
	LastHour          int32 `json:"last_hour"`
}

type preludeCase struct {
	Initial, Selected, Prepared, Result map[string]*string
	CacheInitial                        preludeCacheFixture `json:"cache_initial"`
	CacheResult                         preludeCacheFixture `json:"cache_result"`
	Query, Body, Failure                string
	CookieHeader                        string  `json:"cookie_header"`
	ServerHost                          *string `json:"server_host"`
	SessionSID1                         *string `json:"session_sid1"`
	RunSource                           bool    `json:"run_source"`
	Hours                               []int
	Nonce                               int
	Events                              []string
	Error                               *string
	ErrorMessage                        *string `json:"error_message"`
	ErrorStage                          *string `json:"error_stage"`
}

func preludeFields(s *SIDPreludeState) map[string]*legacy.Text {
	fields := sidFieldMap(&s.SIDReadState)
	fields["classid"], fields["r"] = &s.ClassID, &s.R
	return fields
}

func preparePreludeCase(t *testing.T, c preludeCase) (*SIDPreludeState, SIDPrelude, *[]string) {
	t.Helper()
	state := &SIDPreludeState{}
	fields := preludeFields(state)
	if len(fields) != len(c.Initial) {
		t.Fatal("missing original initial fields")
	}
	for name, field := range fields {
		*field = unhexSIDText(t, c.Initial[name])
	}
	cache := &SIDCacheState{Enabled: unhexSIDText(t, c.CacheInitial.Enabled), Interval: unhexSIDText(t, c.CacheInitial.Interval), LastHour: c.CacheInitial.LastHour}
	events := []string{}
	clockIndex := 0
	step := SIDPrelude{Cache: cache, Now: func() time.Time {
		events = append(events, "now")
		if clockIndex >= len(c.Hours) {
			t.Fatal("unexpected clock read")
		}
		hour := c.Hours[clockIndex]
		clockIndex++
		return time.Date(2024, 10, 28, hour, 0, 0, 0, legacy.Shanghai())
	}, ClearCache: func(kind SIDCacheKind, site string) error {
		events = append(events, string(kind)+":"+site)
		if string(kind) == c.Failure {
			return errors.New("probe:" + c.Failure)
		}
		return nil
	}, Nonce: func() (int, error) {
		events = append(events, "random:5000:99999")
		if c.Failure == "random" {
			return 0, errors.New("probe:random")
		}
		return c.Nonce, nil
	}}
	return state, step, &events
}

func TestSIDPreludeAgainstOriginalILAndFullInputInterval(t *testing.T) {
	for _, live := range []bool{false, true} {
		t.Run(fmt.Sprintf("live-fields=%v", live), func(t *testing.T) { testSIDPreludeOriginalInterval(t, live) })
	}
}

func preparePreludeCaseWithOwner(t *testing.T, c preludeCase, live bool) (*SIDPreludeState, SIDPrelude, *[]string) {
	t.Helper()
	state, step, events := preparePreludeCase(t, c)
	if !live {
		return state, step, events
	}
	initial := step.Cache
	runtime := &WAPCacheRuntime{
		Config: func(name legacy.Text) (legacy.Text, error) {
			switch name.String() {
			case "KL_OpenCache":
				return initial.Enabled, nil
			case "KL_OpenCacheTime":
				return initial.Interval, nil
			default:
				return legacy.TextFromString(""), nil
			}
		},
		Connection: func(legacy.Text) (WAPToolConnection, error) { return nil, nil },
		Clock: func() (time.Time, error) {
			return time.Date(2024, 10, 28, int(initial.LastHour), 0, 0, 0, legacy.Shanghai()), nil
		},
	}
	if err := runtime.Ensure(); err != nil {
		t.Fatal(err)
	}
	// A static checkpoint can be outside today's 0..23 hour range.
	if err := runtime.Fields().SetHour(initial.LastHour); err != nil {
		t.Fatal(err)
	}
	step.Cache, step.Fields = nil, runtime.Fields()
	now := step.Now
	step.Now = nil
	step.Clock = func() (time.Time, error) { return now(), nil }
	return state, step, events
}

func testSIDPreludeOriginalInterval(t *testing.T, live bool) {
	raw, err := os.ReadFile(filepath.Join("testdata", "csharp_sid_prelude.json"))
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct{ Cases []preludeCase }
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if len(fixture.Cases) != 404 {
		t.Fatal("incomplete original SID prelude vectors")
	}
	for i, c := range fixture.Cases {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			values, err := legacy.ParseRequestValues(c.Query, []byte(c.Body), "utf-8")
			if err != nil {
				t.Fatal(err)
			}
			state, step, events := preparePreludeCaseWithOwner(t, c, live)
			checkState := func(want map[string]*string) {
				t.Helper()
				fields := preludeFields(state)
				if len(want) != len(fields) {
					t.Fatal("missing original output field")
				}
				for name, field := range fields {
					if !reflect.DeepEqual(*field, unhexSIDText(t, want[name])) {
						t.Errorf("%s got %04X want %04X", name, *field, unhexSIDText(t, want[name]))
					}
				}
			}
			errorStage := ""
			if c.RunSource {
				err = SelectRequestSID(values, legacy.InputFilter{}, unhexSIDText(t, c.ServerHost), legacy.TextFromString(c.CookieHeader), &state.SIDRequestState)
				if err != nil {
					errorStage = "ProbeSIDSource"
				}
			}
			checkState(c.Selected)
			if err == nil {
				err = step.Prepare(values, legacy.InputFilter{}, state)
				if err != nil {
					errorStage = "ProbeSIDPrelude"
				}
			}
			checkState(c.Prepared)
			if err == nil {
				ReadSIDFields(&state.SIDReadState, unhexSIDText(t, c.SessionSID1))
			}
			checkError := func() {
				t.Helper()
				if c.Error == nil {
					if err != nil {
						t.Fatal(err)
					}
					return
				}
				if err == nil {
					t.Fatal("original error was swallowed")
				}
				if *c.Error == "System.NullReferenceException" {
					if !errors.Is(err, ErrSIDSourceNull) {
						t.Fatal("wrong source null error")
					}
				} else if *c.Error != "System.InvalidOperationException" || c.ErrorMessage == nil || err.Error() != *c.ErrorMessage {
					t.Fatalf("wrong original boundary error: %v", err)
				}
			}
			checkEffects := func() {
				t.Helper()
				checkState(c.Result)
				if !reflect.DeepEqual(*events, c.Events) {
					t.Errorf("events got %v want %v", *events, c.Events)
				}
				want := SIDCacheState{Enabled: unhexSIDText(t, c.CacheResult.Enabled), Interval: unhexSIDText(t, c.CacheResult.Interval), LastHour: c.CacheResult.LastHour}
				var got SIDCacheState
				if live {
					if step.Cache != nil {
						t.Fatal("live fields retained the legacy snapshot")
					}
					var readErr error
					got.Enabled, readErr = step.Fields.Text("enabled")
					if readErr != nil {
						t.Fatal(readErr)
					}
					got.Interval, readErr = step.Fields.Text("interval")
					if readErr != nil {
						t.Fatal(readErr)
					}
					got.LastHour, readErr = step.Fields.Hour()
					if readErr != nil {
						t.Fatal(readErr)
					}
				} else {
					got = *step.Cache
				}
				if !reflect.DeepEqual(got, want) {
					t.Errorf("cache state got %+v want %+v", got, want)
				}
				checkError()
			}
			if c.ErrorStage != nil && errorStage != *c.ErrorStage {
				t.Errorf("error stage got %s want %s", errorStage, *c.ErrorStage)
			}
			checkEffects()
			if c.RunSource {
				state, step, events = preparePreludeCaseWithOwner(t, c, live)
				err = step.ReadRequestSID(values, legacy.InputFilter{}, unhexSIDText(t, c.ServerHost), legacy.TextFromString(c.CookieHeader), unhexSIDText(t, c.SessionSID1), state)
				checkEffects()
			}
		})
	}
}

func TestSIDPreludeUsesShanghaiAndPreservesCheckpointOnFailure(t *testing.T) {
	state := &SIDPreludeState{SIDRequestState: SIDRequestState{SIDReadState: SIDReadState{SiteID: legacy.TextFromString("00")}}, R: legacy.TextFromString("old")}
	cache := &SIDCacheState{Enabled: legacy.TextFromString("1"), Interval: legacy.TextFromString("1"), LastHour: 9}
	failure := errors.New("cache failure")
	step := SIDPrelude{Cache: cache, Now: func() time.Time { return time.Date(2024, 10, 28, 2, 0, 0, 0, time.UTC) },
		ClearCache: func(kind SIDCacheKind, site string) error {
			if kind != SIDCacheTemp || site != "0" {
				t.Fatal("cache order changed")
			}
			return failure
		}, Nonce: func() (int, error) { t.Fatal("random ran after cache failure"); return 0, nil }}
	if err := step.Prepare(legacy.RequestValues{}, legacy.InputFilter{}, state); !errors.Is(err, failure) {
		t.Fatal("Shanghai hour did not trigger the original branch")
	}
	if cache.LastHour != 10 || state.SiteID.String() != "00" || state.ClassID.String() != "0" || state.R.String() != "old" {
		t.Fatal("partial normalized/checkpoint state was not preserved")
	}
}
