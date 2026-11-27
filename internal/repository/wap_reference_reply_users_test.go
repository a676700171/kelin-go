package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// SOURCE: second-package user_DAL.cs:1813-1941. One complete row proves the
// batch adapter maps before projecting its embedded base, not just 3 fields.
var referenceReplyUserColumns = []string{
	"userid", "siteid", "username", "nickname", "password", "managerlvl", "sex", "age",
	"shenggao", "tizhong", "xingzuo", "aihao", "fenfuo", "zhiye", "city", "mobile",
	"email", "money", "moneyname", "regtime", "lastlogintime", "lastloginip", "logintimes",
	"lockuser", "headimg", "remark", "endtime", "sessiontimeout", "SidTimeOut", "mybankmoney",
	"mybanktime", "dtimes", "expR", "MaxPerPage_Content", "MailServerUserName", "idname",
	"isonline", "RMB", "zoneCount", "bbsCount", "bbsReCount", "actionTime", "actionState", "TJCount",
}

func referenceReplyUserValues() map[string]driver.Value {
	return map[string]driver.Value{
		"userid": "7", "siteid": "1000", "username": "account", "nickname": "n&/[x]\u3000'<>",
		"password": "pw", "managerlvl": "03", "sex": "1", "age": "23",
		"shenggao": "height", "tizhong": "weight", "xingzuo": "star", "aihao": "hobby",
		"fenfuo": "education", "zhiye": "job", "city": "[City]", "mobile": "mobile", "email": "mail",
		"money": "101", "moneyname": "medals", "regtime": "2006-01-02 15:04:00",
		"lastlogintime": "2006-01-03 12:13:00", "lastloginip": "ip", "logintimes": "102",
		"lockuser": "103", "headimg": "head.gif", "remark": "[tag]", "endtime": "2006-01-04 13:14:15",
		"sessiontimeout": "104", "SidTimeOut": "timeout", "mybankmoney": "105",
		"mybanktime": "2006-01-05 14:15:16", "dtimes": "106", "expR": "107",
		"MaxPerPage_Content": "50", "MailServerUserName": "server-user", "idname": "i.png#abc",
		"isonline": "1", "RMB": "12.50", "zoneCount": "108", "bbsCount": "109",
		"bbsReCount": "110", "actionTime": "2006-01-06 15:16:17", "actionState": "state", "TJCount": "111",
	}
}

func referenceReplyUserRows(drop []string, overrides ...map[string]driver.Value) *sqlmock.Rows {
	columns := make([]string, 0, len(referenceReplyUserColumns))
	for _, name := range referenceReplyUserColumns {
		omit := false
		for _, excluded := range drop {
			omit = omit || strings.EqualFold(name, excluded)
		}
		if !omit {
			columns = append(columns, name)
		}
	}
	rows := sqlmock.NewRows(columns)
	for _, override := range overrides {
		base := referenceReplyUserValues()
		for name, value := range override {
			base[name] = value
		}
		values := make([]driver.Value, len(columns))
		for i, name := range columns {
			values[i] = base[name]
		}
		rows.AddRow(values...)
	}
	return rows
}

func referenceReplyUsersBLL(t *testing.T) (*WAPUserBLL, Users, sqlmock.Sqlmock) {
	t.Helper()
	repo, mock := testRepo(t)
	runtime := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) {
		return &WAPBLLConnection{Users: repo, CommandDB: repo.DB}, nil
	}}
	b, err := runtime.NewUserBLL(legacy.TextFromString("saved"))
	if err != nil {
		t.Fatal(err)
	}
	return b, repo, mock
}

const referenceReplyUsersBatchTwo = "SELECT * FROM `uservo_view` WHERE `siteid`=? AND `userid` IN(?,?,0)"
const referenceReplyUsersBatchOne = "SELECT * FROM `uservo_view` WHERE `siteid`=? AND `userid` IN(?,0)"

