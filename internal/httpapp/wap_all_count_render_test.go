package httpapp

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"reflect"
	"strconv"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Lock the first actual Framework generation. Missing evidence fails; there is
// no environment-variable or skip fallback.
const wapAllCountRenderFixtureSHA256 = "927694C22F84F6A843F73064E52190B06EAD9A3590F32890BB2467BB7966D22D"

type wapAllCountRenderQuery struct {
	Connection, SQL legacy.Text
	Command         int32
	Dataset         json.RawMessage
}

type wapAllCountRenderCase struct {
	wapCodeRenderCase
	AllCountProfile      int         `json:"all_count_profile"`
	NegativeSign         legacy.Text `json:"negative_sign"`
	Connection, Instance legacy.Text
	ReplaceOwner         bool `json:"replace_owner"`
	Before, After        map[string]json.RawMessage
	Connections          []legacy.Text
	Queries              []wapAllCountRenderQuery
	ConnectionAfter      legacy.Text     `json:"connection_after"`
	InstanceAfter        legacy.Text     `json:"instance_after"`
	DatasetBefore        json.RawMessage `json:"dataset_before"`
	DatasetAfter         json.RawMessage `json:"dataset_after"`
	CustomCalls          int             `json:"custom_calls"`
}

func loadWAPAllCountRenderCases(t *testing.T) []wapAllCountRenderCase {
	t.Helper()
	raw, err := os.ReadFile("testdata/csharp_wap_all_count_render.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != wapAllCountRenderFixtureSHA256 {
		t.Fatal("original complete GetAllCount renderer evidence is missing or changed", err)
	}
	var fixture struct {
		Assembly     string `json:"assembly_sha256"`
		UBB          string `json:"ubb_sha256"`
		Instructions int    `json:"all_count_instructions"`
		Handlers     int    `json:"all_count_exception_handlers"`
		Cases        []wapAllCountRenderCase
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || len(fixture.Cases) != 3312 || fixture.Instructions != 79 || fixture.Handlers != 0 ||
		fixture.Assembly != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || fixture.UBB != "FE9FB1A16493722938588BFFECF24F00A95E1010363E89CB8D740A021235FDDD" {
		t.Fatal("incomplete original GetAllCount composition", err)
	}
	return fixture.Cases
}

type wapAllCountRenderCell struct {
	Throws bool
	Calls  int
}
type wapAllCountRenderRow struct {
	Table *wapAllCountRenderTable
	Value any
}
type wapAllCountRenderTable struct {
	Column string
	Rows   []*wapAllCountRenderRow
}
type wapAllCountRenderData struct{ Tables []*wapAllCountRenderTable }

func buildWAPAllCountRenderData(profile int) (*wapAllCountRenderData, *wapAllCountRenderCell) {
	if profile == 6 {
		return nil, nil
	}
	data := &wapAllCountRenderData{Tables: []*wapAllCountRenderTable{}}
	if profile == 7 {
		return data, nil
	}
	table := &wapAllCountRenderTable{Column: "mm", Rows: []*wapAllCountRenderRow{}}
	data.Tables = append(data.Tables, table)
	if profile == 9 {
		table.Column = "missing"
	}
	if profile == 8 || profile == 12 {
		if profile == 12 {
			second := &wapAllCountRenderTable{Column: "mm"}
			second.Rows = []*wapAllCountRenderRow{{Table: second, Value: &auth.WAPAllCountInt64{Value: 909}}}
			data.Tables = append(data.Tables, second)
		}
		return data, nil
	}
	var custom *wapAllCountRenderCell
	var value any = &auth.WAPAllCountInt64{Value: 748}
	switch profile {
	case 1:
		value = &auth.WAPAllCountDBNull{}
	case 2:
		value = &auth.WAPAllCountInt64{Value: 0}
	case 3:
		value = &auth.WAPAllCountInt64{Value: math.MaxInt64}
	case 4:
		value = &auth.WAPAllCountInt64{Value: math.MinInt64}
	case 5:
		value = &auth.WAPAllCountInt64{Value: -1}
	case 11:
		value = &auth.WAPAllCountInt64{Value: 7}
	case 13, 14:
		custom = &wapAllCountRenderCell{Throws: profile == 14}
		value = custom
	case 15:
		value = &auth.WAPAllCountInt64{Value: 1}
	}
	table.Rows = append(table.Rows, &wapAllCountRenderRow{Table: table, Value: value})
	if profile == 11 {
		table.Rows = append(table.Rows, &wapAllCountRenderRow{Table: table, Value: &auth.WAPAllCountInt64{Value: 909}})
	}
	return data, custom
}

func snapshotWAPAllCountRenderData(data *wapAllCountRenderData) any {
	if data == nil {
		return nil
	}
	type cell struct {
		Kind   string  `json:"kind"`
		Scalar *string `json:"scalar"`
	}
	tables := []map[string]any{}
	for _, source := range data.Tables {
		rows := [][]cell{}
		for _, row := range source.Rows {
			value := cell{}
			switch v := row.Value.(type) {
			case *auth.WAPAllCountInt64:
				digits := strconv.FormatInt(v.Value, 10)
				value = cell{"System.Int64", &digits}
			case *auth.WAPAllCountDBNull:
				value = cell{Kind: "System.DBNull"}
			case *wapAllCountRenderCell:
				value = cell{Kind: "AllCountRecordingCell"}
			default:
				panic("unexpected test-only SUM cell type")
			}
			rows = append(rows, []cell{value})
		}
		tables = append(tables, map[string]any{"columns": []string{source.Column}, "types": []string{"System.Object"}, "rows": rows})
	}
	return map[string]any{"tables": tables}
}

func checkWAPAllCountJSON(t *testing.T, actual any, expected json.RawMessage) {
	t.Helper()
	raw, err := json.Marshal(actual)
	if err != nil {
		t.Fatal(err)
	}
	var got, want any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(expected, &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatal("original unformatted dataset/query shape differs", string(raw), string(expected))
	}
}

type wapAllCountRenderBoundaryError struct{ Type, Message string }

func (e *wapAllCountRenderBoundaryError) Error() string   { return e.Message }
func (e *wapAllCountRenderBoundaryError) CLRType() string { return e.Type }

func wapAllCountRenderFormatter(sign legacy.Text) auth.WAPAllCountInt64Formatter {
	return func(value int64) (legacy.Text, error) {
		digits := strconv.FormatInt(value, 10)
		if value >= 0 {
			return legacy.TextFromString(digits), nil
		}
		return append(append(legacy.Text{}, sign...), legacy.TextFromString(digits[1:])...), nil
	}
}

func wapAllCountRenderSteps(data *wapAllCountRenderData, format auth.WAPAllCountInt64Formatter) auth.WAPAllCountSteps {
	indexError := func() error {
		return &wapAllCountRenderBoundaryError{Type: "System.IndexOutOfRangeException", Message: "original DataSet index boundary"}
	}
	return auth.WAPAllCountSteps{
		Tables: func(value any) (any, error) { return value.(*wapAllCountRenderData), nil },
		Table: func(value any, index int32) (any, error) {
			data := value.(*wapAllCountRenderData)
			if index < 0 || int(index) >= len(data.Tables) {
				return nil, indexError()
			}
			return data.Tables[index], nil
		},
		Rows:  func(value any) (any, error) { return value.(*wapAllCountRenderTable), nil },
		Count: func(value any) (int32, error) { return int32(len(value.(*wapAllCountRenderTable).Rows)), nil },
		Row: func(value any, index int32) (any, error) {
			table := value.(*wapAllCountRenderTable)
			if index < 0 || int(index) >= len(table.Rows) {
				return nil, indexError()
			}
			return table.Rows[index], nil
		},
		Cell: func(value any, name legacy.Text) (any, error) {
			row := value.(*wapAllCountRenderRow)
			if !reflect.DeepEqual(name, legacy.TextFromString(row.Table.Column)) {
				return nil, &wapAllCountRenderBoundaryError{Type: "System.ArgumentException", Message: "original missing mm column"}
			}
			return row.Value, nil
		},
		ToString: func(value any) (legacy.Text, error) {
			switch cell := value.(type) {
			case *auth.WAPAllCountInt64:
				return format(cell.Value)
			case *auth.WAPAllCountDBNull:
				return legacy.Text{}, nil
			case *wapAllCountRenderCell:
				cell.Calls++
				if cell.Throws {
					return nil, &wapAllCountRenderBoundaryError{Type: "System.InvalidOperationException", Message: "controlled all-count ToString failure"}
				}
				return nil, nil
			default:
				return nil, errors.New("unexpected test-only boxed SUM value")
			}
		},
	}
}

type wapAllCountBoundRenderConnection struct {
	query func(context.Context, int32, legacy.Text) (*auth.WAPAllCountDataset, error)
}

func (*wapAllCountBoundRenderConnection) QueryCodeWEB(context.Context, legacy.Text) (*auth.WAPTitleDataset, error) {
	return nil, errors.New("unexpected CodeWEB from AllCount composition")
}
func (c *wapAllCountBoundRenderConnection) QueryAllCount(ctx context.Context, command int32, source legacy.Text) (*auth.WAPAllCountDataset, error) {
	return c.query(ctx, command, source)
}

func typedWAPAllCountRenderData(data *wapAllCountRenderData) *auth.WAPAllCountDataset {
	if data == nil {
		return nil
	}
	result := &auth.WAPAllCountDataset{Tables: &auth.WAPAllCountTables{Values: []*auth.WAPAllCountTable{}}}
	for _, table := range data.Tables {
		target := &auth.WAPAllCountTable{Rows: &auth.WAPAllCountRows{Values: []*auth.WAPAllCountRow{}}}
		for _, row := range table.Rows {
			target.Rows.Values = append(target.Rows.Values, &auth.WAPAllCountRow{MM: row.Value})
		}
		result.Tables.Values = append(result.Tables.Values, target)
	}
	return result
}

func observeWAPAllCountRender(t *testing.T, f LegacyFlow, c wapAllCountRenderCase, production bool) {
	t.Helper()
	data, custom := buildWAPAllCountRenderData(c.AllCountProfile)
	checkWAPAllCountJSON(t, snapshotWAPAllCountRenderData(data), c.DatasetBefore)
	connection, instance := c.Connection, c.Instance
	connections, queries := []legacy.Text{}, []wapAllCountRenderQuery{}
	query := func(command int32, source legacy.Text, owner legacy.Text) (any, error) {
		if command != 1 || !reflect.DeepEqual(source, legacy.TextFromString("select  sum(vtotal) as mm  from vcount")) {
			t.Fatal("original GetAllCount query changed")
		}
		raw, err := json.Marshal(snapshotWAPAllCountRenderData(data))
		if err != nil {
			t.Fatal(err)
		}
		queries = append(queries, wapAllCountRenderQuery{Connection: owner, SQL: source, Command: command, Dataset: raw})
		if c.ReplaceOwner {
			connection, instance = legacy.TextFromString("changed-owner"), legacy.TextFromString("changed-instance")
		}
		if c.AllCountProfile == 10 {
			return nil, &wapAllCountRenderBoundaryError{Type: "System.InvalidOperationException", Message: "controlled all-count execute failure"}
		}
		if data == nil {
			return nil, nil
		}
		return data, nil
	}
	if production {
		f.WAPInt64Format = nil
		if c.AllCountProfile == 4 || c.AllCountProfile == 5 {
			// This is an explicit oracle-input culture boundary, not proof that
			// the original HTTP request always uses a '-' NegativeSign.
			f.WAPInt64Format = wapAllCountRenderFormatter(c.NegativeSign)
		}
		owner := &wapAllCountBoundRenderConnection{query: func(_ context.Context, command int32, source legacy.Text) (*auth.WAPAllCountDataset, error) {
			connections = append(connections, connection)
			_, err := query(command, source, connection)
			return typedWAPAllCountRenderData(data), err
		}}
		if err := f.WAPCache.SetConnectionHandle(owner); err != nil {
			t.Fatal(err)
		}
		if err := f.WAPCache.SetInstanceName(instance); err != nil {
			t.Fatal(err)
		}
	}
	refs := map[any]string{}
	initialize := func(w *auth.WAPWMLContext) {
		switch c.Profile {
		case 3:
			w.Site = nil
		case 4:
			w.Class = nil
		case 5:
			w.User = nil
		}
		for _, pair := range []struct {
			value any
			name  string
		}{{w.Site, "owner"}, {w.User, "owner"}, {w.Class, "class"}} {
			if pair.value != nil {
				refs[pair.value] = pair.name
			}
		}
		if !reflect.DeepEqual(snapshotWAPVSRender(t, w, refs), c.Before) {
			t.Fatal("original full 36-field WML input differs")
		}
	}
	configure := func(p *auth.WAPRenderSteps) {
		if production {
			return
		}
		steps := wapAllCountRenderSteps(data, wapAllCountRenderFormatter(c.NegativeSign))
		steps.Connection = func() (any, error) { connections = append(connections, connection); return connection, nil }
		steps.ExecuteDataset = func(owner any, command int32, source legacy.Text) (any, error) {
			return query(command, source, owner.(legacy.Text))
		}
		// Real GetAllCount leaf scheduling and delayed boxed ToString are retained;
		// only its SQL/DataSet boundary is controlled, never its output string.
		p.Extend.AllCount = func() (legacy.Text, error) { return auth.GetWAPAllCount(steps) }
	}
	got, w := observeWMLRenderCase(t, f, c.wapCodeRenderCase, initialize, configure)
	if errors.Is(got.Err, auth.ErrWAPCultureValueNull) {
		got.Err = &wapVSArgumentNull{got.Err}
	}
	checkRenderCase(t, c.wapCodeRenderCase, got)
	if !reflect.DeepEqual(snapshotWAPVSRender(t, w, refs), c.After) || !reflect.DeepEqual(connections, c.Connections) || !reflect.DeepEqual(connection, c.ConnectionAfter) || !reflect.DeepEqual(instance, c.InstanceAfter) || len(queries) != len(c.Queries) {
		t.Fatal("original full WML/saved owner/query trace differs")
	}
	for n, q := range queries {
		want := c.Queries[n]
		if !reflect.DeepEqual(q.Connection, want.Connection) || !reflect.DeepEqual(q.SQL, want.SQL) || q.Command != want.Command {
			t.Fatal("original saved _ConnStr/SQL arguments differ")
		}
		var actual any
		if err := json.Unmarshal(q.Dataset, &actual); err != nil {
			t.Fatal(err)
		}
		checkWAPAllCountJSON(t, actual, want.Dataset)
	}
	checkWAPAllCountJSON(t, snapshotWAPAllCountRenderData(data), c.DatasetAfter)
	calls := 0
	if custom != nil {
		calls = custom.Calls
	}
	if calls != c.CustomCalls {
		t.Fatal("custom ToString reached count differs", calls, c.CustomCalls)
	}
}

func TestWAPAllCountRenderOriginalComposition(t *testing.T) {
	f := runtimeWAPRender(t)
	for n, c := range loadWAPAllCountRenderCases(t) {
		t.Run(fmt.Sprint(n), func(t *testing.T) { observeWAPAllCountRender(t, f, c, false) })
	}
	t.Log("3312 original complete AllCount renderer combinations: actual leaf/DataSet scheduling, query arguments, typed values, null return/culture inputs, output/errors and all 36 WML fields; no HTTP/database aggregation proof")
}

func TestWAPAllCountRenderUnmodifiedProductionBinding(t *testing.T) {
	f := runtimeWAPRender(t)
	checked := 0
	for n, c := range loadWAPAllCountRenderCases(t) {
		if c.ReplaceOwner || !reflect.DeepEqual(c.NegativeSign, legacy.TextFromString("-")) || !reflect.DeepEqual(c.Connection, legacy.TextFromString("initial:")) || !reflect.DeepEqual(c.Instance, legacy.TextFromString("changed-css-instance")) || c.AllCountProfile == 9 || c.AllCountProfile == 10 || c.AllCountProfile == 13 || c.AllCountProfile == 14 {
			continue
		}
		t.Run(fmt.Sprint(n), func(t *testing.T) { observeWAPAllCountRender(t, f, c, true) })
		checked++
	}
	if checked != 1746 {
		t.Fatal("unmodified production AllCount binding coverage changed", checked)
	}
	t.Log("1746 original complete combinations reached unmodified production AllCount binding: 1674 default nonnegative/DBNull/shape cases plus 72 explicitly configured negative-sign cases; no original HTTP CurrentCulture or actual DB/authorization claim")
}
