package auth

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

type wapStrCountCall struct {
	Source, Key legacy.Text
	Start       int
	Result      *int
	Exception   *string
}

type wapStrCountCase struct {
	ID              string
	Source, Key     legacy.Text
	FailAt          int     `json:"fail_at"`
	MutateAt        int     `json:"mutate_at"`
	NativeExecuted  bool    `json:"native_executed"`
	NativeResult    *int32  `json:"native_result"`
	NativeException *string `json:"native_exception"`
	Result          *int32
	Exception       *string
	Calls           []wapStrCountCall
}

var errWAPStrCountProbe = errors.New("original CheckStrCount injected IndexOf failure")

func wapStrCountErrorName(err error) *string {
	if err == nil {
		return nil
	}
	name := "unclassified:" + err.Error()
	switch {
	case errors.Is(err, legacy.ErrCLRNullString):
		name = "System.NullReferenceException"
	case errors.Is(err, ErrWAPCultureValueNull):
		name = "System.ArgumentNullException"
	case errors.Is(err, ErrWAPCultureStartIndex):
		name = "System.ArgumentOutOfRangeException"
	case errors.Is(err, errWAPStrCountProbe):
		name = "System.InvalidOperationException"
	}
	return &name
}

func wapStrCountFixture(t *testing.T) []wapStrCountCase {
	t.Helper()
	raw, err := os.ReadFile("testdata/csharp_wap_check_str_count.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "C5D3A3AD9DC9F341B8CA72C877E3BA0FAD04EF7A7447D441826B5EEA384A28AB" {
		t.Fatal("original CheckStrCount evidence missing or changed", err)
	}
	var fixture struct {
		AssemblySHA256 string `json:"assembly_sha256"`
		Culture        string
		Audit          struct {
			Instructions      int
			Handlers          int
			ObservedHooks     int  `json:"observed_hooks"`
			CctorInstructions int  `json:"cctor_instructions"`
			CctorExecuted     bool `json:"cctor_executed"`
		}
		Cases []wapStrCountCase
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.AssemblySHA256 != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || fixture.Culture != "zh-CN" || fixture.Audit.Instructions != 60 || fixture.Audit.Handlers != 0 || fixture.Audit.ObservedHooks != 2 || fixture.Audit.CctorInstructions != 56 || fixture.Audit.CctorExecuted || len(fixture.Cases) != 263 {
		t.Fatal("incomplete original CheckStrCount evidence")
	}
	native := 0
	for _, c := range fixture.Cases {
		if c.NativeExecuted {
			native++
			if !reflect.DeepEqual(c.NativeResult, c.Result) || !reflect.DeepEqual(c.NativeException, c.Exception) || c.FailAt != 0 || c.MutateAt != 0 {
				t.Fatal("original/observed capture divergence", c.ID)
			}
		}
	}
	if native != 255 {
		t.Fatal("unchanged original leaf execution count differs", native)
	}
	return fixture.Cases
}

func replayWAPStrCount(t *testing.T, c wapStrCountCase, actual WAPIndexOfFrom) {
	t.Helper()
	position := 0
	index := func(source, key legacy.Text, start int) (int, error) {
		if position >= len(c.Calls) {
			t.Fatal("unobserved extra IndexOf call", position, start)
		}
		want := c.Calls[position]
		position++
		if !reflect.DeepEqual(source, want.Source) || !reflect.DeepEqual(key, want.Key) || start != want.Start {
			t.Fatalf("IndexOf call %d arguments differ: %v/%v %v/%v %d/%d", position, source, want.Source, key, want.Key, start, want.Start)
		}
		if actual != nil {
			var found int
			var err error
			if position == c.FailAt {
				err = errWAPStrCountProbe
			} else {
				found, err = actual(source, key, start)
				if err == nil && position == c.MutateAt {
					found = 2
				}
			}
			if !reflect.DeepEqual(wapStrCountErrorName(err), want.Exception) || (err == nil && (want.Result == nil || found != *want.Result)) {
				t.Fatalf("real CLR-culture call %d differs: result=%d/%v error=%v/%v", position, found, want.Result, err, want.Exception)
			}
			return found, err
		}
		if want.Exception != nil {
			switch *want.Exception {
			case "System.ArgumentNullException":
				return 0, ErrWAPCultureValueNull
			case "System.ArgumentOutOfRangeException":
				return 0, ErrWAPCultureStartIndex
			case "System.InvalidOperationException":
				return 0, errWAPStrCountProbe
			default:
				t.Fatal("unmapped original IndexOf exception", *want.Exception)
			}
		}
		if want.Result == nil {
			t.Fatal("missing successful original IndexOf result")
		}
		return *want.Result, nil
	}
	count, err := CheckWAPStrCount(c.Source, c.Key, index)
	if position != len(c.Calls) || !reflect.DeepEqual(wapStrCountErrorName(err), c.Exception) || (err == nil && (c.Result == nil || count != *c.Result)) {
		t.Fatalf("original CheckStrCount result/order differs: count=%d/%v error=%v/%v calls=%d/%d", count, c.Result, err, c.Exception, position, len(c.Calls))
	}
}

func TestOriginalWAPCheckStrCount(t *testing.T) {
	for _, c := range wapStrCountFixture(t) {
		t.Run(c.ID, func(t *testing.T) { replayWAPStrCount(t, c, nil) })
	}
}

func TestWAPCheckStrCountRuntimeCulture(t *testing.T) {
	culture := testRuntimeWAPCulture(t)
	for _, c := range wapStrCountFixture(t) {
		t.Run(c.ID, func(t *testing.T) { replayWAPStrCount(t, c, culture.IndexOfFrom) })
	}
}

func TestWAPCheckStrCountDependencyOrder(t *testing.T) {
	if _, err := CheckWAPStrCount(nil, nil, nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("receiver null must precede missing culture", err)
	}
	for _, key := range []legacy.Text{nil, {}, legacy.TextFromString("|")} {
		if _, err := CheckWAPStrCount(legacy.Text{}, key, nil); !errors.Is(err, ErrWAPStrCountPending) {
			t.Fatal("no culture fallback for nonnull receiver", key, err)
		}
	}
	failure := errors.New("own dependency failure")
	if _, err := CheckWAPStrCount(legacy.Text{}, nil, func(_, _ legacy.Text, start int) (int, error) {
		if start != 0 {
			t.Fatal("first IndexOf does not start at zero", start)
		}
		return 0, failure
	}); err != failure {
		t.Fatal("dependency error was replaced", err)
	}
}
