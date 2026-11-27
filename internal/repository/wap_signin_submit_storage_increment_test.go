package repository

import (
	"context"
	"errors"
	"math"
	"reflect"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const signinDoTodayFixtureSQL = "select ID AS id from wap_qiandao where YEAR(`date`)=CAST(? AS DECIMAL(38,0)) AND MONTH(`date`)=CAST(? AS DECIMAL(38,0)) AND DAY(`date`)=CAST(? AS DECIMAL(38,0)) AND userid=? limit 1"

func TestWAPSigninSubmitStorageIncrement(t *testing.T) {
	t.Run("saved-do-today-full-read-envelope", func(t *testing.T) {
		for _, state := range []string{"row", "empty", "null"} {
			db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
			if err != nil {
				t.Fatal(err)
			}
			b, err := NewWAPBLLRuntimeWithCommands(Users{}, db, nil).NewSigninBLL(legacy.TextFromString("kelinkWAP_Check"))
			if err != nil {
				t.Fatal(err)
			}
			o := signinPrefixFixtureOptions(t)
			var allocated *auth.WAPSigninModel
			clockCalls := 0
			clock := o.Now
			o.Now = func() (legacy.CLRDateTimeValue, error) { clockCalls++; return clock() }
			o.ModelCreated = func(model *auth.WAPSigninModel) { allocated = model }
			var command legacy.Text
			o.Read.Observe = func(e *auth.WAPSigninReadQueryEvent) error {
				if e.Stage == "execute-dataset" {
					if allocated == nil || allocated.ID != 0 {
						t.Fatal("DoToday model created after dataset")
					}
					command = e.Text
				}
				return nil
			}
			rows := sqlmock.NewRows([]string{"id"})
			if state == "row" {
				rows.AddRow(int64(math.MaxInt64))
			} else if state == "null" {
				rows.AddRow(nil)
			}
			mock.ExpectQuery(signinDoTodayFixtureSQL).WithArgs("2026", "11", "13", int64(math.MinInt64)).WillReturnRows(rows).RowsWillBeClosed()
			model, err := b.DoTodaySign(context.Background(), math.MinInt64, o)
			if state == "null" {
				if !errors.Is(err, legacy.ErrCLRFormat) || model != nil || allocated == nil || allocated.ID != 0 {
					t.Fatal("DoToday NULL turned into success", model, err)
				}
			} else if err != nil || state == "row" && (model == nil || model != allocated || model.ID != math.MaxInt64 || model.UserID != 0) || state == "empty" && model != nil {
				t.Fatal(state, model, err)
			}
			if clockCalls != 1 || command.String() != "select top 1 id from wap_qiandao  where year(date)= 2026  and month(date)= 11 and day(date)= 13 and userid=@userid " {
				t.Fatal("DoToday command/clock/site/order differs", command.String(), clockCalls)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
			mock.ExpectClose()
			if err := db.Close(); err != nil {
				t.Fatal(err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		}
	})
	t.Run("do-today-query-failure-keeps-created-model", func(t *testing.T) {
		db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		b, err := NewWAPBLLRuntimeWithCommands(Users{}, db, nil).NewSigninBLL(legacy.TextFromString("kelinkWAP_Check"))
		if err != nil {
			t.Fatal(err)
		}
		failed := errors.New("DoToday provider failed")
		mock.ExpectQuery(signinDoTodayFixtureSQL).WithArgs("2026", "11", "13", int64(1001)).WillReturnError(failed)
		o := signinPrefixFixtureOptions(t)
		var allocated *auth.WAPSigninModel
		o.ModelCreated = func(model *auth.WAPSigninModel) { allocated = model }
		if model, err := b.DoTodaySign(context.Background(), 1001, o); !errors.Is(err, failed) || model != nil || allocated == nil || allocated.ID != 0 {
			t.Fatal(model, err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("six-original-submit-write-plans", func(t *testing.T) {
		for _, c := range []struct {
			source, table, query string
			args                 []any
			insert               bool
		}{
			{"insert into [wap_qiandao](userid,content,date,siteid) values (1001,'mood','2026/11/9 12:34:12',1000)", "wap_qiandao", "INSERT INTO `wap_qiandao` (`userid`,`content`,`date`,`siteid`) VALUES(CAST(? AS DECIMAL(38,0)),?,?,CAST(? AS DECIMAL(38,0)))", []any{"1001", "mood", "2026-11-09 12:34:12", "1000"}, true},
			{"insert into [wap_qiandao_total](userid,Total,LastSigninTime,siteid) values (1001,1,'2026/11/9 12:34:12',1000)", "wap_qiandao_total", "INSERT INTO `wap_qiandao_total` (`userid`,`Total`,`LastSigninTime`,`siteid`) VALUES(CAST(? AS DECIMAL(38,0)),CAST(? AS DECIMAL(38,0)),?,CAST(? AS DECIMAL(38,0)))", []any{"1001", "1", "2026-11-09 12:34:12", "1000"}, true},
			{"insert into wap_message(siteid,userid,nickname,title,content,touserid,issystem)values(1000,1000,'s','t','c',1001,0)", "wap_message", "INSERT INTO `wap_message` (`siteid`,`userid`,`nickname`,`title`,`content`,`touserid`,`issystem`,`addtime`) VALUES(CAST(? AS DECIMAL(38,0)),CAST(? AS DECIMAL(38,0)),?,?,?,CAST(? AS DECIMAL(38,0)),CAST(? AS DECIMAL(38,0))," + visitSmallClockSQL("CURRENT_TIMESTAMP(6)") + ")", []any{"1000", "1000", "s", "t", "c", "1001", "0"}, true},
			{"update [user] set moneyname='old|43.gif'  where userid=1001", "user", "UPDATE `user` SET `moneyname`=? WHERE `userid`=CAST(? AS DECIMAL(38,0))", []any{"old|43.gif", "1001"}, false},
			{"update [wap_qiandao_total] set Total=Total+1 ,LastSigninTime='2026/11/9 12:34:12' where userid=1001", "wap_qiandao_total", "UPDATE `wap_qiandao_total` SET `Total`=CAST(`Total` AS DECIMAL(38,0))+1,`LastSigninTime`=? WHERE `userid`=CAST(? AS DECIMAL(38,0))", []any{"2026-11-09 12:34:12", "1001"}, false},
			{"update [user] set money=money+-8 ,expR=expR+3000  where userid=1001", "user", "UPDATE `user` SET `money`=CAST(`money` AS DECIMAL(38,0))+CAST(? AS DECIMAL(38,0)),`expR`=CAST(`expR` AS DECIMAL(38,0))+CAST(? AS DECIMAL(38,0)) WHERE `userid`=CAST(? AS DECIMAL(38,0))", []any{"-8", "3000", "1001"}, false},
		} {
			plan, err := planWAPSigninSubmitWrite(legacy.TextFromString(c.source))
			if err != nil || plan.table != c.table || plan.query != c.query || plan.insert != c.insert || !reflect.DeepEqual(plan.args, c.args) {
				t.Fatal(c.source, plan, err)
			}
		}
	})
	t.Run("no-new-site-filter-batch-or-write-shape", func(t *testing.T) {
		for _, source := range []string{
			"update [user] set moneyname='43.gif' where userid=1001 and siteid=1000",
			"update [wap_qiandao_total] set Total=Total+2,LastSigninTime='2026/11/9 12:34:12' where userid=1001",
			"insert into [wap_qiandao_total](userid,Total,LastSigninTime,siteid) values (1001,0,'2026/11/9 12:34:12',1000)",
			"update [user] set moneyname='43.gif' where userid=1001; delete from user",
		} {
			if _, err := planWAPSigninSubmitWrite(legacy.TextFromString(source)); err == nil {
				t.Fatal("unproved submit SQL admitted", source)
			}
		}
	})
}
