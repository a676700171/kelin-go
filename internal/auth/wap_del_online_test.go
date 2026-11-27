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

func TestOriginalWAPDelOnlineDALCommand(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_del_online.json")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "93FEE54622BF7022D2B0C5772808A71DD073F2297CFA411D337C1223FE728470" {
		t.Fatal("original DelOnline BLL/DAL/preparation evidence changed")
	}
	var fixture struct {
		Class string            `json:"class_sha256"`
		IL    map[string]string `json:"il_sha256"`
		Cases []struct {
			Input struct {
				Site, Interval legacy.Text
				NullDAL        bool `json:"null_dal"`
				ClosedState    bool `json:"closed_state"`
				Connection     legacy.Text
				Failure        string
				Result         int64
			}
			Exception *string
			Events    []string
			Commands  []struct {
				SQL         legacy.Text
				CommandType string `json:"command_type"`
				Timeout     int
				Result      int64
				Parameters  []struct {
					Name, Type, Direction string
					Size                  int
					Nullable              bool
					IsNull                bool `json:"is_null"`
					IsDBNull              bool `json:"is_dbnull"`
					Text                  legacy.Text
				}
			}
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if len(fixture.Cases) != 422 || len(fixture.IL) != 6 || fixture.Class != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" {
		t.Fatal("incomplete original DelOnline chain evidence")
	}
	compared := 0
	for n, c := range fixture.Cases {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			if c.Input.NullDAL {
				if c.Exception == nil || *c.Exception != "System.NullReferenceException" || len(c.Events) != 0 || len(c.Commands) != 0 {
					t.Fatal("original BLL lost null-DAL receiver failure before its leaf")
				}
				return
			}
			command := BuildWAPDelOnlineCommand(c.Input.Site, c.Input.Interval)
			if textEqual(c.Input.Interval, "0") {
				if command != nil || c.Exception != nil || !reflect.DeepEqual(c.Events, []string{"dal-call"}) || len(c.Commands) != 0 {
					t.Fatal("exact zero interval did not retain original DAL early return")
				}
				return
			}
			if command == nil {
				t.Fatal("non-exact-zero interval was parsed/normalized before the original procedure call")
			}
			for _, original := range c.Commands {
				compared++
				if !reflect.DeepEqual(command.SQL, original.SQL) || command.CommandType != original.CommandType || command.Timeout != original.Timeout || len(command.Parameters) != len(original.Parameters) {
					t.Fatal("original DelOnline SQL/preparation shape differs")
				}
				for i, p := range original.Parameters {
					actual := command.Parameters[i]
					if actual.Name != p.Name || actual.SQLType != p.Type || actual.Size != p.Size || actual.IsDBNull != p.IsDBNull ||
						!reflect.DeepEqual(actual.Value, p.Text) || p.Direction != "Input" || p.Nullable || p.IsNull {
						t.Fatalf("original parameter %d differs: actual=%#v original=%#v", i, actual, p)
					}
				}
			}
			// Go owns only the command leaf here. CLR connection construction,
			// PrepareCommand/finally cleanup evidence belongs to the DAL adapter.
			if c.Input.Failure == "execute" || (c.Input.Failure == "" && len(c.Commands) == 1 && c.Exception == nil) {
				calls := 0
				probe := errors.New("controlled saved-DAL execution failure")
				err := ExecuteWAPDelOnline(c.Input.Site, c.Input.Interval, func(actual *WAPDelOnlineCommand) (int64, error) {
					calls++
					if !reflect.DeepEqual(actual, command) {
						t.Fatal("execution did not receive the original command plan")
					}
					if c.Input.Failure == "execute" {
						return 0, probe
					}
					return c.Input.Result, nil
				})
				if calls != 1 || (c.Input.Failure == "execute" && err != probe) || (c.Input.Failure == "" && err != nil) {
					t.Fatal("execution return/error was swallowed or normalized", calls, err)
				}
			}
		})
	}
	if compared < 170 {
		t.Fatalf("insufficient original prepared-command comparisons: %d", compared)
	}
}

func TestWAPDelOnlineLeafZeroPendingAndReturnDiscard(t *testing.T) {
	text := legacy.TextFromString
	if err := ExecuteWAPDelOnline(nil, text("0"), nil); err != nil {
		t.Fatal("exact zero reached unavailable saved-DAL adapter", err)
	}
	for _, interval := range []legacy.Text{nil, text(""), text("00"), text("0 "), text(" 0"), text("invalid")} {
		if err := ExecuteWAPDelOnline(text("1000"), interval, nil); !errors.Is(err, ErrWAPLoadTailPending) {
			t.Fatal("nonzero/raw interval bypassed pending procedure execution", interval, err)
		}
	}
	for _, result := range []int64{-1 << 63, -1, 0, 1, 1<<63 - 1} {
		if err := ExecuteWAPDelOnline(text("1000"), text("245"), func(*WAPDelOnlineCommand) (int64, error) { return result, nil }); err != nil {
			t.Fatal("original void leaf interpreted ExecuteNonQuery row count", result, err)
		}
	}
}

func TestOriginalWAPDelOnlineSQLPrimitiveEvidenceIsComplete(t *testing.T) {
	raw, err := os.ReadFile("testdata/sql_wap_del_online_primitives.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "37BF63DE3BD159B79BEA4E04443350E5BA14A082481AD4DA66D19D2F0961E293" {
		t.Fatal("original DelOnline SQL primitive evidence missing or changed", err)
	}
	var evidence struct {
		ReadOnly  bool `json:"read_only"`
		Synthetic bool `json:"synthetic_select_only"`
		Data      struct {
			DefinitionSHA       string `json:"definition_sha256"`
			Parameters, Columns []json.RawMessage
			ParameterCases      []json.RawMessage `json:"parameter_cases"`
			PredicateCases      []json.RawMessage `json:"predicate_cases"`
		}
	}
	if err := json.Unmarshal(raw, &evidence); err != nil || !evidence.ReadOnly || !evidence.Synthetic ||
		evidence.Data.DefinitionSHA != "C8A03D29188626994434A5E33C2D1855BC04C6B4CB488FEB692F206AE83E5767" ||
		len(evidence.Data.Parameters) != 2 || len(evidence.Data.Columns) != 2 ||
		len(evidence.Data.ParameterCases) != 280 || len(evidence.Data.PredicateCases) != 221 {
		t.Fatal("incomplete original DelOnline SQL primitive capture", err)
	}
	// This guards independent SQL evidence, not a Go/MySQL DELETE adapter.
}
