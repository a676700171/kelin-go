package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPBBSViewModelOriginalNativeBoxWidths(t *testing.T) {
	groups := []struct {
		columns []string
		bits    int
	}{
		{[]string{"book_good", "book_top", "reShow", "isVote", "sendMoney", "hasMoney", "HangBiaoShi"}, 32},
		{[]string{"islock", "ischeck", "isdown", "viewtype"}, 16},
		{[]string{"id", "userid", "book_classid", "book_re", "book_click", "sysid", "suport", "oppose", "topic", "smalltype", "makerid", "viewmoney", "freeMoney", "freeLeftMoney"}, 64},
	}
	for _, group := range groups {
		for _, name := range group.columns {
			min, max := int64(-1)<<uint(group.bits-1), int64(^uint64(0)>>uint(65-group.bits))
			for _, n := range []int64{min, -1, 0, max} {
				value, err := wapBBSViewModelCell(name, sql.NullString{String: strconv.FormatInt(n, 10), Valid: true})
				if err != nil {
					t.Fatal(name, n, err)
				}
				switch group.bits {
				case 16:
					if box, ok := value.(*auth.WAPBBSListInt16); !ok || int64(box.Value) != n {
						t.Fatal("original Int16 boxing", name, value)
					}
				case 32:
					if box, ok := value.(*auth.WAPCounterInt32); !ok || int64(box.Value) != n {
						t.Fatal("original Int32 boxing", name, value)
					}
				case 64:
					if box, ok := value.(*auth.WAPCountInt64); !ok || box.Value != n {
						t.Fatal("original Int64 boxing", name, value)
					}
				}
			}
			if group.bits < 64 {
				for _, n := range []int64{min - 1, max + 1} {
					if _, err := wapBBSViewModelCell(name, sql.NullString{String: strconv.FormatInt(n, 10), Valid: true}); !errors.Is(err, ErrWAPBBSListStoragePending) {
						t.Fatal("incompatible imported boxed width admitted", name, n, err)
					}
				}
			}
		}
	}
	for _, name := range strings.Split(wapBBSViewModelColumns, ",") {
		value, err := wapBBSViewModelCell(name, sql.NullString{})
		if _, ok := value.(*auth.WAPCountDBNull); err != nil || !ok {
			t.Fatal("native DBNull differs", name, value, err)
		}
	}
	for _, name := range []string{"book_title", "book_author", "book_pub", "book_content", "whylock", "freeRule"} {
		const text = "raw<&\x00中文"
		value, err := wapBBSViewModelCell(name, sql.NullString{String: text, Valid: true})
		box, ok := value.(*auth.WAPCountString)
		if err != nil || !ok || !slices.Equal(box.Value, legacy.TextFromString(text)) {
			t.Fatal("native raw text changed", name, value, err)
		}
	}
}

func bbsViewModelMockValues() []driver.Value {
	var values []driver.Value
	for i, name := range strings.Split(wapBBSViewModelColumns, ",") {
		switch name {
		case "book_title", "book_author", "book_pub", "book_content", "whylock", "freeRule":
			values = append(values, "raw-"+name)
		case "book_date":
			values = append(values, "2026-10-31 12:35:00")
		case "reDate":
			values = append(values, "2026-10-31 12:34:56.123")
		default:
			values = append(values, strconv.Itoa(101+i))
		}
	}
	return append(values, "1")
}

