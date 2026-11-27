package auth

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

func responsePrepareFields(s *WAPResponsePrepareState) map[string]*legacy.Text {
	return map[string]*legacy.Text{
		"siteid": &s.SiteID, "ver": &s.Ver, "cs": &s.CS, "lang": &s.Lang, "myua": &s.MyUA,
		"width": &s.Width, "TJ": &s.TJ, "sid1": &s.SID1, "sid2": &s.SID2, "sid": &s.SID,
	}
}

func responseProbeHex(text legacy.Text) string {
	if text == nil {
		return "<null>"
	}
	var b strings.Builder
	for _, u := range text {
		fmt.Fprintf(&b, "%04X", u)
	}
	return b.String()
}

func TestWAPResponsePrepareAgainstOriginalIL(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "csharp_response_prepare.json"))
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Cases []struct {
			Initial, Result struct {
				Fields map[string]*string
				CSS    *string
			}
			CSS            *string
			PreviousCSS    *string `json:"previous_css"`
			LookupCSS      *string `json:"lookup_css"`
			Clock, Failure string
			Error          *string
			ErrorMessage   *string `json:"error_message"`
			Events         []string
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if len(fixture.Cases) != 327 {
		t.Fatal("incomplete response preparation vectors")
	}
	decodeCSS := func(value *string) *WAPCSSBuffer {
		if value == nil {
			return nil
		}
		return &WAPCSSBuffer{Text: unhexSIDText(t, value)}
	}
	for i, c := range fixture.Cases {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			state := &WAPResponsePrepareState{SIDReadState: &SIDReadState{}, CSS: decodeCSS(c.Initial.CSS)}
			previous, lookup := state.CSS, decodeCSS(c.CSS)
			if len(c.Initial.Fields) != 10 || len(c.Result.Fields) != 10 {
				t.Fatal("missing original fields")
			}
			for name, field := range responsePrepareFields(state) {
				*field = unhexSIDText(t, c.Initial.Fields[name])
			}
			clock, err := time.ParseInLocation("2006-01-02T15:04:05.9999999", c.Clock, legacy.Shanghai())
			if err != nil {
				t.Fatal(err)
			}
			events := []string{}
			event := func(kind, value string) error {
				events = append(events, kind+":"+value)
				if c.Failure == kind || c.Failure == kind+":"+value {
					return errors.New("probe:" + c.Failure)
				}
				return nil
			}
			step := WAPResponsePrepare{
				LookupCSS: func(site, cs legacy.Text) (*WAPCSSBuffer, error) {
					return lookup, event("css", responseProbeHex(site)+":"+responseProbeHex(cs))
				},
				Now: func() time.Time { events = append(events, "now"); return clock },
				Set: func(p WAPResponseProperty) error {
					value := strconv.FormatInt(p.Number, 10)
					if p.Name == "ContentType" || p.Name == "CacheControl" {
						value = responseProbeHex(p.Text)
					}
					return event(p.Name, value)
				},
			}
			err = step.Prepare(state)
			if c.Error == nil {
				if err != nil {
					t.Fatal(err)
				}
			} else {
				switch *c.Error {
				case "System.NullReferenceException":
					if !errors.Is(err, ErrWAPCSSNull) {
						t.Fatal("wrong null CSS error", err)
					}
				case "System.ArgumentOutOfRangeException":
					if !errors.Is(err, ErrWAPDateRange) {
						t.Fatal("wrong DateTime error", err)
					}
				case "System.InvalidOperationException":
					if err == nil || c.ErrorMessage == nil || err.Error() != *c.ErrorMessage {
						t.Fatal("wrong boundary error", err)
					}
				default:
					t.Fatal("unrecognized original exception", *c.Error)
				}
			}
			for name, field := range responsePrepareFields(state) {
				if !reflect.DeepEqual(*field, unhexSIDText(t, c.Result.Fields[name])) {
					t.Errorf("%s got %04X want %04X", name, *field, unhexSIDText(t, c.Result.Fields[name]))
				}
			}
			for _, pair := range []struct {
				name string
				got  *WAPCSSBuffer
				want *string
			}{{"page CSS", state.CSS, c.Result.CSS}, {"previous CSS", previous, c.PreviousCSS}, {"lookup CSS", lookup, c.LookupCSS}} {
				if !reflect.DeepEqual(pair.got, decodeCSS(pair.want)) {
					t.Errorf("%s got %+v want %+v", pair.name, pair.got, decodeCSS(pair.want))
				}
			}
			if !reflect.DeepEqual(events, c.Events) {
				t.Errorf("operation sequence got %q want %q", events, c.Events)
			}
		})
	}
}

func TestResponsePreviousDayTicksUsesShanghaiNotElapsedDay(t *testing.T) {
	local := time.Date(1991, 4, 15, 2, 30, 0, 123456789, legacy.Shanghai())
	ticks, err := previousBusinessDayTicks(local.UTC())
	if err != nil {
		t.Fatal(err)
	}
	// 1991-04-14 02:30 did not exist in Shanghai, but DateTime arithmetic
	// preserves those wall fields; only the eventual HTTP adapter converts it.
	want := (time.Date(1991, 4, 14, 2, 30, 0, 0, time.UTC).Unix()+62135596800)*10000000 + 1234567
	if ticks != want {
		t.Fatalf("ticks got %d want %d", ticks, want)
	}
}
