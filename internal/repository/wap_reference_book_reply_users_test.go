package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"io"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const referenceBookReplyUsersBatch = "SELECT * FROM `uservo_view` WHERE `siteid`=? AND `userid` IN(9,7,5,3,2,1,0)"

func referenceBookReplyUserIDs() []int64 { return []int64{9, 7, 5, 3, 2, 1} }

func TestWAPReferenceBookReplyUsersFullLiteralPlan(t *testing.T) {
	for _, count := range []int{6, 111, 65536} {
		t.Run(strconv.Itoa(count), func(t *testing.T) {
			ids := make([]int64, count)
			literals := make([]string, count+1)
			for i := range ids {
				ids[i] = int64(count - i)
				literals[i] = strconv.FormatInt(ids[i], 10)
			}
			literals[count] = "0"
			before := append([]int64(nil), ids...)
			query, args, err := referenceBookReplyUsersPlan(legacy.TextFromString("1000"), ids)
			want := "SELECT * FROM `uservo_view` WHERE `siteid`=? AND `userid` IN(" + strings.Join(literals, ",") + ")"
			if err != nil || query != want || !reflect.DeepEqual(args, []any{int64(1000)}) || !reflect.DeepEqual(ids, before) {
				t.Fatalf("full literal plan changed: count=%d bytes=%d args=%v err=%v", count, len(query), args, err)
			}
			if strings.Count(query, "?") != 1 {
				t.Fatal("user IDs were rebound as limited placeholders")
			}
		})
	}
	query, args, err := referenceBookReplyUsersPlan(legacy.TextFromString("-9223372036854775808"), []int64{9223372036854775807, 1})
	if err != nil || query != "SELECT * FROM `uservo_view` WHERE `siteid`=? AND `userid` IN(9223372036854775807,1,0)" || !reflect.DeepEqual(args, []any{int64(-9223372036854775808)}) {
		t.Fatalf("Int64 boundaries changed: %q %v %v", query, args, err)
	}
	if _, _, err := referenceReplyUsersPlan(legacy.TextFromString("1000"), referenceBookReplyUserIDs()); !errors.Is(err, auth.ErrWAPBootstrapPending) {
		t.Fatalf("old Book_View plan no longer rejects six IDs: %v", err)
	}
}

func TestWAPReferenceBookReplyUsersCanonicalAndUniqueDomain(t *testing.T) {
	for _, site := range []string{"0", "-1000", "9223372036854775807"} {
		query, args, err := referenceBookReplyUsersPlan(legacy.TextFromString(site), referenceBookReplyUserIDs())
		value, parseErr := strconv.ParseInt(site, 10, 64)
		if err != nil || parseErr != nil || query != referenceBookReplyUsersBatch || !reflect.DeepEqual(args, []any{value}) {
			t.Fatalf("canonical signed site rejected: %q %v %v", site, args, err)
		}
	}
	for _, c := range []struct {
		name string
		site legacy.Text
		ids  []int64
	}{
		{"null-site", nil, referenceBookReplyUserIDs()},
		{"decimal-site", legacy.TextFromString("1000.0"), referenceBookReplyUserIDs()},
		{"leading-zero", legacy.TextFromString("01000"), referenceBookReplyUserIDs()},
		{"plus", legacy.TextFromString("+1000"), referenceBookReplyUserIDs()},
		{"whitespace", legacy.TextFromString(" 1000"), referenceBookReplyUserIDs()},
		{"expression", legacy.TextFromString("1000 OR 1=1"), referenceBookReplyUserIDs()},
		{"site-overflow", legacy.TextFromString("9223372036854775808"), referenceBookReplyUserIDs()},
		{"nil-IDs", legacy.TextFromString("1000"), nil},
		{"empty-IDs", legacy.TextFromString("1000"), []int64{}},
		{"zero-last", legacy.TextFromString("1000"), []int64{9, 7, 5, 3, 2, 0}},
		{"negative-last", legacy.TextFromString("1000"), []int64{9, 7, 5, 3, 2, -1}},
		{"duplicate-last", legacy.TextFromString("1000"), []int64{9, 7, 5, 3, 2, 9}},
	} {
		t.Run(c.name, func(t *testing.T) {
			query, args, err := referenceBookReplyUsersPlan(c.site, c.ids)
			if query != "" || args != nil || !errors.Is(err, auth.ErrWAPBootstrapPending) {
				t.Fatalf("invalid plan escaped: query=%q args=%v err=%v", query, args, err)
			}
			b, _, _ := referenceReplyUsersBLL(t)
			if got, err := b.GetReferenceBookReplyUsers(context.Background(), c.site, c.ids); got != nil || !errors.Is(err, auth.ErrWAPBootstrapPending) {
				t.Fatalf("reader queried invalid prepared batch: %#v %v", got, err)
			}
		})
	}
}

