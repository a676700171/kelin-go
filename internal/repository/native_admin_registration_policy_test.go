package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

func nativeRegistrationPolicyTestRepository(t *testing.T) (NativeAdminRegistrationPolicyRepository, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		_ = db.Close()
	})
	return NativeAdminRegistrationPolicyRepository{
		Runtime: &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) {
			return &WAPBLLConnection{CommandDB: db}, nil
		}},
		Instance: legacy.TextFromString("native-policy-test"),
	}, mock
}

func nativeRegistrationPolicyTestRecord() nativeRegistrationPolicyRecord {
	return nativeRegistrationPolicyRecord{
		ID: 19, SiteID: 1000, MyOrder: "unchanged-order'\x00", MyOrderID: 23,
		CheckCode: "receiving-code", IsClose: 0,
		Remark:      sql.NullString{String: "old remark", Valid: true},
		HangBiaoShi: sql.NullInt64{Int64: 9, Valid: true},
	}
}

func nativeRegistrationPolicyTestRows(records ...nativeRegistrationPolicyRecord) *sqlmock.Rows {
	rows := sqlmock.NewRows(smsRegColumns)
	for _, record := range records {
		remark, _ := record.Remark.Value()
		first, _ := record.FirstName.Value()
		hang, _ := record.HangBiaoShi.Value()
		rows.AddRow(record.ID, record.SiteID, record.MyOrder, record.MyOrderID, record.CheckCode, record.IsClose, remark, first, hang)
	}
	return rows
}

func expectNativeRegistrationPolicyRead(mock sqlmock.Sqlmock, records ...nativeRegistrationPolicyRecord) {
	mock.ExpectQuery(regexp.QuoteMeta(nativeRegistrationPolicyReadSQL)).WithArgs(int64(1000)).WillReturnRows(nativeRegistrationPolicyTestRows(records...))
}

func expectNativeRegistrationPolicyStart(t *testing.T, mock sqlmock.Sqlmock, records ...nativeRegistrationPolicyRecord) {
	t.Helper()
	expectSMSRegGuard(t, mock)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT GET_LOCK(?,0)")).WithArgs("kelin-go:smsreg:1000").WillReturnRows(sqlmock.NewRows([]string{"lock"}).AddRow(1))
	expectNativeRegistrationPolicyRead(mock, records...)
}

func expectNativeRegistrationPolicyRelease(mock sqlmock.Sqlmock) {
	mock.ExpectQuery(regexp.QuoteMeta("SELECT RELEASE_LOCK(?)")).WithArgs("kelin-go:smsreg:1000").WillReturnRows(sqlmock.NewRows([]string{"released"}).AddRow(1))
}

func nativeRegistrationPolicyTestInput(record *nativeRegistrationPolicyRecord) NativeAdminRegistrationPolicyInput {
	return NativeAdminRegistrationPolicyInput{Mode: 4, Remark: "new remark", Revision: nativeRegistrationPolicyView(1000, record).Revision}
}

func nativeRegistrationPolicyTestUpdateArgs(record nativeRegistrationPolicyRecord, input NativeAdminRegistrationPolicyInput) []driver.Value {
	remark, _ := record.Remark.Value()
	first, _ := record.FirstName.Value()
	hang, _ := record.HangBiaoShi.Value()
	return []driver.Value{int64(input.Mode), input.Remark, record.ID, record.SiteID, record.MyOrder, record.MyOrderID, record.CheckCode, int64(record.IsClose), remark, first, hang}
}

func TestNativeAdminRegistrationPolicyCompleteReadAndPrivateRevision(t *testing.T) {
	for _, scenario := range []string{"present", "absent", "duplicate", "nullable"} {
		t.Run(scenario, func(t *testing.T) {
			repository, mock := nativeRegistrationPolicyTestRepository(t)
			expectSMSRegGuard(t, mock)
			record := nativeRegistrationPolicyTestRecord()
			switch scenario {
			case "absent":
				expectNativeRegistrationPolicyRead(mock)
			case "duplicate":
				second := record
				second.ID++
				expectNativeRegistrationPolicyRead(mock, record, second)
			case "nullable":
				record.Remark, record.HangBiaoShi = sql.NullString{}, sql.NullInt64{}
				expectNativeRegistrationPolicyRead(mock, record)
			default:
				expectNativeRegistrationPolicyRead(mock, record)
			}
			policy, err := repository.Read(context.Background(), 1000)
			if scenario == "duplicate" {
				if !errors.Is(err, ErrNativeAdminRegistrationPolicyConflict) || policy.Exists {
					t.Fatal(policy, err)
				}
				return
			}
			if err != nil || policy.SiteID != 1000 || len(policy.Revision) != 64 || policy.Exists != (scenario != "absent") {
				t.Fatal(policy, err)
			}
			if scenario == "nullable" && (!policy.RemarkIsNull || policy.Remark != "") {
				t.Fatal("NULL remark became empty stored text", policy)
			}
			data, err := json.Marshal(policy)
			if err != nil || strings.Contains(string(data), record.MyOrder) || strings.Contains(string(data), record.CheckCode) {
				t.Fatal("page policy leaked full SMS record", err)
			}
		})
	}
}

