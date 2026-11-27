package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

func sidFieldMap(s *SIDReadState) map[string]*legacy.Text {
	return map[string]*legacy.Text{"sidtemp": &s.SIDTemp, "siteid": &s.SiteID, "sid1": &s.SID1, "sid1Session": &s.SID1Session,
		"ver": &s.Ver, "cs": &s.CS, "lang": &s.Lang, "myua": &s.MyUA, "width": &s.Width, "TJ": &s.TJ, "fid": &s.FID, "userid": &s.UserID, "sessionid": &s.SessionID}
}

func unhexSIDText(t *testing.T, hex *string) legacy.Text {
	t.Helper()
	if hex == nil {
		return nil
	}
	if len(*hex)%4 != 0 {
		t.Fatal("invalid UTF-16 oracle hex")
	}
	text := make(legacy.Text, 0, len(*hex)/4)
	for i := 0; i < len(*hex); i += 4 {
		unit, err := strconv.ParseUint((*hex)[i:i+4], 16, 16)
		if err != nil {
			t.Fatal(err)
		}
		text = append(text, uint16(unit))
	}
	return text
}

func TestSIDReadAgainstOriginalILRegion(t *testing.T) {
	data, err := os.ReadFile("testdata/csharp_sid_read_vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Cases []struct {
			Initial, Result map[string]*string
			SessionSID1     *string `json:"session_sid1"`
			Exception       *string
		}
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	if len(fixture.Cases) != 512 {
		t.Fatal("incomplete original SID-read vectors")
	}
	for i, c := range fixture.Cases {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			if c.Exception != nil {
				t.Fatalf("oracle escaped original catch: %s", *c.Exception)
			}
			state := &SIDReadState{}
			fields := sidFieldMap(state)
			if len(c.Initial) != len(fields) || len(c.Result) != len(fields) {
				t.Fatal("missing original page fields")
			}
			for name, field := range fields {
				*field = unhexSIDText(t, c.Initial[name])
			}
			ReadSIDFields(state, unhexSIDText(t, c.SessionSID1))
			for name, field := range fields {
				want := unhexSIDText(t, c.Result[name])
				if !reflect.DeepEqual(*field, want) {
					t.Errorf("%s: got %04X, want %04X", name, *field, want)
				}
			}
		})
	}
}

func TestIssuedWAPSIDFeedsOriginalReadStage(t *testing.T) {
	for _, save := range []string{"0", "1"} {
		t.Run(save, func(t *testing.T) {
			probe := &sessionProbe{}
			step := WAPSessionStep{Writer: probe, UA: probe, Nonce: func() int { return 54321 }, Now: func() time.Time { return time.Date(2024, 2, 29, 0, 0, 0, 0, time.UTC) }}
			issued := &WAPUserState{MyUA: "0", Width: "240"}
			err := step.CheckUser(context.Background(), WAPUserInput{Account: &Account{UserID: 1001, Password: "49BA59ABBE56E057"}, Password: "123456",
				SiteID: "1000", Host: "wap.example.test", SaveSID: save, Ver: "1", CS: "0", Lang: "1"}, issued)
			if err != nil {
				t.Fatal(err)
			}
			read := &SIDReadState{}
			for _, field := range sidFieldMap(read) {
				*field = legacy.Text{}
			}
			read.SID1Session = nil
			read.SiteID = legacy.TextFromString("0")
			read.SIDTemp = legacy.TextFromString(issued.SID)
			var session legacy.Text
			if issued.SID1 != nil {
				session = legacy.TextFromString(*issued.SID1)
			}
			ReadSIDFields(read, session)
			if read.SiteID.String() != "1000" || read.UserID.String() != "1001" || read.SessionID.String() != issued.SessID || read.Width.String() != "240" {
				t.Fatal("issued state did not survive original read stage")
			}
			if save == "1" && len(read.SID1) != 0 {
				t.Fatal("session token leaked into page SID1")
			}
			// A following request still MUST look up and validate the user, site,
			// lock state and stored SidTimeOut. This test grants no identity.
		})
	}
}

func TestMalformedSIDRetainsPartialFields(t *testing.T) {
	s := &SIDReadState{SIDTemp: legacy.TextFromString("bad-2-3"), SID1: legacy.Text{}, Ver: legacy.Text{}, CS: legacy.Text{}, Lang: legacy.TextFromString("old")}
	ReadSIDFields(s, legacy.TextFromString("not-used"))
	if s.SID1.String() != "bad" || s.Ver.String() != "2" || s.CS.String() != "3" || s.Lang.String() != "old" || s.SID1Session != nil {
		t.Fatal("original partial assignment behavior was normalized away")
	}
}

// Keep a compact UTF-16 diagnostic for replaying a failing field manually.
func ExampleSIDReadState() {
	s := &SIDReadState{SIDTemp: legacy.TextFromString("-1-0-1-0-240"), SID1: legacy.Text{}}
	ReadSIDFields(s, nil)
	var units strings.Builder
	for _, unit := range s.Width {
		fmt.Fprintf(&units, "%04X", unit)
	}
	fmt.Println(units.String())
	// Output: 003200340030
}
