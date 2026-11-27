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

// Lock the first actual Framework generation; no environment or skip fallback.
const wapOnlineCountRenderFixtureSHA256 = "E04DB1F0AF11ABAF70FE62A665A446D64F85012E97BFCE8381305904083F6207"

type wapOnlineCountRenderCase struct {
	wapCodeRenderCase
	DataProfile          int         `json:"data_profile"`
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

func loadWAPOnlineCountRenderCases(t *testing.T) []wapOnlineCountRenderCase {
	t.Helper()
	raw, err := os.ReadFile("testdata/csharp_wap_online_count_render.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != wapOnlineCountRenderFixtureSHA256 {
		t.Fatal("original online complete renderer fixture missing or changed", err)
	}
	var fixture struct {
		Assembly     string `json:"assembly_sha256"`
		UBB          string `json:"ubb_sha256"`
		Instructions int
		Handlers     int `json:"exception_handlers"`
		Cases        []wapOnlineCountRenderCase
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || len(fixture.Cases) != 4464 || fixture.Instructions != 137 || fixture.Handlers != 0 || fixture.Assembly != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || fixture.UBB != "FE9FB1A16493722938588BFFECF24F00A95E1010363E89CB8D740A021235FDDD" {
		t.Fatal("incomplete original online renderer matrix", err)
	}
	return fixture.Cases
}

type wapOnlineRenderCustomCell struct {
	Throws bool
	Calls  int
}
type wapOnlineRenderData struct {
	Data    *auth.WAPOnlineCountDataset
	Columns map[*auth.WAPOnlineCountTable][]string
	Custom  *wapOnlineRenderCustomCell
}

func buildWAPOnlineRenderData(profile int) wapOnlineRenderData {
	result := wapOnlineRenderData{Columns: map[*auth.WAPOnlineCountTable][]string{}}
	if profile == 6 {
		return result
	}
	value := int32(3)
	switch profile {
	case 2:
		value = 0
	case 3:
		value = math.MaxInt32
	case 4:
		value = math.MinInt32
	case 5:
		value = -1
	}
	result.Data = auth.NewWAPOnlineCountDataset(&value)
	table := result.Data.Tables.Values[0]
	result.Columns[table] = []string{"renamed-count"}
	switch profile {
	case 1:
		table.Rows.Values[0].Cells[0] = &auth.WAPOnlineCountDBNull{}
	case 7:
		result.Data.Tables.Values = []*auth.WAPOnlineCountTable{}
	case 8:
		table.Rows.Values = []*auth.WAPOnlineCountRow{}
	case 9:
		table.Rows.Values[0].Cells = []any{}
		result.Columns[table] = []string{}
	case 10, 11:
		result.Custom = &wapOnlineRenderCustomCell{Throws: profile == 11}
		table.Rows.Values[0].Cells[0] = result.Custom
	case 12:
		table.Rows.Values = append(table.Rows.Values, &auth.WAPOnlineCountRow{Cells: []any{&auth.WAPOnlineCountInt32{Value: 909}}})
	case 13:
		table.Rows.Values = []*auth.WAPOnlineCountRow{}
		other := int32(909)
		second := auth.NewWAPOnlineCountDataset(&other).Tables.Values[0]
		result.Columns[second] = []string{"second"}
		result.Data.Tables.Values = append(result.Data.Tables.Values, second)
	case 14:
		table.Rows.Values[0].Cells[0] = int64(2147483648)
	case 15:
		table.Rows.Values[0].Cells[0] = append(legacy.TextFromString("x\x00"), 0xd800, '<', '&')
	}
	return result
}

func snapshotWAPOnlineRenderData(input wapOnlineRenderData) any {
	if input.Data == nil {
		return nil
	}
	type cell struct {
		Kind   string      `json:"kind"`
		Scalar *string     `json:"scalar"`
		Text   legacy.Text `json:"text"`
	}
	tables := []map[string]any{}
	for _, table := range input.Data.Tables.Values {
		rows := [][]cell{}
		for _, row := range table.Rows.Values {
			cells := []cell{}
			for _, value := range row.Cells {
				item := cell{}
				switch v := value.(type) {
				case *auth.WAPOnlineCountInt32:
					scalar := strconv.FormatInt(int64(v.Value), 10)
					item = cell{Kind: "System.Int32", Scalar: &scalar}
				case *auth.WAPOnlineCountDBNull:
					item.Kind = "System.DBNull"
				case *wapOnlineRenderCustomCell:
					item.Kind = "RecordingCell"
				case int64:
					scalar := strconv.FormatInt(v, 10)
					item = cell{Kind: "System.Int64", Scalar: &scalar}
				case legacy.Text:
					item = cell{Kind: "System.String", Text: v}
				default:
					panic("unexpected online renderer test cell")
				}
				cells = append(cells, item)
			}
			rows = append(rows, cells)
		}
		types := []string{}
		for range input.Columns[table] {
			types = append(types, "System.Object")
		}
		tables = append(tables, map[string]any{"columns": input.Columns[table], "types": types, "rows": rows})
	}
	return map[string]any{"tables": tables}
}

func wapOnlineRenderFormat(sign legacy.Text, value int64) legacy.Text {
	digits := strconv.FormatInt(value, 10)
	if value >= 0 {
		return legacy.TextFromString(digits)
	}
	return append(append(legacy.Text{}, sign...), legacy.TextFromString(digits[1:])...)
}

type wapOnlineBoundRenderConnection struct {
	query func(context.Context, int32, legacy.Text) (*auth.WAPOnlineCountDataset, error)
}

func (*wapOnlineBoundRenderConnection) QueryCodeWEB(context.Context, legacy.Text) (*auth.WAPTitleDataset, error) {
	return nil, errors.New("unexpected CodeWEB from online rendering")
}
func (c *wapOnlineBoundRenderConnection) QueryOnlineCount(ctx context.Context, command int32, source legacy.Text) (*auth.WAPOnlineCountDataset, error) {
	return c.query(ctx, command, source)
}

func observeWAPOnlineCountRender(t *testing.T, f LegacyFlow, c wapOnlineCountRenderCase, production bool) {
	t.Helper()
	data := buildWAPOnlineRenderData(c.DataProfile)
	checkWAPAllCountJSON(t, snapshotWAPOnlineRenderData(data), c.DatasetBefore)
	connection, instance := c.Connection, c.Instance
	connections, queries := []legacy.Text{}, []wapAllCountRenderQuery{}
	query := func(command int32, source, owner legacy.Text) (any, error) {
		if command != 1 || !reflect.DeepEqual(source, auth.WAPOnlineCountSQL(legacy.TextFromString("0"), c.Site)) {
			t.Fatal("original online exact SQL/ordinal helper arguments changed", source)
		}
		raw, err := json.Marshal(snapshotWAPOnlineRenderData(data))
		if err != nil {
			t.Fatal(err)
		}
		queries = append(queries, wapAllCountRenderQuery{Connection: owner, SQL: source, Command: command, Dataset: raw})
		if c.ReplaceOwner {
			connection, instance = legacy.TextFromString("changed-owner"), legacy.TextFromString("changed-instance")
		}
		if data.Data == nil {
			return nil, nil
		}
		return data.Data, nil
	}
	if production {
		owner := &wapOnlineBoundRenderConnection{query: func(_ context.Context, command int32, source legacy.Text) (*auth.WAPOnlineCountDataset, error) {
			connections = append(connections, connection)
			_, err := query(command, source, connection)
			return data.Data, err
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
		w.SiteID = c.Site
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
			t.Fatal("original online all 36 WML input fields differ")
		}
	}
	configure := func(p *auth.WAPRenderSteps) {
		if production {
			return
		}
		steps := auth.WAPOnlineCountDatasetSteps(func(value int32) (legacy.Text, error) {
			return wapOnlineRenderFormat(c.NegativeSign, int64(value)), nil
		})
		steps.Connection = func() (any, error) { connections = append(connections, connection); return connection, nil }
		steps.ExecuteDataset = func(owner any, command int32, source legacy.Text) (any, error) {
			return query(command, source, owner.(legacy.Text))
		}
		steps.ToString = func(value any) (legacy.Text, error) {
			switch cell := value.(type) {
			case *auth.WAPOnlineCountInt32:
				return wapOnlineRenderFormat(c.NegativeSign, int64(cell.Value)), nil
			case *auth.WAPOnlineCountDBNull:
				return legacy.Text{}, nil
			case *wapOnlineRenderCustomCell:
				cell.Calls++
				if cell.Throws {
					return nil, &wapAllCountRenderBoundaryError{Type: "System.InvalidOperationException", Message: "controlled online renderer ToString failure"}
				}
				return nil, nil
			case int64:
				return wapOnlineRenderFormat(c.NegativeSign, cell), nil
			case legacy.Text:
				return cell, nil
			default:
				return nil, errors.New("unexpected online test-only Object.ToString receiver")
			}
		}
		// Original leaf and actual ordinal DataSet access are kept. The controlled
		// SQL/culture boundary never substitutes a precomputed helper output.
		p.Extend.Online = func(kind, site legacy.Text) (legacy.Text, error) { return auth.GetWAPOnlineCount(kind, site, steps) }
	}
	got, w := observeWMLRenderCase(t, f, c.wapCodeRenderCase, initialize, configure)
	if errors.Is(got.Err, auth.ErrWAPCultureValueNull) {
		got.Err = &wapVSArgumentNull{got.Err}
	}
	checkRenderCase(t, c.wapCodeRenderCase, got)
	if !reflect.DeepEqual(snapshotWAPVSRender(t, w, refs), c.After) || !reflect.DeepEqual(connections, c.Connections) || !reflect.DeepEqual(connection, c.ConnectionAfter) || !reflect.DeepEqual(instance, c.InstanceAfter) || len(queries) != len(c.Queries) {
		t.Fatal("online complete WML/owner/query trace differs")
	}
	for n, actual := range queries {
		want := c.Queries[n]
		if !reflect.DeepEqual(actual.Connection, want.Connection) || !reflect.DeepEqual(actual.SQL, want.SQL) || actual.Command != want.Command {
			t.Fatal("online saved connection/query arguments differ")
		}
		var value any
		if err := json.Unmarshal(actual.Dataset, &value); err != nil {
			t.Fatal(err)
		}
		checkWAPAllCountJSON(t, value, want.Dataset)
	}
	checkWAPAllCountJSON(t, snapshotWAPOnlineRenderData(data), c.DatasetAfter)
	calls := 0
	if data.Custom != nil {
		calls = data.Custom.Calls
	}
	if calls != c.CustomCalls {
		t.Fatal("online custom ToString count changed", calls, c.CustomCalls)
	}
}

func TestWAPOnlineCountOriginalCompleteRenderer(t *testing.T) {
	f := runtimeWAPRender(t)
	for n, c := range loadWAPOnlineCountRenderCases(t) {
		t.Run(fmt.Sprint(n), func(t *testing.T) { observeWAPOnlineCountRender(t, f, c, false) })
	}
	t.Log("4464 original complete online helper combinations retained the actual leaf/ordinal data reads, typed/culture/null boundaries, full query/output/error/stage trace and all 36 WML fields; no original HTTP or real DB completion claim")
}

func TestWAPOnlineCountUnmodifiedProductionRenderBinding(t *testing.T) {
	f := runtimeWAPRender(t)
	checked := 0
	for n, c := range loadWAPOnlineCountRenderCases(t) {
		if c.ReplaceOwner || !reflect.DeepEqual(c.NegativeSign, legacy.TextFromString("-")) || !reflect.DeepEqual(c.Connection, legacy.TextFromString("fixture-owner")) || !reflect.DeepEqual(c.Instance, legacy.TextFromString("changed-css")) || !(textEqualOnline(c.Site, "1000") || textEqualOnline(c.Site, "0") || textEqualOnline(c.Site, "-1")) {
			continue
		}
		switch c.DataProfile {
		case 4, 5, 10, 11, 14, 15:
			continue
		}
		t.Run(fmt.Sprint(n), func(t *testing.T) { observeWAPOnlineCountRender(t, f, c, true) })
		checked++
	}
	if checked != 2304 {
		t.Fatal("production online complete-pipeline coverage changed", checked)
	}
	t.Log("2304 original complete combinations used the unchanged production Online callback with nonnegative boxed Int32/DBNull/ordinal-shape boundaries; no negative-culture/real aggregation/HTTP claim")
}

func textEqualOnline(value legacy.Text, text string) bool {
	return value != nil && reflect.DeepEqual(value, legacy.TextFromString(text))
}
