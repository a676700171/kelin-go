package repository

// Pure/mock regression source only; not a live SQL or HTTP acceptance.

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func expectLogoutFcountGuardCandidate(t *testing.T, mock sqlmock.Sqlmock) {
	t.Helper()
	mock.ExpectQuery(regexp.QuoteMeta(bbsUpdateSessionSQL)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles", "packet"}).AddRow("STRICT_ALL_TABLES", "+08:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE", 65536))
	expectFcountVisitWriteDDL(mock, fcountVisitWriteWitness(t))
	expectFcountVisitWriteGrant(mock, "GRANT TRIGGER ON `kelin`.`fcount` TO `fixture`@`localhost`")
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='fcount'")).WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(0))
}

func TestWAPLogoutWriteCandidate20261107(t *testing.T) {
	t.Run("userid-only-shapes", func(t *testing.T) {
		for _, user := range []string{"-9223372036854775808", "-1", "0", "23", "9223372036854775807"} {
			for _, head := range []string{"delete from [fcount] where userid=", "update [user] set SidTimeOut=null where userid="} {
				source := legacy.TextFromString(head + user)
				p, err := planWAPLogoutWriteCandidate(source)
				if err != nil || !reflect.DeepEqual(p.args, []any{user}) || strings.Contains(strings.ToLower(p.query), "siteid") || strings.Contains(strings.ToLower(p.query), "fuserid") || strings.Contains(strings.ToLower(p.query), "fip") || !strings.HasSuffix(p.query, "WHERE `userid`=CAST(? AS DECIMAL(38,0))") {
					t.Fatal("original userid-only shape changed", p, err)
				}
				if _, err := planWAPVisitWrite(source); err == nil {
					t.Fatal("Logout widened Visit grammar")
				}
			}
		}
		for _, source := range []string{"delete from [fcount] where userid=23 and fuserid=1000", "update [user] set SidTimeOut=null where siteid=1000 and userid=23", "update [user] set password=null where userid=23", "delete from [user] where userid=23", "delete from [fcount] where userid=01", "delete from [fcount] where userid=23;delete from user", "delete from [fcount] where userid='23'", "delete from [fcount] where userid=9223372036854775808"} {
			if _, err := planWAPLogoutWriteCandidate(legacy.TextFromString(source)); !errors.Is(err, auth.ErrWAPLogoutPending) {
				t.Fatal("unproved logout domain admitted", source, err)
			}
		}
	})
	for stage := 0; stage <= 2; stage++ {
		t.Run(fmt.Sprintf("original-independent-stage-%d", stage), func(t *testing.T) {
			c, mock := userVisitWriteTestConnection(t)
			decoy, unused := userVisitReadTestConnection(t)
			c.Users.DB = decoy.CommandDB
			c.userVisitWriteFoundRows = false
			s, _ := auth.NewWAPLogoutState()
			s.UserID, s.SiteID, s.HTTPStart, s.SID2 = legacy.TextFromString("23"), legacy.TextFromString("2000"), legacy.TextFromString("http://wap.site.test/"), legacy.TextFromString("nextsid")
			statics := &auth.WAPLogoutStaticValues{Connection: c}
			failure := errors.New("pure mock SQL failure")
			expectLogoutFcountGuardCandidate(t, mock)
			first := mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `fcount` WHERE `userid`=CAST(? AS DECIMAL(38,0))")).WithArgs("23")
			if stage == 1 {
				first.WillReturnError(failure)
			} else {
				first.WillReturnResult(sqlmock.NewErrorResult(errors.New("void result must not be inspected")))
			}
			if stage != 1 {
				expectUserPersonalGuard(t, mock)
				second := mock.ExpectExec(regexp.QuoteMeta("UPDATE `user` SET `SidTimeOut`=NULL WHERE `userid`=CAST(? AS DECIMAL(38,0))")).WithArgs("23")
				if stage == 2 {
					second.WillReturnError(failure)
				} else {
					second.WillReturnResult(sqlmock.NewErrorResult(errors.New("no-op/zero-match count discarded")))
				}
			}
			var order []string
			err := auth.LoadWAPLogoutPage(s, auth.WAPLogoutPageSteps{
				Static: statics,
				IsLogin: func(user, back legacy.Text) error {
					if user.String() != "23" || back.String() != "waplogout.aspx?siteid=2000" {
						t.Fatal("original login guard changed")
					}
					order = append(order, "login")
					return nil
				},
				RequestValue: func(name legacy.Text) (legacy.Text, error) {
					if name.String() != "isGO" {
						t.Fatal(name)
					}
					order = append(order, "request")
					return legacy.TextFromString("OK"), nil
				},
				ExecuteNonQuery: func(owner any, command int32, source legacy.Text) error {
					if owner != c || command != 1 {
						t.Fatal("static saved owner/command changed")
					}
					order = append(order, source.String())
					return owner.(*WAPBLLConnection).ExecuteWAPLogoutNonQueryCandidate(context.Background(), command, source)
				},
				HTTPHost: func() (legacy.Text, error) {
					order = append(order, "host")
					return legacy.TextFromString("wap.site.test"), nil
				},
				SetCookieValue: func(name, value legacy.Text) error {
					if name.String() != "sidwap" || value.String() != "" {
						t.Fatal("cookie changed")
					}
					order = append(order, "cookie")
					return nil
				},
				SetSessionText: func(name, value legacy.Text) error {
					if name.String() != "sid1" || value.String() != "" {
						t.Fatal("session changed")
					}
					order = append(order, "session")
					return nil
				},
				Redirect: func(target legacy.Text) error {
					if target.String() != "http://wap.site.test/wapindex.aspx?siteid=2000&sid=nextsid" {
						t.Fatal("SID2 redirect changed")
					}
					order = append(order, "redirect")
					return nil
				},
			})
			want := []string{"login", "request", "delete from [fcount] where userid=23"}
			if stage != 1 {
				want = append(want, "update [user] set SidTimeOut=null where userid=23")
			}
			if stage == 0 {
				want = append(want, "host", "cookie", "session", "redirect")
			}
			if !reflect.DeepEqual(order, want) || stage == 0 && err != nil || stage > 0 && !errors.Is(err, failure) {
				t.Fatal("original independent failure prefix or cookie/session order changed", order, err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
			if err := unused.ExpectationsWereMet(); err != nil {
				t.Fatal("borrowed Users/global pool", err)
			}
		})
	}
	t.Run("open-before-120s-and-planning", func(t *testing.T) {
		opens := 0
		failure := errors.New("pure Connection.Open failure")
		pool := orderWriteProbePool(t, func(ctx context.Context) (driver.Conn, error) {
			opens++
			if _, ok := ctx.Deadline(); ok {
				t.Fatal("120s command deadline started before Open")
			}
			return nil, failure
		})
		c := &WAPBLLConnection{CommandDB: pool}
		if err := c.ExecuteWAPLogoutNonQueryCandidate(context.Background(), 1, nil); !errors.Is(err, failure) || opens != 1 {
			t.Fatal("original Open precedence changed", err, opens)
		}
		if err := (*WAPBLLConnection)(nil).ExecuteWAPLogoutNonQueryCandidate(context.Background(), 1, nil); !errors.Is(err, auth.ErrWAPLogoutPending) {
			t.Fatal("missing saved owner admitted", err)
		}
	})
	t.Run("profile-refuses-business-write", func(t *testing.T) {
		c, mock := userVisitWriteTestConnection(t)
		mock.ExpectQuery(regexp.QuoteMeta(bbsUpdateSessionSQL)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles", "packet"}).AddRow("STRICT_ALL_TABLES", "+08:00", 0, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE", 65536))
		if err := c.ExecuteWAPLogoutNonQueryCandidate(context.Background(), 1, legacy.TextFromString("delete from [fcount] where userid=23")); !errors.Is(err, auth.ErrWAPLogoutPending) {
			t.Fatal("transaction profile admitted", err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})
}
