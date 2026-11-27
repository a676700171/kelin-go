package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"math"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPBookAddRewardPlanPreservesOriginalSubtractionAndIDOnly(t *testing.T) {
	for _, c := range []struct {
		source string
		args   []any
	}{
		{"update [user] set [money]=([money]+0-0),expR=expR+0 where userid=123", []any{"0", "0", "0", "123"}},
		{"update [user] set [money]=([money]+5-3),expR=expR+7 where userid=123", []any{"5", "3", "7", "123"}},
		{"update [user] set [money]=([money]+-5-3),expR=expR+-7 where userid=-123", []any{"-5", "3", "-7", "-123"}},
		{"update [user] set [money]=([money]+ +0005- +0003),expR=expR+ +0007 where userid= +00123", []any{"+0005", "+0003", "+0007", "+00123"}},
		{"update [user] set [money]=([money]+9223372036854775807-9223372036854775807),expR=expR+-9223372036854775808 where userid=123", []any{"9223372036854775807", "9223372036854775807", "-9223372036854775808", "123"}},
	} {
		plan, err := planWAPBookAddReward(legacy.TextFromString(c.source))
		if err != nil {
			t.Fatal(c.source, err)
		}
		if plan.table != "user" || plan.insert || !reflect.DeepEqual(plan.args, c.args) || !strings.Contains(plan.query, "-CAST(? AS DECIMAL(38,0))") || !strings.Contains(plan.query, "WHERE `userid`=CAST(? AS DECIMAL(38,0))") || strings.Contains(plan.query, "siteid") {
			t.Fatal("reward SQL semantics changed", plan)
		}
	}
}

func TestWAPBookAddRewardUnwitnessedSQLNeverExecutes(t *testing.T) {
	for _, source := range []string{
		"update [user] set [money]=([money]+5),expR=expR+7 where userid=123",
		"update [user] set [money]=([money]+5-0),expR=expR+7 where siteid=1000 and userid=123",
		"update [user] set [money]=([money]+5-0),expR=expR+7 where userid=123;select 1",
		"update [user] set [money]=([money]+5--3),expR=expR+7 where userid=123",
		"update [user] set [money]=([money]+5-0),expR=expR+7.5 where userid=123",
		"update [user] set [money]=([money]+5-0),expR=expR+1e2 where userid=123",
		"update [user] set [money]=([money]+5-0),expR=expR+NULL where userid=123",
		"update [user] set [money]=([money]+9223372036854775808-0),expR=expR+7 where userid=123",
		"update [user] set [money]=([money]+5-0),expR=expR+7 where userid=123 or 1=1",
	} {
		t.Run(source, func(t *testing.T) {
			c, _ := userVisitWriteTestConnection(t)
			b := &WAPUserBLL{dal: &wapUserDAL{connection: c}}
			if _, err := b.UpdateWAPBookAddReward(context.Background(), legacy.TextFromString(source)); err == nil || errors.Is(err, legacy.ErrCLRFormat) || errors.Is(err, legacy.ErrCLROverflow) {
				t.Fatal("unproved source reached guard/write or fake CLR error", err)
			}
		})
	}
}

func TestWAPBookAddRewardSavedMainCountsAndNoTransaction(t *testing.T) {
	text := legacy.TextFromString
	source := text("update [user] set [money]=([money]+0-0),expR=expR+0 where userid=123")
	plan, err := planWAPBookAddReward(source)
	if err != nil {
		t.Fatal(err)
	}
	for _, count := range []int64{0, 1, 2, -1, math.MaxInt32, math.MaxInt32 + 1} {
		c, mock := userVisitWriteTestConnection(t)
		decoy, _ := userVisitReadTestConnection(t)
		c.Users.DB = decoy.CommandDB
		b := &WAPUserBLL{dal: &wapUserDAL{connection: c}}
		expectUserVisitWriteGuard(t, mock)
		mock.ExpectExec(regexp.QuoteMeta(plan.query)).WithArgs("0", "0", "0", "123").WillReturnResult(driver.RowsAffected(count))
		n, err := b.UpdateWAPBookAddReward(context.Background(), source)
		if count <= math.MaxInt32 {
			if err != nil || n != count {
				t.Fatal("affected rows were changed", count, n, err)
			}
		} else if !errors.Is(err, ErrAdminLayoutTipStoragePending) {
			t.Fatal("unproved ExecuteNonQuery count accepted", n, err)
		}
	}
}

