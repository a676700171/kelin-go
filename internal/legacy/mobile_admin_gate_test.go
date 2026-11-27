package legacy

import (
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"testing"
)

func TestOriginalMobileAdminGateAndRecheck(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_mobile_admin_gate.json")
	if err != nil {
		t.Fatal(err)
	}
	var oracle struct {
		Gates []struct {
			User, Role, Admin, Lang, Back, Result string
			Events                                []string
		}
		Passwords []struct {
			Role, Check, Stored, Input, Flag, Failure, Result string
			Events                                            []string
		}
	}
	if err := json.Unmarshal(raw, &oracle); err != nil {
		t.Fatal(err)
	}
	if len(oracle.Gates) != 144 || len(oracle.Passwords) != 1122 {
		t.Fatal("original mobile admin oracle incomplete")
	}
	for i, c := range oracle.Gates {
		d, err := PrepareMobileManagerGate(MobileManagerContext{UserID: c.User, Role: c.Role, ClassAdmin: c.Admin, Lang: c.Lang, BackURL: c.Back, HTTPStart: "http://wap.example.test/", SiteID: "1000", ClassID: "0", SID: "token-5-0-0-0-390"})
		if err != nil {
			t.Fatal(err)
		}
		result := "ended"
		var events []string
		switch {
		case d.Redirect != "":
			events = append(events, "redirect:"+d.Redirect)
		case d.Tip != "":
			events = append(events, "tip:"+d.Tip+":"+d.BackURL)
		case d.NeedsRecheck:
			events = append(events, "recheck")
			result = "returned"
		default:
			t.Fatal("gate silently allowed without recheck")
		}
		if result != c.Result || !reflect.DeepEqual(events, c.Events) {
			t.Fatalf("gate %d: %q %q vs %q %q", i, result, events, c.Result, c.Events)
		}
	}
	for i, c := range oracle.Passwords {
		var events []string
		failure := errors.New("probe:update")
		state, err := RunMobileAdminRecheck(c.Role, c.Stored, c.Check, MobileAdminRecheckSteps{
			Visit:        func() error { events = append(events, "visit:进入后台管理!"); return nil },
			ReadPassword: func() (string, error) { events = append(events, "request:needpassword"); return c.Input, nil },
			ReadFlag:     func() (string, error) { events = append(events, "flag:1000:1000:127.0.0.1"); return c.Flag, nil },
			WriteFlag: func(flag string) error {
				// Recorded T-SQL is evidence only; production uses structured SQL.
				events = append(events, "update [fcount] set SubMoneyFlag='"+flag+"' where fip='127.0.0.1' and fuserid=1000 and userid=1000")
				if c.Failure == "update" {
					return failure
				}
				return nil
			},
		})
		result := "returned"
		if err != nil {
			if !errors.Is(err, failure) {
				t.Fatalf("password %d: %v", i, err)
			}
			result = "update-error"
		} else if !state.Allowed {
			events = append(events, "url", "password:"+state.Tip+":admin/addclasswap.aspx?siteid=1000&classid=0&needpassword=old&sid=token")
			result = "ended"
		}
		if result != c.Result || !reflect.DeepEqual(events, c.Events) {
			t.Fatalf("password %d (%q/%q/%q/%q/%q): %q %q vs %q %q", i, c.Role, c.Check, c.Stored, c.Input, c.Flag, result, events, c.Result, c.Events)
		}
	}
}

func TestMobileAdminRecheckStopsAtFailedBoundary(t *testing.T) {
	failure := errors.New("boundary failed")
	for stop := 0; stop < 4; stop++ {
		calls := 0
		step := func() error {
			n := calls
			calls++
			if n == stop {
				return failure
			}
			return nil
		}
		d, err := RunMobileAdminRecheck("00", MD5("plain"), "", MobileAdminRecheckSteps{
			Visit:        step,
			ReadPassword: func() (string, error) { return "plain", step() },
			ReadFlag:     func() (string, error) { return "ADMPASS,", step() },
			WriteFlag:    func(string) error { return step() },
		})
		if !errors.Is(err, failure) || d.Allowed || calls != stop+1 {
			t.Fatalf("stop %d: %+v, %v, calls=%d", stop, d, err, calls)
		}
	}
}

func TestMobileAdminCultureBoundariesRemainExplicit(t *testing.T) {
	if _, err := PrepareMobileManagerGate(MobileManagerContext{UserID: "1000", ClassAdmin: "100\u00ad0"}); !errors.Is(err, ErrMobileAdminSearchPending) {
		t.Fatal(err)
	}
	state, err := RunMobileAdminRecheck("00", "", "", MobileAdminRecheckSteps{
		Visit: func() error { return nil }, ReadPassword: func() (string, error) { return "", nil }, ReadFlag: func() (string, error) { return "ADM\u00adPASS,", nil }, WriteFlag: func(string) error { t.Fatal("unexpected write"); return nil },
	})
	if state.Allowed || !errors.Is(err, ErrMobileAdminSearchPending) {
		t.Fatal(state, err)
	}
}
