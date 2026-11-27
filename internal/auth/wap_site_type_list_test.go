package auth

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPSiteTypeListSavedOwnerRankOnlySQLAndTypedProjection(t *testing.T) {
	owner := &struct{}{}
	rows := []*WAPCountRow{
		{Cells: map[string]any{"id": &WAPCounterInt32{Value: 8}, "classname": &WAPCountString{Value: legacy.Text{'a', 0xd800}}, "rank": &WAPCounterInt32{Value: 1}, "HangBiaoShi": &WAPCounterInt32{Value: 9}}},
		{Cells: map[string]any{"id": &WAPCounterInt32{Value: 2}, "classname": &WAPCountDBNull{}, "rank": &WAPCounterInt32{Value: 1}}},
	}
	var events []string
	p := WAPSiteTypeDatasetSteps{
		Connection: func() (any, error) { events = append(events, "owner"); return owner, nil },
		ExecuteDataset: func(saved any, cmd int32, sql legacy.Text) (*WAPCountDataset, error) {
			events = append(events, "query")
			if saved != owner || cmd != 1 || sql.String() != "select * from sitetype order by rank asc" {
				t.Fatal(saved, cmd, sql)
			}
			return NewWAPCountDataset(rows), nil
		},
		Cell: func(row *WAPCountRow, name legacy.Text) (any, error) {
			events = append(events, "cell:"+name.String())
			return row.Cells[name.String()], nil
		},
		ParseInt64: func(v legacy.Text) (int64, error) {
			events = append(events, "parse:"+v.String())
			return legacy.ParseCLRInt64ZhCN(v)
		},
		NewModel: func() (*WAPSiteTypeModel, error) {
			events = append(events, "new-model")
			return &WAPSiteTypeModel{}, nil
		},
		SetNumber: func(m *WAPSiteTypeModel, name string, n int64) error {
			events = append(events, "set:"+name)
			if name == "ID" {
				m.ID = n
			} else {
				m.Rank = n
			}
			return nil
		},
		SetText: func(m *WAPSiteTypeModel, name string, v legacy.Text) error {
			events = append(events, "set:"+name)
			m.ClassName = v
			return nil
		},
	}
	list, err := WAPSiteTypeGetListVoALL(p)
	want := []string{"owner", "query", "new-model", "cell:id", "parse:8", "set:ID", "cell:classname", "set:classname", "cell:rank", "parse:1", "set:rank", "new-model", "cell:id", "parse:2", "set:ID", "cell:classname", "set:classname", "cell:rank", "parse:1", "set:rank"}
	if err != nil || !reflect.DeepEqual(events, want) || list == nil || len(list.Values) != 2 || list.Values[0].ID != 8 || list.Values[1].ID != 2 || list.Values[0].HangBiaoShi != 0 || list.Values[1].ClassName == nil || !reflect.DeepEqual(list.Values[0].ClassName, legacy.Text{'a', 0xd800}) {
		t.Fatal(err, events, list)
	}
	for _, name := range []string{"ID", "classname", "rank", "HangBiaoShi"} {
		if _, err := list.Values[0].Get(name); err != nil {
			t.Fatal(name, err)
		}
	}
}

func TestWAPSiteTypeListNullAndEmptyTableGuard(t *testing.T) {
	for _, data := range []*WAPCountDataset{nil, {Tables: &WAPCountTables{}}, NewWAPCountDataset(nil)} {
		list, err := WAPSiteTypeGetListVoALL(WAPSiteTypeDatasetSteps{
			Connection:     func() (any, error) { return "saved", nil },
			ExecuteDataset: func(any, int32, legacy.Text) (*WAPCountDataset, error) { return data, nil },
		})
		if err != nil || list != nil {
			t.Fatal("original empty DAL returns null list", data, list, err)
		}
	}
	_, err := WAPSiteTypeGetListVoALL(WAPSiteTypeDatasetSteps{
		Connection:     func() (any, error) { return "saved", nil },
		ExecuteDataset: func(any, int32, legacy.Text) (*WAPCountDataset, error) { return &WAPCountDataset{}, nil },
	})
	if !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("null Tables silently empty", err)
	}
}

type siteTypeTestEnumerator struct {
	row     *WAPCountRow
	moved   bool
	dispose func() error
}

func (e *siteTypeTestEnumerator) MoveNext() (bool, error) {
	if e.moved {
		return false, nil
	}
	e.moved = true
	return true, nil
}
func (e *siteTypeTestEnumerator) Current() (*WAPCountRow, error) { return e.row, nil }
func (e *siteTypeTestEnumerator) Dispose() error                 { return e.dispose() }

func TestWAPSiteTypeListProjectionFailureDisposesAndDoesNotReadLaterFields(t *testing.T) {
	for _, disposeFails := range []bool{false, true} {
		var columns []string
		disposed := 0
		failure := errors.New("parse failed")
		disposeFailure := errors.New("Dispose failed")
		p := WAPSiteTypeDatasetSteps{
			Connection: func() (any, error) { return "saved", nil },
			ExecuteDataset: func(any, int32, legacy.Text) (*WAPCountDataset, error) {
				return NewWAPCountDataset([]*WAPCountRow{{}}), nil
			},
			GetEnumerator: func(*WAPCountRows) (WAPSiteTypeEnumerator, error) {
				return &siteTypeTestEnumerator{row: &WAPCountRow{}, dispose: func() error {
					disposed++
					if disposeFails {
						return disposeFailure
					}
					return nil
				}}, nil
			},
			Cell: func(_ *WAPCountRow, name legacy.Text) (any, error) {
				columns = append(columns, name.String())
				return &WAPCountString{Value: legacy.TextFromString("bad")}, nil
			},
			ParseInt64: func(legacy.Text) (int64, error) { return 0, failure },
		}
		list, err := WAPSiteTypeGetListVoALL(p)
		wantErr := failure
		if disposeFails {
			wantErr = disposeFailure
		}
		if list != nil || err != wantErr || disposed != 1 || !reflect.DeepEqual(columns, []string{"id"}) {
			t.Fatal(list, err, disposed, columns)
		}
	}
}
