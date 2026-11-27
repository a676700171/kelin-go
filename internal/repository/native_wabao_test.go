package repository

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func nativeWaBaoMock(t *testing.T) (NativeWaBaoRepository, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		db.Close()
	})
	return NativeWaBaoRepository{DB: db}, mock
}

func TestNativeWaBaoSQLIndependentInsertAndIdentityOverflow(t *testing.T) {
	for _, id := range []int64{10, 1 << 31} {
		t.Run(string(rune(id%26+'a')), func(t *testing.T) {
			store, mock := nativeWaBaoMock(t)
			when := time.Date(2026, 11, 19, 12, 0, 0, 0, legacy.Shanghai())
			date, err := nativeWaBaoDateArg(when)
			if err != nil {
				t.Fatal(err)
			}
			row := auth.NativeWaBaoBet{SiteID: 1000, BookID: 7, Year: "2026", Period: 1001, UserID: 1002, Nickname: "member", Type: 2, Content: ",9,10", Num: 2, BetTime: when, BetMoney: 100}
			query := "INSERT INTO `wap2_games_wabao_bet` (siteid,bookid,years,peroid,userid,nickname,types,types_content,num,betTime,betMoney,GetMoney,state,attribute,HangBiaoShi) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)"
			// No Begin/Commit expectation: each original write must execute alone.
			mock.ExpectExec(query).WithArgs(int64(1000), int64(7), "2026", int64(1001), int64(1002), "member", int64(2), ",9,10", int64(2), date, int64(100), int64(0), int64(0), int64(0), int64(0)).WillReturnResult(sqlmock.NewResult(id, 1))
			err = store.AddBet(context.Background(), &row)
			if id <= math.MaxInt32 {
				if err != nil || row.ID != id {
					t.Fatal(row, err)
				}
			} else {
				var failure *auth.NativeWaBaoCommandFailure
				if !errors.As(err, &failure) || !failure.CommandCommitted || !errors.Is(err, legacy.ErrCLROverflow) {
					t.Fatal(err)
				}
			}
		})
	}
	store, _ := nativeWaBaoMock(t)
	row := auth.NativeWaBaoBet{Type: 1 << 31, BetTime: time.Now()}
	if err := store.AddBet(context.Background(), &row); !errors.Is(err, legacy.ErrCLROverflow) {
		t.Fatal(err)
	}
}

func TestNativeWaBaoSQLNullAndMissingMappings(t *testing.T) {
	store, mock := nativeWaBaoMock(t)
	query := "SELECT " + nativeWaBaoConfigColumns + " FROM `wap2_games_config` WHERE gameen='waBao' AND siteid=? LIMIT 1"
	mock.ExpectQuery(query).WithArgs(int64(1000)).WillReturnRows(sqlmock.NewRows(strings.Split(nativeWaBaoConfigColumns, ",")))
	if row, err := store.Config(context.Background(), 1000); err != nil || row != nil {
		t.Fatal(row, err)
	}
	mock.ExpectQuery(query).WithArgs(int64(1000)).WillReturnRows(sqlmock.NewRows(strings.Split(nativeWaBaoConfigColumns, ",")).AddRow(1, 1000, nil, nil, nil, nil, nil, nil, nil, nil))
	row, err := store.Config(context.Background(), 1000)
	if err != nil || row.ID != 1 || row.Config != "" || row.TodayTimes != 0 || row.TodayMoney != 0 || row.UpdateTime.Year() != 1 || row.AddTime.Year() != 1 {
		t.Fatal(row, err)
	}
	mock.ExpectQuery("SELECT SUM(betMoney*num) FROM `wap2_games_wabao_bet` WHERE siteid=?").WithArgs(int64(1000)).WillReturnRows(sqlmock.NewRows([]string{"sum"}).AddRow(nil))
	if got, err := store.BetTotal(context.Background(), auth.NativeWaBaoFilter{SiteID: 1000}); err != nil || got != 0 {
		t.Fatal(got, err)
	}
	if _, err := nativeWaBaoInteger(sql.NullString{String: "9223372036854775808", Valid: true}); err == nil {
		t.Fatal("overflow accepted")
	}
	mock.ExpectQuery("SELECT COUNT(*) FROM `wap2_games_wabao_bet` WHERE siteid=?").WithArgs(int64(1000)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(1 << 31)))
	if _, err := store.CountBets(context.Background(), auth.NativeWaBaoFilter{SiteID: 1000}); !errors.Is(err, legacy.ErrCLROverflow) {
		t.Fatal("original Int32 count overflow lost", err)
	}
}

