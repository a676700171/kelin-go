package httpapp

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type wapCountRenderConnection struct {
	query func(context.Context, int32, legacy.Text) (*auth.WAPCountDataset, error)
}

func (c *wapCountRenderConnection) QueryCount(ctx context.Context, command int32, source legacy.Text) (*auth.WAPCountDataset, error) {
	return c.query(ctx, command, source)
}

func (*wapCountRenderConnection) QueryCodeWEB(context.Context, legacy.Text) (*auth.WAPTitleDataset, error) {
	return nil, fmt.Errorf("unexpected CodeWEB call in isolated Count provider")
}

func buildWAPCountRenderDataset(profile int) *auth.WAPCountDataset {
	if profile == 5 {
		return nil
	}
	if profile == 6 {
		return &auth.WAPCountDataset{Tables: &auth.WAPCountTables{}}
	}
	if profile == 7 {
		return auth.NewWAPCountDataset(nil)
	}
	numbers, month := []int64{2, 3, 748, 2}, legacy.TextFromString("10")
	switch profile {
	case 2:
		numbers, month = []int64{0, 0, 0, 0}, legacy.Text{}
	case 3:
		numbers = []int64{9223372036854775807, -9223372036854775808, 9223372036854775807, -9223372036854775808}
		month = append(legacy.TextFromString("x\x00"), 0xd800, '<', '&')
	case 4:
		numbers, month = []int64{-1, -2, -3, -4}, legacy.TextFromString("0010")
	}
	row := &auth.WAPCountRow{Cells: map[string]any{}}
	for n, name := range []string{"vtoday", "vyestaday", "vtotal", "vweek"} {
		row.Cells[name] = &auth.WAPCountInt64{Value: numbers[n]}
	}
	row.Cells["vmonth"] = &auth.WAPCountString{Value: month}
	if profile == 1 {
		for name := range row.Cells {
			row.Cells[name] = &auth.WAPCountDBNull{}
		}
	}
	return auth.NewWAPCountDataset([]*auth.WAPCountRow{row})
}

func snapshotWAPCountRenderDataset(t *testing.T, data *auth.WAPCountDataset) any {
	t.Helper()
	if data == nil {
		return nil
	}
	tables := []map[string]any{}
	if len(data.Tables.Values) == 0 {
		return map[string]any{"tables": tables}
	}
	tables = append(tables, map[string]any{
		"columns": []string{"vtoday", "vyestaday", "vtotal", "vmonth", "vweek"},
		"types":   []string{"System.Object", "System.Object", "System.Object", "System.Object", "System.Object"},
		"rows":    wapCountEvidenceCells(t, data),
	})
	return map[string]any{"tables": tables}
}

func TestWAPCountOriginalCompleteProductionRendering(t *testing.T) {
	f := runtimeWAPRender(t)
	raw, err := os.ReadFile("testdata/csharp_wap_count_render.json")
	if err != nil {
		t.Fatal("missing original full GetCount renderer evidence", err)
	}
	// The hash is filled from the first original execution, never from Go output.
	const fixtureHash = "3064A176B79B154836EBD404E371C698F1CD71506EE16FFCFA7F254CF2F1A2E3"
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != fixtureHash {
		t.Fatal("original full GetCount renderer evidence changed")
	}
	var fixture struct {
		Instructions int
		Cases        []wapOnlineCountRenderCase
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || fixture.Instructions != 218 || len(fixture.Cases) != 3024 {
		t.Fatal("incomplete full GetCount matrix", err)
	}
	for n, c := range fixture.Cases {
		ok := t.Run(fmt.Sprint(n), func(t *testing.T) {
			flow := f
			flow.WAPInt64Format = auth.WAPAllCountInt64Formatter(wapAllCountRenderFormatter(c.NegativeSign))
			data := buildWAPCountRenderDataset(c.DataProfile)
			connection, instance := c.Connection, c.Instance
			queries := []wapAllCountRenderQuery{}
			connections := []legacy.Text{}
			var owner func(legacy.Text) *wapCountRenderConnection
			owner = func(label legacy.Text) *wapCountRenderConnection {
				return &wapCountRenderConnection{query: func(_ context.Context, command int32, source legacy.Text) (*auth.WAPCountDataset, error) {
					connections = append(connections, label)
					queries = append(queries, wapAllCountRenderQuery{Connection: label, Command: command, SQL: source})
					if c.ReplaceOwner {
						connection, instance = legacy.TextFromString("changed-owner"), legacy.TextFromString("changed-instance")
						if err := flow.WAPCache.SetConnectionHandle(owner(connection)); err != nil {
							t.Fatal(err)
						}
						if err := flow.WAPCache.SetInstanceName(instance); err != nil {
							t.Fatal(err)
						}
					}
					return data, nil
				}}
			}
			if err := flow.WAPCache.SetConnectionHandle(owner(connection)); err != nil {
				t.Fatal(err)
			}
			if err := flow.WAPCache.SetInstanceName(instance); err != nil {
				t.Fatal(err)
			}
			checkWAPAllCountJSON(t, snapshotWAPCountRenderDataset(t, data), c.DatasetBefore)
			refs := map[any]string{}
			got, w := observeWMLRenderCase(t, flow, c.wapCodeRenderCase, func(w *auth.WAPWMLContext) {
				w.SiteID, w.SiteUsername = legacy.TextFromString("1000"), c.Site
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
					t.Fatal("original full GetCount WML input differs")
				}
			})
			if errors.Is(got.Err, auth.ErrWAPCultureValueNull) {
				got.Err = &wapVSArgumentNull{got.Err}
			}
			checkRenderCase(t, c.wapCodeRenderCase, got)
			if !reflect.DeepEqual(snapshotWAPVSRender(t, w, refs), c.After) || !reflect.DeepEqual(connections, c.Connections) || !reflect.DeepEqual(connection, c.ConnectionAfter) || !reflect.DeepEqual(instance, c.InstanceAfter) || len(queries) != len(c.Queries) {
				t.Fatal("GetCount WML/query/owner effects differ")
			}
			for n, query := range queries {
				want := c.Queries[n]
				if query.Command != want.Command || !reflect.DeepEqual(query.SQL, want.SQL) || !reflect.DeepEqual(query.Connection, want.Connection) {
					t.Fatal("original GetCount query order/arguments differ")
				}
				checkWAPAllCountJSON(t, snapshotWAPCountRenderDataset(t, data), want.Dataset)
			}
			checkWAPAllCountJSON(t, snapshotWAPCountRenderDataset(t, data), c.DatasetAfter)
		})
		if !ok {
			t.FailNow()
		}
	}
	t.Log("3024 complete original compositions through the production Count callback; controlled provider and explicit culture, not real SQL or HTTP proof")
}
