package auth

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type wapInputManagerCase struct {
	UserID    legacy.Text `json:"userid"`
	Admin     legacy.Text
	Role      legacy.Text
	HasUser   bool `json:"has_user"`
	Path      legacy.Text
	Result    *bool
	Exception *string
}

func wapInputManagerCases(t *testing.T) []wapInputManagerCase {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "csharp_wap_input_manager.json"))
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "704C95433DF7549D79F213558668B3B848D0EB6EF789F6C2CB279FF3E51AA7FB" {
		t.Fatal("whole original manager evidence changed")
	}
	var fixture struct {
		Website string `json:"website_sha256"`
		Shape   struct {
			Instructions, Catches int
			Unmodified            bool `json:"method_unmodified"`
		}
		Cases []wapInputManagerCase
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Website != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" || fixture.Shape.Instructions != 392 || fixture.Shape.Catches != 0 || !fixture.Shape.Unmodified || len(fixture.Cases) != 144 {
		t.Fatal("incomplete original Boolean manager method evidence")
	}
	return fixture.Cases
}

func replayWAPInputManager(t *testing.T, c wapInputManagerCase, culture WAPCultureSteps) {
	t.Helper()
	s := NewWAPHomepageState()
	s.UserID = c.UserID
	user := NewWAPUserModel()
	user.ManagerLevel = c.Role
	if c.HasUser {
		s.User = user
	} else {
		s.User = nil
	}
	indexCalls, urlCalls := 0, 0
	p := WAPInputManagerFromState(s, WAPInputManagerSteps{
		IndexOf: func(source, value legacy.Text) (int, error) {
			indexCalls++
			return culture.IndexOf(source, value)
		},
		RequestURL: func() (legacy.Text, error) { urlCalls++; return c.Path, nil },
		Lower:      legacy.CLRLowerZhCN, StartsWith: culture.StartsWith,
	})
	got, err := CheckWAPInputManager(legacy.TextFromString("04"), c.Admin, p)
	if c.Exception != nil {
		if *c.Exception != "System.NullReferenceException" || !errors.Is(err, legacy.ErrCLRNullString) || c.Result != nil {
			t.Fatalf("original error not preserved: got %t %v want %s", got, err, *c.Exception)
		}
	} else if err != nil || c.Result == nil || got != *c.Result {
		t.Fatalf("original allow04 leaf differs: got %t %v want %v", got, err, c.Result)
	}
	if textEqual(c.UserID, "0") && (indexCalls != 0 || urlCalls != 0) {
		t.Fatal("original guest return acquired member/culture/request dependencies")
	}
	if urlCalls > 1 {
		t.Fatal("original manager URL acquired more than once")
	}
}

func TestOriginalWAPInputManagerASCIILeaf(t *testing.T) {
	culture := WAPCultureSteps{
		IndexOf: func(source, value legacy.Text) (int, error) {
			return strings.Index(source.String(), value.String()), nil
		},
		StartsWith: func(source, value legacy.Text) (bool, error) {
			return strings.HasPrefix(source.String(), value.String()), nil
		},
	}
	count := 0
	for n, c := range wapInputManagerCases(t) {
		ascii := true
		for _, value := range []legacy.Text{c.UserID, c.Admin, c.Role, c.Path} {
			for _, unit := range value {
				if unit > 127 {
					ascii = false
				}
			}
		}
		if !ascii {
			continue
		}
		count++
		t.Run(fmt.Sprint(n), func(t *testing.T) { replayWAPInputManager(t, c, culture) })
	}
	if count == 0 {
		t.Fatal("no original ASCII leaf evidence replayed")
	}
	t.Logf("%d ASCII cases; not the CLR culture integration gate", count)
}

func TestOriginalWAPInputManagerRuntimeCulture(t *testing.T) {
	culture := testRuntimeWAPCulture(t)
	for n, c := range wapInputManagerCases(t) {
		t.Run(fmt.Sprint(n), func(t *testing.T) { replayWAPInputManager(t, c, culture) })
	}
}

func TestWAPInputManagerPendingAndGuestShortCircuit(t *testing.T) {
	s := NewWAPHomepageState()
	p := WAPInputManagerFromState(s, WAPInputManagerSteps{})
	if got, err := CheckWAPInputManager(legacy.TextFromString("04"), nil, p); got || err != nil {
		t.Fatal("real constructor userid0 guest requires unrelated dependencies", got, err)
	}
	s.UserID = legacy.TextFromString("1001")
	if _, err := CheckWAPInputManager(legacy.TextFromString("04"), nil, p); !errors.Is(err, ErrWAPRequestValuePending) {
		t.Fatal("missing real culture edge fabricated manager denial", err)
	}
}