func TestNativeWaBaoSQLPagingOriginalNestedTopAndWinnerTie(t *testing.T) {
	for _, tc := range []struct{ total, size, page, first, last int64 }{{25, 10, 3, 30, 5}, {0, 10, 0, 0, 10}, {101, 100, 2, 200, 1}} {
		q, args, err := nativeWaBaoWindow("wap2_games_wabao_win_view", "siteid,types,num,attribute,idname,nickname,HangBiaoShi", "siteid=?", "attribute", auth.NativeWaBaoListWindow{Total: tc.total, Size: tc.size, Page: tc.page}, true)
		if err != nil || !reflect.DeepEqual(args, []any{int32(tc.first), int32(tc.last)}) || strings.Count(q, "ORDER BY attribute DESC,HangBiaoShi ASC") != 2 || strings.Count(q, "ORDER BY attribute ASC,HangBiaoShi DESC") != 1 || strings.Contains(q, "OFFSET") {
			t.Fatal(q, args, err)
		}
	}
	if _, _, err := nativeWaBaoWindow("table", "*", "siteid=?", "id", auth.NativeWaBaoListWindow{Total: 1 << 31, Size: 10, Page: 1}, true); !errors.Is(err, legacy.ErrCLROverflow) {
		t.Fatal(err)
	}
	store, mock := nativeWaBaoMock(t)
	kind := int64(14)
	filter := auth.NativeWaBaoFilter{SiteID: 1000, Type: &kind}
	w := auth.NativeWaBaoListWindow{Total: 30, Size: 10, Page: 2}
	q, _, err := nativeWaBaoWindow("wap2_games_wabao_win_view", "siteid,types,num,attribute,idname,nickname,HangBiaoShi", "siteid=? AND types=?", "attribute", w, true)
	if err != nil {
		t.Fatal(err)
	}
	mock.ExpectQuery(q).WithArgs(int64(1000), int64(14), int32(20), int32(10)).WillReturnRows(sqlmock.NewRows([]string{"siteid", "types", "num", "attribute", "idname", "nickname", "HangBiaoShi"}).AddRow(1000, 14, 11, 3, "color", "winner", 77))
	rows, err := store.Winners(context.Background(), filter, w)
	if err != nil || len(rows) != 1 || rows[0].Num != 11 || rows[0].Attribute != 3 || rows[0].HangBiaoShi != 77 {
		t.Fatal(rows, err)
	}
}

func TestNativeWaBaoSQLRebateTopZeroAndNullQuery(t *testing.T) {
	for _, top := range []int{0, 2} {
		store, mock := nativeWaBaoMock(t)
		query := "SELECT " + nativeWaBaoRankColumns + " FROM `wap2_games_rank` WHERE siteid=? AND gameen='waBao' AND rankMoney<0"
		if top != 0 {
			query += " LIMIT ?"
			mock.ExpectQuery(query).WithArgs(int64(1000), top).WillReturnRows(sqlmock.NewRows(strings.Split(nativeWaBaoRankColumns, ",")))
		} else {
			mock.ExpectQuery(query).WithArgs(int64(1000)).WillReturnRows(sqlmock.NewRows(strings.Split(nativeWaBaoRankColumns, ",")))
		}
		if strings.Contains(query, "ORDER BY") {
			t.Fatal("rebate sorting changed")
		}
		rows, err := store.Ranks(context.Background(), 1000, "2", nil, top)
		if err != nil || rows != nil {
			t.Fatal(rows, err)
		}
	}
	store, mock := nativeWaBaoMock(t)
	failure := errors.New("query failed")
	mock.ExpectQuery("SELECT " + nativeWaBaoRankColumns + " FROM `wap2_games_rank` WHERE siteid=? AND gameen='waBao' AND rankMoney>0").WithArgs(int64(1000)).WillReturnError(failure)
	if rows, err := store.Ranks(context.Background(), 1000, "1", nil, 0); rows != nil || !errors.Is(err, failure) {
		t.Fatal(rows, err)
	}
}

