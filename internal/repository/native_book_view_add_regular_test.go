package repository

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func ordinaryPostOperationTest(t *testing.T, w NativeBookViewAddWrite) (*NativeBookViewAddOperation, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	op := &NativeBookViewAddOperation{repository: NativeBookViewAddRepository{Pool: NativeAdminDirectPool{Binding: nativeAdminDirectTestBinding()}}, conn: conn, ctx: ctx, cancel: func() {}, write: w}
	t.Cleanup(func() {
		_ = op.Close()
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		_ = db.Close()
	})
	return op, mock
}

func expectOrdinaryPostMain(t *testing.T, mock sqlmock.Sqlmock, w NativeBookViewAddWrite, id int64, badClass bool) {
	t.Helper()
	expectNativeAdminDirectBinding(mock)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT @@max_allowed_packet")).WillReturnRows(sqlmock.NewRows([]string{"max_allowed_packet"}).AddRow(int64(32 * 1024 * 1024)))
	query, _, err := nativeBookViewAddInsertPlan(w)
	if err != nil {
		t.Fatal(err)
	}
	mock.ExpectExec(regexp.QuoteMeta(query)).WillReturnResult(sqlmock.NewResult(id, 1))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT LAST_INSERT_ID()")).WillReturnRows(sqlmock.NewRows([]string{"LAST_INSERT_ID()"}).AddRow(id))
	class := w.Policy.Class.ClassID
	if badClass {
		class++
	}
	mock.ExpectQuery(regexp.QuoteMeta("SELECT `userid`,`book_classid`,`book_title`,`book_content`,`book_img`,`isCheck` FROM `wap_bbs` WHERE `id`=?")).WithArgs(id).WillReturnRows(sqlmock.NewRows([]string{"userid", "book_classid", "book_title", "book_content", "book_img", "isCheck"}).AddRow(w.Policy.Site.UserID, class, w.Prepared.StoredTitle, w.Content, w.Image, w.Policy.Site.IsCheck))
}

func expectOrdinaryPostReward(mock sqlmock.Sqlmock, w NativeBookViewAddWrite, bad bool) {
	expectNativeAdminDirectBinding(mock)
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `user` SET `money`=`money`+?,`expR`=`expR`+?,`bbsCount`=? WHERE `siteid`=? AND `userid`=? AND `money`=? AND `expR`=? AND `bbsCount` <=> ?")).WithArgs(w.Prepared.MoneyDelta, w.Prepared.ExprDelta, w.Extras.Count+1, w.Policy.Site.UserID, w.Policy.User.UserID, w.Policy.User.Money, w.Policy.User.Expr, nativeBookViewAddRawCount(w.Extras)).WillReturnResult(sqlmock.NewResult(0, 1))
	money := w.Policy.User.Money + w.Prepared.MoneyDelta
	if bad {
		money++
	}
	mock.ExpectQuery(regexp.QuoteMeta("SELECT `bbsCount`,`money`,`expR` FROM `user` WHERE `siteid`=? AND `userid`=?")).WithArgs(w.Policy.Site.UserID, w.Policy.User.UserID).WillReturnRows(sqlmock.NewRows([]string{"bbsCount", "money", "expR"}).AddRow(w.Extras.Count+1, money, w.Policy.User.Expr+w.Prepared.ExprDelta))
}

func expectOrdinaryPostBank(mock sqlmock.Sqlmock, w NativeBookViewAddWrite, id int64, action, money, remark string, bad bool) {
	mock.ExpectExec(regexp.QuoteMeta(nativeBankLogInsertSQL)).WithArgs(w.Policy.Site.UserID, w.Policy.User.UserID, action, money, w.Policy.User.UserID, w.Policy.User.Nickname, remark, w.IP, w.Policy.User.UserID, w.Policy.Site.UserID).WillReturnResult(sqlmock.NewResult(id, 1))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT LAST_INSERT_ID()")).WillReturnRows(sqlmock.NewRows([]string{"LAST_INSERT_ID()"}).AddRow(id))
	left := strconv.FormatInt(w.Policy.User.Money+w.Prepared.MoneyDelta, 10)
	if bad {
		left = "999999"
	}
	mock.ExpectQuery(regexp.QuoteMeta("SELECT `siteid`,`userid`,`actionName`,`money`,`leftMoney`,`opera_userid`,`opera_nickname`,`remark`,`ip`,CAST(`addtime` AS CHAR),`HangBiaoShi` FROM `wap_banklog` WHERE `id`=?")).WithArgs(id).WillReturnRows(sqlmock.NewRows([]string{"siteid", "userid", "actionName", "money", "leftMoney", "opera_userid", "opera_nickname", "remark", "ip", "addtime", "HangBiaoShi"}).AddRow(w.Policy.Site.UserID, w.Policy.User.UserID, action, money, left, w.Policy.User.UserID, w.Policy.User.Nickname, remark, w.IP, "2026-11-18 12:00:00.000", nil))
}

