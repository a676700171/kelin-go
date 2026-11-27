package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func nativePurchaseTestDB(t *testing.T) (*sql.DB, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		_ = db.Close()
	})
	return db, mock
}

func nativePurchaseTestValues(cells []sql.NullString) []driver.Value {
	values := make([]driver.Value, len(cells))
	for i, cell := range cells {
		if cell.Valid {
			values[i] = cell.String
		}
	}
	return values
}

func nativePurchaseTestArgs(args []any) []driver.Value {
	values := make([]driver.Value, len(args))
	for i, arg := range args {
		values[i] = arg
	}
	return values
}

func nativePurchaseTestUser(id, money int64, nickname string) nativeForumPurchaseUser {
	values := []string{strconv.FormatInt(id, 10), "1000", "pw", "0", "0", "abc", strconv.FormatInt(money, 10), "1.0000", nickname, "5"}
	cells := make([]sql.NullString, len(values))
	for i, value := range values {
		cells[i] = sql.NullString{String: value, Valid: true}
	}
	return nativeForumPurchaseUser{cells: cells}
}

func nativePurchaseTestOperation(t *testing.T, self bool) (*NativeForumPurchaseOperation, sqlmock.Sqlmock) {
	t.Helper()
	db, mock := nativePurchaseTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	buyer := nativePurchaseTestUser(7, 100, "buyer 'quoted")
	seller := nativePurchaseTestUser(8, 200, "seller")
	if self {
		seller = buyer
	}
	token, err := legacy.EncodeSIDPayload("1000_8_7_unused_abc")
	if err != nil {
		t.Fatal(err)
	}
	identity, err := (auth.NativeMemberIdentityService{Store: nativeForumPurchaseIdentityStore{buyer}}).Verify(ctx, 1000, legacy.TextFromString(token))
	if err != nil || identity.Member == nil {
		t.Fatalf("identity: %+v %v", identity, err)
	}
	binding := NativeMemberCommonEffectsBinding{ServerUUID: "server", Schema: "owned", Actor: "fixture@localhost"}
	row := nativeCommonRow{columns: slices.Clone(nativeForumDetailColumns), values: make([]sql.NullString, len(nativeForumDetailColumns))}
	values := map[string]string{"id": "12", "userid": "1000", "book_classid": "2", "book_title": "title", "book_author": "seller", "book_pub": seller.cells[0].String, "book_content": "content", "islock": "0", "isCheck": "0", "viewType": "6", "viewMoney": "25"}
	for i, name := range row.columns {
		if value, ok := values[name]; ok {
			row.values[i] = sql.NullString{String: value, Valid: true}
		}
	}
	post, err := nativeForumDetailMap(row, binding)
	if err != nil {
		t.Fatal(err)
	}
	flags := nativeMemberLoginFlagRow{}
	for i, value := range map[int]string{0: "1", 6: "127.0.0.1", 10: "2026-11-16 10:00:00", 12: "1000", 14: "7", 18: "OTHER,"} {
		flags.cells[i] = sql.NullString{String: value, Valid: true}
	}
	key, err := nativeMemberLoginFlagKey(1000, 7, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	op := &NativeForumPurchaseOperation{conn: conn, ctx: ctx, cancel: cancel, binding: binding, buyer: buyer, seller: seller, flags: flags, flagKey: key, nextFlag: "OTHER,BBSNEED12,", version: "0|0", input: NativeForumPurchaseInput{Identity: identity.Member, Post: post, IP: "127.0.0.1"}, plan: auth.NativeForumDetailPurchasePlan{SiteID: 1000, PostID: 12, BuyerID: 7, SellerIDText: seller.cells[0].String, Currency: auth.NativeForumDetailCoins, Price: 25, Flag: "BBSNEED12", Inline: self, PasswordRequired: true}}
	t.Cleanup(func() { _ = op.Close() })
	return op, mock
}

func nativePurchaseTestModel(op *NativeForumPurchaseOperation) NativeForumPurchaseOperation {
	return NativeForumPurchaseOperation{conn: op.conn, ctx: op.ctx, cancel: op.cancel, plan: op.plan, input: op.input, binding: op.binding, buyer: op.buyer, seller: op.seller, flags: op.flags, flagKey: op.flagKey, nextFlag: op.nextFlag, version: op.version}
}

func nativePurchaseTestProfile(mock sqlmock.Sqlmock) {
	mock.ExpectQuery(nativeMemberOnlineBindingSQL).WillReturnRows(sqlmock.NewRows([]string{"server", "schema", "actor", "auto", "client", "connection", "results", "zone", "roles", "mode"}).AddRow("server", "owned", "fixture@localhost", 1, "utf8mb4", "utf8mb4", "utf8mb4", "+08:00", "NONE", "STRICT_ALL_TABLES"))
}

func nativePurchaseTestUserRead(mock sqlmock.Sqlmock, user nativeForumPurchaseUser) {
	mock.ExpectQuery(nativeForumPurchaseUserReadSQL).WithArgs(int64(1000), user.record().UserID).WillReturnRows(sqlmock.NewRows(nativeForumPurchaseUserColumns).AddRow(nativePurchaseTestValues(user.cells)...))
}

func nativePurchaseTestFlagRead(mock sqlmock.Sqlmock, op *NativeForumPurchaseOperation, marked bool) {
	flags := op.flags
	if marked {
		flags.cells[nativeMemberLoginFlagValueColumn] = sql.NullString{String: op.nextFlag, Valid: true}
	}
	mock.ExpectQuery(nativeMemberLoginFlagReadSQL).WithArgs(int64(1000), int64(7)).WillReturnRows(sqlmock.NewRows(nativeMemberLoginFlagColumns).AddRow(nativePurchaseTestValues(flags.cells[:])...))
}

func nativePurchaseTestRecheck(mock sqlmock.Sqlmock, op *NativeForumPurchaseOperation, marked bool) {
	nativePurchaseTestProfile(mock)
	post := op.input.Post
	query := "SELECT " + nativeForumDetailProjection(post.columns, nativeForumDetailDates) + " FROM `wap_bbs` WHERE `userid`=? AND `id`=? AND `book_classid`=?"
	mock.ExpectQuery(query).WithArgs(int64(1000), int64(12), int64(2)).WillReturnRows(sqlmock.NewRows(post.columns).AddRow(nativePurchaseTestValues(post.cells)...))
	nativePurchaseTestUserRead(mock, op.buyer)
	nativePurchaseTestUserRead(mock, op.seller)
	nativePurchaseTestFlagRead(mock, op, marked)
	mock.ExpectQuery("SELECT `version` FROM `user` WHERE `userid`=?").WithArgs(int64(1000)).WillReturnRows(sqlmock.NewRows([]string{"version"}).AddRow(op.version))
}

func nativePurchaseTestLogRow(op *NativeForumPurchaseOperation, buyer bool, id int64) []driver.Value {
	user := op.seller
	if buyer {
		user = op.buyer
	}
	action, amount, remark := nativeForumPurchaseLogTerms(op.plan, buyer)
	return []driver.Value{id, 1000, user.record().UserID, action, amount, user.cells[6].String, 7, op.buyer.cells[8].String, remark, op.input.IP, "2026-11-16 10:00:00.123", nil}
}

func nativePurchaseTestStage(t *testing.T, mock sqlmock.Sqlmock, model *NativeForumPurchaseOperation, index int, failure error) {
	t.Helper()
	var query string
	var args []any
	var user nativeForumPurchaseUser
	var target int64
	switch index {
	case 0:
		query, args = model.flagCommand()
	case 1, 2:
		query, args, user, target = model.balanceCommand(index == 1)
	case 3, 4:
		query, args, _ = model.logCommand(index == 3)
	default:
		t.Fatal("unknown stage")
	}
	expect := mock.ExpectExec(query).WithArgs(nativePurchaseTestArgs(args)...)
	if failure != nil {
		expect.WillReturnError(failure)
		return
	}
	id := int64(40 + index)
	expect.WillReturnResult(sqlmock.NewResult(id, 1))
	switch index {
	case 0:
		nativePurchaseTestFlagRead(mock, model, true)
	case 1, 2:
		updated := nativeForumPurchaseUser{cells: slices.Clone(user.cells)}
		updated.cells[6] = sql.NullString{String: strconv.FormatInt(target, 10), Valid: true}
		nativePurchaseTestUserRead(mock, updated)
		if index == 1 {
			model.buyer = updated
		} else {
			model.seller = updated
		}
		if model.plan.BuyerID == model.seller.record().UserID {
			model.buyer = updated
			model.seller = updated
		}
	case 3, 4:
		columns := []string{"id", "siteid", "userid", "actionName", "money", "leftMoney", "opera_userid", "opera_nickname", "remark", "ip", "log_time", "HangBiaoShi"}
		mock.ExpectQuery(nativeBankLogReadSQL).WithArgs(id).WillReturnRows(sqlmock.NewRows(columns).AddRow(nativePurchaseTestLogRow(model, index == 3, id)...))
	}
}

func TestNativeForumPurchaseFiveStagesAndSelfBuy(t *testing.T) {
	for _, self := range []bool{false, true} {
		t.Run(strconv.FormatBool(self), func(t *testing.T) {
			op, mock := nativePurchaseTestOperation(t, self)
			model := nativePurchaseTestModel(op)
			nativePurchaseTestRecheck(mock, &model, false)
			for index := range op.plan.RequiredStages() {
				if index > 0 {
					nativePurchaseTestRecheck(mock, &model, true)
				}
				nativePurchaseTestStage(t, mock, &model, index, nil)
			}
			result, err := op.Execute(context.Background())
			if err != nil || !result.ContentAuthorized || !result.RetryForbidden || len(result.Receipts) != 5 {
				t.Fatalf("result=%+v err=%v", result, err)
			}
			for _, receipt := range result.Receipts {
				if !receipt.Attempted || !receipt.Confirmed || receipt.Affected != 1 {
					t.Fatal(receipt)
				}
			}
			if self && op.buyer.money() != 100 || !self && (op.buyer.money() != 75 || op.seller.money() != 225) {
				t.Fatalf("wrong balances buyer=%d seller=%d", op.buyer.money(), op.seller.money())
			}
			if repeat, err := op.Execute(context.Background()); !errors.Is(err, ErrNativeForumPurchaseUnconfirmed) || repeat.ContentAuthorized || len(repeat.Receipts) != 0 {
				t.Fatalf("replayed: %+v %v", repeat, err)
			}
		})
	}
}

func TestNativeForumPurchaseEachStageStopsWithoutRetry(t *testing.T) {
	for failureStage := 0; failureStage < 5; failureStage++ {
		t.Run(strconv.Itoa(failureStage), func(t *testing.T) {
			op, mock := nativePurchaseTestOperation(t, false)
			model := nativePurchaseTestModel(op)
			nativePurchaseTestRecheck(mock, &model, false)
			boom := errors.New("injected command failure")
			for index := 0; index <= failureStage; index++ {
				if index > 0 {
					nativePurchaseTestRecheck(mock, &model, true)
				}
				var err error
				if index == failureStage {
					err = boom
				}
				nativePurchaseTestStage(t, mock, &model, index, err)
			}
			result, err := op.Execute(context.Background())
			var partial *NativeForumPurchaseError
			if !errors.Is(err, boom) || !errors.As(err, &partial) || result.ContentAuthorized || !result.RetryForbidden || len(result.Receipts) != failureStage+1 {
				t.Fatalf("partial=%+v err=%v", result, err)
			}
			for i, receipt := range result.Receipts {
				if !receipt.Attempted || receipt.Confirmed != (i < failureStage) {
					t.Fatal(receipt)
				}
			}
			if _, err := op.Execute(context.Background()); !errors.Is(err, ErrNativeForumPurchaseUnconfirmed) {
				t.Fatalf("retry=%v", err)
			}
		})
	}
}

func TestNativeForumPurchaseMoneyCommandsAreScopedAndPositive(t *testing.T) {
	op, _ := nativePurchaseTestOperation(t, false)
	query, args, _, target := op.balanceCommand(false)
	if target != 225 || args[2] != int64(225) || !strings.Contains(query, "u.`siteid`=? AND u.`userid`=?") || !strings.Contains(query, "u.`SidTimeOut`") || !strings.Contains(query, "JOIN `user` AS s") || strings.Contains(query, "EXISTS (SELECT 1 FROM `user`") {
		t.Fatalf("seller command %s %+v", query, args)
	}
	_, args, _ = op.logCommand(false)
	if args[3] != "25" || args[4] != int64(7) {
		t.Fatalf("seller log reversed: %+v", args)
	}
	flag, args := op.flagCommand()
	if strings.Contains(flag, "ADMPASS") || !strings.Contains(flag, "`fuserid`=? AND `userid`=?") || !strings.Contains(flag, "a.`SidTimeOut`") || len(args) < 20 {
		t.Fatalf("flag scope %s", flag)
	}
	self, _ := nativePurchaseTestOperation(t, true)
	self.buyer = nativePurchaseTestUser(7, math.MaxInt64-25, "buyer 'quoted")
	self.seller = self.buyer
	_, _, _, target = self.balanceCommand(false)
	if target != math.MaxInt64 {
		t.Fatal("positive target overflow")
	}
}

func TestNativeForumPurchaseRMBFailsBeforeAnyDependencyOrSQL(t *testing.T) {
	plan := auth.NativeForumDetailPurchasePlan{Currency: auth.NativeForumDetailRMB, Price: 25}
	called := false
	input := NativeForumPurchaseInput{PasswordConfirm: func(context.Context, *auth.NativeMemberIdentity) (auth.NativeMemberPasswordGateResult, error) {
		called = true
		return auth.NativeMemberPasswordGateResult{}, nil
	}}
	if op, err := (NativeForumPurchaseRepository{}).OpenPurchase(context.Background(), plan, input); op != nil || !errors.Is(err, ErrNativeForumPurchaseRMBLogSchema) || called {
		t.Fatalf("RMB proceeded: %v %v", op, err)
	}
	if ok, err := (NativeForumPurchaseRepository{}).ConfirmPurchasedContent(context.Background(), plan, input); ok || !errors.Is(err, ErrNativeForumPurchaseRMBLogSchema) {
		t.Fatalf("RMB unlocked: %v %v", ok, err)
	}
}

func TestNativeForumPurchaseSIDChangeRefusesBeforeFlag(t *testing.T) {
	op, mock := nativePurchaseTestOperation(t, false)
	nativePurchaseTestProfile(mock)
	post := op.input.Post
	query := "SELECT " + nativeForumDetailProjection(post.columns, nativeForumDetailDates) + " FROM `wap_bbs` WHERE `userid`=? AND `id`=? AND `book_classid`=?"
	mock.ExpectQuery(query).WithArgs(int64(1000), int64(12), int64(2)).WillReturnRows(sqlmock.NewRows(post.columns).AddRow(nativePurchaseTestValues(post.cells)...))
	changed := nativeForumPurchaseUser{cells: slices.Clone(op.buyer.cells)}
	changed.cells[5] = sql.NullString{String: "new-session", Valid: true}
	nativePurchaseTestUserRead(mock, changed)
	result, err := op.Execute(context.Background())
	if !errors.Is(err, ErrNativeForumPurchaseConflict) || len(result.Receipts) != 0 || result.ContentAuthorized {
		t.Fatalf("SID mismatch executed: %+v %v", result, err)
	}
}

func TestNativeForumPurchaseMetadataFailureHasNoDML(t *testing.T) {
	op, mock := nativePurchaseTestOperation(t, false)
	nativePurchaseTestProfile(mock)
	mock.ExpectQuery("SHOW CREATE TABLE `user`").WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow("user", "CREATE TABLE `user` (`userid` bigint)"))
	if err := nativeForumPurchaseMetadata(context.Background(), op.conn, op.binding, op.input.Post.columns); err == nil {
		t.Fatal("incomplete metadata accepted")
	}
}

