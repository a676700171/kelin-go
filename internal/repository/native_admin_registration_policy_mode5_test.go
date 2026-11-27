package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestNativeAdminRegistrationPolicyAllSixModesReadAndUpdateExactRow(t *testing.T) {
	for mode := int32(0); mode <= 5; mode++ {
		t.Run(fmt.Sprintf("mode%d", mode), func(t *testing.T) {
			repo, mock := nativeRegistrationPolicyTestRepository(t)
			old := nativeRegistrationPolicyTestRecord()
			old.IsClose = mode
			expectSMSRegGuard(t, mock)
			expectNativeRegistrationPolicyRead(mock, old)
			policy, err := repo.Read(context.Background(), 1000)
			if err != nil || policy != nativeRegistrationPolicyView(1000, &old) || policy.Mode != mode {
				t.Fatal(policy, err)
			}
			input := NativeAdminRegistrationPolicyInput{Mode: mode, Remark: "updated details", Revision: policy.Revision}
			expectNativeRegistrationPolicyStart(t, mock, old)
			mock.ExpectExec(regexp.QuoteMeta(nativeRegistrationPolicyUpdateSQL)).WithArgs(nativeRegistrationPolicyTestUpdateArgs(old, input)...).WillReturnResult(sqlmock.NewResult(0, 1))
			fresh := old
			fresh.Remark = sql.NullString{String: input.Remark, Valid: true}
			expectNativeRegistrationPolicyRead(mock, fresh)
			expectNativeRegistrationPolicyRelease(mock)
			result, err := repo.Save(context.Background(), 1000, input)
			if err != nil || result.State != NativeAdminRegistrationPolicySaved || !result.WriteAttempted || result.Policy != nativeRegistrationPolicyView(1000, &fresh) {
				t.Fatal(result, err)
			}
		})
	}
}

func TestNativeAdminRegistrationPolicyMode5InsertUsesOriginalDefaultsAndReadback(t *testing.T) {
	repo, mock := nativeRegistrationPolicyTestRepository(t)
	input := nativeRegistrationPolicyTestInput(nil)
	input.Mode = 5
	expectNativeRegistrationPolicyStart(t, mock)
	mock.ExpectExec(regexp.QuoteMeta(nativeRegistrationPolicyInsertSQL)).WithArgs(int64(1000), "", int64(0), "", int64(5), input.Remark, "", int64(0), int64(1000)).WillReturnResult(sqlmock.NewResult(201, 1))
	fresh := nativeRegistrationPolicyRecord{
		ID: 201, SiteID: 1000, IsClose: 5, Remark: sql.NullString{String: input.Remark, Valid: true},
		FirstName: sql.NullString{Valid: true}, HangBiaoShi: sql.NullInt64{Valid: true},
	}
	expectNativeRegistrationPolicyRead(mock, fresh)
	expectNativeRegistrationPolicyRelease(mock)
	result, err := repo.Save(context.Background(), 1000, input)
	if err != nil || result.State != NativeAdminRegistrationPolicySaved || !result.WriteAttempted || result.Policy != nativeRegistrationPolicyView(1000, &fresh) {
		t.Fatal(result, err)
	}
}

func TestNativeAdminRegistrationPolicyMode5NoopAndStaleRevisionRetainGuards(t *testing.T) {
	for _, stale := range []bool{false, true} {
		t.Run(fmt.Sprintf("stale%t", stale), func(t *testing.T) {
			repo, mock := nativeRegistrationPolicyTestRepository(t)
			old := nativeRegistrationPolicyTestRecord()
			old.IsClose = 5
			input := NativeAdminRegistrationPolicyInput{Mode: 5, Remark: old.Remark.String, Revision: nativeRegistrationPolicyView(1000, &old).Revision}
			if stale {
				old.CheckCode += "x"
			}
			expectNativeRegistrationPolicyStart(t, mock, old)
			expectNativeRegistrationPolicyRelease(mock)
			result, err := repo.Save(context.Background(), 1000, input)
			if result.WriteAttempted {
				t.Fatal("no-op/stale mode5 attempted a write", result, err)
			}
			if stale {
				if !errors.Is(err, ErrNativeAdminRegistrationPolicyConflict) || result.State != NativeAdminRegistrationPolicyConflict {
					t.Fatal(result, err)
				}
			} else if err != nil || result.State != NativeAdminRegistrationPolicyUnchanged || result.Policy.Mode != 5 {
				t.Fatal(result, err)
			}
		})
	}
}

func TestNativeAdminRegistrationPolicyMode5UnconfirmedReadbackNeverRetries(t *testing.T) {
	for _, kind := range []string{"mode", "private-column", "query-error"} {
		t.Run(kind, func(t *testing.T) {
			repo, mock := nativeRegistrationPolicyTestRepository(t)
			old := nativeRegistrationPolicyTestRecord()
			input := nativeRegistrationPolicyTestInput(&old)
			input.Mode = 5
			expectNativeRegistrationPolicyStart(t, mock, old)
			mock.ExpectExec(regexp.QuoteMeta(nativeRegistrationPolicyUpdateSQL)).WithArgs(nativeRegistrationPolicyTestUpdateArgs(old, input)...).WillReturnResult(sqlmock.NewResult(0, 1))
			fresh := old
			fresh.IsClose, fresh.Remark = 5, sql.NullString{String: input.Remark, Valid: true}
			switch kind {
			case "mode":
				fresh.IsClose = 4
				expectNativeRegistrationPolicyRead(mock, fresh)
			case "private-column":
				fresh.MyOrder += "external change"
				expectNativeRegistrationPolicyRead(mock, fresh)
			case "query-error":
				mock.ExpectQuery(regexp.QuoteMeta(nativeRegistrationPolicyReadSQL)).WithArgs(int64(1000)).WillReturnError(errors.New("controlled readback failure"))
			}
			expectNativeRegistrationPolicyRelease(mock)
			result, err := repo.Save(context.Background(), 1000, input)
			if !result.WriteAttempted || result.State != NativeAdminRegistrationPolicyUnconfirmed || !errors.Is(err, ErrNativeAdminRegistrationPolicyUnconfirmed) {
				t.Fatal(result, err)
			}
		})
	}
	if strings.Split(nativeRegistrationPolicyUpdateSQL, " WHERE ")[0] != "UPDATE `wap_sms_reg` SET `isClose`=?,`remark`=?" {
		t.Fatal("mode5 changed unrelated SMS provider fields")
	}
}