func TestWAPReferenceReplyUsersSavedCommandOwnerAndCompleteBase(t *testing.T) {
	userRepo, _ := testRepo(t)
	commandRepo, commandMock := testRepo(t)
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
		return nil, errors.New("saved DAL must not resolve again")
	}
	commandMock.ExpectQuery(referenceReplyUsersBatchTwo).WithArgs(int64(1000), int64(7), int64(9)).WillReturnRows(referenceReplyUserRows(nil, nil)).RowsWillBeClosed()
	got, err := b.GetReferenceReplyUsers(context.Background(), legacy.TextFromString("1000"), []int64{7, 9})
	if err != nil || len(got) != 1 || got[0] == nil || resolves != 1 || clocks != 0 {
		t.Fatalf("saved CommandDB/single batch changed: models=%#v err=%v resolves=%d clocks=%d", got, err, resolves, clocks)
	}
	text := legacy.TextFromString
	want := auth.NewWAPUserModel()
	want.UserID, want.SiteID, want.Username = 7, 1000, text("account")
	want.Nickname = text("n\uff06\uff5c\uff3bx\uff3d\u7a7a\u683c\u2019\u300a\u300b")
	want.Password, want.ManagerLevel, want.Sex, want.Age = text("pw"), text("03"), 1, 23
	want.ShengGao, want.TiZhong, want.XingZuo, want.AiHao = text("height"), text("weight"), text("star"), text("hobby")
	want.FenFuo, want.ZhiYe, want.City, want.Mobile, want.Email = text("education"), text("job"), text("City"), text("mobile"), text("mail")
	want.Money, want.MoneyName, want.LastLoginIP, want.LoginTimes, want.LockUser = 101, text("medals"), text("ip"), 102, 103
	want.HeadImg, want.Remark = text("head.gif"), text("\uff3btag\uff3d")
	want.SessionTimeout, want.SIDTimeOut, want.MyBankMoney, want.Days, want.Expr = 104, text("timeout"), 105, 106, 107
	want.MaxPerPageContent, want.MailServerUserName, want.IDName, want.IsOnline, want.ZoneCount = 100, text("server-user"), text("i.png#abc"), text("1"), 108
	want.RMB, err = legacy.ParseDecimal("12.50")
	if err != nil {
		t.Fatal(err)
	}
	want.RegTime = time.Date(2006, 1, 2, 15, 4, 0, 0, legacy.Shanghai())
	want.LastLoginTime = time.Date(2006, 1, 3, 12, 13, 0, 0, legacy.Shanghai())
	want.EndTime = time.Date(2006, 1, 4, 13, 14, 15, 0, legacy.Shanghai())
	want.MyBankTime = time.Date(2006, 1, 5, 14, 15, 16, 0, legacy.Shanghai())
	if !reflect.DeepEqual(got[0], want) {
		t.Fatalf("full mapped embedded base mismatch\ngot:  %#v\nwant: %#v", got[0], want)
	}
}

func TestWAPReferenceReplyUsersPreservesViewOrderAndDuplicates(t *testing.T) {
	b, _, mock := referenceReplyUsersBLL(t)
	mock.ExpectQuery(referenceReplyUsersBatchTwo).WithArgs(int64(1000), int64(7), int64(9)).WillReturnRows(referenceReplyUserRows(nil,
		map[string]driver.Value{"userid": "9", "nickname": "first"},
		map[string]driver.Value{"userid": "7", "nickname": "second"},
		map[string]driver.Value{"userid": "9", "nickname": "third"},
	)).RowsWillBeClosed()
	got, err := b.GetReferenceReplyUsers(context.Background(), legacy.TextFromString("1000"), []int64{7, 9})
	if err != nil || len(got) != 3 {
		t.Fatalf("view rows were sorted/limited/deduplicated: %#v %v", got, err)
	}
	for i, expected := range []struct {
		id   int64
		name string
	}{{9, "first"}, {7, "second"}, {9, "third"}} {
		if got[i].UserID != expected.id || got[i].Nickname.String() != expected.name {
			t.Fatalf("view order changed at %d: %#v", i, got[i])
		}
	}
	if got[0] == got[2] {
		t.Fatal("duplicate view rows incorrectly share a projected model")
	}
}

func TestWAPReferenceReplyUsersEmptyAndDBNullDate(t *testing.T) {
	t.Run("empty-is-source-null", func(t *testing.T) {
		b, _, mock := referenceReplyUsersBLL(t)
		mock.ExpectQuery(referenceReplyUsersBatchOne).WithArgs(int64(1000), int64(7)).WillReturnRows(referenceReplyUserRows(nil)).RowsWillBeClosed()
		got, err := b.GetReferenceReplyUsers(context.Background(), legacy.TextFromString("1000"), []int64{7})
		if err != nil || got != nil {
			t.Fatalf("empty source dataset must return nil: %#v %v", got, err)
		}
	})
	t.Run("DBNull-end-is-CLR-MinValue", func(t *testing.T) {
		b, _, mock := referenceReplyUsersBLL(t)
		mock.ExpectQuery(referenceReplyUsersBatchOne).WithArgs(int64(1000), int64(7)).WillReturnRows(referenceReplyUserRows(nil,
			map[string]driver.Value{"endtime": nil, "regtime": nil, "lastlogintime": nil},
		)).RowsWillBeClosed()
		got, err := b.GetReferenceReplyUsers(context.Background(), legacy.TextFromString("1000"), []int64{7})
		minimum := auth.NewWAPUserModel().EndTime
		if err != nil || len(got) != 1 || !got[0].EndTime.Equal(minimum) || !got[0].RegTime.Equal(minimum) || !got[0].LastLoginTime.Equal(minimum) || got[0].IDName.String() != "i.png#abc" {
			t.Fatalf("DBNull/date boxing changed: %#v %v", got, err)
		}
	})
}