func TestWAPBookAddRewardIndependentWritesDoNotRollbackEarlierCommit(t *testing.T) {
	c, mock := userVisitWriteTestConnection(t)
	b := &WAPUserBLL{dal: &wapUserDAL{connection: c}}
	first := legacy.TextFromString("update [user] set [money]=([money]+5-0),expR=expR+7 where userid=123")
	second := legacy.TextFromString("update [user] set [money]=([money]+1-0),expR=expR+2 where userid=123")
	cause := errors.New("second independent UPDATE failed")
	for i, source := range []legacy.Text{first, second} {
		plan, err := planWAPBookAddReward(source)
		if err != nil {
			t.Fatal(err)
		}
		expectUserVisitWriteGuard(t, mock)
		args := make([]driver.Value, len(plan.args))
		for j, v := range plan.args {
			args[j] = v
		}
		exec := mock.ExpectExec(regexp.QuoteMeta(plan.query)).WithArgs(args...)
		if i == 0 {
			exec.WillReturnResult(driver.RowsAffected(1))
		} else {
			exec.WillReturnError(cause)
		}
	}
	if n, err := b.UpdateWAPBookAddReward(context.Background(), first); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if n, err := b.UpdateWAPBookAddReward(context.Background(), second); err != cause || n != 0 {
		t.Fatal("second failure replayed/replaced", n, err)
	}
	// Begin/Rollback/Commit would be unexpected sqlmock operations. This checks
	// call ordering, not native MySQL persistence or arithmetic overflow parity.
}

func TestWAPBookAddRewardAdmissionProfileIsMetadataOnly(t *testing.T) {
	c, mock := userVisitWriteTestConnection(t)
	decoy, _ := userVisitReadTestConnection(t)
	c.Users.DB = decoy.CommandDB
	b := &WAPUserBLL{dal: &wapUserDAL{connection: c}}
	expectUserVisitWriteGuard(t, mock)
	if err := b.CheckBookAddRewardProfile(context.Background()); err != nil {
		t.Fatal(err)
	}
	// Only the saved main pool's SELECT guards are expected, never UPDATE.
	for _, b := range []*WAPUserBLL{nil, {}, {dal: &wapUserDAL{}}} {
		if err := b.CheckBookAddRewardProfile(context.Background()); err == nil {
			t.Fatal("missing main profile accepted")
		}
	}
	c, _ = userVisitReadTestConnection(t)
	b = &WAPUserBLL{dal: &wapUserDAL{connection: c}}
	if err := b.CheckBookAddRewardProfile(context.Background()); !errors.Is(err, ErrWAPBBSAddStoragePending) {
		t.Fatal("unproven found rows profile accepted", err)
	}
	if _, err := b.UpdateWAPBookAddReward(context.Background(), legacy.TextFromString("update [user] set [money]=([money]+0-0),expR=expR+0 where userid=123")); !errors.Is(err, ErrWAPBBSAddStoragePending) {
		t.Fatal("unproven found rows update executed", err)
	}
}

func TestWAPBookAddRewardAdmissionUsesOnlyItsSavedPool(t *testing.T) {
	post, _ := userVisitWriteTestConnection(t)
	main, mock := userVisitWriteTestConnection(t)
	post.CommandDB.SetMaxOpenConns(1)
	held, err := post.CommandDB.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	b := &WAPUserBLL{dal: &wapUserDAL{connection: main}}
	expectUserVisitWriteGuard(t, mock)
	if err := b.CheckBookAddRewardProfileOn(context.Background(), post, held); err != nil {
		t.Fatal("different Main pool was replaced by the held post connection", err)
	}
	main.userVisitWriteFoundRows = false
	main.CommandDB = post.CommandDB
	if err := b.CheckBookAddRewardProfileOn(context.Background(), post, held); !errors.Is(err, ErrWAPBBSAddStoragePending) {
		t.Fatal("post owner flag was substituted for Main proof", err)
	}
	main.userVisitWriteFoundRows = true
	if err := b.CheckBookAddRewardProfileOn(context.Background(), post, nil); !errors.Is(err, ErrWAPBBSAddStoragePending) {
		t.Fatal("missing shared lease tried acquiring another connection", err)
	}
}

func TestWAPBookAddRewardGuardFailureNeverWrites(t *testing.T) {
	c, mock := userVisitWriteTestConnection(t)
	b := &WAPUserBLL{dal: &wapUserDAL{connection: c}}
	cause := errors.New("main profile unavailable")
	mock.ExpectQuery(regexp.QuoteMeta(userVisitWriteGuardSessionSQL)).WillReturnError(cause)
	if _, err := b.UpdateWAPBookAddReward(context.Background(), legacy.TextFromString("update [user] set [money]=([money]+5-0),expR=expR+7 where userid=123")); err != cause {
		t.Fatal("guard failure changed or wrote", err)
	}
}
