package auth

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func uaUBBTestDataset(cells map[string]any) *WAPCounterDataset {
	rows := []*WAPCounterRow{}
	if cells != nil {
		rows = append(rows, &WAPCounterRow{Cells: cells})
	}
	return &WAPCounterDataset{Tables: &WAPCounterTables{Values: []*WAPCounterTable{{Rows: &WAPCounterRows{Values: rows}}}}}
}

func uaUBBTestCell(row any, name legacy.Text) (any, error) {
	m, ok := row.(*WAPCounterRow)
	if !ok || m == nil {
		return nil, legacy.ErrCLRNullString
	}
	value, ok := m.Cells[name.String()]
	if !ok {
		return nil, &WAPCounterDataColumnError{Name: name}
	}
	return value, nil
}

func TestWAPUAUBBNormalRawQueryLanguageAndUTF16Replacement(t *testing.T) {
	x := legacy.TextFromString
	for _, c := range []struct {
		lang string
		show int
		name string
	}{{"0", 1, "CN"}, {"1", 1, "CN"}, {"2", 1, "EN"}, {"bad-never-parse", 0, ""}, {"bad-never-parse", 2, ""}} {
		var events []string
		connection := &struct{}{}
		sid := legacy.Text{'s', 0xd800}
		data := uaUBBTestDataset(map[string]any{"namecn": &WAPCountString{Value: x("CN")}, "nameen": &WAPCountString{Value: x("EN")}, "mode": &WAPCountString{Value: x("M")}, "remark": &WAPCountString{Value: x("[b][sid][/b]-[sid]")}})
		p := WAPUAUBBSteps{Connection: func() (any, error) { events = append(events, "connection"); return connection, nil }, ExecuteDataset: func(saved any, command int32, sql legacy.Text) (*WAPCounterDataset, error) {
			events = append(events, "query")
			if saved != connection || command != 1 || !textEqual(sql, "select  namecn,nameen,mode,remark from wap2_mobile_ua where id=001") {
				t.Fatal(saved, command, sql)
			}
			return data, nil
		}, Dataset: WAPCounterMapperSteps{Cell: func(row any, name legacy.Text) (any, error) {
			events = append(events, name.String())
			return uaUBBTestCell(row, name)
		}}, GetLang: func(legacy.Text, legacy.Text) (legacy.Text, error) { t.Fatal("unexpected unselected"); return nil, nil }}
		got, err := GetWAPUAUBB(x("001"), nil, x(c.lang), sid, c.show, p)
		prefix := "M "
		if c.name != "" {
			prefix = c.name + " M "
		}
		want := concatWAPGateText(x(prefix+"[b]"), sid, x("[/b]-"), sid)
		if err != nil || !wapPersonalEditEqual(got, want) {
			t.Fatal(c, err, got, want)
		}
		wantEvents := []string{"connection", "query", "mode", "remark"}
		if c.show == 1 {
			wantEvents = []string{"connection", "query", map[string]string{"CN": "namecn", "EN": "nameen"}[c.name], "mode", "remark"}
		}
		if !reflect.DeepEqual(events, wantEvents) {
			t.Fatal(c, events)
		}
	}
}

func TestWAPUAUBBUnselectedDBNullAndReachedErrorIdentity(t *testing.T) {
	x := legacy.TextFromString
	for _, ua := range []legacy.Text{nil, x("0"), x("notnumeric")} {
		p := WAPUAUBBSteps{GetLang: func(title, lang legacy.Text) (legacy.Text, error) {
			if !wapPersonalEditEqual(title, x("\u672a\u9009|\u672a\u9009|\u672a\u9009")) || !textEqual(lang, "bad-unread") {
				t.Fatal(title, lang)
			}
			return x("unselected"), nil
		}, Connection: func() (any, error) { t.Fatal("connection on unselected UA"); return nil, nil }}
		if got, err := GetWAPUAUBB(ua, x("1"), x("bad-unread"), nil, 1, p); err != nil || !textEqual(got, "unselected") {
			t.Fatal(ua, got, err)
		}
	}
	for _, data := range []*WAPCounterDataset{nil, uaUBBTestDataset(nil)} {
		p := WAPUAUBBSteps{Connection: func() (any, error) { return nil, nil }, ExecuteDataset: func(any, int32, legacy.Text) (*WAPCounterDataset, error) { return data, nil }, GetLang: func(title, lang legacy.Text) (legacy.Text, error) { return x("none"), nil }}
		if got, err := GetWAPUAUBB(x("1"), nil, x("not-parsed"), nil, 1, p); err != nil || !textEqual(got, "none") {
			t.Fatal(got, err)
		}
	}
	data := uaUBBTestDataset(map[string]any{"mode": &WAPCountDBNull{}, "remark": &WAPCountString{Value: x("before[sid]after")}})
	p := WAPUAUBBSteps{Connection: func() (any, error) { return nil, nil }, ExecuteDataset: func(any, int32, legacy.Text) (*WAPCounterDataset, error) { return data, nil }, Dataset: WAPCounterMapperSteps{Cell: uaUBBTestCell}}
	if got, err := GetWAPUAUBB(x("7"), nil, nil, nil, 0, p); err != nil || !textEqual(got, " beforeafter") {
		t.Fatal(got, err)
	}
	stop := errors.New("native query failure")
	p.ExecuteDataset = func(any, int32, legacy.Text) (*WAPCounterDataset, error) { return nil, stop }
	if _, err := GetWAPUAUBB(x("7"), nil, nil, nil, 0, p); err != stop {
		t.Fatal(err)
	}
	p.ExecuteDataset = func(any, int32, legacy.Text) (*WAPCounterDataset, error) { return data, nil }
	p.ParseInt64 = func(legacy.Text) (int64, error) { return 0, stop }
	if _, err := GetWAPUAUBB(x("7"), nil, x("bad"), nil, 1, p); err != stop {
		t.Fatal(err)
	}
	if strings.Contains(ErrWAPUAUBBPending.Error(), "counter") {
		t.Fatal("independent helper error domain")
	}
}