// sqlmock verifies query/API ownership and error ordering, not MySQL behavior.
func TestWAPBBSViewModelSavedBLLAndIDOnlyQuery(t *testing.T) {
	first, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, later, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	var calls int
	runtime := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) {
		calls++
		if calls == 1 {
			return &WAPBLLConnection{CommandDB: first}, nil
		}
		return &WAPBLLConnection{CommandDB: second}, nil
	}}
	bll, err := runtime.NewBBSListBLL(context.Background(), legacy.TextFromString("saved-view"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := runtime.NewBBSListBLL(context.Background(), legacy.TextFromString("later")); err != nil {
		t.Fatal(err)
	}
	query := wapBBSViewModelNativeSQL()
	if strings.Contains(strings.ToLower(query), "order by") || strings.Count(query, "?") != 1 || !strings.Contains(query, "WHERE `id`=? LIMIT 1") || strings.Contains(query, "WHERE `userid`") || strings.Contains(query, "AND `ischeck`") {
		t.Fatal("id-only original GetModel predicate changed", query)
	}
	columns := append(strings.Split(wapBBSViewModelColumns, ","), "__view_model_id_count")
	for _, id := range []int64{-9223372036854775808, -1, 0, 9223372036854775807} {
		mock.ExpectQuery(query).WithArgs(id).WillReturnRows(sqlmock.NewRows(columns)).RowsWillBeClosed()
		model, err := bll.GetModel(id)
		if model != nil || err != nil {
			t.Fatal("missing row is original null", id, model, err)
		}
	}
	mock.ExpectQuery(query).WithArgs(int64(101)).WillReturnRows(sqlmock.NewRows(columns).AddRow(bbsViewModelMockValues()...)).RowsWillBeClosed()
	model, err := bll.GetModel(101)
	if err != nil || model == nil || model.ID != 101 || model.UserID != 102 || model.ReShow != 115 || model.HasMoney != 124 || model.ViewType != 129 || model.ClassName != nil || model.WhyLock.String() != "raw-whylock" || model.FreeRule.String() != "raw-freeRule" {
		t.Fatal("native whole GetModel result differs", model, err)
	}
	if calls != 2 || runtime.LastBBSListInstance().String() != "later" || bll.dal.instance.String() != "saved-view" {
		t.Fatal("saved GetModel provider/instance replaced by later BLL")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	if err := later.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPBBSViewModelNativeQueryRejectsIncompatibleDuplicates(t *testing.T) {
	for _, count := range []driver.Value{"0", "2", nil} {
		db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
		if err != nil {
			t.Fatal(err)
		}
		columns := append(strings.Split(wapBBSViewModelColumns, ","), "__view_model_id_count")
		values := bbsViewModelMockValues()
		values[len(values)-1] = count
		mock.ExpectQuery(wapBBSViewModelNativeSQL()).WithArgs(int64(101)).WillReturnRows(sqlmock.NewRows(columns).AddRow(values...)).RowsWillBeClosed()
		connection := &WAPBLLConnection{CommandDB: db}
		result, err := connection.QueryWAPBBSViewModel(context.Background(), 101)
		if result != nil || !errors.Is(err, ErrWAPBBSListStoragePending) {
			t.Fatal("original unique id domain silently weakened", count, result, err)
		}
		mock.ExpectClose()
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWAPBBSViewModelEmptyAndRawTextStayLazy(t *testing.T) {
	got, err := runWAPBBSViewModel(func() (*auth.WAPCounterDataset, error) {
		return auth.NewWAPCounterDataset(nil), nil
	}, WAPBBSViewModelOptions{})
	if got != nil || err != nil {
		t.Fatal("empty original GetModel required formatting", err)
	}
	raw := legacy.Text{0xd800, 0}
	p := wapBBSViewModelMapper{options: WAPBBSViewModelOptions{Formatting: auth.WAPBBSListFormattingZhCN()}, steps: auth.WAPCounterDatasetSteps(auth.WAPBBSListFormattingZhCN()), dataset: auth.NewWAPCounterDataset([]*auth.WAPCounterRow{{Cells: map[string]any{"book_title": raw}}})}
	if value, err := p.cell("book_title"); err != nil || !reflect.DeepEqual(value, raw) {
		t.Fatal("logical raw UTF16 was normalized", value, err)
	}
	var nilBLL *WAPBBSListBLL
	if _, err := nilBLL.GetModel(1); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("nil original BLL failure changed", err)
	}
}
