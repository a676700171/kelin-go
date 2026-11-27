package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"math"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func expectLinkAdminDelSession(mock sqlmock.Sqlmock, values []driver.Value) {
	mock.ExpectQuery(regexp.QuoteMeta(linkViewWriteSessionSQL)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles", "packet"}).AddRow(values...))
}

func linkAdminDelSession() []driver.Value {
	return []driver.Value{"STRICT_TRANS_TABLES", "+08:00", int64(1), "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE", int64(67108864)}
}

func expectLinkAdminDelGuard(mock sqlmock.Sqlmock) {
	expectLinkAdminDelSession(mock, linkAdminDelSession())
	expectLinkBLLMetadata(mock, linkAddDDL, "GRANT TRIGGER ON `kelin`.`wap_link` TO `fixture`@`localhost`", 0)
}

func TestWAPLinkAdminDelRepositoryIncrement(t *testing.T) {
	t.Run("saved-owner-id-site-order-zero-and-one-are-success", func(t *testing.T) {
		for _, affected := range []int64{0, 1} {
			c, mock := userVisitReadTestConnection(t)
			decoy, _ := userVisitReadTestConnection(t)
			runtime := &WAPBLLRuntime{Resolve: func(instance legacy.Text) (*WAPBLLConnection, error) {
				if instance.String() == "saved" {
					return c, nil
				}
				return decoy, nil
			}}
			b, err := runtime.NewLinkBLL(legacy.TextFromString("saved"))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := runtime.NewLinkBLL(legacy.TextFromString("later")); err != nil {
				t.Fatal(err)
			}
			expectLinkAdminDelGuard(mock)
			mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `wap_link` WHERE `id`=? AND `userid`=?")).WithArgs(int64(9201), int64(1000)).WillReturnResult(sqlmock.NewResult(0, affected))
			if err := b.Delete(context.Background(), 1000, 9201); err != nil {
				t.Fatal(affected, err)
			}
		}
	})
	t.Run("signed-bigint-extremes-no-class-limit-or-transaction", func(t *testing.T) {
		c, mock := userVisitReadTestConnection(t)
		expectLinkAdminDelGuard(mock)
		mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `wap_link` WHERE `id`=? AND `userid`=?")).WithArgs(int64(math.MaxInt64), int64(math.MinInt64)).WillReturnResult(sqlmock.NewResult(0, 0))
		if err := (&WAPLinkBLL{connection: c}).Delete(context.Background(), math.MinInt64, math.MaxInt64); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("null-owner-and-missing-pool-stay-distinct", func(t *testing.T) {
		var nilBLL *WAPLinkBLL
		if err := nilBLL.Delete(context.Background(), 1, 2); err != legacy.ErrCLRNullString {
			t.Fatal(err)
		}
		for _, b := range []*WAPLinkBLL{{}, {connection: &WAPBLLConnection{}}} {
			if err := b.Delete(context.Background(), 1, 2); !errors.Is(err, auth.ErrWAPLinkPending) {
				t.Fatal(err)
			}
		}
	})
	t.Run("open-error-before-metadata-and-execution", func(t *testing.T) {
		b := &WAPLinkBLL{connection: &WAPBLLConnection{CommandDB: linkBLLFailOpenDB(t)}}
		before := userVisitReadOpenCalls.Load()
		if err := b.Delete(context.Background(), 1000, 9201); err != userVisitReadOpenFailure || userVisitReadOpenCalls.Load() != before+1 {
			t.Fatal(err)
		}
	})
	t.Run("session-rejected-before-delete", func(t *testing.T) {
		for _, index := range []int{0, 1, 2, 3, 4, 5, 7, 8} {
			c, mock := userVisitReadTestConnection(t)
			values := linkAdminDelSession()
			switch index {
			case 0:
				values[index] = ""
			case 1:
				values[index] = "+00:00"
			case 2:
				values[index] = int64(0)
			case 3, 4, 5:
				values[index] = "latin1"
			case 7:
				values[index] = "role"
			case 8:
				values[index] = int64(4096)
			}
			expectLinkAdminDelSession(mock, values)
			if err := (&WAPLinkBLL{connection: c}).Delete(context.Background(), 1000, 9201); !errors.Is(err, auth.ErrWAPLinkPending) {
				t.Fatal(index, err)
			}
		}
	})
	t.Run("ddl-and-trigger-rejection-before-delete", func(t *testing.T) {
		for _, stage := range []string{"ddl", "trigger"} {
			c, mock := userVisitReadTestConnection(t)
			expectLinkAdminDelSession(mock, linkAdminDelSession())
			if stage == "ddl" {
				expectLinkBLLMetadata(mock, "CREATE TABLE `wap_link` (`id` bigint)", "", -1)
			} else {
				expectLinkBLLMetadata(mock, linkAddDDL, "GRANT TRIGGER ON `kelin`.`wap_link` TO `fixture`@`localhost`", 1)
			}
			if err := (&WAPLinkBLL{connection: c}).Delete(context.Background(), 1000, 9201); err == nil {
				t.Fatal(stage)
			}
		}
	})
	t.Run("native-execution-and-result-errors-propagate", func(t *testing.T) {
		for _, stage := range []string{"exec", "result"} {
			c, mock := userVisitReadTestConnection(t)
			expectLinkAdminDelGuard(mock)
			failure := errors.New(stage)
			exec := mock.ExpectExec(regexp.QuoteMeta(linkAdminDeleteSQL)).WithArgs(int64(9201), int64(1000))
			if stage == "exec" {
				exec.WillReturnError(failure)
			} else {
				exec.WillReturnResult(sqlmock.NewErrorResult(failure))
			}
			if err := (&WAPLinkBLL{connection: c}).Delete(context.Background(), 1000, 9201); err != failure {
				t.Fatal(stage, err)
			}
		}
	})
	t.Run("unproved-non-int32-affected-domain-is-pending", func(t *testing.T) {
		for _, n := range []int64{-1, math.MaxInt32 + 1} {
			c, mock := userVisitReadTestConnection(t)
			expectLinkAdminDelGuard(mock)
			mock.ExpectExec(regexp.QuoteMeta(linkAdminDeleteSQL)).WithArgs(int64(9201), int64(1000)).WillReturnResult(sqlmock.NewResult(0, n))
			if err := (&WAPLinkBLL{connection: c}).Delete(context.Background(), 1000, 9201); !errors.Is(err, auth.ErrWAPLinkPending) {
				t.Fatal(n, err)
			}
		}
	})
}
