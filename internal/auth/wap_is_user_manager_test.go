package auth

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"testing"

	"kelin-go/internal/clrculture"
	"kelin-go/internal/legacy"
)

type wapIsUserManagerOp struct {
	Source, Value legacy.Text
	Result        int
	Completed     bool
}

type wapIsUserManagerCase struct {
	User, Level, Admin legacy.Text
	Fail               bool
	Result             *bool
	Exception          *string
	Events             []wapIsUserManagerOp
}

func loadWAPIsUserManagerCases(t *testing.T) []wapIsUserManagerCase {
	t.Helper()
	raw, err := os.ReadFile("testdata/csharp_wap_is_user_manager.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "884901335A2CB4CD66F54F6B0CD915819B313F882F9DD6D6DF9E949EA554844A" {
		t.Fatal("fixed original IsUserManager evidence missing or changed", err)
	}
	var fixture struct {
		Assembly     string `json:"assembly_sha256"`
		Instructions int
		Handlers     int `json:"exception_handlers"`
		Fields       int
		Cases        []wapIsUserManagerCase
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || fixture.Assembly != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" || fixture.Instructions != 137 || fixture.Handlers != 0 || fixture.Fields != 0 || len(fixture.Cases) != 2871 {
		t.Fatal("incomplete original IsUserManager matrix", err)
	}
	return fixture.Cases
}

func replayWAPIsUserManager(t *testing.T, c wapIsUserManagerCase, index WAPCultureIndexOf) {
	t.Helper()
	events := []wapIsUserManagerOp{}
	probe := errors.New("controlled original IsUserManager IndexOf boundary")
	copyText := func(value legacy.Text) legacy.Text {
		if value == nil {
			return nil
		}
		return append(make(legacy.Text, 0, len(value)), value...)
	}
	user, level, admin := copyText(c.User), copyText(c.Level), copyText(c.Admin)
	var hook WAPCultureIndexOf
	if index != nil {
		hook = func(source, value legacy.Text) (int, error) {
			op := wapIsUserManagerOp{Source: source, Value: value}
			if c.Fail {
				events = append(events, op)
				return 0, probe
			}
			result, err := index(source, value)
			if err != nil {
				return 0, err
			}
			op.Result, op.Completed = result, true
			events = append(events, op)
			return result, nil
		}
	}
	result, err := IsWAPUserManager(c.User, c.Level, c.Admin, hook)
	if c.Exception != nil {
		if *c.Exception != "LegacyWapIsUserManagerOracle+ProbeException" || !errors.Is(err, probe) || c.Result != nil {
			t.Fatal("original reached failure was lost or remapped", c.Exception, err)
		}
	} else if err != nil || c.Result == nil || result != *c.Result {
		t.Fatal("original permission result differs", result, c.Result, err)
	}
	if !reflect.DeepEqual(events, c.Events) {
		t.Fatal("original argument/IndexOf order differs", events, c.Events)
	}
	if !reflect.DeepEqual(c.User, user) || !reflect.DeepEqual(c.Level, level) || !reflect.DeepEqual(c.Admin, admin) {
		t.Fatal("IsUserManager mutated input UTF16 storage")
	}
}

func TestWAPIsUserManagerOriginalNoCulturePaths(t *testing.T) {
	reached := 0
	for n, c := range loadWAPIsUserManagerCases(t) {
		if len(c.Events) != 0 {
			continue
		}
		reached++
		t.Run(strconv.Itoa(n), func(t *testing.T) { replayWAPIsUserManager(t, c, nil) })
	}
	if reached != 99 {
		t.Fatal("original early/no-index matrix changed", reached)
	}
}

func TestWAPIsUserManagerOriginalCompleteLeaf(t *testing.T) {
	cases := loadWAPIsUserManagerCases(t)
	path := os.Getenv("KELIN_TEST_NLS_TABLE")
	if path == "" {
		t.Skip("requires explicit private NLS table; no ordinal/culture fallback")
	}
	engine, err := clrculture.LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	index := NewWAPCultureSteps(engine).IndexOf
	for n, c := range cases {
		t.Run(strconv.Itoa(n), func(t *testing.T) { replayWAPIsUserManager(t, c, index) })
	}
}

func TestWAPIsUserManagerMissingCultureDoesNotSkipAdminSearch(t *testing.T) {
	for _, admin := range []legacy.Text{nil, legacy.TextFromString("7")} {
		allowed, err := IsWAPUserManager(legacy.TextFromString("7"), legacy.TextFromString("00"), admin, nil)
		if allowed || !errors.Is(err, ErrWAPIsUserManagerPending) {
			t.Fatal("superadmin skipped an earlier original culture dependency", allowed, err)
		}
	}
}
