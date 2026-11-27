package repository

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestNativeWaBaoSQLActionRewardRejectsOriginalNonIntegerSlots(t *testing.T) {
	for _, tc := range []struct{ name, money, experience string }{
		{"decimal-exponent", "25.5", "1e1"},
		{"leading-minus", "-25", "-0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store, mock := nativeWaBaoMock(t)
			effects := NativeWaBaoSQLEffects{Repository: store}
			now := time.Date(2026, 11, 19, 12, 0, 0, 0, legacy.Shanghai())
			slots := make([]string, 39)
			slots[36], slots[37], slots[38] = "1", tc.money, tc.experience
			actor := auth.NativeWaBaoActor{SiteID: 1000, UserID: 1001, Now: now, ActionTime: now, ActionState: "0", ActionStateRead: true, SiteVersion: strings.Join(slots, "|"), MoneyName: "coin", Nickname: "member", IP: "127.0.0.1"}
			mock.ExpectExec("UPDATE `wap_action` SET state=(CASE WHEN (numFinish+1)>=num THEN 1 ELSE 0 END),numFinish=numFinish+1 WHERE siteid=? AND userid=? AND issystem=0 AND actionID=?").WithArgs(int64(1000), int64(1001), 14).WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectQuery("SELECT COUNT(*) FROM `wap_action` WHERE siteid=? AND userid=? AND issystem=0 AND state=1").WithArgs(int64(1000), int64(1001)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
			mock.ExpectExec("UPDATE `user` SET money=money+(0),expR=expR+(0),actionstate=1 WHERE siteid=? AND userid=?").WithArgs(int64(1000), int64(1001)).WillReturnResult(sqlmock.NewResult(0, 1))
			date, err := legacy.CLRBusinessDateTime(now, 0)
			if err != nil {
				t.Fatal(err)
			}
			dateText, err := legacy.FormatCLRVisitGeneralDateZhCN(date)
			if err != nil {
				t.Fatal(err)
			}
			mock.ExpectExec(nativeBankLogInsertSQL).WithArgs(int64(1000), int64(1001), "\u5b8c\u6210\u4efb\u52a1", "0", int64(1001), "member", "\u5b8c\u6210\u65f6\u95f4["+dateText.String()+"]", "127.0.0.1", int64(1001), int64(1000)).WillReturnResult(sqlmock.NewResult(1, 1))
			var notice *auth.NativeWaBaoActionNotice
			if err = effects.WaBaoUserAction(context.Background(), actor, 14); !errors.As(err, &notice) || !strings.Contains(notice.Message, "coin:0") || !strings.Contains(notice.Message, ":0") {
				t.Fatal(err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