func TestNativeForumPurchasePacketPreflightHasNoDML(t *testing.T) {
	op, mock := nativePurchaseTestOperation(t, false)
	mock.ExpectQuery("SELECT @@session.max_allowed_packet").WillReturnRows(sqlmock.NewRows([]string{"maximum"}).AddRow(1024))
	if err := op.preflightPackets(context.Background()); !errors.Is(err, ErrNativeForumPurchaseDependency) {
		t.Fatalf("undersized command packet accepted: %v", err)
	}
	if nativeForumPurchasePacketFits("SELECT ?", []any{strings.Repeat("x", 4096)}, 4096) {
		t.Fatal("text argument excluded from packet preflight")
	}
}

func TestNativeForumPurchaseZeroMatchedFlagIsUnconfirmed(t *testing.T) {
	op, mock := nativePurchaseTestOperation(t, false)
	nativePurchaseTestRecheck(mock, op, false)
	query, args := op.flagCommand()
	mock.ExpectExec(query).WithArgs(nativePurchaseTestArgs(args)...).WillReturnResult(sqlmock.NewResult(0, 0))
	result, err := op.Execute(context.Background())
	if !errors.Is(err, ErrNativeForumPurchaseUnconfirmed) || result.ContentAuthorized || len(result.Receipts) != 1 || !result.Receipts[0].Attempted || result.Receipts[0].Confirmed {
		t.Fatalf("zero matched flag: %+v %v", result, err)
	}
}