func TestNativeAdminRegistrationPolicyRevisionCoversAllStoredFieldsAndNulls(t *testing.T) {
	record := nativeRegistrationPolicyTestRecord()
	base := nativeRegistrationPolicyView(1000, &record).Revision
	for _, mutate := range []func(*nativeRegistrationPolicyRecord){
		func(r *nativeRegistrationPolicyRecord) { r.ID++ },
		func(r *nativeRegistrationPolicyRecord) { r.SiteID++ },
		func(r *nativeRegistrationPolicyRecord) { r.MyOrder += "x" },
		func(r *nativeRegistrationPolicyRecord) { r.MyOrderID++ },
		func(r *nativeRegistrationPolicyRecord) { r.CheckCode += "x" },
		func(r *nativeRegistrationPolicyRecord) { r.IsClose++ },
		func(r *nativeRegistrationPolicyRecord) { r.Remark = sql.NullString{} },
		func(r *nativeRegistrationPolicyRecord) { r.FirstName = sql.NullString{Valid: true} },
		func(r *nativeRegistrationPolicyRecord) { r.HangBiaoShi = sql.NullInt64{} },
	} {
		changed := record
		mutate(&changed)
		if nativeRegistrationPolicyView(1000, &changed).Revision == base {
			t.Fatal("complete-row change was not detected")
		}
	}
	if nativeRegistrationPolicyView(1001, nil).Revision == nativeRegistrationPolicyView(1000, nil).Revision {
		t.Fatal("absent-row revision does not cover authenticated site")
	}
}

func TestNativeAdminRegistrationPolicyUpdateOnlyTwoFieldsAndReadBack(t *testing.T) {
	repository, mock := nativeRegistrationPolicyTestRepository(t)
	old := nativeRegistrationPolicyTestRecord()
	input := nativeRegistrationPolicyTestInput(&old)
	expectNativeRegistrationPolicyStart(t, mock, old)
	mock.ExpectExec(regexp.QuoteMeta(nativeRegistrationPolicyUpdateSQL)).WithArgs(nativeRegistrationPolicyTestUpdateArgs(old, input)...).WillReturnResult(sqlmock.NewResult(0, 1))
	fresh := old
	fresh.IsClose, fresh.Remark = input.Mode, sql.NullString{String: input.Remark, Valid: true}
	expectNativeRegistrationPolicyRead(mock, fresh)
	expectNativeRegistrationPolicyRelease(mock)
	result, err := repository.Save(context.Background(), 1000, input)
	if err != nil || result.State != NativeAdminRegistrationPolicySaved || !result.WriteAttempted || result.Policy != nativeRegistrationPolicyView(1000, &fresh) {
		t.Fatal(result, err)
	}
	set := strings.Split(nativeRegistrationPolicyUpdateSQL, " WHERE ")[0]
	if set != "UPDATE `wap_sms_reg` SET `isClose`=?,`remark`=?" {
		t.Fatal("unrelated SMS fields are in SET", set)
	}
}