func TestWAPReferenceReplyUsersMissingColumnsAndSharedDateCatch(t *testing.T) {
	for _, name := range []string{"idname", "endtime", "TJCount"} {
		t.Run("missing-"+name, func(t *testing.T) {
			b, _, mock := referenceReplyUsersBLL(t)
			mock.ExpectQuery(referenceReplyUsersBatchOne).WithArgs(int64(1000), int64(7)).WillReturnRows(referenceReplyUserRows([]string{name}, nil)).RowsWillBeClosed()
			got, err := b.GetReferenceReplyUsers(context.Background(), legacy.TextFromString("1000"), []int64{7})
			var missing *auth.WAPCounterDataColumnError
			if got != nil || !errors.As(err, &missing) || !strings.EqualFold(missing.Name.String(), name) {
				t.Fatalf("missing late/profile column was ignored: got=%#v err=%v", got, err)
			}
		})
	}
	t.Run("regtime-catch-skips-lastlogin", func(t *testing.T) {
		b, _, mock := referenceReplyUsersBLL(t)
		mock.ExpectQuery(referenceReplyUsersBatchOne).WithArgs(int64(1000), int64(7)).WillReturnRows(referenceReplyUserRows([]string{"regtime", "lastlogintime"}, nil)).RowsWillBeClosed()
		got, err := b.GetReferenceReplyUsers(context.Background(), legacy.TextFromString("1000"), []int64{7})
		minimum := auth.NewWAPUserModel().RegTime
		if err != nil || len(got) != 1 || !got[0].RegTime.Equal(minimum) || !got[0].LastLoginTime.Equal(minimum) || got[0].LoginTimes != 102 || got[0].IDName.String() != "i.png#abc" {
			t.Fatalf("shared source date catch did not continue later assignments: %#v %v", got, err)
		}
	})
}

func TestWAPReferenceReplyUsersLateMappingFailureIsNotThreeFieldProjection(t *testing.T) {
	b, _, mock := referenceReplyUsersBLL(t)
	mock.ExpectQuery(referenceReplyUsersBatchOne).WithArgs(int64(1000), int64(7)).WillReturnRows(referenceReplyUserRows(nil,
		map[string]driver.Value{"TJCount": "bad-number"},
	)).RowsWillBeClosed()
	got, err := b.GetReferenceReplyUsers(context.Background(), legacy.TextFromString("1000"), []int64{7})
	if got != nil || !errors.Is(err, legacy.ErrCLRFormat) {
		t.Fatalf("late 44th assignment was skipped or swallowed: got=%#v err=%v", got, err)
	}
}

func TestWAPReferenceReplyUsersDatabaseAndRowsErrors(t *testing.T) {
	failure := errors.New("reference-batch-driver-failed")
	for _, name := range []string{"query", "rows", "close"} {
		t.Run(name, func(t *testing.T) {
			b, _, mock := referenceReplyUsersBLL(t)
			expect := mock.ExpectQuery(referenceReplyUsersBatchOne).WithArgs(int64(1000), int64(7))
			switch name {
			case "query":
				expect.WillReturnError(failure)
			case "rows":
				expect.WillReturnRows(referenceReplyUserRows(nil, nil).RowError(0, failure)).RowsWillBeClosed()
			case "close":
				// A driver EOF before its stored rows are exhausted makes the
				// sqlmock CloseError observable at automatic rows closure.
				expect.WillReturnRows(referenceReplyUserRows(nil, nil, nil).RowError(0, io.EOF).CloseError(failure)).RowsWillBeClosed()
			}
			got, err := b.GetReferenceReplyUsers(context.Background(), legacy.TextFromString("1000"), []int64{7})
			if got != nil || !errors.Is(err, failure) {
				t.Fatalf("driver %s error was lost: got=%#v err=%v", name, got, err)
			}
		})
	}
}