func TestNativeOrdinaryPostActualMainRewardAndBothBankLogReadbackPhases(t *testing.T) {
	for _, bounty := range []int64{0, 3} {
		w := nativeBookViewAddWriteFixture()
		w.Prepared.BaseMoney, w.Prepared.BaseExpr, w.Prepared.MoneyDelta, w.Prepared.ExprDelta, w.Prepared.SendMoney = 5, 2, 5-bounty, 2, bounty
		op, mock := ordinaryPostOperationTest(t, w)
		expectOrdinaryPostMain(t, mock, w, 41, false)
		expectOrdinaryPostReward(mock, w, false)
		expectNativeAdminDirectBinding(mock)
		expectOrdinaryPostBank(mock, w, 51, "\u8bba\u575b\u53d1\u5e16", "5", "\u53d1\u65b0\u5e16[41]", false)
		wantLogs := 1
		if bounty > 0 {
			expectOrdinaryPostBank(mock, w, 52, "\u53d1\u5e03\u8d4f\u5e16", "-3", "\u53d1\u8d4f\u5e16[41]", false)
			wantLogs = 2
		}
		id, err := op.InsertMain(context.Background())
		if err != nil || id != 41 || !op.Progress().MainConfirmed {
			t.Fatal("main save/readback failed", id, err)
		}
		if err := op.UpdateReward(context.Background()); err != nil {
			t.Fatal(err)
		}
		if err := op.SaveBankLogs(context.Background()); err != nil {
			t.Fatal(err)
		}
		progress := op.Progress()
		if !progress.Attempted || progress.PostID != 41 || !progress.MainConfirmed || !progress.RewardConfirmed || progress.BankLogsConfirmed != wantLogs || progress.AttachmentsConfirmed != 0 {
			t.Fatal("only actual confirmed cells may form progress", progress)
		}
		if _, err := op.InsertMain(context.Background()); !errors.Is(err, ErrNativeBookViewAddStorage) {
			t.Fatal("confirmed command replay accepted")
		}
	}
}

func TestNativeOrdinaryPostMainReadbackMismatchRetainsKnownIDAndBlocksLaterPhases(t *testing.T) {
	w := nativeBookViewAddWriteFixture()
	op, mock := ordinaryPostOperationTest(t, w)
	expectOrdinaryPostMain(t, mock, w, 41, true)
	id, err := op.InsertMain(context.Background())
	if !errors.Is(err, ErrNativeBookViewAddStorage) || id != 41 || op.Progress().PostID != 41 || op.Progress().MainConfirmed {
		t.Fatal("scoped post readback mismatch became confirmed", id, err)
	}
	if err := op.UpdateReward(context.Background()); !errors.Is(err, ErrNativeBookViewAddStorage) {
		t.Fatal("reward ran after uncertain main")
	}
	if _, err := op.InsertMain(context.Background()); !errors.Is(err, ErrNativeBookViewAddStorage) {
		t.Fatal("uncertain main replay accepted")
	}
}

func TestNativeOrdinaryPostRewardReadbackMismatchDoesNotConfirmOrSaveLogs(t *testing.T) {
	w := nativeBookViewAddWriteFixture()
	op, mock := ordinaryPostOperationTest(t, w)
	expectOrdinaryPostMain(t, mock, w, 41, false)
	expectOrdinaryPostReward(mock, w, true)
	if _, err := op.InsertMain(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := op.UpdateReward(context.Background()); !errors.Is(err, ErrNativeBookViewAddStorage) || op.Progress().RewardConfirmed {
		t.Fatal("wrong actual reward accepted", err)
	}
	if err := op.SaveBankLogs(context.Background()); !errors.Is(err, ErrNativeBookViewAddStorage) {
		t.Fatal("logs ran after uncertain reward")
	}
}

func TestNativeOrdinaryPostBankLogReadbackMismatchCannotBecomeReceiptOrReplay(t *testing.T) {
	w := nativeBookViewAddWriteFixture()
	op, mock := ordinaryPostOperationTest(t, w)
	expectOrdinaryPostMain(t, mock, w, 41, false)
	expectOrdinaryPostReward(mock, w, false)
	expectNativeAdminDirectBinding(mock)
	expectOrdinaryPostBank(mock, w, 51, "\u8bba\u575b\u53d1\u5e16", "0", "\u53d1\u65b0\u5e16[41]", true)
	if _, err := op.InsertMain(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := op.UpdateReward(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := op.SaveBankLogs(context.Background()); !errors.Is(err, ErrNativeBookViewAddStorage) || op.Progress().BankLogsConfirmed != 0 {
		t.Fatal("wrong left balance accepted", err)
	}
	if err := op.SaveBankLogs(context.Background()); !errors.Is(err, ErrNativeBookViewAddStorage) {
		t.Fatal("uncertain bank log replay accepted")
	}
}

func TestNativeOrdinaryPostCacheRejectsUnownedPlansAndUnqualifiedScopes(t *testing.T) {
	conn := NativeBookViewAddCacheConnection{}
	if _, err := conn.QueryCodeWEB(context.Background(), nil); !errors.Is(err, ErrNativeBookViewAddStorage) {
		t.Fatal("unsupported code reader became a provider")
	}
	if _, err := conn.QueryWAPReplyGuard(context.Background(), 2, nil); !errors.Is(err, ErrNativeBookViewAddStorage) {
		t.Fatal("unsupported command accepted")
	}
	if _, err := CaptureNativeBookViewAddSchema(context.Background(), NativeAdminDirectPool{}, ""); !errors.Is(err, ErrNativeBookViewAddStorage) {
		t.Fatal("schema witness fabricated")
	}
	if receipt, err := (NativeMemberUserInfoRepository{}).AdvanceBookViewAddAction1(context.Background(), 0, 42); !errors.Is(err, ErrNativeMemberUserInfo) || receipt.Attempted {
		t.Fatal("invalid action scope reached mutation")
	}
}
