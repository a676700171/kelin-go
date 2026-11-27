package auth

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strconv"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

type smallTypeOriginalCell struct {
	Kind  string
	Text  legacy.Text
	Calls int
}
type smallTypeOriginalTable struct {
	Columns []string
	Rows    [][]smallTypeOriginalCell
}
type smallTypeOriginalState struct {
	Connection legacy.Text
	Tables     []smallTypeOriginalTable
}
type smallTypeOriginalEvent struct {
	Stage         string
	Source, Value legacy.Text
	Number        int
	State         smallTypeOriginalState
}
type smallTypeCustomCell struct {
	Value legacy.Text
	Fail  bool
	Calls int
}

func TestOriginalWAPSmallTypeName(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_small_type_name.json")
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%X", sha256.Sum256(raw)); got != "5E261C2C9F991ADDD1F306EBCB80EFBFE0069B9763AD34DFEFCCDECCD69E9931" {
		t.Fatal("original SmallTypeName frozen raw hash differs", got)
	}
	var fixture struct {
		ClassSHA string `json:"class_sha256"`
		Cases    []struct {
			Input struct {
				Site, ID       legacy.Text
				Profile        int
				Fail, Mutation string
			}
			Result     legacy.Text
			Exception  *string
			ErrorChain []string `json:"error_chain"`
			Events     []smallTypeOriginalEvent
			State      smallTypeOriginalState
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || len(fixture.Cases) != 107 || fixture.ClassSHA != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" {
		t.Fatal("original SmallTypeName evidence incomplete", err)
	}
	for i, c := range fixture.Cases {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			text := legacy.TextFromString
			var data *WAPCountDataset
			column := "subclassname"
			if c.Input.Profile != 0 {
				data = &WAPCountDataset{Tables: &WAPCountTables{Values: []*WAPCountTable{}}}
				if c.Input.Profile != 1 {
					rows := []*WAPCountRow{}
					if c.Input.Profile != 2 {
						var value any = &WAPCountString{Value: legacy.Text{'f', 'i', 'r', 's', 't', 0xd800, 0, '<', '&'}}
						switch c.Input.Profile {
						case 4:
							value = &WAPCountDBNull{}
						case 5:
							value = &WAPCountInt64{Value: -9223372036854775808}
						case 6:
							column = "SUBCLASSNAME"
						case 7:
							column = "missing"
						case 8:
							value = &smallTypeCustomCell{}
						case 9:
							value = &smallTypeCustomCell{Value: append(text("custom"), 0xdc00)}
						case 10:
							value = &smallTypeCustomCell{Fail: true}
						}
						rows = append(rows, &WAPCountRow{Cells: map[string]any{column: value}})
						if c.Input.Profile == 11 {
							rows = append(rows, &WAPCountRow{Cells: map[string]any{column: &WAPCountString{Value: text("second")}}})
						}
					}
					data.Tables.Values = append(data.Tables.Values, &WAPCountTable{Rows: &WAPCountRows{Values: rows}})
				}
			}
			connection := text("saved-owner")
			snapshot := func() smallTypeOriginalState {
				state := smallTypeOriginalState{Connection: slices.Clone(connection)}
				if data == nil {
					return state
				}
				state.Tables = []smallTypeOriginalTable{}
				for _, table := range data.Tables.Values {
					result := smallTypeOriginalTable{Columns: []string{column}, Rows: [][]smallTypeOriginalCell{}}
					for _, row := range table.Rows.Values {
						v := row.Cells[column]
						cell := smallTypeOriginalCell{}
						switch v := v.(type) {
						case *WAPCountDBNull:
							cell.Kind = "dbnull"
						case *WAPCountString:
							cell.Kind, cell.Text = "System.String", slices.Clone(v.Value)
						case *WAPCountInt64:
							cell.Kind, cell.Text = "System.Int64", text(strconv.FormatInt(v.Value, 10))
						case *smallTypeCustomCell:
							cell.Kind, cell.Text, cell.Calls = "custom", slices.Clone(v.Value), v.Calls
						default:
							t.Fatalf("unhandled actual cell %T", v)
						}
						result.Rows = append(result.Rows, []smallTypeOriginalCell{cell})
					}
					state.Tables = append(state.Tables, result)
				}
				return state
			}
			events, counts := []smallTypeOriginalEvent{}, map[string]int{}
			probe := errors.New("smalltype boundary")
			event := func(name string, source, value legacy.Text, number int) error {
				counts[name]++
				stage := name
				if name == "tables" || name == "table" || name == "rows" {
					stage += ":" + strconv.Itoa(counts[name])
				}
				events = append(events, smallTypeOriginalEvent{stage, slices.Clone(source), slices.Clone(value), number, snapshot()})
				if stage == c.Input.Mutation {
					switch stage {
					case "connection":
						connection = text("changed-owner")
					case "count":
						column = "subclassname"
						data.Tables.Values = []*WAPCountTable{{Rows: &WAPCountRows{Values: []*WAPCountRow{{Cells: map[string]any{"subclassname": &WAPCountString{Value: text("late-name")}}}}}}}
					case "cell":
						data.Tables.Values[0].Rows.Values[0].Cells["subclassname"] = &WAPCountString{Value: text("changed-cell")}
					}
				}
				if stage == c.Input.Fail {
					return probe
				}
				return nil
			}
			p := WAPSmallTypeNameDatasetSteps()
			p.Connection = func() (any, error) {
				saved := slices.Clone(connection)
				return saved, event("connection", saved, nil, 0)
			}
			p.ExecuteDataset = func(owner any, command int32, source legacy.Text) (any, error) {
				if err := event("execute", owner.(legacy.Text), source, int(command)); err != nil {
					return nil, err
				}
				if data == nil {
					return nil, nil
				}
				return data, nil
			}
			tables, table, rows, count, row, stringify := p.Tables, p.Table, p.Rows, p.Count, p.Row, p.ToString
			p.Tables = func(v any) (any, error) {
				if err := event("tables", nil, nil, 0); err != nil {
					return nil, err
				}
				return tables(v)
			}
			p.Table = func(v any, i int32) (any, error) {
				if err := event("table", nil, nil, int(i)); err != nil {
					return nil, err
				}
				return table(v, i)
			}
			p.Rows = func(v any) (any, error) {
				if err := event("rows", nil, nil, 0); err != nil {
					return nil, err
				}
				return rows(v)
			}
			p.Count = func(v any) (int32, error) {
				n, err := count(v)
				if err != nil {
					return 0, err
				}
				return n, event("count", nil, nil, int(n))
			}
			p.Row = func(v any, i int32) (any, error) {
				if err := event("row", nil, nil, int(i)); err != nil {
					return nil, err
				}
				return row(v, i)
			}
			p.Cell = func(v any, name legacy.Text) (any, error) {
				values := v.(*WAPCountRow).Cells
				value, ok := values[column]
				if !ok || column == "missing" {
					return nil, &WAPCountDataColumnError{Name: name}
				}
				return value, event("cell", name, nil, 0)
			}
			p.ToString = func(v any) (legacy.Text, error) {
				if err := event("to-string", nil, nil, 0); err != nil {
					return nil, err
				}
				if cell, ok := v.(*smallTypeCustomCell); ok {
					cell.Calls++
					if cell.Fail {
						return nil, probe
					}
					return cell.Value, nil
				}
				return stringify(v)
			}
			got, err := GetWAPSmallTypeName(c.Input.Site, c.Input.ID, p)
			var exception *string
			if err != nil {
				name := "unmapped:" + err.Error()
				var index *WAPCountDataIndexError
				var col *WAPCountDataColumnError
				switch {
				case errors.Is(err, probe):
					name = "System.InvalidOperationException"
				case errors.Is(err, legacy.ErrCLRInt64ArgumentNull):
					name = "System.ArgumentNullException"
				case errors.Is(err, legacy.ErrCLRFormat):
					name = "System.FormatException"
				case errors.Is(err, legacy.ErrCLROverflow):
					name = "System.OverflowException"
				case errors.As(err, &index):
					name = "System.IndexOutOfRangeException"
				case errors.As(err, &col):
					name = "System.ArgumentException"
				case errors.Is(err, legacy.ErrCLRNullString):
					name = "System.NullReferenceException"
				}
				exception = &name
			}
			chain := []string{}
			if exception != nil {
				chain = append(chain, *exception)
			}
			if !reflect.DeepEqual(got, c.Result) || !reflect.DeepEqual(exception, c.Exception) || !reflect.DeepEqual(chain, c.ErrorChain) || !reflect.DeepEqual(events, c.Events) || !reflect.DeepEqual(snapshot(), c.State) {
				t.Fatalf("smalltype original differs: err=%v result=%v want=%v events=%v want=%v state=%v want=%v", err, got, c.Result, events, c.Events, snapshot(), c.State)
			}
		})
	}
}

func TestWAPSmallTypeRuntimeInitializationPrecedesLeafShortCircuits(t *testing.T) {
	stop := errors.New("cctor stop")
	r := &WAPCacheRuntime{Config: func(legacy.Text) (legacy.Text, error) { return nil, stop }, Connection: func(legacy.Text) (WAPToolConnection, error) {
		t.Fatal("connection after cctor failure")
		return nil, nil
	}, Clock: func() (time.Time, error) { return time.Time{}, nil }}
	for _, id := range []legacy.Text{nil, legacy.Text{}, legacy.TextFromString("0"), legacy.TextFromString("bad")} {
		if got, err := r.GetSmallTypeName(context.Background(), nil, id); got != nil || !errors.Is(err, stop) {
			t.Fatal("leaf bypassed cctor failure", got, err)
		}
	}
}