func TestWAPReferenceReplyUsersCanonicalBatchDomain(t *testing.T) {
	for _, site := range []string{"0", "-1000", "9223372036854775807"} {
		t.Run("canonical-"+site, func(t *testing.T) {
			b, _, mock := referenceReplyUsersBLL(t)
			value, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(site))
			if err != nil {
				t.Fatal(err)
			}
			mock.ExpectQuery("SELECT * FROM `uservo_view` WHERE `siteid`=? AND `userid` IN(?,?,?,?,?,0)").WithArgs(value, int64(1), int64(2), int64(3), int64(4), int64(5)).WillReturnRows(referenceReplyUserRows(nil)).RowsWillBeClosed()
			if _, err := b.GetReferenceReplyUsers(context.Background(), legacy.TextFromString(site), []int64{1, 2, 3, 4, 5}); err != nil {
				t.Fatalf("canonical signed site/5 IDs rejected: %v", err)
			}
		})
	}
	for _, c := range []struct {
		name string
		site legacy.Text
		ids  []int64
	}{
		{"null-site", nil, []int64{7}}, {"decimal", legacy.TextFromString("1000.0"), []int64{7}},
		{"leading-zero", legacy.TextFromString("01000"), []int64{7}}, {"plus", legacy.TextFromString("+1000"), []int64{7}},
		{"whitespace", legacy.TextFromString(" 1000"), []int64{7}}, {"expression", legacy.TextFromString("1000 OR 1=1"), []int64{7}},
		{"nil-IDs", legacy.TextFromString("1000"), nil}, {"zero-ID", legacy.TextFromString("1000"), []int64{0}},
		{"negative-ID", legacy.TextFromString("1000"), []int64{-7}}, {"duplicate-ID", legacy.TextFromString("1000"), []int64{7, 7}},
		{"six-IDs", legacy.TextFromString("1000"), []int64{1, 2, 3, 4, 5, 6}},
	} {
		t.Run(c.name, func(t *testing.T) {
			b, _, _ := referenceReplyUsersBLL(t)
			if _, err := b.GetReferenceReplyUsers(context.Background(), c.site, c.ids); !errors.Is(err, auth.ErrWAPBootstrapPending) {
				t.Fatalf("unknown SQL plan escaped Pending domain: %v", err)
			}
		})
	}
}

func TestWAPReferenceReplyUsersSavedPoolAndOpenPrecedence(t *testing.T) {
	t.Run("nil-BLL-DAL", func(t *testing.T) {
		for _, b := range []*WAPUserBLL{nil, {}} {
			if _, err := b.GetReferenceReplyUsers(context.Background(), nil, nil); !errors.Is(err, legacy.ErrCLRNullString) {
				t.Fatalf("saved DAL null dereference changed: %v", err)
			}
		}
	})
	t.Run("missing-command-pool", func(t *testing.T) {
		for _, b := range []*WAPUserBLL{{dal: &wapUserDAL{}}, {dal: &wapUserDAL{connection: &WAPBLLConnection{}}}} {
			if _, err := b.GetReferenceReplyUsers(context.Background(), nil, nil); !errors.Is(err, auth.ErrWAPBootstrapPending) {
				t.Fatalf("missing saved command pool not Pending: %v", err)
			}
		}
	})
	t.Run("Users-DB-not-required", func(t *testing.T) {
		b, _, mock := referenceReplyUsersBLL(t)
		b.dal.connection.Users = Users{}
		mock.ExpectQuery(referenceReplyUsersBatchOne).WithArgs(int64(1000), int64(7)).WillReturnRows(referenceReplyUserRows(nil)).RowsWillBeClosed()
		if _, err := b.GetReferenceReplyUsers(context.Background(), legacy.TextFromString("1000"), []int64{7}); err != nil {
			t.Fatalf("saved CommandDB wrongly depended on Users.DB: %v", err)
		}
	})
	t.Run("closed-pool-before-unknown-plan", func(t *testing.T) {
		b, repo, mock := referenceReplyUsersBLL(t)
		mock.ExpectClose()
		if err := repo.DB.Close(); err != nil {
			t.Fatal(err)
		}
		if _, err := b.GetReferenceReplyUsers(context.Background(), legacy.TextFromString("raw expression"), nil); err == nil || err.Error() != "sql: database is closed" {
			t.Fatalf("plan was evaluated before saved pool open: %v", err)
		}
	})
	t.Run("canceled-open-before-unknown-plan", func(t *testing.T) {
		b, _, _ := referenceReplyUsersBLL(t)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err := b.GetReferenceReplyUsers(ctx, nil, nil); !errors.Is(err, context.Canceled) {
			t.Fatalf("canceled open lost precedence over plan: %v", err)
		}
	})
}
