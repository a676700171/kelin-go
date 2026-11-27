package auth

import (
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

func TestOriginalWAPIndexPath(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_index_path.json")
	if err != nil {
		t.Fatal(err)
	}
	var evidence struct {
		AssemblySHA256 string `json:"assembly_sha256"`
		Cases          []struct {
			Culture string
			Input   struct {
				Path, Site, Column, SID, Start legacy.Text
			}
			ResponseNull bool `json:"response_null"`
			ServerNull   bool `json:"server_null"`
			Failure      string
			Exception    *string
			Events       []string
			Operations   []struct {
				Kind                  string
				Source, Result, Value legacy.Text
				Matches               bool
			}
			Navigation []struct {
				Kind   string
				Target legacy.Text
			}
		}
	}
	if err = json.Unmarshal(raw, &evidence); err != nil || len(evidence.Cases) != 270 || evidence.AssemblySHA256 != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" {
		t.Fatal("original homepage navigation evidence incomplete or assembly changed", err)
	}
	probeError := errors.New("probe boundary failure")
	for i, c := range evidence.Cases {
		t.Run(strconv.Itoa(i)+"-"+c.Culture, func(t *testing.T) {
			events, operation, navigation := []string{}, 0, 0
			event := func(value string) error {
				events = append(events, value)
				if c.Failure == value {
					return probeError
				}
				return nil
			}
			observe := func(kind string, source, value legacy.Text) (legacy.Text, bool, error) {
				if err := event(kind); err != nil {
					return nil, false, err
				}
				if operation >= len(c.Operations) {
					t.Fatal("unobserved original navigation culture operation")
				}
				o := c.Operations[operation]
				operation++
				if o.Kind != kind || !reflect.DeepEqual(source, o.Source) || !reflect.DeepEqual(value, o.Value) {
					t.Fatal("navigation culture operation input differs", kind, source, value, o)
				}
				return o.Result, o.Matches, nil
			}
			navigate := func(kind string, target legacy.Text) error {
				if err := event(kind); err != nil {
					return err
				}
				if navigation >= len(c.Navigation) {
					t.Fatal("unexpected navigation edge", kind, target)
				}
				n := c.Navigation[navigation]
				navigation++
				if n.Kind != kind || !reflect.DeepEqual(target, n.Target) {
					t.Fatal("original navigation kind/target differs", kind, target, n)
				}
				return nil
			}
			p := WAPIndexPathSteps{
				Trim: func(source legacy.Text) (legacy.Text, error) {
					value, _, err := observe("trim", source, nil)
					return value, err
				},
				Lower: func(source legacy.Text) (legacy.Text, error) {
					value, _, err := observe("lower", source, nil)
					return value, err
				},
				StartsWith: func(source, value legacy.Text) (bool, error) {
					_, matches, err := observe("starts", source, value)
					return matches, err
				},
				EndsWith: func(source, value legacy.Text) (bool, error) {
					_, matches, err := observe("ends", source, value)
					return matches, err
				},
				Response: func() (*WAPIndexRedirect, error) {
					if err := event("response"); err != nil {
						return nil, err
					}
					if c.ResponseNull {
						return nil, nil
					}
					return &WAPIndexRedirect{Redirect: func(target legacy.Text) error { return navigate("redirect", target) }}, nil
				},
				Server: func() (*WAPIndexTransfer, error) {
					if err := event("server"); err != nil {
						return nil, err
					}
					if c.ServerNull {
						return nil, nil
					}
					return &WAPIndexTransfer{Transfer: func(target legacy.Text) error { return navigate("transfer", target) }}, nil
				},
			}
			err := NavigateWAPIndexPath(WAPIndexPathState{Path: c.Input.Path, SiteID: c.Input.Site, ClassID: c.Input.Column, SID: c.Input.SID, HTTPStart: c.Input.Start}, p)
			var exception *string
			if err != nil {
				name := ""
				switch {
				case errors.Is(err, probeError):
					name = "System.InvalidOperationException"
				case errors.Is(err, legacy.ErrCLRNullString):
					name = "System.NullReferenceException"
				default:
					t.Fatal("unexpected navigation error", err)
				}
				exception = &name
			}
			if !reflect.DeepEqual(exception, c.Exception) || !reflect.DeepEqual(events, c.Events) || operation != len(c.Operations) || navigation != len(c.Navigation) {
				t.Fatalf("navigation sequence differs: err=%v events=%v; want exception=%v events=%v", err, events, c.Exception, c.Events)
			}
		})
	}
}

func TestWAPIndexPathStopsAtUnresolvedCulture(t *testing.T) {
	pending := errors.New("navigation culture pending")
	s := WAPIndexPathState{Path: legacy.TextFromString("http://site.test/")}
	p := WAPIndexPathSteps{
		Trim:       func(source legacy.Text) (legacy.Text, error) { return source, nil },
		Lower:      func(source legacy.Text) (legacy.Text, error) { return source, nil },
		StartsWith: func(legacy.Text, legacy.Text) (bool, error) { return false, pending },
		EndsWith: func(legacy.Text, legacy.Text) (bool, error) {
			t.Fatal("suffix check after unresolved prefix")
			return false, nil
		},
		Response: func() (*WAPIndexRedirect, error) {
			t.Fatal("response after unresolved prefix")
			return nil, nil
		},
	}
	if err := NavigateWAPIndexPath(s, p); !errors.Is(err, pending) {
		t.Fatal("unresolved prefix was replaced by ordinal matching", err)
	}
	p.StartsWith = func(legacy.Text, legacy.Text) (bool, error) { return false, nil }
	p.EndsWith = func(legacy.Text, legacy.Text) (bool, error) { return false, pending }
	if err := NavigateWAPIndexPath(s, p); !errors.Is(err, pending) {
		t.Fatal("unresolved suffix was replaced by ordinal matching", err)
	}
}