func TestNativeAdminRegistrationPolicyInsertOriginalDefaultsAndReadBack(t *testing.T) {
	repository, mock := nativeRegistrationPolicyTestRepository(t)
	input := nativeRegistrationPolicyTestInput(nil)
	expectNativeRegistrationPolicyStart(t, mock)
	mock.ExpectExec(regexp.QuoteMeta(nativeRegistrationPolicyInsertSQL)).WithArgs(int64(1000), "", int64(0), "", int64(4), "new remark", "", int64(0), int64(1000)).WillReturnResult(sqlmock.NewResult(201, 1))
	fresh := nativeRegistrationPolicyRecord{
		ID: 201, SiteID: 1000, IsClose: 4, Remark: sql.NullString{String: "new remark", Valid: true},
		FirstName: sql.NullString{Valid: true}, HangBiaoShi: sql.NullInt64{Valid: true},
	}
	expectNativeRegistrationPolicyRead(mock, fresh)
	expectNativeRegistrationPolicyRelease(mock)
	result, err := repository.Save(context.Background(), 1000, input)
	if err != nil || result.State != NativeAdminRegistrationPolicySaved || result.Policy.RecordID != 201 || !result.WriteAttempted {
		t.Fatal(result, err)
	}
}

func TestNativeAdminRegistrationPolicyInvalidInputsDoNotOpenStorage(t *testing.T) {
	for _, scenario := range []string{"site", "negative", "mode", "width", "utf8", "revision", "missing"} {
		t.Run(scenario, func(t *testing.T) {
			repository, _ := nativeRegistrationPolicyTestRepository(t)
			input, site := nativeRegistrationPolicyTestInput(nil), int64(1000)
			switch scenario {
			case "site":
				site = 0
			case "negative":
				input.Mode = -1
			case "mode":
				input.Mode = 6
			case "width":
				input.Remark = strings.Repeat("\U0001f600", 101)
			case "utf8":
				input.Remark = string([]byte{0xff})
			case "revision":
				input.Revision = strings.Repeat("z", 64)
			case "missing":
				input.Revision = ""
			}
			result, err := repository.Save(context.Background(), site, input)
			if !errors.Is(err, ErrNativeAdminRegistrationPolicyInvalid) || result.WriteAttempted || result.State != NativeAdminRegistrationPolicyNotWritten {
				t.Fatal(result, err)
			}
		})
	}
	for _, mode := range []int32{0, 1, 2, 3, 4, 5} {
		input := nativeRegistrationPolicyTestInput(nil)
		input.Mode, input.Remark = mode, strings.Repeat("\U0001f600", 100)
		if err := validateNativeRegistrationPolicyInput(1000, input); err != nil {
			t.Fatal(mode, err)
		}
	}
}

func TestNativeAdminRegistrationPolicyConflictsAndUnchangedDoNotWrite(t *testing.T) {
	for _, scenario := range []string{"stale", "other-site-revision", "duplicate", "unchanged"} {
		t.Run(scenario, func(t *testing.T) {
			repository, mock := nativeRegistrationPolicyTestRepository(t)
			old := nativeRegistrationPolicyTestRecord()
			input := nativeRegistrationPolicyTestInput(&old)
			switch scenario {
			case "stale":
				changed := old
				changed.CheckCode = "changed-code"
				expectNativeRegistrationPolicyStart(t, mock, changed)
			case "other-site-revision":
				input.Revision = nativeRegistrationPolicyView(1001, &old).Revision
				expectNativeRegistrationPolicyStart(t, mock, old)
			case "duplicate":
				second := old
				second.ID++
				expectNativeRegistrationPolicyStart(t, mock, old, second)
			case "unchanged":
				input.Mode, input.Remark = old.IsClose, old.Remark.String
				expectNativeRegistrationPolicyStart(t, mock, old)
			}
			expectNativeRegistrationPolicyRelease(mock)
			result, err := repository.Save(context.Background(), 1000, input)
			if result.WriteAttempted {
				t.Fatal("conflict/no-op attempted a write", result, err)
			}
			if scenario == "unchanged" {
				if err != nil || result.State != NativeAdminRegistrationPolicyUnchanged {
					t.Fatal(result, err)
				}
			} else if !errors.Is(err, ErrNativeAdminRegistrationPolicyConflict) || result.State != NativeAdminRegistrationPolicyConflict {
				t.Fatal(result, err)
			}
		})
	}
}

type nativeRegistrationPolicyIdentityError struct{ failure error }

func (r nativeRegistrationPolicyIdentityError) LastInsertId() (int64, error) { return 0, r.failure }
func (r nativeRegistrationPolicyIdentityError) RowsAffected() (int64, error) { return 1, nil }