func TestWAPReferenceBookReplyUsersSavedOwnerFullRowsAndZero(t *testing.T) {
	userRepo, _ := testRepo(t)
	commandRepo, mock := testRepo(t)
	userRepo.Timeout = time.Nanosecond
	resolves, clocks := 0, 0
	runtime := &WAPBLLRuntime{
		Resolve: func(legacy.Text) (*WAPBLLConnection, error) {
			resolves++
			return &WAPBLLConnection{Users: userRepo, CommandDB: commandRepo.DB}, nil
		},
		Now: func() time.Time { clocks++; return time.Time{} },
	}
	b, err := runtime.NewUserBLL(legacy.TextFromString("saved"))
	if err != nil {
		t.Fatal(err)
	}
	runtime.Resolve = func(legacy.Text) (*WAPBLLConnection, error) {
		resolves++
		return nil, errors.New("must retain saved CommandDB")
	}
	ids := []int64{3, 0, 9, 1, 7, 5, 2, 3}
	overrides := make([]map[string]driver.Value, len(ids))
	for i, id := range ids {
		overrides[i] = map[string]driver.Value{"userid": strconv.FormatInt(id, 10), "nickname": "row" + strconv.Itoa(i)}
	}
	mock.ExpectQuery(referenceBookReplyUsersBatch).WithArgs(int64(1000)).WillReturnRows(referenceReplyUserRows(nil, overrides...)).RowsWillBeClosed()
	got, err := b.GetReferenceBookReplyUsers(context.Background(), legacy.TextFromString("1000"), referenceBookReplyUserIDs())
	if err != nil || len(got) != len(ids) || resolves != 1 || clocks != 0 {
		t.Fatalf("full saved batch changed: len=%d err=%v resolves=%d clocks=%d", len(got), err, resolves, clocks)
	}
	want := referenceBookReplyUserExpectedBase(t)
	for i, user := range got {
		want.UserID, want.Nickname = ids[i], legacy.TextFromString("row"+strconv.Itoa(i))
		if !reflect.DeepEqual(user, want) {
			t.Fatalf("full base/order/zero row changed at %d: got=%#v want=%#v", i, user, want)
		}
	}
	if got[0] == got[7] {
		t.Fatal("duplicate view rows share a model")
	}
}

func referenceBookReplyUserExpectedBase(t *testing.T) *auth.WAPUserModel {
	t.Helper()
	text := legacy.TextFromString
	want := auth.NewWAPUserModel()
	want.UserID, want.SiteID, want.Username = 7, 1000, text("account")
	want.Password, want.ManagerLevel, want.Sex, want.Age = text("pw"), text("03"), 1, 23
	want.ShengGao, want.TiZhong, want.XingZuo, want.AiHao = text("height"), text("weight"), text("star"), text("hobby")
	want.FenFuo, want.ZhiYe, want.City, want.Mobile, want.Email = text("education"), text("job"), text("City"), text("mobile"), text("mail")
	want.Money, want.MoneyName, want.LastLoginIP, want.LoginTimes, want.LockUser = 101, text("medals"), text("ip"), 102, 103
	want.HeadImg, want.Remark = text("head.gif"), text("\uff3btag\uff3d")
	want.SessionTimeout, want.SIDTimeOut, want.MyBankMoney, want.Days, want.Expr = 104, text("timeout"), 105, 106, 107
	want.MaxPerPageContent, want.MailServerUserName, want.IDName, want.IsOnline, want.ZoneCount = 100, text("server-user"), text("i.png#abc"), text("1"), 108
	var err error
	want.RMB, err = legacy.ParseDecimal("12.50")
	if err != nil {
		t.Fatal(err)
	}
	want.RegTime = time.Date(2006, 1, 2, 15, 4, 0, 0, legacy.Shanghai())
	want.LastLoginTime = time.Date(2006, 1, 3, 12, 13, 0, 0, legacy.Shanghai())
	want.EndTime = time.Date(2006, 1, 4, 13, 14, 15, 0, legacy.Shanghai())
	want.MyBankTime = time.Date(2006, 1, 5, 14, 15, 16, 0, legacy.Shanghai())
	return want
}

