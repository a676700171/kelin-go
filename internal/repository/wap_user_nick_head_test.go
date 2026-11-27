package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

func TestWAPUserNickHeadIndependentRawCP936Leaves(t *testing.T) {
	for _, column := range []string{"nickname", "headimg"} {
		source := legacy.TextFromString("update [user] set " + column + "='a\\b\u4e2d\U0001f600' where siteid=1000 and userid=101")
		p, err := planWAPUserNickHead(source, column)
		if err != nil || p.query != "UPDATE `user` SET `"+column+"`=? WHERE `siteid`=1000 AND `userid`=101" || !reflect.DeepEqual(p.args, []any{"a\\b\u4e2d??"}) {
			t.Fatal(p, err)
		}
		for _, old := range []func(legacy.Text) (wapUserPersonalPlan, error){planWAPUserPassword} {
			if _, err := old(source); err == nil {
				t.Fatal("old password planner expanded")
			}
		}
		if _, err := planWAPVisitWrite(source); err == nil {
			t.Fatal("Visit grammar expanded")
		}
		for _, bad := range []string{
			source.String() + ";delete [user]",
			strings.Replace(source.String(), "siteid=1000", "siteid=01", 1),
			strings.Replace(source.String(), "userid=101", "userid=@userid", 1),
			"update [user] set " + column + "='a'b' where siteid=1000 and userid=101",
		} {
			if _, err := planWAPUserNickHead(legacy.TextFromString(bad), column); !errors.Is(err, ErrWAPUserPersonalWritePending) {
				t.Fatal(bad, err)
			}
		}
		p, err = planWAPUserNickHead(legacy.TextFromString("update [user] set "+column+"='a''b' where siteid=-4 and userid=101"), column)
		if err != nil || p.args[0] != "a'b" {
			t.Fatal(p, err)
		}
	}
	if _, err := planWAPUserNickHead(legacy.TextFromString("update [user] set headimg='"+strings.Repeat("x", 101)+"' where siteid=1000 and userid=101"), "headimg"); !errors.Is(err, ErrWAPUserPersonalWritePending) {
		t.Fatal(err)
	}
}

func TestWAPUserNickHeadSavedRawWriters(t *testing.T) {
	for _, column := range []string{"nickname", "headimg"} {
		c, mock := userVisitWriteTestConnection(t)
		decoy, unused := userVisitReadTestConnection(t)
		c.Users.DB = decoy.CommandDB
		b := &WAPUserBLL{dal: &wapUserDAL{connection: c}}
		source := legacy.TextFromString("update [user] set " + column + "='ke\\lin\u4e2d' where siteid=1000 and userid=101")
		p, err := planWAPUserNickHead(source, column)
		if err != nil {
			t.Fatal(err)
		}
		expectUserPersonalGuard(t, mock)
		mock.ExpectExec(regexp.QuoteMeta(p.query)).WithArgs(p.args[0].(driver.Value)).WillReturnResult(sqlmock.NewResult(0, 1))
		if column == "nickname" {
			err = b.UpdateSQLPersonalNickname(context.Background(), source)
		} else {
			err = b.UpdateSQLPersonalHead(context.Background(), source)
		}
		if err != nil {
			t.Fatal(err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
		if err := unused.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWAPUserNickHeadTypedNicknameLookupSavedAndNull(t *testing.T) {
	for _, tc := range []struct {
		input   legacy.Text
		rows    []string
		want    bool
		pending bool
	}{
		{legacy.TextFromString("OWN"), []string{"own"}, true, false},
		{legacy.TextFromString("\uff2b\uff45\uff4c\uff49\uff4e "), []string{"kelin"}, true, false},
		{legacy.TextFromString("missing"), []string{"own"}, false, false},
		{nil, []string{"own"}, false, false},
		{legacy.TextFromString("missing"), []string{"\u4e2d"}, false, true},
		{legacy.TextFromString("own"), []string{"\u4e2d", "own"}, true, false},
	} {
		c, mock := userVisitReadTestConnection(t)
		decoy, unused := userVisitReadTestConnection(t)
		c.Users.DB = decoy.CommandDB
		b := &WAPUserBLL{dal: &wapUserDAL{connection: c}}
		rows := sqlmock.NewRows([]string{"userid", "nickname"})
		for i, nick := range tc.rows {
			rows.AddRow(i+101, nick)
		}
		mock.ExpectQuery(regexp.QuoteMeta(wapUserNicknameLookupSQL)).WithArgs(int64(1000)).WillReturnRows(rows)
		got, err := b.HasExistPersonalNickname(context.Background(), legacy.TextFromString("1000"), tc.input)
		if got != tc.want || (tc.pending && !errors.Is(err, ErrWAPUserPersonalWritePending)) || (!tc.pending && err != nil) {
			t.Fatal(tc, got, err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
		if err := unused.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWAPUserNickHeadLookupOpensBeforeTypedCoercion(t *testing.T) {
	opens := 0
	failure := errors.New("open failure")
	pool := orderWriteProbePool(t, func(ctx context.Context) (driver.Conn, error) {
		opens++
		if _, ok := ctx.Deadline(); ok {
			t.Fatal("command timeout before open")
		}
		return nil, failure
	})
	b := &WAPUserBLL{dal: &wapUserDAL{connection: &WAPBLLConnection{CommandDB: pool}}}
	if _, err := b.HasExistPersonalNickname(context.Background(), legacy.TextFromString("not a number"), legacy.Text{0xd800}); !errors.Is(err, failure) || opens != 1 {
		t.Fatal(err, opens)
	}
}
