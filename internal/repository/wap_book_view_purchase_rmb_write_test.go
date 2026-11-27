package repository

import (
	"context"
	"crypto/sha256"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"os"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type wapBookViewPurchaseRMBSelectCase struct {
	Balance  *string `json:"balance"`
	Amount   string  `json:"amount"`
	Operator string  `json:"operator"`
	ZeroRows bool    `json:"zero_rows"`
	Capture  struct {
		Dataset   *counterSQLDataset `json:"dataset"`
		Exception *struct {
			Type      string `json:"type"`
			SQLNumber *int   `json:"sql_number"`
		} `json:"exception"`
	} `json:"capture"`
}

func readWAPBookViewPurchaseRMBCases(t *testing.T) []wapBookViewPurchaseRMBSelectCase {
	t.Helper()
	raw, err := os.ReadFile("../legacy/testdata/sql_wap_bbs_purchase_rmb.json")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "C6B9D8BE572B19EB164B47C236D1F98855C68383283F2F492C52BD269F20A313" {
		t.Fatal("original RMB SELECT evidence changed")
	}
	var capture struct {
		Cases []wapBookViewPurchaseRMBSelectCase `json:"cases"`
	}
	if err := json.Unmarshal(raw, &capture); err != nil || len(capture.Cases) != 640 {
		t.Fatal("original RMB SELECT accounting", err, len(capture.Cases))
	}
	return capture.Cases
}

func purchaseRMBExpected(t *testing.T, balance, amount, op string) (string, bool) {
	t.Helper()
	b, ok := new(big.Rat).SetString(balance)
	if !ok {
		t.Fatal("invalid original MONEY balance", balance)
	}
	b.Mul(b, big.NewRat(10000, 1))
	if !b.IsInt() {
		t.Fatal("balance not exactly four places", balance)
	}
	a, ok := new(big.Int).SetString(strings.ReplaceAll(amount, " ", ""), 10)
	if !ok {
		t.Fatal("invalid original SQL integer", amount)
	}
	a.Mul(a, big.NewInt(10000))
	value := new(big.Int).Set(b.Num())
	if op == "+" {
		value.Add(value, a)
	} else {
		value.Sub(value, a)
	}
	if value.Cmp(big.NewInt(-9223372036854775808)) < 0 || value.Cmp(big.NewInt(9223372036854775807)) > 0 {
		return "", true
	}
	return new(big.Rat).SetFrac(value, big.NewInt(10000)).FloatString(4), false
}

func TestWAPBookViewPurchaseRMBOriginalSELECTExactDomain(t *testing.T) {
	matched, nulls, pending := 0, 0, 0
	for _, c := range readWAPBookViewPurchaseRMBCases(t) {
		amount := strings.ReplaceAll(c.Amount, " ", "")
		if _, err := strconv.ParseInt(amount, 10, 64); err != nil {
			pending++
			continue
		}
		if c.Balance == nil {
			nulls++
			continue
		}
		matched++
		want, overflow := purchaseRMBExpected(t, *c.Balance, amount, c.Operator)
		if c.ZeroRows {
			if c.Capture.Exception != nil || c.Capture.Dataset == nil || len(c.Capture.Dataset.Tables[0].Rows) != 0 {
				t.Fatal("original zero-row MONEY evaluated overflow", c)
			}
		} else if overflow {
			if c.Capture.Exception == nil || c.Capture.Exception.SQLNumber == nil || *c.Capture.Exception.SQLNumber != 8115 {
				t.Fatal("original MONEY overflow changed", c)
			}
		} else if c.Capture.Exception != nil || c.Capture.Dataset == nil || len(c.Capture.Dataset.Tables[0].Rows) != 1 || c.Capture.Dataset.Tables[0].Rows[0][1].Number != want {
			t.Fatal("integer MONEY formula differs from actual SQL Server", *c.Balance, c.Amount, c.Operator, want, c)
		}
		// Deliberately separated negative operands avoid the original -- comment.
		plan, err := planWAPBookViewPurchaseWrite(legacy.TextFromString("update [user] set RMB=RMB" + c.Operator + " " + c.Amount + " where userid=8"))
		if err != nil || plan.table != "user" || plan.chargeMoney || !reflect.DeepEqual(plan.args, []any{amount, amount, "8"}) {
			t.Fatal("original RMB raw integer domain lost", c.Amount, plan, err)
		}
	}
	if matched != 468 || nulls != 52 || pending != 120 {
		t.Fatal("RMB supported/nonstoredNULL/pending accounting", matched, nulls, pending)
	}
}

func TestWAPBookViewPurchaseRMBCommentsAndPending(t *testing.T) {
	for _, c := range []struct {
		source, query string
		args          []any
	}{
		{"RMB--1 where userid=8", "UPDATE `user` SET `RMB`=`RMB`", nil},
		{"RMB--9223372036854775808'INVALID", "UPDATE `user` SET `RMB`=`RMB`", nil},
		{"RMB--1\x00where userid=8", "UPDATE `user` SET `RMB`=`RMB`", nil},
		{"RMB--1\r\nwhere userid=+0008", "UPDATE `user` SET `RMB`=`RMB` WHERE `userid`=CAST(? AS DECIMAL(38,0))", []any{"+0008"}},
	} {
		plan, err := planWAPBookViewPurchaseWrite(legacy.TextFromString("update [user] set RMB=" + c.source))
		if err != nil || plan.query != c.query || !reflect.DeepEqual(plan.args, c.args) {
			t.Fatal("RMB original comment changed predicate", c, plan, err)
		}
	}
	for _, source := range []string{
		"RMB-1.5 where userid=8", "RMB-1e2 where userid=8", "RMB-'1' where userid=8", "RMB-9223372036854775808 where userid=8", "RMB-5 where siteid=1000 and userid=8", "RMB-5", "RMB+5 where userid=8;update [user] set RMB=0",
	} {
		if _, err := planWAPBookViewPurchaseWrite(legacy.TextFromString("update [user] set RMB=" + source)); !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
			t.Fatal("unproven RMB literal/SQL grammar became supported", source, err)
		}
	}
}