func TestNativeWaBaoSQLFilterYearAndStatisticsNull(t *testing.T) {
	year := "2026"
	period := int64(1001)
	where, args := nativeWaBaoWhere(auth.NativeWaBaoFilter{SiteID: 1000, Period: &period, State: "4"}, false)
	if where != "siteid=? AND peroid=? AND state=1 AND getmoney>0 AND attribute=0" || !reflect.DeepEqual(args, []any{int64(1000), period}) {
		t.Fatal(where, args)
	}
	store, mock := nativeWaBaoMock(t)
	query := "SELECT COUNT(DISTINCT userid),SUM(betMoney*num),SUM(num),COUNT(DISTINCT CASE WHEN state=1 AND getmoney>0 THEN userid END),SUM(CASE WHEN state=1 AND getmoney>0 THEN num END),SUM(CASE WHEN state=1 AND getmoney>0 THEN getmoney END) FROM `wap2_games_wabao_bet` WHERE siteid=? AND peroid=? AND years=?"
	mock.ExpectQuery(query).WithArgs(int64(1000), period, year).WillReturnRows(sqlmock.NewRows([]string{"people", "money", "count", "winners", "winning-count", "prize"}).AddRow(0, nil, nil, 0, nil, nil))
	stats, err := store.Statistics(context.Background(), auth.NativeWaBaoFilter{SiteID: 1000, Period: &period, Year: year})
	if err != nil || stats != (auth.NativeWaBaoStatistics{People: "0", Money: "0", Count: "0", Winners: "0", WinningCount: "0", Prize: "0"}) {
		t.Fatal(stats, err)
	}
}

func TestNativeWaBaoSQLEffectsActualBankAndMessage(t *testing.T) {
	store, mock := nativeWaBaoMock(t)
	effects := NativeWaBaoSQLEffects{Repository: store}
	mock.ExpectExec(nativeBankLogInsertSQL).WithArgs(int64(1000), int64(1001), "bet", "-100", int64(1001), "member", "remark", "127.0.0.1", int64(1001), int64(1000)).WillReturnResult(sqlmock.NewResult(1, 1))
	if err := effects.SaveWaBaoBank(context.Background(), auth.NativeWaBaoBankEntry{SiteID: 1000, UserID: 1001, OperatorID: 1001, OperatorName: "member", Title: "bet", Money: "-100", Remark: "remark", IP: "127.0.0.1"}); err != nil {
		t.Fatal(err)
	}
	query := "INSERT INTO `wap_message` (`siteid`,`userid`,`nickname`,`title`,`content`,`touserid`,`tonickname`,`isnew`,`issystem`,`addtime`) VALUES (?,?,?,?,?,?,?,1,1," + visitSmallClockSQL("CURRENT_TIMESTAMP(6)") + ")"
	mock.ExpectExec(query).WithArgs(int64(1000), int64(1000), "system", "won", "amount=100", int64(1001), "").WillReturnResult(sqlmock.NewResult(2, 1))
	if err := effects.SaveWaBaoMessage(context.Background(), auth.NativeWaBaoMessage{SiteID: 1000, UserID: 1001, Sender: "system", Title: "won", Content: "amount=100"}); err != nil {
		t.Fatal(err)
	}
	if got := nativeWaBaoLeft("\U0001f600abc", 3); got != "\U0001f600a" {
		t.Fatal(got)
	}
}

