package legacy

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"testing"
)

type defaultRandomState struct {
	Seed        [56]int32
	Next, NextP int
}

func TestDefaultFrameworkRandomAgainstOriginalConstructor(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_default_random.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "AE128D04D8BD10B2EF039222502CB22192B185928EA9D8285A943B3C90A43F01" {
		t.Fatal("original default Random evidence missing or changed", err)
	}
	var evidence struct {
		Website      string `json:"website_sha256"`
		Corelib      string `json:"corelib_sha256"`
		Instructions int    `json:"constructor_instructions"`
		Sites        []struct {
			Type, Method string
			Instructions int
			Offsets      []int
		}
		Cases []struct {
			Milliseconds   string
			Tick           int32
			Events         []string
			Initial, Final defaultRandomState
			Calls          []struct {
				Min, Max             int
				Result               *int
				Exception, Parameter *string
			}
		}
	}
	if err := json.Unmarshal(raw, &evidence); err != nil || evidence.Instructions != 4 || len(evidence.Cases) != 16 || evidence.Website != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" || evidence.Corelib != "CBBA0B14D43901FF3D92CC44EFE6A79149BFCAA3006C08CA05E186B2A75B54B5" {
		t.Fatal("incomplete original CLR constructor evidence", err)
	}
	if len(evidence.Sites) != 5 {
		t.Fatal("original Random call sites missing")
	}
	for n, want := range []struct {
		Type, Method string
		Instructions int
		Offsets      []int
	}{
		{"KeLin.WebSite.PageWap", "a", 3890, []int{13118}},
		{"KeLin.WebSite.WapLogin", "checkUser", 542, []int{1077}},
		{"KeLin.WebSite.CreatImage", "CreateCode", 74, []int{67}},
		{"KeLin.WebSite.CreatImage", "CreateImages", 199, []int{90}},
		{"KeLin.WebSite.WapReg", "Page_Load", 1521, []int{}},
	} {
		if !reflect.DeepEqual(evidence.Sites[n], want) {
			t.Fatal("original default constructor call site changed")
		}
	}
	state := func(r *FrameworkRandom) defaultRandomState { return defaultRandomState{r.seed, r.next, r.nextP} }
	for _, c := range evidence.Cases {
		t.Run(c.Milliseconds, func(t *testing.T) {
			ms, err := strconv.ParseUint(c.Milliseconds, 10, 64)
			if err != nil || tickCountMilliseconds(ms) != c.Tick {
				t.Fatal("signed 32-bit uptime wrap differs", err)
			}
			events := []string{}
			r, err := NewDefaultFrameworkRandom(func() (int32, error) { events = append(events, "tick"); return tickCountMilliseconds(ms), nil })
			if err != nil || !reflect.DeepEqual(events, c.Events) || state(r) != c.Initial || len(c.Calls) != 16 {
				t.Fatal("original constructor state/read count differs", err)
			}
			for n, call := range c.Calls {
				got, err := r.NextRange(call.Min, call.Max)
				if call.Exception != nil {
					if *call.Exception != "System.ArgumentOutOfRangeException" || call.Parameter == nil || *call.Parameter != "minValue" || !errors.Is(err, ErrLegacyRandomRange) {
						t.Fatal("original range error differs", n, err)
					}
				} else if err != nil || call.Result == nil || got != *call.Result {
					t.Fatal("original Next stream differs", n, got, call.Result, err)
				}
			}
			if state(r) != c.Final || !reflect.DeepEqual(events, c.Events) {
				t.Fatal("original stream state or constructor-only tick reads differ")
			}
		})
	}
}

func TestDefaultRandomUnavailableTickNeverFallsBackToTime(t *testing.T) {
	if r, err := NewDefaultFrameworkRandom(nil); r != nil || !errors.Is(err, ErrLegacyTickCountPending) {
		t.Fatal("nil tick source became a wall/crypto seed", err)
	}
	failure := errors.New("bounded uptime failure")
	reads := 0
	if r, err := NewDefaultFrameworkRandom(func() (int32, error) { reads++; return 123, failure }); r != nil || !errors.Is(err, failure) || reads != 1 {
		t.Fatal("failed tick was retried or became a usable Random", err)
	}
}

func TestBootClockMillisecondsAndWrap(t *testing.T) {
	for _, c := range []struct {
		Sec, Nsec int64
		Want      int32
	}{
		{0, 999999, 0}, {0, 1000000, 1}, {0, 999999999, 999}, {1, 0, 1000},
		{2147483, 647999999, 2147483647}, {2147483, 648000000, -2147483648},
		{4294967, 295999999, -1}, {4294967, 296000000, 0},
	} {
		if got, err := tickCountUptime(c.Sec, c.Nsec); err != nil || got != c.Want {
			t.Fatal("boot millisecond truncation/signed wrap differs", c, got, err)
		}
	}
	for _, c := range [][2]int64{{-1, 0}, {0, -1}, {0, 1000000000}} {
		if _, err := tickCountUptime(c[0], c[1]); !errors.Is(err, ErrLegacyTickCountPending) {
			t.Fatal("invalid native uptime became a valid seed", err)
		}
	}
}
