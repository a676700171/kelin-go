package auth

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func networkFields(s *WAPNetworkState) map[string]*legacy.Text {
	return map[string]*legacy.Text{"http_start": &s.HTTPStart, "UA": &s.UA, "IP": &s.IP}
}

func TestWAPNetworkAgainstOriginalIL(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "csharp_network.json"))
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Cases []struct {
			Initial, Result, Variables map[string]*string
			Failure                    string
			Error                      *string
			Events                     []string
			UseRequest                 bool `json:"use_request"`
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if len(fixture.Cases) != 643 {
		t.Fatal("incomplete request network vectors")
	}
	requestCases := 0
	for i, c := range fixture.Cases {
		if c.UseRequest {
			requestCases++
		}
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			state := &WAPNetworkState{}
			if len(c.Initial) != 3 || len(c.Result) != 3 || len(c.Variables) != 4 {
				t.Fatal("missing original state or variables")
			}
			for name, field := range networkFields(state) {
				*field = unhexSIDText(t, c.Initial[name])
			}
			events := []string{}
			err := ReadWAPNetwork(func(name string) (legacy.Text, error) {
				events = append(events, name)
				if name == c.Failure {
					return nil, errors.New("probe:" + name)
				}
				value, ok := c.Variables[name]
				if !ok {
					t.Fatal("unexpected server variable", name)
				}
				return unhexSIDText(t, value), nil
			}, state)
			if (err == nil) != (c.Error == nil) || err != nil && err.Error() != *c.Error {
				t.Fatalf("error got %v want %v", err, c.Error)
			}
			for name, field := range networkFields(state) {
				if !reflect.DeepEqual(*field, unhexSIDText(t, c.Result[name])) {
					t.Errorf("%s got %04X want %04X", name, *field, unhexSIDText(t, c.Result[name]))
				}
			}
			if !reflect.DeepEqual(events, c.Events) {
				t.Errorf("read order got %q want %q", events, c.Events)
			}
		})
	}
	if requestCases != 38 {
		t.Fatal("missing real CLR HttpRequest boundary cases")
	}
}

func TestWAPNetworkMissingDependenciesDoNotMutate(t *testing.T) {
	state := &WAPNetworkState{HTTPStart: legacy.TextFromString("old")}
	if ReadWAPNetwork(nil, state) == nil || state.HTTPStart.String() != "old" {
		t.Fatal("missing dependency mutated page state")
	}
	if ReadWAPNetwork(func(string) (legacy.Text, error) { t.Fatal("unexpected read"); return nil, nil }, nil) == nil {
		t.Fatal("missing state accepted")
	}
}
