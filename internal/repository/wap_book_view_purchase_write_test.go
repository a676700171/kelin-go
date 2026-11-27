package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"reflect"
	"regexp"
	"testing"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPBookViewPurchasePlanUserOnlyAndSignedAmount(t *testing.T) {
	for _, c := range []struct {
		source, query string
		args          []any
	}{
		{"money-5 where userid=23", "CAST(`money` AS DECIMAL(38,0))-CAST(? AS DECIMAL(38,0)) WHERE `userid`=CAST(? AS DECIMAL(38,0))", []any{"5", "23"}},
		{"money+05 where userid=99", "CAST(`money` AS DECIMAL(38,0))+CAST(? AS DECIMAL(38,0)) WHERE `userid`=CAST(? AS DECIMAL(38,0))", []any{"05", "99"}},
		{"money+ -1 where userid=-0002", "CAST(`money` AS DECIMAL(38,0))+CAST(? AS DECIMAL(38,0)) WHERE `userid`=CAST(? AS DECIMAL(38,0))", []any{"-1", "-0002"}},
		{"money-\x00+0005 where userid=23", "CAST(`money` AS DECIMAL(38,0))-CAST(? AS DECIMAL(38,0)) WHERE `userid`=CAST(? AS DECIMAL(38,0))", []any{"+0005", "23"}},
		{"money--1 where userid=23", "`money`", nil},
		{"money--1' where userid=23;<>invalid", "`money`", nil},
		{"money--1\r\n where userid=23", "`money` WHERE `userid`=CAST(? AS DECIMAL(38,0))", []any{"23"}},
	} {
		plan, err := planWAPBookViewPurchaseWrite(legacy.TextFromString("update [user] set money=" + c.source))
		if err != nil || plan.table != "user" || !plan.chargeMoney || plan.insert || plan.query != "UPDATE `user` SET `money`="+c.query || !reflect.DeepEqual(plan.args, c.args) {
			t.Fatal("purchase changed predicate/comment/raw amount", c.source, plan, err)
		}
	}
}

func TestWAPBookViewPurchasePlanUnprovenDomain(t *testing.T) {
	for _, source := range []string{
		"update [user] set money=money-5 where siteid=1000 and userid=23",
		"update [user] set money=money-5",
		"update [user] set money=money-1.5 where userid=23",
		"update [user] set money=money-1e2 where userid=23",
		"update [user] set money=money-9223372036854775808 where userid=23",
		"update [user] set money=money-'5' where userid=23",
		"update [user] set money=money-5 where userid=23;update [user] set money=0",
		"update [user] set rmb=rmb-1.5 where userid=23",
		"insert into [chinabank_wap_order](siteid,userid,orderid,amount,cardno,cardpwd,frpid,code,codeinfo,banktype)values('1000',23,'20261101120102-23',-5,'','','','1','23RMB',-5)",
		"update wap_bbs set book_click=1 where id=101",
	} {
		if _, err := planWAPBookViewPurchaseWrite(legacy.TextFromString(source)); !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
			t.Fatal("purchase unsupported SQL acquired invented semantics", source, err)
		}
	}
}

func TestWAPBookViewPurchaseSavedDALCountAndError(t *testing.T) {
	connection, mock := userVisitWriteTestConnection(t)
	bll := &WAPUserBLL{dal: &wapUserDAL{connection: connection}}
	source := legacy.TextFromString("update [user] set money=money+05 where userid=99")
	plan, err := planWAPBookViewPurchaseWrite(source)
	if err != nil {
		t.Fatal(err)
	}
	for _, count := range []int64{0, 1, 2, 2147483647} {
		expectUserVisitWriteGuard(t, mock)
		mock.ExpectExec(regexp.QuoteMeta(plan.query)).WithArgs("05", "99").WillReturnResult(driver.RowsAffected(count))
		if rows, err := bll.UpdateWAPBookViewPurchaseSQL(context.Background(), source); err != nil || rows != count {
			t.Fatal("purchase count collapsed or stopped at zero", rows, err)
		}
	}
	cause := &mysql.MySQLError{Number: 1264, Message: "Out of range value for column 'money' at row 1"}
	expectUserVisitWriteGuard(t, mock)
	mock.ExpectExec(regexp.QuoteMeta(plan.query)).WillReturnError(cause)
	_, err = bll.UpdateWAPBookViewPurchaseSQL(context.Background(), source)
	var overflow *WAPChargeMoneyWriteOverflow
	if !errors.As(err, &overflow) || !errors.Is(err, cause) || overflow.SQLNumber() != 8115 {
		t.Fatal("purchase BIGINT overflow mapping changed", err)
	}
}

