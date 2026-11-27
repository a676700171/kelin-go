package auth

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPIDNameOriginalRolesNullEmptyAndUnknown(t *testing.T) {
	x := legacy.TextFromString
	for _, c := range []struct {
		site, user, role, lang legacy.Text
		allowed                bool
		title                  string
		calls                  int
	}{
		{x("1000"), x("1000"), x("01"), x("0"), false, "\u7ad9\u957f", 0},
		{x("1000"), x("23"), x("01"), x("1"), false, "\u526f\u7ad9\u9577", 0},
		{nil, nil, x("00"), x("0"), false, "\u8d85\u7ea7\u7ba1\u7406\u5458", 0},
		{nil, x(""), x("00"), x("1"), false, "\u526f\u8d85\u7d1a\u7ba1\u7406\u54e1", 0},
		{x(""), nil, x("01"), x("0"), false, "\u526f\u7ad9\u957f", 0},
		{x("1000"), x("23"), x("03"), x("2"), false, "Editor In Chief", 0},
		{x("1000"), x("23"), x("04"), x("invalid"), false, "Super Moderator", 0},
		{x("1000"), x("23"), x("02"), x("2"), true, "Column Master", 1},
		{x("1000"), x("23"), x("02"), x("0"), false, "\u666e\u901a", 1},
		{x(""), x("23"), x("02"), x("2"), true, "Normal", 0},
		{x("1000"), x(""), x("02"), x("2"), true, "Normal", 0},
		{nil, nil, x("02"), x("2"), false, "Normal", 1},
		{x("1000"), x("23"), nil, x("2"), false, "", 0},
		{x("1000"), x("23"), x("unknown"), x("2"), false, "", 0},
	} {
		calls := 0
		got, err := GetWAPIDName(c.site, c.user, c.role, c.lang, func(site, user legacy.Text) (bool, error) {
			calls++
			if !reflect.DeepEqual(site, c.site) || !reflect.DeepEqual(user, c.user) {
				t.Fatal(site, user)
			}
			return c.allowed, nil
		})
		if err != nil || !reflect.DeepEqual(got, x(c.title)) || calls != c.calls {
			t.Fatal(c, got, err, calls)
		}
	}
	stop := errors.New("class admin")
	if _, err := GetWAPIDName(x("1000"), x("23"), x("02"), x("0"), func(legacy.Text, legacy.Text) (bool, error) { return false, stop }); err != stop {
		t.Fatal(err)
	}
	if _, err := GetWAPIDName(nil, nil, x("02"), x("0"), nil); !errors.Is(err, ErrWAPIDNamePending) {
		t.Fatal("null is not empty", err)
	}
}

func TestWAPIDNameClassAdminNumericFirstRawSQLAndDatasetShape(t *testing.T) {
	x := legacy.TextFromString
	for _, value := range []legacy.Text{nil, x(""), x("x"), x("9223372036854775808")} {
		if allowed, err := IsWAPClassAdmin(x("1000"), value, WAPClassAdminSteps{Connection: func() (any, error) { t.Fatal("invalid numeric initialized WapTool"); return nil, nil }}); allowed || err != nil {
			t.Fatal(value, allowed, err)
		}
	}
	for _, kind := range []string{"nil", "empty", "one", "missing-table", "null-rows"} {
		t.Run(kind, func(t *testing.T) {
			owner := &struct{}{}
			var events []string
			data := NewWAPCounterDataset([]*WAPCounterRow{{}})
			switch kind {
			case "nil":
				data = nil
			case "empty":
				data = NewWAPCounterDataset(nil)
			case "missing-table":
				data = &WAPCounterDataset{Tables: &WAPCounterTables{}}
			case "null-rows":
				data = &WAPCounterDataset{Tables: &WAPCounterTables{Values: []*WAPCounterTable{{Rows: nil}}}}
			}
			p := WAPClassAdminSteps{IsNumeric: func(value legacy.Text) (bool, error) {
				events = append(events, "numeric")
				return legacy.CLRIsNumericZhCN(value)
			}, Connection: func() (any, error) { events = append(events, "connection"); return owner, nil }, ExecuteDataset: func(got any, command int32, sql legacy.Text) (*WAPCounterDataset, error) {
				events = append(events, "query")
				if got != owner || command != 1 || !textEqual(sql, "select top 1 classid from [class] where userid=1000 and adminusername is not null and adminusername<>'' and  '|'+adminusername+'|' like '%| +0023 |%'") {
					t.Fatal(got, command, sql)
				}
				return data, nil
			}, Dataset: WAPCounterDatasetSteps(WAPCounterFormattingZhCN())}
			allowed, err := IsWAPClassAdmin(x("1000"), x(" +0023 "), p)
			if !reflect.DeepEqual(events, []string{"numeric", "connection", "query"}) {
				t.Fatal(events)
			}
			if kind == "missing-table" || kind == "null-rows" {
				if err == nil {
					t.Fatal("fabricated empty table", allowed)
				}
			} else if err != nil || allowed != (kind == "one") {
				t.Fatal(kind, allowed, err)
			}
		})
	}
}
