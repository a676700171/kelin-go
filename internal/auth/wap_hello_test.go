package auth

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

func TestWAPHelloOriginalClockSchedules(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_hello.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "F4DDEFA678DD119381AC6D6D57D565AC4B5CF566A6B7419E6FE22587939E5578" {
		t.Fatal("original GetHello evidence changed", err)
	}
	var fixture struct {
		AssemblySHA256            string `json:"assembly_sha256"`
		Instructions              int    `json:"instructions"`
		IsolatedCctorInstructions int    `json:"isolated_cctor_instructions"`
		NowCalls                  int    `json:"now_calls"`
		HourCalls                 int    `json:"hour_calls"`
		Cases                     []struct {
			Name      string      `json:"name"`
			Hours     []int       `json:"hours"`
			FailAt    int         `json:"fail_at"`
			Result    legacy.Text `json:"result"`
			Exception *string     `json:"exception"`
			Clocks    int         `json:"clocks"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || len(fixture.Cases) != 221 ||
		fixture.AssemblySHA256 != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" ||
		fixture.Instructions != 247 || fixture.IsolatedCctorInstructions != 56 || fixture.NowCalls != 10 || fixture.HourCalls != 10 {
		t.Fatal("incomplete original GetHello evidence", err)
	}
	clockFailure := errors.New("controlled clock failure")
	seen := map[string]bool{}
	scopes := map[string]int{}
	for _, c := range fixture.Cases {
		if seen[c.Name] || len(c.Hours) == 0 || len(c.Hours) > 10 || c.Clocks < 1 || c.Clocks > 10 {
			t.Fatal("invalid original clock schedule", c.Name)
		}
		seen[c.Name] = true
		for _, hour := range c.Hours {
			if hour < 0 || hour > 23 {
				t.Fatal("invalid original clock hour", c.Name, hour)
			}
		}
		for _, prefix := range []string{"constant-", "boundary-", "changing-", "clock-error-"} {
			if strings.HasPrefix(c.Name, prefix) {
				scopes[prefix]++
			}
		}
		// UTC represents the same instant as the injected Shanghai wall clock.
		// Both inputs must follow the original local-hour results and read count.
		for _, utc := range []bool{false, true} {
			clocks := 0
			now := func() (time.Time, error) {
				clocks++
				at := clocks - 1
				if at >= len(c.Hours) {
					at = len(c.Hours) - 1
				}
				date := time.Date(2000, 1, 2, c.Hours[at], 0, 0, 0, legacy.Shanghai())
				if utc {
					date = date.UTC()
				}
				if clocks == c.FailAt {
					return date, clockFailure
				}
				return date, nil
			}
			got, err := GetWAPHello(now)
			if c.Exception == nil {
				if err != nil || c.FailAt != 0 {
					t.Fatalf("original GetHello %s/UTC=%t unexpected error: %v", c.Name, utc, err)
				}
			} else if *c.Exception != "System.InvalidOperationException" || !errors.Is(err, clockFailure) || c.FailAt != c.Clocks {
				t.Fatalf("original GetHello %s/UTC=%t clock failure changed: %v", c.Name, utc, err)
			}
			if clocks != c.Clocks || !reflect.DeepEqual(got, c.Result) {
				t.Fatalf("original GetHello %s/UTC=%t differs: output=%v/%v clocks=%d/%d", c.Name, utc, got, c.Result, clocks, c.Clocks)
			}
		}
	}
	if scopes["constant-"] != 24 || scopes["boundary-"] != 120 || scopes["changing-"] != 32 || scopes["clock-error-"] != 45 {
		t.Fatal("original GetHello schedule scope changed", scopes)
	}
}

func TestWAPHelloMissingClockStaysPending(t *testing.T) {
	got, err := GetWAPHello(nil)
	if got != nil || !errors.Is(err, ErrWAPExtendPending) {
		t.Fatal("missing GetHello clock became business success", got, err)
	}
}
