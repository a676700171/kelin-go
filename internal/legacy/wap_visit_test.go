package legacy

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestOriginalWAPVisit(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_visit.json")
	if err != nil {
		t.Fatal(err)
	}
	var oracle struct {
		Cases []struct {
			Date, User, Action, Failure string
			Present                     bool
			Elapsed                     int64
			Profile                     int
			Referer                     *string
			Events                      []string
		}
	}
	if err = json.Unmarshal(raw, &oracle); err != nil {
		t.Fatal(err)
	}
	if len(oracle.Cases) != 896 {
		t.Fatal("original visit evidence incomplete")
	}
	for i, c := range oracle.Cases {
		now, err := time.ParseInLocation("2006-01-02T15:04:05", c.Date, Shanghai())
		if err != nil {
			t.Fatal(err)
		}
		var events []string
		failure, _ := strconv.Atoi(c.Failure)
		injected := errors.New("probe:visit")
		event := func(value string) error {
			events = append(events, value)
			if len(events) == failure {
				return injected
			}
			return nil
		}
		steps := WAPVisitSteps{
			Now:     func() (time.Time, error) { return now, event("now") },
			Browser: func(ua string) (string, error) { return "browser-probe", event("browser:" + ua) },
			OS:      func(ua string) (string, error) { return "os-probe", event("os:" + ua) },
			Request: func() error { return event("request") },
			ServerVariable: func(name string) (Text, error) {
				var value Text
				if c.Referer != nil {
					value = TextFromString(*c.Referer)
				}
				return value, event("server:" + name)
			},
			IsOnline: func(site, user, ip string) (bool, error) {
				return c.Present, event("online:" + site + ":" + user + ":" + ip)
			},
			Elapsed: func(site, user, ip, unit string) (int64, error) {
				return c.Elapsed, event("elapsed:" + site + ":" + user + ":" + ip + ":" + unit)
			},
			Regular: func(value string, key int) (int64, error) {
				return 3, event(fmt.Sprintf("regular:%s:%d", value, key))
			},
			Update:     func(sql string) error { return event("sql:" + sql) },
			Config:     func(name string) (string, error) { return "probe", event("config:" + name) },
			NewCounter: func(instance string) error { return event("new-count:" + instance) },
			ReadCounter: func(owner string) (*WAPVisitCounter, error) {
				err := event("counter:" + owner)
				if c.Profile == 0 {
					return nil, err
				}
				model := &WAPVisitCounter{Date: now.AddDate(0, 0, -1), Month: "old", Year: "old", Week: "old", IP: "old", Today: 9, NowMonth: 13}
				if c.Profile == 1 {
					model.Date, model.Month, model.Year, model.Week, model.IP, model.Total = now, strconv.Itoa(int(now.Month())), strconv.Itoa(now.Year()), strconv.Itoa(VisitWeek(now)), "127.0.0.1", 123
				}
				return model, err
			},
			// Only these fixed original actions are replayed. This is not a
			// production replacement for unverified culture-search inputs.
			Contains: func(text, needle string) (bool, error) { return strings.Contains(text, needle), nil },
		}
		result := RunWAPVisit(WAPVisitInput{Action: c.Action, UA: "agent", SiteID: "1000", UserID: c.User, ClassID: "7", Owner: "wap", Nickname: "admin", IP: "127.0.0.1", LevelRegular: "rate-probe"}, steps)
		if !reflect.DeepEqual(events, c.Events) {
			t.Fatalf("visit case %d differs\ngot %q\nwant %q", i, events, c.Events)
		}
		if failure > 0 && len(events) == failure {
			if !errors.Is(result, injected) {
				t.Fatalf("case %d discarded suppressed diagnostic: %v", i, result)
			}
		} else if !c.Present && c.Profile == 0 {
			if !errors.Is(result, ErrWAPVisitNullCounter) {
				t.Fatalf("case %d silently substituted a counter: %v", i, result)
			}
		} else if result != nil {
			t.Fatalf("case %d unexpected diagnostic: %v", i, result)
		}
	}
}

func TestOriginalVisitWeekCompleteGregorianCycle(t *testing.T) {
	weeks, err := os.ReadFile("testdata/csharp_visit_weeks.bin")
	if err != nil || len(weeks) != 146097 {
		t.Fatal("original Gregorian cycle evidence incomplete", err)
	}
	day := time.Date(2000, 1, 1, 0, 0, 0, 0, Shanghai())
	for _, expected := range weeks {
		if got := VisitWeek(day); got != int(expected) {
			t.Fatalf("%s: got %d, original %d", day.Format("2006-01-02"), got, expected)
		}
		day = day.AddDate(0, 0, 1)
	}
	// The production calculation must use Beijing's calendar date.
	utc := time.Date(2026, 1, 4, 16, 0, 0, 0, time.UTC)
	if got := VisitWeek(utc); got != 2 {
		t.Fatal("visit week used host/UTC instead of Beijing calendar", got)
	}
}

func TestWAPVisitMissingSteps(t *testing.T) {
	called := false
	err := RunWAPVisit(WAPVisitInput{}, WAPVisitSteps{Now: func() (time.Time, error) { called = true; return time.Time{}, nil }})
	if !errors.Is(err, ErrWAPVisitDependencies) || called {
		t.Fatal("partially configured visit executed", err, called)
	}
}