func TestWAPReferenceBookReplyUsersNullRowsAndDBNull(t *testing.T) {
	t.Run("no-database-rows-stays-nil", func(t *testing.T) {
		b, _, mock := referenceReplyUsersBLL(t)
		mock.ExpectQuery(referenceBookReplyUsersBatch).WithArgs(int64(1000)).WillReturnRows(referenceReplyUserRows(nil)).RowsWillBeClosed()
		got, err := b.GetReferenceBookReplyUsers(context.Background(), legacy.TextFromString("1000"), referenceBookReplyUserIDs())
		if err != nil || got != nil {
			t.Fatalf("empty database result became nonnil: %#v %v", got, err)
		}
	})
	t.Run("boxed-DBNull-dates-and-text", func(t *testing.T) {
		b, _, mock := referenceReplyUsersBLL(t)
		mock.ExpectQuery(referenceBookReplyUsersBatch).WithArgs(int64(1000)).WillReturnRows(referenceReplyUserRows(nil,
			map[string]driver.Value{"regtime": nil, "lastlogintime": nil, "endtime": nil, "mybanktime": nil, "actionTime": nil, "idname": nil, "actionState": nil},
		)).RowsWillBeClosed()
		got, err := b.GetReferenceBookReplyUsers(context.Background(), legacy.TextFromString("1000"), referenceBookReplyUserIDs())
		minimum := auth.NewWAPUserModel().EndTime
		if err != nil || len(got) != 1 || !got[0].RegTime.Equal(minimum) || !got[0].LastLoginTime.Equal(minimum) || !got[0].EndTime.Equal(minimum) || !got[0].MyBankTime.Equal(minimum) || got[0].IDName == nil || got[0].IDName.String() != "" {
			t.Fatalf("DBNull was not passed through the full mapper: %#v %v", got, err)
		}
	})
}

func TestWAPReferenceBookReplyUsersFullMapperAndLateFailure(t *testing.T) {
	for _, name := range []string{"idname", "endtime", "TJCount"} {
		t.Run("missing-"+name, func(t *testing.T) {
			b, _, mock := referenceReplyUsersBLL(t)
			mock.ExpectQuery(referenceBookReplyUsersBatch).WithArgs(int64(1000)).WillReturnRows(referenceReplyUserRows([]string{name}, nil)).RowsWillBeClosed()
			got, err := b.GetReferenceBookReplyUsers(context.Background(), legacy.TextFromString("1000"), referenceBookReplyUserIDs())
			var missing *auth.WAPCounterDataColumnError
			if got != nil || !errors.As(err, &missing) || !strings.EqualFold(missing.Name.String(), name) {
				t.Fatalf("full mapper missing column ignored: %#v %v", got, err)
			}
		})
	}
	for _, c := range []struct {
		name string
		row  map[string]driver.Value
		err  error
	}{
		{"44th-assignment", map[string]driver.Value{"TJCount": "bad-number"}, legacy.ErrCLRFormat},
		{"DBNull-required-number", map[string]driver.Value{"money": nil}, legacy.ErrCLRFormat},
		{"late-date-storage", map[string]driver.Value{"endtime": "invalid-date"}, auth.ErrWAPBootstrapPending},
		{"invalid-UTF8-storage", map[string]driver.Value{"nickname": string([]byte{0xff})}, auth.ErrWAPBootstrapPending},
	} {
		t.Run(c.name, func(t *testing.T) {
			b, _, mock := referenceReplyUsersBLL(t)
			mock.ExpectQuery(referenceBookReplyUsersBatch).WithArgs(int64(1000)).WillReturnRows(referenceReplyUserRows(nil, nil, c.row)).RowsWillBeClosed()
			got, err := b.GetReferenceBookReplyUsers(context.Background(), legacy.TextFromString("1000"), referenceBookReplyUserIDs())
			if got != nil || !errors.Is(err, c.err) {
				t.Fatalf("late failure exposed partial users or changed error: %#v %v", got, err)
			}
		})
	}
	t.Run("shared-regtime-catch", func(t *testing.T) {
		b, _, mock := referenceReplyUsersBLL(t)
		mock.ExpectQuery(referenceBookReplyUsersBatch).WithArgs(int64(1000)).WillReturnRows(referenceReplyUserRows([]string{"regtime", "lastlogintime"}, nil)).RowsWillBeClosed()
		got, err := b.GetReferenceBookReplyUsers(context.Background(), legacy.TextFromString("1000"), referenceBookReplyUserIDs())
		minimum := auth.NewWAPUserModel().RegTime
		if err != nil || len(got) != 1 || !got[0].RegTime.Equal(minimum) || !got[0].LastLoginTime.Equal(minimum) || got[0].LoginTimes != 102 || got[0].IDName.String() != "i.png#abc" {
			t.Fatalf("shared date catch did not retain later assignments: %#v %v", got, err)
		}
	})
}

