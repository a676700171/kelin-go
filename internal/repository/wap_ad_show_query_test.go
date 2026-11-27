package repository

import (
	"context"
	"errors"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func adShowTestSource(site string) legacy.Text {
	return legacy.TextFromString(wapAdShowOriginalPrefix + " and systype='bbs' and siteid=" + site)
}

func TestWAPAdShowPlanKeepsOriginalUnorderedSelectionBoundary(t *testing.T) {
	for _, site := range []string{"1000", "+001000", "-9223372036854775808", "NULL"} {
		query, args, err := planWAPAdShowQuery(adShowTestSource(site))
		if err != nil || len(args) != 1 || strings.Contains(query, "ORDER BY") || strings.Contains(query, "LIMIT") || strings.Contains(query, "systype`=") {
			t.Fatal(site, query, args, err)
		}
	}
	query, args, err := planWAPAdShowQuery(adShowTestSource("+001000"))
	if err != nil || !reflect.DeepEqual(args, []any{int64(1000)}) || !strings.HasSuffix(query, "WHERE `siteid`=CAST(? AS DECIMAL(38,0))") {
		t.Fatal(query, args, err)
	}
	for _, source := range []legacy.Text{nil, legacy.TextFromString(wapAdShowOriginalPrefix), adShowTestSource("1000 OR 1=1"), adShowTestSource("9223372036854775808"), legacy.TextFromString(strings.Replace(adShowTestSource("1000").String(), "'bbs'", "'article'", 1))} {
		if _, _, err := planWAPAdShowQuery(source); !errors.Is(err, ErrWAPAdShowStoragePending) {
			t.Fatal(source.String(), err)
		}
	}
}

func TestWAPAdShowQueryFiltersBeforeTOPAndMapsOriginalBoxedTypes(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	source := adShowTestSource("1000")
	query, _, err := planWAPAdShowQuery(source)
	if err != nil {
		t.Fatal(err)
	}
	columns := strings.Split(wapAdShowColumns, ",")
	rows := sqlmock.NewRows(columns).
		AddRow(1, 1000, "article", "wrong", "", "", "", 0).
		AddRow(2, 1000, "ＢbＳ ", "<b>top</b>", nil, "", "down", int32(-2147483648))
	mock.ExpectQuery(regexp.QuoteMeta(query)).WithArgs(int64(1000)).WillReturnRows(rows).RowsWillBeClosed()
	provider := &WAPBLLConnection{CommandDB: db}
	data, err := provider.QueryWAPAdShowDataset(context.Background(), source)
	if err != nil {
		t.Fatal(err)
	}
	model, err := auth.MapWAPAdShowDataset(data)
	if err != nil || model.ID != 2 || model.HangBiaoShi != -2147483648 || model.SysType.String() != "ＢbＳ " || model.SecondShowTop.String() != "<b>top</b>" || model.SecondShowDown == nil || len(model.SecondShowDown) != 0 || model.MakerID != 0 {
		t.Fatal(model, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPAdShowQueryAmbiguousUnorderedTOPRemainsPending(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	source := adShowTestSource("1000")
	query, _, _ := planWAPAdShowQuery(source)
	rows := sqlmock.NewRows(strings.Split(wapAdShowColumns, ",")).AddRow(1, 1000, "bbs", "first", "", "", "", nil).AddRow(2, 1000, "BBS ", "second", "", "", "", nil)
	mock.ExpectQuery(regexp.QuoteMeta(query)).WithArgs(int64(1000)).WillReturnRows(rows).RowsWillBeClosed()
	if _, err := (&WAPBLLConnection{CommandDB: db}).QueryWAPAdShowDataset(context.Background(), source); !errors.Is(err, ErrWAPAdShowStoragePending) {
		t.Fatal("do not invent an advertisement winner", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPAdShowBLLKeepsIndependentStaticAndSavedProvider(t *testing.T) {
	a := &WAPBLLConnection{Identity: legacy.TextFromString("provider-a")}
	b := &WAPBLLConnection{Identity: legacy.TextFromString("provider-b")}
	r := &WAPBLLRuntime{}
	calls := 0
	failure := errors.New("provider failure")
	r.Resolve = func(instance legacy.Text) (*WAPBLLConnection, error) {
		calls++
		if !reflect.DeepEqual(r.LastAdShowInstance(), instance) {
			t.Fatal("advertisement static precedes provider resolution")
		}
		switch instance.String() {
		case "a":
			return a, nil
		case "b":
			return b, nil
		}
		return nil, failure
	}
	first, err := r.NewAdShowBLL(context.Background(), legacy.TextFromString("a"))
	if err != nil {
		t.Fatal(err)
	}
	second, err := r.NewAdShowBLL(context.Background(), legacy.TextFromString("b"))
	if err != nil || first.dal == second.dal || first.dal.connection != a || second.dal.connection != b || r.LastInstance().String() != "" || r.LastBBSListInstance().String() != "" {
		t.Fatal(first, second, err)
	}
	if _, err := r.NewAdShowBLL(context.Background(), legacy.TextFromString("fail")); !errors.Is(err, failure) || r.LastAdShowInstance().String() != "fail" || first.dal.connection != a || calls != 3 {
		t.Fatal("failed ctor/static must not replace saved DAL", err)
	}
	if _, err := first.GetModelBySQL(nil); !errors.Is(err, legacy.ErrCLRNullString) || calls != 3 {
		t.Fatal("original Trim failure before querying/provider reopen", err)
	}
}
