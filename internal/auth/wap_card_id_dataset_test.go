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
	"strings"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

func cardDatasetCLRType(err error) any {
	if err == nil {
		return nil
	}
	var clr interface{ CLRType() string }
	if errors.As(err, &clr) {
		return clr.CLRType()
	}
	return err.Error()
}

func TestWAPCardIDDatasetActualFrameworkEnumeratorMatrix(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_card_enumerator.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "D5465D04ECEE6EE3FFA5A553AFE966C76E24F8ACABD6511C7D3ABA5F79D5369B" {
		t.Fatal("actual Framework enumerator evidence changed", err)
	}
	var fixture struct {
		Cases []struct {
			Count            int
			Mutation, Timing string
			Disposable       bool
			Attached         bool `json:"table_attached"`
			Rows             int
			Events           []struct {
				Stage  string
				Result map[string]any
			}
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || len(fixture.Cases) != 54 {
		t.Fatal("incomplete enumerator matrix", err)
	}
	for _, c := range fixture.Cases {
		t.Run(fmt.Sprintf("%d-%s-%s", c.Count, c.Mutation, c.Timing), func(t *testing.T) {
			original := make([]*WAPCardIDRow, c.Count)
			for i := range original {
				original[i] = &WAPCardIDRow{Cells: map[string]any{"subclassName": &WAPCountString{Value: legacy.TextFromString(fmt.Sprintf("row-%d", i))}}}
			}
			data := NewWAPCardIDDataset(original)
			table, rows := data.Tables.Values[0], data.Tables.Values[0].Rows
			p := WAPCardIDDatasetSteps()
			enumerator, err := p.GetEnumerator(rows)
			if err != nil {
				t.Fatal(err)
			}
			observe := func(read func() (any, error)) map[string]any {
				value, err := read()
				if err != nil {
					value = nil
				}
				return map[string]any{"value": value, "exception": cardDatasetCLRType(err)}
			}
			current := func() (any, error) {
				value, err := p.Current(enumerator)
				if err != nil || value == nil {
					return nil, err
				}
				row := value.(*WAPCardIDRow)
				state := "Added"
				if row.detached {
					state = "Detached"
				}
				cell := observe(func() (any, error) {
					box, err := p.Cell(row, legacy.TextFromString("subclassname"))
					if err != nil {
						return nil, err
					}
					text, err := p.ToString(box)
					return text.String(), err
				})
				return map[string]any{"original_index": float64(slices.Index(original, row)), "state": state, "cell": cell}, nil
			}
			mutate := func() {
				switch c.Mutation {
				case "clear":
					rows.Clear()
				case "remove-current":
					if len(original) > 0 {
						if err := rows.Remove(original[0]); err != nil {
							t.Fatal(err)
						}
					}
				case "remove-next":
					if len(original) > 1 {
						if err := rows.Remove(original[1]); err != nil {
							t.Fatal(err)
						}
					}
				case "add":
					if err := rows.Add(&WAPCardIDRow{Cells: map[string]any{"subclassName": &WAPCountString{Value: legacy.TextFromString("added")}}}); err != nil {
						t.Fatal(err)
					}
				case "tables-clear":
					data.Tables.Clear()
				case "none":
				default:
					t.Fatal("unknown original mutation")
				}
			}
			for _, event := range c.Events {
				if event.Stage == "first-move" && c.Timing == "before-first" || event.Stage == "first-current" && c.Timing == "after-first-move" || event.Stage == "second-current" && c.Timing == "after-first-current" {
					mutate()
				}
				var got map[string]any
				if event.Stage == "dispose" {
					disposable, err := p.Disposable(enumerator)
					if err != nil || (disposable != nil) != c.Disposable {
						t.Fatal("original disposable cast differs", err)
					}
					got = observe(func() (any, error) { return nil, p.Dispose(disposable) })
				} else if strings.HasSuffix(event.Stage, "move") {
					got = observe(func() (any, error) { return p.MoveNext(enumerator) })
				} else {
					got = observe(current)
				}
				if !reflect.DeepEqual(got, event.Result) {
					t.Fatal("actual Framework event differs", event.Stage, got, event.Result)
				}
			}
			count, err := p.RowCount(rows)
			if err != nil || int(count) != c.Rows || table.Attached != c.Attached {
				t.Fatal("original final collection state differs", count, err, table.Attached)
			}
		})
	}
}

func TestWAPCardIDDatasetFixedColumnBoxesAndPendingDomain(t *testing.T) {
	p := WAPCardIDDatasetSteps()
	text := legacy.Text{'x', 0xd800, 0, 'y'}
	row := &WAPCardIDRow{Cells: map[string]any{"subclassName": &WAPCountString{Value: text}}}
	box, err := p.Cell(row, legacy.TextFromString("subclassname"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := p.ToString(box)
	if err != nil || !reflect.DeepEqual(got, text) {
		t.Fatal("card string UTF16 was altered", got, err)
	}
	row.Cells["subclassName"] = &WAPCountDBNull{}
	box, err = p.Cell(row, legacy.TextFromString("subclassname"))
	if err != nil {
		t.Fatal(err)
	}
	got, err = p.ToString(box)
	if err != nil || got == nil || len(got) != 0 {
		t.Fatal("DBNull.ToString did not return empty string", got, err)
	}
	if _, err := p.Cell(row, legacy.TextFromString("SUBCLASSNAME")); !errors.Is(err, ErrWAPCardIDNamesPending) {
		t.Fatal("general column comparer was invented", err)
	}
	if _, err := p.ToString(&WAPCountInt64{Value: 1}); !errors.Is(err, ErrWAPCardIDNamesPending) {
		t.Fatal("non-schema box got invented formatting", err)
	}
	row.Cells["SUBCLASSNAME"] = &WAPCountString{Value: legacy.TextFromString("other")}
	if _, err := p.Cell(row, legacy.TextFromString("subclassname")); !errors.Is(err, ErrWAPCardIDNamesPending) {
		t.Fatal("ambiguous non-schema columns received a fabricated comparer", err)
	}
	if _, err := p.Cell(&WAPCardIDRow{Cells: map[string]any{}}, legacy.TextFromString("subclassname")); cardDatasetCLRType(err) != "System.ArgumentException" {
		t.Fatal("missing fixed column was not an original column error", err)
	}
	if _, err := p.Table(&WAPCardIDTables{}, 0); cardDatasetCLRType(err) != "System.IndexOutOfRangeException" {
		t.Fatal("empty table indexed successfully", err)
	}
}

func TestWAPCardIDDatasetProductionColumnMappingAgainstFramework(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_card_column.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "0AB81C82686F6AA870385793C8A778E9CBA2C80393D492DAC3E9A235539B7C9E" {
		t.Fatal("original Framework column evidence changed", err)
	}
	var fixture struct {
		Source string `json:"source_sha256"`
		Cases  []struct {
			Profile        int
			Names          []string
			Sensitive      bool `json:"case_sensitive"`
			Culture, Query string
			Column         struct {
				Value *struct {
					Name    string
					Ordinal int
				}
				Exception *string
			}
			Cell struct {
				Value     *struct{ Type, Text string }
				Exception *string
			}
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || len(fixture.Cases) != 270 || fixture.Source != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" {
		t.Fatal("original column fixture incomplete", err)
	}
	compared := 0
	for _, c := range fixture.Cases {
		if (c.Profile != 1 && c.Profile != 8) || c.Query != "subclassname" {
			continue
		}
		compared++
		t.Run(fmt.Sprintf("%d-%s-%t", c.Profile, c.Culture, c.Sensitive), func(t *testing.T) {
			if !reflect.DeepEqual(c.Names, []string{"subclassName"}) || c.Column.Exception != nil || c.Column.Value == nil || c.Column.Value.Name != "subclassName" || c.Column.Value.Ordinal != 0 || c.Cell.Exception != nil || c.Cell.Value == nil {
				t.Fatal("production fixed column original shape changed")
			}
			var value any
			switch c.Cell.Value.Type {
			case "System.String":
				value = &WAPCountString{Value: legacy.TextFromString(c.Cell.Value.Text)}
			case "System.DBNull":
				value = &WAPCountDBNull{}
			default:
				t.Fatal("unexpected production column box", c.Cell.Value.Type)
			}
			p := WAPCardIDDatasetSteps()
			gotBox, err := p.Cell(&WAPCardIDRow{Cells: map[string]any{"subclassName": value}}, legacy.TextFromString(c.Query))
			if err != nil {
				t.Fatal(err)
			}
			got, err := p.ToString(gotBox)
			if err != nil || got == nil || got.String() != c.Cell.Value.Text {
				t.Fatal("fixed production case mapping/ToString differs from Framework", got, c.Cell.Value.Text, err)
			}
		})
	}
	if compared != 12 {
		t.Fatal("production mapping culture/case-sensitive domain incomplete", compared)
	}
}

func TestWAPCardIDDatasetRejectsSharedAndDetachedRowOwnership(t *testing.T) {
	newRow := func(value string) *WAPCardIDRow {
		return &WAPCardIDRow{Cells: map[string]any{"subclassName": &WAPCountString{Value: legacy.TextFromString(value)}}}
	}
	first, next := newRow("first"), newRow("next")
	data := NewWAPCardIDDataset([]*WAPCardIDRow{first, next})
	rows := data.Tables.Values[0].Rows
	other := NewWAPCardIDDataset(nil).Tables.Values[0].Rows
	p := WAPCardIDDatasetSteps()
	enumerator, err := p.GetEnumerator(rows)
	if err != nil {
		t.Fatal(err)
	}
	version := rows.version
	for _, target := range []*WAPCardIDRows{rows, other} {
		if err := target.Add(first); !errors.Is(err, ErrWAPCardIDNamesPending) {
			t.Fatal("attached row was accepted by a row collection", err)
		}
	}
	if first.owner != rows || first.detached || rows.version != version || len(rows.values) != 2 || len(other.values) != 0 {
		t.Fatal("rejected Add changed ownership/records/version")
	}
	if more, err := p.MoveNext(enumerator); err != nil || !more {
		t.Fatal("rejected Add invalidated existing enumeration", more, err)
	}

	fresh := newRow("fresh")
	for _, input := range [][]*WAPCardIDRow{{fresh, first}, {fresh, fresh}, {nil}} {
		invalid := NewWAPCardIDDataset(input)
		if _, err := p.Tables(invalid); !errors.Is(err, ErrWAPCardIDNamesPending) {
			t.Fatal("unsupported constructor input was silently accepted", err)
		}
		invalidRows := invalid.Tables.Values[0].Rows
		if _, err := p.RowCount(invalidRows); !errors.Is(err, ErrWAPCardIDNamesPending) {
			t.Fatal("invalid constructor rows exposed a usable Count", err)
		}
		if _, err := p.GetEnumerator(invalidRows); !errors.Is(err, ErrWAPCardIDNamesPending) {
			t.Fatal("invalid constructor rows exposed an enumerator", err)
		}
		if err := invalidRows.Add(newRow("extra")); !errors.Is(err, ErrWAPCardIDNamesPending) {
			t.Fatal("invalid constructor state was repaired implicitly", err)
		}
		invalidRows.Clear()
		if fresh.owner != nil || first.owner != rows || first.detached {
			t.Fatal("failed constructor mutated earlier/fresh ownership")
		}
	}
	if err := other.Add(fresh); err != nil || fresh.owner != other || fresh.detached {
		t.Fatal("fresh unique row failed supported Add", err)
	}
	if err := rows.Remove(first); err != nil || first.owner != nil || !first.detached {
		t.Fatal("Remove did not release ownership while retaining detached record", err)
	}
	if _, err := p.Cell(first, legacy.TextFromString("subclassname")); cardDatasetCLRType(err) != "System.Data.RowNotInTableException" {
		t.Fatal("removed captured row regained readable cells", err)
	}
	if err := other.Add(first); !errors.Is(err, ErrWAPCardIDNamesPending) || first.owner != nil || !first.detached {
		t.Fatal("unverified removed-row readd resurrected old cells", err)
	}
	if _, err := p.Tables(NewWAPCardIDDataset([]*WAPCardIDRow{first})); !errors.Is(err, ErrWAPCardIDNamesPending) {
		t.Fatal("constructor resurrected removed row", err)
	}
	rows.Clear()
	if next.owner != nil || !next.detached {
		t.Fatal("Clear retained owner or revived record")
	}
	if err := other.Add(next); !errors.Is(err, ErrWAPCardIDNamesPending) {
		t.Fatal("cleared row was implicitly reattached", err)
	}
	otherData := NewWAPCardIDDataset([]*WAPCardIDRow{newRow("table-only")})
	stillAttached := otherData.Tables.Values[0].Rows.values[0]
	owner := stillAttached.owner
	otherData.Tables.Clear()
	if stillAttached.owner != owner || stillAttached.detached {
		t.Fatal("Tables.Clear detached a DataRow")
	}
	if err := other.Add(stillAttached); !errors.Is(err, ErrWAPCardIDNamesPending) {
		t.Fatal("table removal released row ownership to another table", err)
	}
}

type wapCardIDOwnerProbe struct {
	query func(context.Context, int32, legacy.Text) (*WAPCardIDDataset, error)
}

func (p *wapCardIDOwnerProbe) QueryCardIDNames(ctx context.Context, command int32, source legacy.Text) (*WAPCardIDDataset, error) {
	return p.query(ctx, command, source)
}
func (*wapCardIDOwnerProbe) QueryCodeWEB(context.Context, legacy.Text) (*WAPTitleDataset, error) {
	panic("Card names must not query CodeWEB")
}

func TestWAPCardIDNamesRuntimeSavedOwnerMyIDAndReachedDependencies(t *testing.T) {
	text := legacy.TextFromString
	reads, alternateReads, resolves, lowerCalls, indexCalls := 0, 0, 0, 0, 0
	ctx := context.WithValue(context.Background(), struct{}{}, "card-context")
	data := NewWAPCardIDDataset([]*WAPCardIDRow{{Cells: map[string]any{"subclassName": &WAPCountString{Value: text("A.GIF")}}}, {Cells: map[string]any{"subclassName": &WAPCountDBNull{}}}})
	query := func(counter *int, result *WAPCardIDDataset) func(context.Context, int32, legacy.Text) (*WAPCardIDDataset, error) {
		return func(gotCtx context.Context, command int32, source legacy.Text) (*WAPCardIDDataset, error) {
			*counter++
			if gotCtx != ctx || command != 1 || source.String() != "select * from [wap2_smallType] where siteid = 7 and systype='card' and id in (01,+2,0)" {
				t.Fatal("card runtime context/command/source changed", command, source)
			}
			return result, nil
		}
	}
	initial := &wapCardIDOwnerProbe{query: query(&reads, data)}
	alternate := &wapCardIDOwnerProbe{query: query(&alternateReads, NewWAPCardIDDataset(nil))}
	r := &WAPCacheRuntime{
		Config: func(name legacy.Text) (legacy.Text, error) {
			if name.String() == "InstanceName" {
				return text("initial"), nil
			}
			return legacy.Text{}, nil
		},
		Connection: func(name legacy.Text) (WAPToolConnection, error) {
			resolves++
			if name.String() != "initial" {
				t.Fatal("mutable InstanceName was re-resolved")
			}
			return initial, nil
		},
		Clock: func() (time.Time, error) { return time.Date(2026, 10, 31, 0, 0, 0, 0, legacy.Shanghai()), nil },
	}
	myID := WAPMyIDSteps{
		Lower: func(v legacy.Text) (legacy.Text, error) { lowerCalls++; return legacy.CLRLowerZhCN(v) },
		// A supplied ASCII fixture-domain comparer; production culture selection
		// stays outside this runtime adapter and is not replaced by strings.Index.
		IndexOf: func(v, needle legacy.Text) (int, error) {
			indexCalls++
			return strings.Index(v.String(), needle.String()), nil
		},
	}
	check := func(want string, steps WAPMyIDSteps) error {
		got, err := r.GetCardIDNames(ctx, text("7"), text("\u0085 01 | +2 |bad|\u200b"), text("2"), steps)
		if err == nil && got.String() != want {
			t.Fatal("runtime GetMyID/trailing delimiter changed", got, want)
		}
		return err
	}
	if err := check("<img src=\"A.GIF\" alt=\"PIC\"/> ; Ordinary Members ; ", myID); err != nil {
		t.Fatal(err)
	}
	if err := r.SetInstanceName(text("changed")); err != nil {
		t.Fatal(err)
	}
	if err := check("<img src=\"A.GIF\" alt=\"PIC\"/> ; Ordinary Members ; ", myID); err != nil {
		t.Fatal(err)
	}
	if reads != 2 || alternateReads != 0 || resolves != 1 || lowerCalls != 6 || indexCalls != 6 {
		t.Fatal("saved owner or actual MyID calls changed", reads, alternateReads, resolves, lowerCalls, indexCalls)
	}
	if err := check("", WAPMyIDSteps{}); !errors.Is(err, ErrWAPMyIDPending) {
		t.Fatal("reached missing MyID culture became output", err)
	}
	if err := r.SetConnectionHandle(alternate); err != nil {
		t.Fatal(err)
	}
	if err := check(" ", WAPMyIDSteps{}); err != nil {
		t.Fatal("empty result reached missing MyID", err)
	}
	if reads != 3 || alternateReads != 1 || resolves != 1 {
		t.Fatal("explicit saved owner replacement ignored", reads, alternateReads, resolves)
	}
	uninitialized := &WAPCacheRuntime{}
	got, err := uninitialized.GetCardIDNames(ctx, text("7"), text("bad|\u200b| \t"), text("2"), WAPMyIDSteps{})
	if err != nil || got == nil || len(got) != 0 {
		t.Fatal("no numeric IDs initialized or queried runtime", got, err)
	}
	if _, err := uninitialized.GetCardIDNames(ctx, text("7"), nil, text("2"), WAPMyIDSteps{}); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("null IDs did not fail Split before initialization", err)
	}
}