func expectPurchaseRMBGuard(mock sqlmock.Sqlmock, invalid int64) {
	mock.ExpectQuery(regexp.QuoteMeta(wapBookViewPurchaseRMBStoredDomainSQL)).WillReturnRows(sqlmock.NewRows([]string{"invalid"}).AddRow(invalid))
}

func TestWAPBookViewPurchaseRMBMockCountOverflowAndStoredDomain(t *testing.T) {
	connection, mock := userVisitWriteTestConnection(t)
	bll := &WAPUserBLL{dal: &wapUserDAL{connection: connection}}
	source := legacy.TextFromString("update [user] set RMB=RMB+05 where userid=99")
	plan, err := planWAPBookViewPurchaseWrite(source)
	if err != nil {
		t.Fatal(err)
	}
	for _, count := range []int64{0, 1, 2, 2147483647} {
		expectUserVisitWriteGuard(t, mock)
		expectPurchaseRMBGuard(mock, 0)
		mock.ExpectExec(regexp.QuoteMeta(plan.query)).WithArgs("05", "05", "99").WillReturnResult(driver.RowsAffected(count))
		if rows, err := bll.UpdateWAPBookViewPurchaseSQL(context.Background(), source); err != nil || rows != count {
			t.Fatal("RMB count changed", rows, err)
		}
	}
	cause := &mysql.MySQLError{Number: 1264, Message: "Out of range value for column 'RMB' at row 1"}
	expectUserVisitWriteGuard(t, mock)
	expectPurchaseRMBGuard(mock, 0)
	mock.ExpectExec(regexp.QuoteMeta(plan.query)).WithArgs("05", "05", "99").WillReturnError(cause)
	_, err = bll.UpdateWAPBookViewPurchaseSQL(context.Background(), source)
	var overflow *WAPBookViewPurchaseRMBOverflow
	if !errors.As(err, &overflow) || !errors.Is(err, cause) || overflow.SQLNumber() != 8115 {
		t.Fatal("RMB native MONEY overflow mapping", err)
	}
	expectUserVisitWriteGuard(t, mock)
	expectPurchaseRMBGuard(mock, 1)
	if _, err := bll.UpdateWAPBookViewPurchaseSQL(context.Background(), source); !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
		t.Fatal("wider MySQL stored RMB silently admitted", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
