package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const wmlContentTestSQL = "SELECT `id`,`userid`,`book_classid`,`book_content`,`book_content2` FROM `wap_wml` WHERE `ischeck`=0 AND (`userid`=1000 OR `userid`=?)"

var wmlContentTestColumns = []string{"id", "userid", "book_classid", "book_content", "book_content2"}

type wmlContentUnscannable struct{}

type wmlContentTestConverter struct{}

func (wmlContentTestConverter) ConvertValue(value any) (driver.Value, error) {
	if _, ok := value.(wmlContentUnscannable); ok {
		return value, nil
	}
	return driver.DefaultParameterConverter.ConvertValue(value)
}

func newWMLContentTestDB(t *testing.T) (*sql.DB, sqlmock.Sqlmock) {
	t.Helper()
	matcher := sqlmock.QueryMatcherFunc(func(expected, actual string) error {
		if expected != actual {
			return fmt.Errorf("SQL changed: want %q, got %q", expected, actual)
		}
		return nil
	})
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(matcher), sqlmock.ValueConverterOption(wmlContentTestConverter{}))
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		_ = db.Close()
	})
	return db, mock
}

func newWMLContentTestBLL(t *testing.T, db *sql.DB) *WAPWMLContentBLL {
	t.Helper()
	runtime := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) {
		return &WAPBLLConnection{CommandDB: db}, nil
	}}
	b, err := runtime.NewWMLContentBLL(legacy.TextFromString("saved-instance"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func wmlContentTestValues() []driver.Value {
	return []driver.Value{"305", "1000", "20", "[getwml=7]", "getwml=8"}
}

func TestWAPWMLContentStorageSavedConstructor(t *testing.T) {
	x := legacy.TextFromString
	db1, mock1 := newWMLContentTestDB(t)
	db2, mock2 := newWMLContentTestDB(t)
	first := &WAPBLLConnection{CommandDB: db1, Identity: x("first-connection")}
	second := &WAPBLLConnection{CommandDB: db2, Identity: x("second-connection")}
	var instances []legacy.Text
	selected := first
	runtime := &WAPBLLRuntime{Resolve: func(instance legacy.Text) (*WAPBLLConnection, error) {
		instances = append(instances, slices.Clone(instance))
		return selected, nil
	}}
	instance := append(x(" raw-instance "), 0xd800)
	b1, err := runtime.NewWMLContentBLL(instance)
	if err != nil || len(instances) != 1 || !slices.Equal(instances[0], instance) {
		t.Fatal("constructor changed its instance or resolved more than once", instances, err)
	}
	selected = second
	b2, err := runtime.NewWMLContentBLL(nil)
	if err != nil || len(instances) != 2 || instances[1] != nil {
		t.Fatal("null instance changed before Resolve", instances, err)
	}
	runtime.Resolve = func(legacy.Text) (*WAPBLLConnection, error) {
		t.Fatal("List resolved the current provider instead of its saved constructor connection")
		return nil, nil
	}
	for _, tc := range []struct {
		b    *WAPWMLContentBLL
		mock sqlmock.Sqlmock
		id   int64
	}{{b1, mock1, 1}, {b2, mock2, 2}, {b1, mock1, 3}} {
		tc.mock.ExpectQuery(wmlContentTestSQL).WithArgs(int64(42)).WillReturnRows(
			tc.mock.NewRows(wmlContentTestColumns).AddRow(tc.id, int64(42), nil, "", "")).RowsWillBeClosed()
		got, err := tc.b.List(context.Background(), x(" ischeck=0 and (userid=1000 or userid=42)"))
		if err != nil || got == nil || len(got.Values) != 1 || got.Values[0].ID != tc.id {
			t.Fatal("saved connection changed", got, err)
		}
	}
}

func TestWAPWMLContentStorageConstructorFailuresAndLazyOpen(t *testing.T) {
	for _, runtime := range []*WAPBLLRuntime{nil, {}} {
		if got, err := runtime.NewWMLContentBLL(nil); got != nil || !errors.Is(err, auth.ErrWAPWMLContentPending) {
			t.Fatal("missing constructor provider", got, err)
		}
	}
	stop := errors.New("Resolve failed")
	calls := 0
	runtime := &WAPBLLRuntime{Resolve: func(instance legacy.Text) (*WAPBLLConnection, error) {
		calls++
		if instance == nil || len(instance) != 0 {
			t.Fatal("empty instance was normalized", instance)
		}
		return &WAPBLLConnection{}, stop
	}}
	if got, err := runtime.NewWMLContentBLL(legacy.Text{}); got != nil || err != stop || calls != 1 {
		t.Fatal("constructor swallowed or retried Resolve failure", got, err, calls)
	}
	db, mock := newWMLContentTestDB(t)
	mock.ExpectClose()
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	b := newWMLContentTestBLL(t, db)
	_, openErr := db.Conn(context.Background())
	for _, where := range []legacy.Text{nil, legacy.TextFromString("malformed"), legacy.TextFromString(" ischeck=0 and (userid=1000 or userid=9223372036854775808)")} {
		got, err := b.List(context.Background(), where)
		if got != nil || err == nil || openErr == nil || err.Error() != openErr.Error() {
			t.Fatal("condition conversion preceded connection open", got, err, openErr)
		}
	}
	for _, b := range []*WAPWMLContentBLL{nil, {}} {
		if got, err := b.List(context.Background(), nil); got != nil || !errors.Is(err, auth.ErrWAPWMLContentPending) {
			t.Fatal("missing list owner", got, err)
		}
	}
}

func TestWAPWMLContentStorageSQLAndEmptyList(t *testing.T) {
	db, mock := newWMLContentTestDB(t)
	b := newWMLContentTestBLL(t, db)
	for _, tc := range []struct {
		literal string
		site    int64
	}{
		{"0", 0}, {"42", 42}, {"1000", 1000}, {"-1", -1},
		{"9223372036854775807", 9223372036854775807}, {"-9223372036854775808", -9223372036854775808},
	} {
		mock.ExpectQuery(wmlContentTestSQL).WithArgs(tc.site).WillReturnRows(mock.NewRows(wmlContentTestColumns)).RowsWillBeClosed()
		got, err := b.List(context.Background(), legacy.TextFromString(" ischeck=0 and (userid=1000 or userid="+tc.literal+")"))
		if got != nil || err != nil {
			t.Fatal("empty dataset must return nil, not an allocated list", tc.literal, got, err)
		}
	}
	// No mapper column access is allowed when Fill returns no rows.
	mock.ExpectQuery(wmlContentTestSQL).WithArgs(int64(42)).WillReturnRows(mock.NewRows([]string{})).RowsWillBeClosed()
	if got, err := b.List(context.Background(), legacy.TextFromString(" ischeck=0 and (userid=1000 or userid=42)")); got != nil || err != nil {
		t.Fatal("empty result accessed mapper fields", got, err)
	}
}

func TestWAPWMLContentStorageConditionGuardAndCancellation(t *testing.T) {
	db, _ := newWMLContentTestDB(t)
	b := newWMLContentTestBLL(t, db)
	for _, where := range []string{
		"", "ischeck=0 and (userid=1000 or userid=42)",
		" ischeck=0 and (userid=1000 or userid=+42)",
		" ischeck=0 and (userid=1000 or userid=42) ORDER BY id",
		" ischeck=0 and (userid=1000 or userid=42) and id=305",
		" ischeck=0 and (userid=1000 or userid=42); SELECT 1",
		" ischeck=1 and (userid=1000 or userid=42)",
	} {
		got, err := b.List(context.Background(), legacy.TextFromString(where))
		if got != nil || !errors.Is(err, auth.ErrWAPWMLContentPending) {
			t.Fatal("unsupported condition reached SQL", where, got, err)
		}
	}
	for _, number := range []string{"9223372036854775808", "-9223372036854775809"} {
		got, err := b.List(context.Background(), legacy.TextFromString(" ischeck=0 and (userid=1000 or userid="+number+")"))
		if got != nil || !errors.Is(err, legacy.ErrCLROverflow) {
			t.Fatal("site binding overflow was hidden", got, err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got, err := b.List(ctx, legacy.TextFromString("malformed")); got != nil || !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled open must precede condition validation", got, err)
	}
}

func TestWAPWMLContentStorageOriginalMapperAndReplacements(t *testing.T) {
	db, mock := newWMLContentTestDB(t)
	b := newWMLContentTestBLL(t, db)
	rows := mock.NewRows(wmlContentTestColumns).
		AddRow("305", "1000", nil, nil, "").
		AddRow("7", "42", "", "getwml=1|getwml=2|GETWML=3|GetWml=4", "[getwml=5]getwml=getwml=").
		AddRow(" +00305 ", "-42", " -0020 ", " \r\n[sid]<>&=\u4e2d\U0001f600 ", "getwml=unchanged-suffix")
	mock.ExpectQuery(wmlContentTestSQL).WithArgs(int64(42)).WillReturnRows(rows).RowsWillBeClosed()
	got, err := b.List(context.Background(), legacy.TextFromString(" ischeck=0 and (userid=1000 or userid=42)"))
	if err != nil || got == nil || len(got.Values) != 3 {
		t.Fatal(got, err)
	}
	want := []auth.WAPWMLContentModel{
		{ID: 305, UserID: 1000, ClassID: 0, Content: legacy.Text{}, Content2: legacy.Text{}},
		{ID: 7, UserID: 42, ClassID: 0, Content: legacy.TextFromString("*******1|*******2|GETWML=3|GetWml=4"), Content2: legacy.TextFromString("[*******5]**************")},
		{ID: 305, UserID: -42, ClassID: -20, Content: legacy.TextFromString(" \r\n[sid]<>&=\u4e2d\U0001f600 "), Content2: legacy.TextFromString("*******unchanged-suffix")},
	}
	for i, model := range got.Values {
		if model == nil || model.ID != want[i].ID || model.UserID != want[i].UserID || model.ClassID != want[i].ClassID || model.Content == nil || model.Content2 == nil || !slices.Equal(model.Content, want[i].Content) || !slices.Equal(model.Content2, want[i].Content2) {
			t.Fatal("DAL order, optional class, DBNull or ordinal replacements changed", i, model, want[i])
		}
	}
	if got.Values[0] == got.Values[2] {
		t.Fatal("duplicate IDs reused one mutable model")
	}
}

func TestWAPWMLContentStorageMissingColumnOrder(t *testing.T) {
	for missing, name := range wmlContentTestColumns {
		t.Run(name, func(t *testing.T) {
			db, mock := newWMLContentTestDB(t)
			b := newWMLContentTestBLL(t, db)
			var columns []string
			var values []driver.Value
			for i, column := range wmlContentTestColumns {
				if i == missing {
					continue
				}
				columns = append(columns, column)
				value := wmlContentTestValues()[i]
				if i > missing {
					value = string([]byte{0xff})
				}
				values = append(values, value)
			}
			mock.ExpectQuery(wmlContentTestSQL).WithArgs(int64(42)).WillReturnRows(mock.NewRows(columns).AddRow(values...)).RowsWillBeClosed()
			got, err := b.List(context.Background(), legacy.TextFromString(" ischeck=0 and (userid=1000 or userid=42)"))
			var column *auth.WAPCounterDataColumnError
			if got != nil || !errors.As(err, &column) || column.Name.String() != name {
				t.Fatal("mapper reached a later field before the missing original column", name, got, err)
			}
		})
	}
}

func TestWAPWMLContentStorageNumericFailuresStopMapping(t *testing.T) {
	for _, tc := range []struct {
		field int
		value driver.Value
		want  error
	}{
		{0, nil, legacy.ErrCLRFormat}, {0, "", legacy.ErrCLRFormat}, {0, "bad", legacy.ErrCLRFormat},
		{0, "9223372036854775808", legacy.ErrCLROverflow},
		{1, nil, legacy.ErrCLRFormat}, {1, "", legacy.ErrCLRFormat}, {1, "bad", legacy.ErrCLRFormat},
		{1, "-9223372036854775809", legacy.ErrCLROverflow},
		{2, " ", legacy.ErrCLRFormat}, {2, "bad", legacy.ErrCLRFormat}, {2, "9223372036854775808", legacy.ErrCLROverflow},
	} {
		t.Run(fmt.Sprintf("%s/%v", wmlContentTestColumns[tc.field], tc.value), func(t *testing.T) {
			db, mock := newWMLContentTestDB(t)
			b := newWMLContentTestBLL(t, db)
			values := wmlContentTestValues()
			values[tc.field] = tc.value
			for i := tc.field + 1; i < len(values); i++ {
				values[i] = string([]byte{0xff})
			}
			mock.ExpectQuery(wmlContentTestSQL).WithArgs(int64(42)).WillReturnRows(mock.NewRows(wmlContentTestColumns).AddRow(values...)).RowsWillBeClosed()
			got, err := b.List(context.Background(), legacy.TextFromString(" ischeck=0 and (userid=1000 or userid=42)"))
			if got != nil || !errors.Is(err, tc.want) || !strings.Contains(err.Error(), wmlContentTestColumns[tc.field]) {
				t.Fatal("required numeric conversion or original mapper order changed", got, err)
			}
		})
	}
}

func TestWAPWMLContentStorageContentFailureOrderAndNoPartialList(t *testing.T) {
	for _, field := range []int{3, 4} {
		t.Run(wmlContentTestColumns[field], func(t *testing.T) {
			db, mock := newWMLContentTestDB(t)
			b := newWMLContentTestBLL(t, db)
			bad := wmlContentTestValues()
			for i := field; i < len(bad); i++ {
				bad[i] = string([]byte{0xff})
			}
			rows := mock.NewRows(wmlContentTestColumns).AddRow(wmlContentTestValues()...).AddRow(bad...)
			mock.ExpectQuery(wmlContentTestSQL).WithArgs(int64(42)).WillReturnRows(rows).RowsWillBeClosed()
			got, err := b.List(context.Background(), legacy.TextFromString(" ischeck=0 and (userid=1000 or userid=42)"))
			if got != nil || err == nil || !strings.HasSuffix(err.Error(), "UTF-16 result cell "+wmlContentTestColumns[field]) {
				t.Fatal("content2 preceded content, or a partially mapped list escaped", got, err)
			}
		})
	}
}

func TestWAPWMLContentStorageFillFailuresBeforeMapping(t *testing.T) {
	for _, stage := range []string{"query", "row-first", "row-late", "close-empty", "close-late", "scan-first", "scan-late"} {
		t.Run(stage, func(t *testing.T) {
			db, mock := newWMLContentTestDB(t)
			b := newWMLContentTestBLL(t, db)
			stop := errors.New("WML Fill " + stage)
			query := mock.ExpectQuery(wmlContentTestSQL).WithArgs(int64(42))
			bad := wmlContentTestValues()
			bad[0] = "mapper must not run before Fill completes"
			rows := mock.NewRows(wmlContentTestColumns)
			switch stage {
			case "query":
				query.WillReturnError(stop)
			case "row-first":
				query.WillReturnRows(rows.AddRow(bad...).RowError(0, stop)).RowsWillBeClosed()
			case "row-late":
				query.WillReturnRows(rows.AddRow(bad...).AddRow(wmlContentTestValues()...).RowError(1, stop)).RowsWillBeClosed()
			case "close-empty":
				query.WillReturnRows(rows.CloseError(stop)).RowsWillBeClosed()
			case "close-late":
				query.WillReturnRows(rows.AddRow(bad...).CloseError(stop)).RowsWillBeClosed()
			case "scan-first", "scan-late":
				if stage == "scan-late" {
					rows.AddRow(bad...)
				}
				poison := wmlContentTestValues()
				poison[0] = wmlContentUnscannable{}
				query.WillReturnRows(rows.AddRow(poison...).CloseError(stop)).RowsWillBeClosed()
			}
			where := legacy.TextFromString(" ischeck=0 and (userid=1000 or userid=42)")
			got, err := b.List(context.Background(), where)
			if strings.HasPrefix(stage, "scan-") {
				if got != nil || err == nil || err == stop || !strings.Contains(err.Error(), "Scan error") || !strings.Contains(err.Error(), "id") {
					t.Fatal("scan error was replaced by close or mapper failure", got, err)
				}
			} else if got != nil || err != stop {
				t.Fatal("incomplete Fill became mapper success or a different failure", got, err)
			}
			// A fresh read with the single-connection pool also proves cleanup.
			mock.ExpectQuery(wmlContentTestSQL).WithArgs(int64(42)).WillReturnRows(mock.NewRows(wmlContentTestColumns)).RowsWillBeClosed()
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			if got, err := b.List(ctx, where); got != nil || err != nil {
				t.Fatal("failed read leaked rows or the saved connection", got, err)
			}
		})
	}
}
