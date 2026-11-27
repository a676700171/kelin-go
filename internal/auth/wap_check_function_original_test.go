package auth

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type checkFunctionState struct{ Cache, Site, Reg legacy.Text }
type checkFunctionEvent struct {
	Name          string
	Source, Value legacy.Text
	State         checkFunctionState
}

func TestOriginalWAPCheckFunction(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_check_function.json")
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%X", sha256.Sum256(raw)); got != "F3571875C01D53BB175401BAB878D89F04A4BAD8C4AAD771163053F94CADFFF2" {
		t.Fatal("original CheckFunction frozen raw hash differs", got)
	}
	var fixture struct {
		WebsiteSHA string `json:"website_sha256"`
		Cases      []struct {
			Input struct {
				Cache, Plain, Encoded, Fun, Reg, Site legacy.Text
				Page, Child                           int64
				NullClass                             bool `json:"null_class"`
				EncryptedNull                         bool `json:"encrypted_null"`
				Malformed                             bool
				Fail, Mutation                        string
			}
			Exception  *string
			ErrorChain []string `json:"error_chain"`
			Events     []checkFunctionEvent
			Searches   []struct {
				Source, Value legacy.Text
				Index         int
			}
			State checkFunctionState
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || len(fixture.Cases) != 500 || fixture.WebsiteSHA != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" {
		t.Fatal("original CheckFunction evidence incomplete", err)
	}
	culture := testRuntimeWAPCulture(t)
	for i, c := range fixture.Cases {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			s := &WAPLoadBodyState{SIDReadState: &SIDReadState{SiteID: slices.Clone(c.Input.Site)}, Class: &WAPClassModel{ParentID: c.Input.Child}}
			if c.Input.NullClass {
				s.Class = nil
			}
			reg := slices.Clone(c.Input.Reg)
			runtime := &WAPFunctionRuntime{Cache: slices.Clone(c.Input.Cache), Lower: legacy.CLRLowerZhCN}
			runtime.GetFunction = func() (legacy.Text, error) {
				if c.Input.EncryptedNull {
					return nil, legacy.ErrCLRNullString
				}
				return legacy.TextFromString(legacy.LicenseFunction("signature=" + c.Input.Encoded.String())), nil
			}
			runtime.Decrypt = func(value legacy.Text) (legacy.Text, error) {
				decoded, err := legacy.DecodeLicenseFunctions(value.String())
				if err != nil {
					if _, decodeErr := base64.StdEncoding.DecodeString(strings.NewReplacer(" ", "", "\r", "", "\n", "", "\t", "").Replace(value.String())); decodeErr != nil {
						return nil, legacy.ErrCLRFormat
					}
					return nil, err
				}
				return legacy.TextFromString(decoded), nil
			}
			snapshot := func() checkFunctionState {
				return checkFunctionState{slices.Clone(runtime.Cache), slices.Clone(s.SiteID), slices.Clone(reg)}
			}
			events := []checkFunctionEvent{}
			searches := []struct {
				Source, Value legacy.Text
				Index         int
			}{}
			probe := errors.New("controlled original CheckFunction boundary")
			event := func(name string, source, value legacy.Text) error {
				events = append(events, checkFunctionEvent{name, slices.Clone(source), slices.Clone(value), snapshot()})
				if c.Input.Mutation == name {
					s.SiteID, reg, runtime.Cache = legacy.TextFromString("2000"), legacy.TextFromString("0"), legacy.TextFromString("late-cache")
				}
				if c.Input.Fail == name {
					return probe
				}
				return nil
			}
			p := WAPCheckFunctionSteps{
				Function:     func() (legacy.Text, error) { return GetWAPFunctionText(runtime) },
				Registration: func() (legacy.Text, error) { return reg, nil },
				IndexOf: func(source, value legacy.Text) (int, error) {
					if err := event("index", source, value); err != nil {
						return 0, err
					}
					index, err := culture.IndexOf(source, value)
					if err == nil {
						searches = append(searches, struct {
							Source, Value legacy.Text
							Index         int
						}{slices.Clone(source), slices.Clone(value), index})
					}
					return index, err
				},
				GetLang: func(value legacy.Text) (legacy.Text, error) {
					return concatWAPGateText(legacy.TextFromString("LANG:"), value), event("lang", value, nil)
				},
				ClassNumber: func(model *WAPClassModel, name string) (int64, error) {
					if name != "childid" {
						t.Fatal("wrong class property")
					}
					return model.ParentID, event("child", nil, nil)
				},
				ShowTip: func(value, back legacy.Text) error { return event("tip", value, back) },
			}
			err := CheckWAPFunction(s, c.Input.Fun, c.Input.Page, p)
			var exception *string
			if err != nil {
				name := "unmapped:" + err.Error()
				switch {
				case errors.Is(err, probe):
					name = "System.InvalidOperationException"
				case errors.Is(err, legacy.ErrCLRNullString):
					name = "System.NullReferenceException"
				case errors.Is(err, ErrWAPCultureValueNull):
					name = "System.ArgumentNullException"
				case errors.Is(err, legacy.ErrCLRFormat):
					name = "System.FormatException"
				case errors.Is(err, legacy.ErrLicensePayload):
					name = "System.Security.Cryptography.CryptographicException"
				}
				exception = &name
			}
			chain := []string{}
			if exception != nil {
				chain = append(chain, *exception)
			}
			if !reflect.DeepEqual(exception, c.Exception) || !reflect.DeepEqual(chain, c.ErrorChain) || !reflect.DeepEqual(events, c.Events) || !reflect.DeepEqual(searches, c.Searches) || !reflect.DeepEqual(snapshot(), c.State) {
				t.Fatalf("original CheckFunction differs: err=%v events=%v want=%v searches=%v want=%v state=%v want=%v", err, events, c.Events, searches, c.Searches, snapshot(), c.State)
			}
		})
	}
}

func TestWAPCheckFunctionMissingAuthorityAndTerminalRemainExplicit(t *testing.T) {
	if err := CheckWAPFunction(nil, legacy.TextFromString("bbs"), 1, WAPCheckFunctionSteps{}); !errors.Is(err, ErrWAPCheckFunctionPending) {
		t.Fatal("missing authority fabricated", err)
	}
	stop := errors.New("nonlocal Response.End")
	s := &WAPLoadBodyState{SIDReadState: &SIDReadState{SiteID: legacy.TextFromString("1000")}, Class: &WAPClassModel{ParentID: 7}}
	p := WAPCheckFunctionSteps{Function: func() (legacy.Text, error) { return legacy.TextFromString("bbs"), nil }, IndexOf: func(legacy.Text, legacy.Text) (int, error) { return 0, nil }}
	if err := CheckWAPFunction(s, legacy.TextFromString("bbs"), 3, p); !errors.Is(err, ErrWAPCheckFunctionPending) {
		t.Fatal("missing registration fabricated", err)
	}
	p.IndexOf = func(legacy.Text, legacy.Text) (int, error) { return -1, nil }
	p.GetLang = func(v legacy.Text) (legacy.Text, error) { return v, nil }
	p.ShowTip = func(legacy.Text, legacy.Text) error { return stop }
	if err := CheckWAPFunction(s, legacy.TextFromString("bbs"), 1, p); err != stop {
		t.Fatal("nonlocal tip transformed", err)
	}
}