func TestNativeForumPurchaseWrongBalanceReadbackStopsBeforeSeller(t *testing.T) {
	op, mock := nativePurchaseTestOperation(t, false)
	model := nativePurchaseTestModel(op)
	nativePurchaseTestRecheck(mock, &model, false)
	nativePurchaseTestStage(t, mock, &model, 0, nil)
	nativePurchaseTestRecheck(mock, &model, true)
	query, args, _, _ := model.balanceCommand(true)
	mock.ExpectExec(query).WithArgs(nativePurchaseTestArgs(args)...).WillReturnResult(sqlmock.NewResult(0, 1))
	nativePurchaseTestUserRead(mock, op.buyer)
	result, err := op.Execute(context.Background())
	if !errors.Is(err, ErrNativeForumPurchaseUnconfirmed) || result.ContentAuthorized || len(result.Receipts) != 2 || result.Receipts[1].Confirmed {
		t.Fatalf("wrong balance opened content: %+v %v", result, err)
	}
}

func TestNativeForumPurchaseCompletedLogsRejectPartialAndOldSeller(t *testing.T) {
	for _, mode := range []string{"complete", "partial", "old-negative-seller", "duplicate", "reverse-time"} {
		t.Run(mode, func(t *testing.T) {
			op, mock := nativePurchaseTestOperation(t, false)
			buyerAction, buyerAmount, buyerRemark := nativeForumPurchaseLogTerms(op.plan, true)
			sellerAction, sellerAmount, sellerRemark := nativeForumPurchaseLogTerms(op.plan, false)
			columns := []string{"id", "siteid", "userid", "actionName", "money", "leftMoney", "opera_userid", "opera_nickname", "remark", "ip", "log_time", "HangBiaoShi"}
			rows := sqlmock.NewRows(columns).AddRow(nativePurchaseTestLogRow(op, true, 43)...)
			if mode != "partial" {
				seller := nativePurchaseTestLogRow(op, false, 44)
				if mode == "old-negative-seller" {
					seller[4] = "-25"
				}
				if mode == "reverse-time" {
					seller[10] = "2026-11-16 09:00:00.123"
				}
				rows.AddRow(seller...)
			}
			if mode == "duplicate" {
				rows.AddRow(nativePurchaseTestLogRow(op, false, 45)...)
			}
			mock.ExpectQuery(nativeForumPurchaseConfirmedLogReadSQL).WithArgs(int64(1000), int64(7), int64(7), buyerAction, buyerAmount, buyerRemark, int64(8), sellerAction, sellerAmount, sellerRemark).WillReturnRows(rows)
			ok, err := nativeForumPurchaseConfirmedLogs(context.Background(), op.conn, op.plan, op.buyer.cells[8].String, op.input.IP, 8)
			if err != nil || ok != (mode == "complete") {
				t.Fatalf("%s: ok=%v err=%v", mode, ok, err)
			}
		})
	}
}