func TestNativeWaBaoSQLActionRequiresReadAndOriginalDay(t *testing.T) {
	store, mock := nativeWaBaoMock(t)
	effects := NativeWaBaoSQLEffects{Repository: store}
	now := time.Date(2026, 11, 19, 12, 0, 0, 0, legacy.Shanghai())
	actor := auth.NativeWaBaoActor{SiteID: 1000, UserID: 1001, Now: now, ActionTime: now, ActionState: "1"}
	if err := effects.WaBaoUserAction(context.Background(), actor, 14); !errors.Is(err, auth.ErrNativeWaBaoDependency) {
		t.Fatal(err)
	}
	actor.ActionStateRead = true
	actor.ActionTime = now.AddDate(0, -1, 0)
	if err := effects.WaBaoUserAction(context.Background(), actor, 14); err != nil {
		t.Fatal(err)
	}
	actor.ActionTime = now
	query := "UPDATE `wap_action` SET state=(CASE WHEN (numFinish+1)>=num THEN 1 ELSE 0 END),numFinish=numFinish+1 WHERE siteid=? AND userid=? AND issystem=0 AND actionID=?"
	mock.ExpectExec(query).WithArgs(int64(1000), int64(1001), 14).WillReturnResult(sqlmock.NewResult(0, 1))
	if err := effects.WaBaoUserAction(context.Background(), actor, 14); err != nil {
		t.Fatal(err)
	}
}

func TestNativeWaBaoSQLActionRewardUsesOriginalConfigExpressions(t *testing.T) {
	store, mock := nativeWaBaoMock(t)
	effects := NativeWaBaoSQLEffects{Repository: store}
	now := time.Date(2026, 11, 19, 12, 0, 0, 0, legacy.Shanghai())
	slots := make([]string, 39)
	slots[36], slots[37], slots[38] = "1", "25", "10"
	actor := auth.NativeWaBaoActor{SiteID: 1000, UserID: 1001, Now: now, ActionTime: now, ActionState: "0", ActionStateRead: true, SiteVersion: strings.Join(slots, "|"), MoneyName: "coin", Nickname: "member", IP: "127.0.0.1"}
	mock.ExpectExec("UPDATE `wap_action` SET state=(CASE WHEN (numFinish+1)>=num THEN 1 ELSE 0 END),numFinish=numFinish+1 WHERE siteid=? AND userid=? AND issystem=0 AND actionID=?").WithArgs(int64(1000), int64(1001), 14).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery("SELECT COUNT(*) FROM `wap_action` WHERE siteid=? AND userid=? AND issystem=0 AND state=1").WithArgs(int64(1000), int64(1001)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectExec("UPDATE `user` SET money=money+(25),expR=expR+(10),actionstate=1 WHERE siteid=? AND userid=?").WithArgs(int64(1000), int64(1001)).WillReturnResult(sqlmock.NewResult(0, 1))
	date, err := legacy.CLRBusinessDateTime(now, 0)
	if err != nil {
		t.Fatal(err)
	}
	dateText, err := legacy.FormatCLRVisitGeneralDateZhCN(date)
	if err != nil {
		t.Fatal(err)
	}
	mock.ExpectExec(nativeBankLogInsertSQL).WithArgs(int64(1000), int64(1001), "\u5b8c\u6210\u4efb\u52a1", "25", int64(1001), "member", "\u5b8c\u6210\u65f6\u95f4["+dateText.String()+"]", "127.0.0.1", int64(1001), int64(1000)).WillReturnResult(sqlmock.NewResult(1, 1))
	var notice *auth.NativeWaBaoActionNotice
	if err = effects.WaBaoUserAction(context.Background(), actor, 14); !errors.As(err, &notice) || !strings.Contains(notice.Message, "coin:25") || !strings.Contains(notice.Message, ":10") {
		t.Fatal(err)
	}
}
