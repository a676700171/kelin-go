package repository

import (
	"context"
	"errors"
	"math"
	"regexp"
	"strconv"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

func TestWAPLinkAdminDel00StorageWriteIncrement(t *testing.T) {
	x := legacy.TextFromString
	t.Run("canonical-parsed-int64-id-only-plan", func(t *testing.T) {
		for _, id := range []int64{0, -1, math.MinInt64, math.MaxInt64} {
			got, err := planWAPLinkAdminDel00Write(x("delete from wap_link where id=" + strconv.FormatInt(id, 10)))
			if err != nil || got != id {
				t.Fatal(got, err)
			}
		}
		for _, raw := range []string{"", "delete from wap_link where id=", "delete from wap_link where id=01", "delete from wap_link where id=+1", "delete from wap_link where id=-0", "delete from wap_link where id=9223372036854775808", "delete from wap_link where id=1 and userid=1000", "delete from wap_link where id=1;"} {
			if _, err := planWAPLinkAdminDel00Write(x(raw)); !errors.Is(err, ErrWAPLinkAdminDel00WritePending) {
				t.Fatal(raw, err)
			}
		}
	})
	t.Run("saved-main-dal-owner-zero-one-no-site-predicate", func(t *testing.T) {
		for _, count := range []int64{0, 1} {
			c, mock := userVisitReadTestConnection(t)
			b := &WAPUserBLL{dal: &wapUserDAL{connection: c}}
			expectLinkAdminDelGuard(mock)
			mock.ExpectExec(regexp.QuoteMeta(linkAdminDel00SQL)).WithArgs(int64(-9201)).WillReturnResult(sqlmock.NewResult(0, count))
			got, err := b.UpdateWAPLinkAdminDel00SQL(context.Background(), x("delete from wap_link where id=-9201"))
			if err != nil || got != count {
				t.Fatal(got, err)
			}
		}
	})
	t.Run("saved-null-owner-and-open-before-plan", func(t *testing.T) {
		var b *WAPUserBLL
		if _, err := b.UpdateWAPLinkAdminDel00SQL(context.Background(), nil); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
		if _, err := (&WAPUserBLL{}).UpdateWAPLinkAdminDel00SQL(context.Background(), nil); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
		c := &WAPBLLConnection{CommandDB: linkBLLFailOpenDB(t)}
		before := userVisitReadOpenCalls.Load()
		if _, err := c.ExecuteWAPLinkAdminDel00Query(context.Background(), x("not a command")); err != userVisitReadOpenFailure || userVisitReadOpenCalls.Load() != before+1 {
			t.Fatal(err)
		}
	})
	t.Run("empty-and-single-space-native-command-boundaries", func(t *testing.T) {
		c, _ := userVisitReadTestConnection(t)
		for _, raw := range []legacy.Text{nil, x("")} {
			var native *WAPUserVisitEmptyCommand
			if _, err := c.ExecuteWAPLinkAdminDel00Query(context.Background(), raw); !errors.As(err, &native) {
				t.Fatal(err)
			}
		}
		if got, err := c.ExecuteWAPLinkAdminDel00Query(context.Background(), x(" ")); got != -1 || err != nil {
			t.Fatal(got, err)
		}
	})
	t.Run("metadata-and-session-failure-before-delete", func(t *testing.T) {
		for _, stage := range []string{"mode", "ddl", "trigger"} {
			c, mock := userVisitReadTestConnection(t)
			values := linkAdminDelSession()
			if stage == "mode" {
				values[0] = ""
			}
			expectLinkAdminDelSession(mock, values)
			if stage == "ddl" {
				expectLinkBLLMetadata(mock, "CREATE TABLE `wap_link` (`id` bigint)", "", -1)
			} else if stage == "trigger" {
				expectLinkBLLMetadata(mock, linkAddDDL, "GRANT TRIGGER ON `kelin`.`wap_link` TO `fixture`@`localhost`", 1)
			}
			if _, err := c.ExecuteWAPLinkAdminDel00Query(context.Background(), x("delete from wap_link where id=9201")); err == nil {
				t.Fatal(stage)
			}
		}
	})
	t.Run("exec-result-and-post-delete-int32-error", func(t *testing.T) {
		for _, stage := range []string{"exec", "result", "overflow"} {
			c, mock := userVisitReadTestConnection(t)
			expectLinkAdminDelGuard(mock)
			failure := errors.New(stage)
			exec := mock.ExpectExec(regexp.QuoteMeta(linkAdminDel00SQL)).WithArgs(int64(9201))
			switch stage {
			case "exec":
				exec.WillReturnError(failure)
			case "result":
				exec.WillReturnResult(sqlmock.NewErrorResult(failure))
			case "overflow":
				exec.WillReturnResult(sqlmock.NewResult(0, math.MaxInt32+1))
			}
			_, err := c.ExecuteWAPLinkAdminDel00Query(context.Background(), x("delete from wap_link where id=9201"))
			if stage == "overflow" {
				if !errors.Is(err, ErrWAPLinkAdminDel00WritePending) {
					t.Fatal(err)
				}
			} else if err != failure {
				t.Fatal(err)
			}
		}
	})
}
