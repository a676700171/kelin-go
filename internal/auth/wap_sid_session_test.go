package auth

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func TestOriginalWAPLiveSIDSession(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "csharp_wap_sid_session.json"))
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "82E3ABF07386F4FB54BBFE5B3D18FA67AA0602F712774E74247B95140853FA9F" {
		t.Fatal("original live SID session fixture changed")
	}
	type operation struct {
		Name string
		Text legacy.Text
	}
	var fixture struct {
		WebsiteSHA256 string `json:"website_sha256"`
		Cases         []struct {
			Input struct {
				Fields         map[string]legacy.Text
				Value, Decoded legacy.Text
				Failure        string
				NullSessionAt  int `json:"null_session_at"`
				NullItemAt     int `json:"null_item_at"`
			}
			Result     map[string]legacy.Text
			Events     []string
			Operations []operation
			Exception  *string
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if len(fixture.Cases) != 112 || fixture.WebsiteSHA256 != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" {
		t.Fatal("incomplete original session evidence")
	}
	for n, c := range fixture.Cases {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			s := &SIDReadState{}
			fields := sidFieldMap(s)
			if len(c.Input.Fields) != 13 || len(c.Result) != 13 || c.Exception != nil {
				t.Fatal("incomplete original field/catch evidence")
			}
			for name, out := range fields {
				*out = c.Input.Fields[name]
			}
			events := []string{}
			operations := []operation{}
			reads := map[string]int{}
			sessions, items := 0, 0
			event := func(name string) error {
				events = append(events, name)
				reads[name]++
				if c.Input.Failure == name || c.Input.Failure == fmt.Sprintf("%s:%d", name, reads[name]) {
					return errors.New("probe:" + c.Input.Failure)
				}
				return nil
			}
			err := ReadWAPSIDFields(s, WAPSIDReadSteps{
				Session: func() (*WAPLoadTailSession, error) {
					if err := event("session"); err != nil {
						return nil, err
					}
					sessions++
					if sessions == c.Input.NullSessionAt {
						return nil, nil
					}
					return &WAPLoadTailSession{Get: func(name legacy.Text) (*WAPLoadTailObject, error) {
						if err := event("item"); err != nil {
							return nil, err
						}
						operations = append(operations, operation{"item", name})
						items++
						if items == c.Input.NullItemAt {
							return nil, nil
						}
						return &WAPLoadTailObject{ToString: func() (legacy.Text, error) {
							if err := event("to-string"); err != nil {
								return nil, err
							}
							operations = append(operations, operation{"to-string", c.Input.Value})
							return c.Input.Value, nil
						}}, nil
					}}, nil
				},
				Decode: func(value legacy.Text) (legacy.Text, error) {
					if err := event("decode"); err != nil {
						return nil, err
					}
					operations = append(operations, operation{"decode", value})
					return c.Input.Decoded, nil
				},
			})
			if err != nil || !reflect.DeepEqual(events, c.Events) || !reflect.DeepEqual(operations, c.Operations) {
				t.Fatalf("original call/catch sequence differs: %v, %q want %q; operations %+v want %+v", err, events, c.Events, operations, c.Operations)
			}
			for name, out := range fields {
				if !reflect.DeepEqual(*out, c.Result[name]) {
					t.Errorf("partial %s got %04X want %04X", name, *out, c.Result[name])
				}
			}
		})
	}
}