func TestNativeAdminRegistrationPolicyWriteFailuresNeverRetryOrClaimSuccess(t *testing.T) {
	for _, scenario := range []string{"exec", "affected", "zero", "many", "read", "missing", "mode", "sms", "duplicate", "identity"} {
		t.Run(scenario, func(t *testing.T) {
			repository, mock := nativeRegistrationPolicyTestRepository(t)
			old := nativeRegistrationPolicyTestRecord()
			input := nativeRegistrationPolicyTestInput(&old)
			if scenario == "identity" {
				input = nativeRegistrationPolicyTestInput(nil)
				expectNativeRegistrationPolicyStart(t, mock)
			} else {
				expectNativeRegistrationPolicyStart(t, mock, old)
			}
			failure := errors.New("controlled write/readback failure")
			query := nativeRegistrationPolicyUpdateSQL
			if scenario == "identity" {
				query = nativeRegistrationPolicyInsertSQL
			}
			exec := mock.ExpectExec(regexp.QuoteMeta(query))
			switch scenario {
			case "exec":
				exec.WillReturnError(failure)
			case "affected":
				exec.WillReturnResult(sqlmock.NewErrorResult(failure))
			case "zero":
				exec.WillReturnResult(sqlmock.NewResult(0, 0))
			case "many":
				exec.WillReturnResult(sqlmock.NewResult(0, 2))
			case "identity":
				exec.WillReturnResult(nativeRegistrationPolicyIdentityError{failure})
			default:
				exec.WillReturnResult(sqlmock.NewResult(0, 1))
				fresh := old
				fresh.IsClose, fresh.Remark = input.Mode, sql.NullString{String: input.Remark, Valid: true}
				switch scenario {
				case "read":
					mock.ExpectQuery(regexp.QuoteMeta(nativeRegistrationPolicyReadSQL)).WithArgs(int64(1000)).WillReturnError(failure)
				case "missing":
					expectNativeRegistrationPolicyRead(mock)
				case "mode":
					fresh.IsClose--
					expectNativeRegistrationPolicyRead(mock, fresh)
				case "sms":
					fresh.FirstName = sql.NullString{String: "changed", Valid: true}
					expectNativeRegistrationPolicyRead(mock, fresh)
				case "duplicate":
					second := fresh
					second.ID++
					expectNativeRegistrationPolicyRead(mock, fresh, second)
				}
			}
			expectNativeRegistrationPolicyRelease(mock)
			result, err := repository.Save(context.Background(), 1000, input)
			if !result.WriteAttempted {
				t.Fatal("missing attempt status", result, err)
			}
			if scenario == "zero" {
				if result.State != NativeAdminRegistrationPolicyConflict || !errors.Is(err, ErrNativeAdminRegistrationPolicyConflict) {
					t.Fatal(result, err)
				}
			} else if result.State != NativeAdminRegistrationPolicyUnconfirmed || !errors.Is(err, ErrNativeAdminRegistrationPolicyUnconfirmed) {
				t.Fatal(result, err)
			}
		})
	}
}

func TestNativeAdminRegistrationPolicyAdvisoryLockBusyAndReleaseFailure(t *testing.T) {
	t.Run("busy", func(t *testing.T) {
		repository, mock := nativeRegistrationPolicyTestRepository(t)
		expectSMSRegGuard(t, mock)
		mock.ExpectQuery(regexp.QuoteMeta("SELECT GET_LOCK(?,0)")).WithArgs("kelin-go:smsreg:1000").WillReturnRows(sqlmock.NewRows([]string{"lock"}).AddRow(0))
		result, err := repository.Save(context.Background(), 1000, nativeRegistrationPolicyTestInput(nil))
		if result.WriteAttempted || result.State != NativeAdminRegistrationPolicyConflict || !errors.Is(err, ErrNativeAdminRegistrationPolicyConflict) {
			t.Fatal(result, err)
		}
	})
	t.Run("release-after-write", func(t *testing.T) {
		repository, mock := nativeRegistrationPolicyTestRepository(t)
		old := nativeRegistrationPolicyTestRecord()
		input := nativeRegistrationPolicyTestInput(&old)
		expectNativeRegistrationPolicyStart(t, mock, old)
		mock.ExpectExec(regexp.QuoteMeta(nativeRegistrationPolicyUpdateSQL)).WillReturnResult(sqlmock.NewResult(0, 1))
		fresh := old
		fresh.IsClose, fresh.Remark = input.Mode, sql.NullString{String: input.Remark, Valid: true}
		expectNativeRegistrationPolicyRead(mock, fresh)
		failure := errors.New("controlled release failed")
		mock.ExpectQuery(regexp.QuoteMeta("SELECT RELEASE_LOCK(?)")).WithArgs("kelin-go:smsreg:1000").WillReturnError(failure)
		result, err := repository.Save(context.Background(), 1000, input)
		if result.State != NativeAdminRegistrationPolicyUnconfirmed || !errors.Is(err, failure) || !errors.Is(err, ErrNativeAdminRegistrationPolicyUnconfirmed) {
			t.Fatal(result, err)
		}
	})
}

