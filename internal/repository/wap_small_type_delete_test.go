package repository

import (
	"context"
	"errors"
	"math"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func smallTypeDeleteText(site, id string) legacy.Text {
	return legacy.TextFromString("delete  from wap2_smallType where siteid=" + site + " and systype='card' and id=" + id)
}

func TestWAPSmallTypeDeleteCanonicalSourceAndAtomicComparisonShape(t *testing.T) {
	args, err := planSmallTypeDelete(smallTypeDeleteText("-9223372036854775808", "9223372036854775807"))
	if err != nil || !reflect.DeepEqual(args, []any{int64(math.MinInt64), int64(math.MaxInt64), smallTypeDeleteDomain}) {
		t.Fatal(args, err)
	}
	for _, raw := range []string{"+1", "01", "-0", "1.0", "1;delete from user", "9223372036854775808"} {
		if _, err := planSmallTypeDelete(smallTypeDeleteText(raw, "1")); !errors.Is(err, auth.ErrWAPSmallTypeListPending) {
			t.Fatal(raw, err)
		}
	}
	for _, text := range []string{"delete from wap2_smallType where siteid=1 and systype='card' and id=2", "delete  from wap2_smallType where siteid=1 and systype='CARD' and id=2", "delete  from wap2_smallType where siteid=1 and id=2", "delete  from wap2_smallType where maker=1 and systype='card' and id=2"} {
		if _, err := planSmallTypeDelete(legacy.TextFromString(text)); !errors.Is(err, auth.ErrWAPSmallTypeListPending) {
			t.Fatal(text, err)
		}
	}
	if strings.Count(smallTypeDeleteQuery, "?") != 3 || !strings.HasPrefix(smallTypeDeleteQuery, "DELETE FROM `wap2_smalltype` WHERE `siteid`=? AND `id`=? AND (CASE ") || !strings.Contains(smallTypeDeleteQuery, "ELSE JSON_EXTRACT(CONCAT('unproved-smallType:'") || !strings.HasSuffix(smallTypeDeleteDomain, `\z`) || strings.Contains(smallTypeDeleteQuery, "SELECT") {
		t.Fatal("atomic comparison/no prior lookup/end-anchor shape changed", smallTypeDeleteQuery)
	}
}

func TestWAPSmallTypeDeleteSavedMainBLLAndInt32Result(t *testing.T) {
	for _, count := range []int64{0, 1, -1, math.MaxInt32} {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		smallTypeModExpectSession(mock, "STRICT_TRANS_TABLES,NO_BACKSLASH_ESCAPES", 67108864)
		smallTypeAddExpectMetadata(t, mock, "GRANT DELETE, TRIGGER ON `kelin`.`wap2_smalltype` TO `kelin`@`localhost`", 0)
		mock.ExpectExec(regexp.QuoteMeta(smallTypeDeleteQuery)).WithArgs(int64(1000), int64(2147483648), smallTypeDeleteDomain).WillReturnResult(sqlmock.NewResult(0, count))
		owner, calls := &WAPBLLConnection{CommandDB: db}, 0
		runtime := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { calls++; return owner, nil }}
		b, err := runtime.NewUserBLL(legacy.TextFromString("saved-smallType-delete"))
		if err != nil {
			t.Fatal(err)
		}
		runtime.Resolve = func(legacy.Text) (*WAPBLLConnection, error) { t.Fatal("re-resolved MainBll"); return nil, nil }
		got, err := b.UpdateSQLSmallTypeDelete(context.Background(), smallTypeDeleteText("1000", "2147483648"))
		if err != nil || got != count || calls != 1 {
			t.Fatal(got, count, err, calls)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWAPSmallTypeDeleteGuardPreventsCommand(t *testing.T) {
	for _, bad := range []string{"mode", "packet", "ddl", "visibility", "trigger"} {
		t.Run(bad, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			mode, packet := "STRICT_TRANS_TABLES", int64(67108864)
			if bad == "mode" {
				mode = "NO_BACKSLASH_ESCAPES"
			}
			if bad == "packet" {
				packet = 4096
			}
			smallTypeModExpectSession(mock, mode, packet)
			if bad == "ddl" {
				mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `wap2_smalltype`")).WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow("wap2_smalltype", "unproved"))
			} else if bad != "mode" && bad != "packet" {
				grant, triggers := "GRANT DELETE, TRIGGER ON `kelin`.`wap2_smalltype` TO `kelin`@`localhost`", int64(0)
				if bad == "visibility" {
					grant = "GRANT DELETE ON `kelin`.`wap2_smalltype` TO `kelin`@`localhost`"
				}
				if bad == "trigger" {
					triggers = 1
				}
				smallTypeAddExpectMetadata(t, mock, grant, triggers)
			}
			_, err = (&WAPBLLConnection{CommandDB: db}).executeWAPSmallTypeDelete(context.Background(), smallTypeDeleteText("1000", "102"))
			if !errors.Is(err, auth.ErrWAPSmallTypeListPending) {
				t.Fatal(bad, err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestWAPSmallTypeDeleteOpenAndOriginalEmptyCommandBoundaries(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	c := &WAPBLLConnection{CommandDB: db}
	if got, err := c.executeWAPSmallTypeDelete(context.Background(), legacy.TextFromString(" ")); err != nil || got != -1 {
		t.Fatal(got, err)
	}
	var empty *WAPUserVisitEmptyCommand
	if _, err := c.executeWAPSmallTypeDelete(context.Background(), nil); !errors.As(err, &empty) {
		t.Fatal(err)
	}
	if _, err := c.executeWAPSmallTypeDelete(context.Background(), legacy.TextFromString("unproved")); !errors.Is(err, auth.ErrWAPSmallTypeListPending) {
		t.Fatal(err)
	}
	_ = db.Close()
	if _, err := c.executeWAPSmallTypeDelete(context.Background(), nil); err == nil || errors.As(err, &empty) || errors.Is(err, auth.ErrWAPSmallTypeListPending) {
		t.Fatal("Open must precede command domain", err)
	}
	if _, err := (*WAPUserBLL)(nil).UpdateSQLSmallTypeDelete(context.Background(), nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
	if _, err := (&WAPUserBLL{}).UpdateSQLSmallTypeDelete(context.Background(), nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
	if _, err := (&WAPUserBLL{dal: &wapUserDAL{}}).UpdateSQLSmallTypeDelete(context.Background(), nil); !errors.Is(err, auth.ErrWAPSmallTypeListPending) {
		t.Fatal(err)
	}
}

func TestWAPSmallTypeDeleteNativeAndPostCommandErrorsRetained(t *testing.T) {
	for _, kind := range []string{"unproved-collation", "permission", "native", "count-error", "count-overflow"} {
		t.Run(kind, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			smallTypeModExpectSession(mock, "STRICT_TRANS_TABLES", 67108864)
			smallTypeAddExpectMetadata(t, mock, "GRANT ALL PRIVILEGES ON *.* TO `root`@`localhost`", 0)
			expect := mock.ExpectExec(regexp.QuoteMeta(smallTypeDeleteQuery))
			failure := errors.New("observed native failure")
			switch kind {
			case "unproved-collation":
				failure = &mysql.MySQLError{Number: 3141, Message: "Invalid JSON text"}
				expect.WillReturnError(failure)
			case "permission":
				failure = &mysql.MySQLError{Number: 1142, Message: "DELETE command denied"}
				expect.WillReturnError(failure)
			case "native":
				expect.WillReturnError(failure)
			case "count-error":
				expect.WillReturnResult(sqlmock.NewErrorResult(failure))
			case "count-overflow":
				expect.WillReturnResult(sqlmock.NewResult(0, math.MaxInt32+1))
			}
			_, err = (&WAPBLLConnection{CommandDB: db}).executeWAPSmallTypeDelete(context.Background(), smallTypeDeleteText("1000", "102"))
			if kind == "count-overflow" {
				if !errors.Is(err, auth.ErrWAPSmallTypeListPending) {
					t.Fatal(err)
				}
			} else if !errors.Is(err, failure) || (kind == "unproved-collation" && !errors.Is(err, auth.ErrWAPSmallTypeListPending)) {
				t.Fatal(kind, err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