func TestWAPReferenceBookReplyUsersDatabaseAndRowsFailures(t *testing.T) {
	failure := errors.New("reference-book-reply-batch-driver-failed")
	for _, name := range []string{"query", "late-row", "close", "duplicate-column"} {
		t.Run(name, func(t *testing.T) {
			b, _, mock := referenceReplyUsersBLL(t)
			expect := mock.ExpectQuery(referenceBookReplyUsersBatch).WithArgs(int64(1000))
			want := failure
			switch name {
			case "query":
				expect.WillReturnError(failure)
			case "late-row":
				expect.WillReturnRows(referenceReplyUserRows(nil, nil, nil).RowError(1, failure)).RowsWillBeClosed()
			case "close":
				expect.WillReturnRows(referenceReplyUserRows(nil, nil, nil).RowError(0, io.EOF).CloseError(failure)).RowsWillBeClosed()
			case "duplicate-column":
				want = auth.ErrWAPBootstrapPending
				expect.WillReturnRows(sqlmock.NewRows([]string{"userid", "USERID"}).AddRow("9", "7")).RowsWillBeClosed()
			}
			got, err := b.GetReferenceBookReplyUsers(context.Background(), legacy.TextFromString("1000"), referenceBookReplyUserIDs())
			if got != nil || !errors.Is(err, want) {
				t.Fatalf("driver %s failure changed: %#v %v", name, got, err)
			}
		})
	}
}

func TestWAPReferenceBookReplyUsersBuffersAndClosesBeforeMapping(t *testing.T) {
	rowFailure := errors.New("late-driver-error-before-mapper")
	for _, name := range []string{"late-storage", "late-driver", "close"} {
		t.Run(name, func(t *testing.T) {
			b, _, mock := referenceReplyUsersBLL(t)
			// The first row would fail the 44th mapper assignment. A later
			// storage/driver failure must win because mapping has not started.
			rows := referenceReplyUserRows(nil, map[string]driver.Value{"TJCount": "bad-number"}, nil, nil)
			want := rowFailure
			switch name {
			case "late-storage":
				want = auth.ErrWAPBootstrapPending
				rows = referenceReplyUserRows(nil,
					map[string]driver.Value{"TJCount": "bad-number"},
					map[string]driver.Value{"endtime": "invalid-date"},
				)
			case "late-driver":
				rows.RowError(1, rowFailure)
			case "close":
				rows.RowError(1, io.EOF).CloseError(rowFailure)
			}
			mock.ExpectQuery(referenceBookReplyUsersBatch).WithArgs(int64(1000)).WillReturnRows(rows).RowsWillBeClosed()
			got, err := b.GetReferenceBookReplyUsers(context.Background(), legacy.TextFromString("1000"), referenceBookReplyUserIDs())
			if got != nil || !errors.Is(err, want) {
				t.Fatalf("mapping preceded complete read/close: %#v %v", got, err)
			}
		})
	}
}

func TestWAPReferenceBookReplyUsersSavedPoolAndPlanPrecedence(t *testing.T) {
	t.Run("nil-BLL-DAL", func(t *testing.T) {
		for _, b := range []*WAPUserBLL{nil, {}} {
			if got, err := b.GetReferenceBookReplyUsers(context.Background(), nil, nil); got != nil || !errors.Is(err, legacy.ErrCLRNullString) {
				t.Fatalf("saved DAL null precedence changed: %#v %v", got, err)
			}
		}
	})
	t.Run("missing-command-pool", func(t *testing.T) {
		for _, b := range []*WAPUserBLL{{dal: &wapUserDAL{}}, {dal: &wapUserDAL{connection: &WAPBLLConnection{}}}} {
			if got, err := b.GetReferenceBookReplyUsers(context.Background(), nil, nil); got != nil || !errors.Is(err, auth.ErrWAPBootstrapPending) {
				t.Fatalf("missing saved CommandDB changed: %#v %v", got, err)
			}
		}
	})
	t.Run("Users-DB-not-required", func(t *testing.T) {
		b, _, mock := referenceReplyUsersBLL(t)
		b.dal.connection.Users = Users{}
		mock.ExpectQuery(referenceBookReplyUsersBatch).WithArgs(int64(1000)).WillReturnRows(referenceReplyUserRows(nil)).RowsWillBeClosed()
		if _, err := b.GetReferenceBookReplyUsers(context.Background(), legacy.TextFromString("1000"), referenceBookReplyUserIDs()); err != nil {
			t.Fatalf("reader wrongly requires Users.DB: %v", err)
		}
	})
	t.Run("closed-pool-before-plan", func(t *testing.T) {
		b, repo, mock := referenceReplyUsersBLL(t)
		mock.ExpectClose()
		if err := repo.DB.Close(); err != nil {
			t.Fatal(err)
		}
		if got, err := b.GetReferenceBookReplyUsers(context.Background(), legacy.TextFromString("raw expression"), nil); got != nil || err == nil || err.Error() != "sql: database is closed" {
			t.Fatalf("plan evaluated before saved pool open: %#v %v", got, err)
		}
	})
	t.Run("canceled-open-before-plan", func(t *testing.T) {
		b, _, _ := referenceReplyUsersBLL(t)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if got, err := b.GetReferenceBookReplyUsers(ctx, nil, nil); got != nil || !errors.Is(err, context.Canceled) {
			t.Fatalf("canceled open lost precedence: %#v %v", got, err)
		}
	})
}