func TestNativeAdminRegistrationPolicyOldMetadataAndSessionGuardRemainRequired(t *testing.T) {
	repository, mock := nativeRegistrationPolicyTestRepository(t)
	mock.ExpectQuery(regexp.QuoteMeta(smsRegSessionQuery)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles", "packet", "increment", "offset"}).AddRow("STRICT_ALL_TABLES", "+08:00", 0, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE", 65536, 1, 1))
	result, err := repository.Save(context.Background(), 1000, nativeRegistrationPolicyTestInput(nil))
	if result.WriteAttempted || !errors.Is(err, ErrWAPSMSRegStoragePending) {
		t.Fatal("autocommit guard was bypassed", result, err)
	}
}

func TestNativeAdminRegistrationPolicyStoredProjectionAndDomains(t *testing.T) {
	for _, scenario := range []string{"projection", "other-site", "int32", "text-null", "invalid-text", "row-error"} {
		t.Run(scenario, func(t *testing.T) {
			repository, mock := nativeRegistrationPolicyTestRepository(t)
			expectSMSRegGuard(t, mock)
			rows := sqlmock.NewRows(smsRegColumns)
			values := []driver.Value{int64(19), int64(1000), "order", int64(0), "code", int64(0), nil, nil, nil}
			switch scenario {
			case "projection":
				rows = sqlmock.NewRows([]string{"id"})
			case "other-site":
				values[1] = int64(9999)
			case "int32":
				values[5] = int64(2147483648)
			case "text-null":
				values[2] = nil
			case "invalid-text":
				values[6] = string([]byte{0xff})
			case "row-error":
				rows.RowError(0, errors.New("controlled row failed"))
			}
			if scenario != "projection" {
				rows.AddRow(values...)
			}
			mock.ExpectQuery(regexp.QuoteMeta(nativeRegistrationPolicyReadSQL)).WithArgs(int64(1000)).WillReturnRows(rows)
			policy, err := repository.Read(context.Background(), 1000)
			if err == nil || policy.Exists {
				t.Fatal("unproved stored domain admitted", policy, err)
			}
		})
	}
}

func TestNativeAdminRegistrationPolicyCompleteRuntimeDDLIsNativeOnly(t *testing.T) {
	data, err := os.ReadFile("testdata/native_admin_registration_policy_runtime_ddl.txt")
	if err != nil {
		t.Fatal(err)
	}
	runtime := strings.TrimSuffix(string(data), "\n")
	if !nativeRegistrationPolicyDDLProven(runtime) || smsRegDDLProven(runtime) || !nativeRegistrationPolicyDDLProven(smsRegWitnessedDDL) {
		t.Fatal("complete runtime profile was not isolated to the native adapter")
	}
	if !nativeRegistrationPolicyDDLProven(strings.Replace(runtime, "AUTO_INCREMENT=3 ", "", 1)) {
		t.Fatal("legitimate untouched allocator was not normalized")
	}
	if nativeRegistrationPolicyDDLProven(smsRegWitnessedDDL + " ROW_FORMAT=DYNAMIC") {
		t.Fatal("unobserved mixed profile was admitted")
	}
	for _, change := range [][2]string{
		{"ROW_FORMAT=DYNAMIC", "ROW_FORMAT=COMPACT"},
		{"`siteid` bigint NOT NULL", "`siteid` bigint DEFAULT NULL"},
		{"varchar(200)", "varchar(201)"},
		{"KEY `PK_sms_siteid`", "UNIQUE KEY `PK_sms_siteid`"},
		{"ENGINE=InnoDB", "ENGINE=MyISAM"},
		{"COLLATE=utf8mb4_bin", "COLLATE=utf8mb4_general_ci"},
	} {
		if nativeRegistrationPolicyDDLProven(strings.Replace(runtime, change[0], change[1], 1)) {
			t.Fatal("unwitnessed schema change admitted", change[0])
		}
	}
}