func TestWAPBookViewPurchaseFiveMockCommandsKeepPartialSuccess(t *testing.T) {
	for fail := 0; fail <= 5; fail++ {
		connection, mock := userVisitWriteTestConnection(t)
		bll := &WAPUserBLL{dal: &wapUserDAL{connection: connection}}
		s, err := auth.NewWAPBookViewState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("0"), nil })
		if err != nil {
			t.Fatal(err)
		}
		s.SiteID, s.UserID, s.ID = legacy.TextFromString("1000"), legacy.TextFromString("23"), legacy.TextFromString("101")
		s.Book = auth.NewWAPBBSModel()
		s.Book.ViewMoney, s.Book.BookPub = 5, legacy.TextFromString("99")
		buyer := auth.NewWAPUserModel()
		buyer.UserID, buyer.Nickname = 23, legacy.TextFromString("buyer")
		s.User, s.BLL = buyer, bll
		commands := []string{
			"update [fcount] set SubMoneyFlag='BBSNEED101,' where fip='127.0.0.1' and fuserid=1000 and userid=23",
			"update [user] set money=money-5 where userid=23",
			"update [user] set money=money+5 where userid=99",
			"insert into wap_banklog(siteid,userid,remark,money)values(1000,23,'\u8d2d\u4e70\u67e5\u770b\u8d34\u5b50ID101','-5')",
			"insert into wap_banklog(siteid,userid,remark,money)values(1000,99,'buyer(ID:23)\u8d2d\u4e70\u4e86\u4f60\u7684\u8d34\u5b50ID101','5')",
		}
		cause := errors.New("controlled purchase command failure")
		limit := 5
		if fail != 0 {
			limit = fail
		}
		for i := 0; i < limit; i++ {
			plan, err := planWAPBookViewPurchaseWrite(legacy.TextFromString(commands[i]))
			if err != nil {
				t.Fatal(err)
			}
			switch plan.table {
			case "fcount":
				expectFcountVisitWriteGuard(t, mock)
			case "user":
				expectUserVisitWriteGuard(t, mock)
			case "wap_banklog":
				expectChargeBanklogGuard(t, mock, "2026-11-01 12:00:00.123456")
				expectVisitInsertIdentityGuard(mock, 1, 1)
			}
			args := make([]driver.Value, len(plan.args))
			for j := range plan.args {
				args[j] = plan.args[j]
			}
			exec := mock.ExpectExec(regexp.QuoteMeta(plan.query)).WithArgs(args...)
			if i+1 == fail {
				exec.WillReturnError(cause)
			} else {
				exec.WillReturnResult(driver.RowsAffected(0))
			}
		}
		completed, resumed, calls := 0, 0, 0
		next := auth.WAPBookViewPurchaseContinuation{
			FirstBLL: bll, FirstSQL: legacy.TextFromString(commands[0]),
			CompleteFirst: func(int64) error { completed++; return nil },
			Resume:        func() error { resumed++; return nil },
		}
		p := auth.WAPBookViewPurchaseSteps{
			UpdateSQL: func(owner any, source legacy.Text) (int64, error) {
				if owner != bll || source.String() != commands[calls] {
					t.Fatal("original command/receiver/order changed", source.String())
				}
				calls++
				return bll.UpdateWAPBookViewPurchaseSQL(context.Background(), source)
			},
		}
		p.Charge.AfterOperation = func(e *auth.WAPBookViewEvent) error {
			if e.Stage == "write-sql" {
				completed++
			}
			return nil
		}
		err = auth.LoadWAPBookViewPurchase(s, nil, nil, next, p)
		if fail == 0 {
			if err != nil || calls != 5 || completed != 5 || resumed != 1 {
				t.Fatal("zero-row original calls were collapsed", err, calls, completed, resumed)
			}
		} else if !errors.Is(err, cause) || calls != fail || completed != fail-1 || resumed != 0 {
			t.Fatal("partial success rolled back or later commands continued", fail, err, calls, completed, resumed)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWAPBookViewPurchasePendingAndNullNeverExecute(t *testing.T) {
	if _, err := (*WAPUserBLL)(nil).UpdateWAPBookViewPurchaseSQL(context.Background(), nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("NULL BLL changed", err)
	}
	if _, err := (&WAPUserBLL{}).UpdateWAPBookViewPurchaseSQL(context.Background(), nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("NULL saved DAL changed", err)
	}
	connection, mock := userVisitWriteTestConnection(t)
	bll := &WAPUserBLL{dal: &wapUserDAL{connection: connection}}
	for _, source := range []string{"update [user] set rmb=rmb-1.5 where userid=23", "insert into [chinabank_wap_order] values(1)"} {
		if _, err := bll.UpdateWAPBookViewPurchaseSQL(context.Background(), legacy.TextFromString(source)); !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
			t.Fatal("unsupported MONEY/order became successful write", err)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPBookViewPurchaseSavedDALPreservesFailedInsertEvidence(t *testing.T) {
	for _, number := range []uint16{1406, 1264, 1048} {
		connection, mock := userVisitWriteTestConnection(t)
		bll := &WAPUserBLL{dal: &wapUserDAL{connection: connection}}
		source := legacy.TextFromString("insert into wap_banklog(siteid,userid,remark,money)values(1000,23,'purchase','-5')")
		plan, err := planWAPBookViewPurchaseWrite(source)
		if err != nil {
			t.Fatal(err)
		}
		expectChargeBanklogGuard(t, mock, "2026-11-01 12:00:00.123456")
		expectVisitInsertIdentityGuard(mock, 1, 1)
		cause := &mysql.MySQLError{Number: number, Message: "controlled native INSERT failure"}
		args := make([]driver.Value, len(plan.args))
		for i := range plan.args {
			args[i] = plan.args[i]
		}
		mock.ExpectExec(regexp.QuoteMeta(plan.query)).WithArgs(args...).WillReturnError(cause)
		_, err = bll.UpdateWAPBookViewPurchaseSQL(context.Background(), source)
		var pending *WAPBookViewPurchaseInsertIdentityPending
		if !errors.As(err, &pending) || pending.Table != "wap_banklog" || !errors.Is(err, cause) || !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
			t.Fatal("saved purchase DAL swallowed failed INSERT evidence", number, err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	}
}
