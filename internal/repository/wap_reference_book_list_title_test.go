package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"reflect"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

func TestWAPReferenceBookListTitleRulesSavedProviderAndOrder(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	columns := []string{"id", "siteid", "systype", "secondShowTop", "secondShowDown", "threeShowTop", "threeShowDown", "makerid", "HangBiaoShi"}
	rows := sqlmock.NewRows(columns).
		AddRow(1, 1000, "bbs", "ignore", "", "", "", nil, 9).
		AddRow(4, 1000, "charReplace", "first", nil, "a", "b", nil, 9).
		AddRow(2, 1000, "CHARREPLACE ", "second", "x", nil, nil, 73, 9)
	mock.ExpectQuery("SELECT * FROM `sys_ad_show` WHERE `siteid`=?").WithArgs(int64(1000)).WillReturnRows(rows).RowsWillBeClosed()
	b := &WAPAdShowBLL{ctx: context.Background(), dal: &wapAdShowDAL{connection: &WAPBLLConnection{CommandDB: db}}}
	list, err := b.GetReferenceBookListTitleRules(legacy.TextFromString(" systype='charReplace' and  siteid=1000"))
	if err != nil || len(list) != 2 {
		t.Fatalf("list=%v err=%v", list, err)
	}
	if list[0].ID != 4 || list[1].ID != 2 || list[0].SecondShowDown == nil || len(list[0].SecondShowDown) != 0 || list[0].MakerID != 0 || list[1].MakerID != 73 || list[1].HangBiaoShi != 0 {
		t.Fatal("source order, DBNull conversion, makerid or source-unassigned field changed", list)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPReferenceBookListTitleRulesNoRowsAndFailure(t *testing.T) {
	for _, fail := range []bool{false, true} {
		db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
		if err != nil {
			t.Fatal(err)
		}
		stop := errors.New("source query failed")
		expect := mock.ExpectQuery("SELECT * FROM `sys_ad_show` WHERE `siteid`=?").WithArgs(int64(-1))
		if fail {
			expect.WillReturnError(stop)
		} else {
			expect.WillReturnRows(sqlmock.NewRows([]string{"systype"})).RowsWillBeClosed()
		}
		b := &WAPAdShowBLL{ctx: context.Background(), dal: &wapAdShowDAL{connection: &WAPBLLConnection{CommandDB: db}}}
		got, err := b.GetReferenceBookListTitleRules(legacy.TextFromString(" systype='charReplace' and  siteid=-1"))
		if got != nil || fail && !errors.Is(err, stop) || !fail && err != nil {
			t.Fatal(got, err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
		db.Close()
	}
}

func TestWAPReferenceBookListTitleRuleMapperAndPredicate(t *testing.T) {
	for _, raw := range []string{"", " systype='bbs' and  siteid=1000", " systype='charReplace' and  siteid=1000 OR 1=1", " systype='charReplace' and  siteid=+1000"} {
		if _, err := referenceBookListTitleSite(legacy.TextFromString(raw)); !errors.Is(err, ErrWAPAdShowStoragePending) {
			t.Fatal(raw, err)
		}
	}
	var calls []string
	fields := map[string]driver.Value{"id": "4", "siteid": "1000", "systype": "charReplace", "secondShowTop": "a", "secondShowDown": "b", "threeShowTop": nil, "threeShowDown": "", "makerid": "99"}
	get := func(name string) (sql.NullString, error) {
		calls = append(calls, name)
		var v sql.NullString
		err := v.Scan(fields[name])
		return v, err
	}
	m, err := mapReferenceBookListTitleRule(get)
	if err != nil || m.MakerID != 99 || !reflect.DeepEqual(calls, []string{"id", "siteid", "systype", "secondShowTop", "secondShowDown", "threeShowTop", "threeShowDown", "makerid", "makerid"}) {
		t.Fatal(m, err, calls)
	}
	fields["id"] = nil
	if _, err := mapReferenceBookListTitleRule(get); !errors.Is(err, legacy.ErrCLRFormat) {
		t.Fatal("required NULL numeric was invented as zero", err)
	}
	if _, err := (*WAPAdShowBLL)(nil).GetReferenceBookListTitleRules(nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
}
