package repository

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

func TestNativeMemberProfileNicknameTwoStageLimitAndNULL(t *testing.T) {
	m, display, code, err := PlanNativeMemberProfileNickname(legacy.TextFromString("12345678901234567890"), 6, false)
	if err != nil || code != "" || display != "123456789012345" || m.nicknameCandidate != display || !m.checkNickname {
		t.Fatal("first15/unique candidate ordering changed", err)
	}
	final, err := nativeMemberProfileFinalizeNickname(m)
	if err != nil || final.values[0].String != "123456" || m.values[0].String != display {
		t.Fatal("configured left order or mutation alias changed", err)
	}
	if _, _, code, err := PlanNativeMemberProfileNickname(legacy.TextFromString("  "), -1, false); err != nil || code != "NULL" {
		t.Fatal("NULL must precede negative configured left", err)
	}
	if _, _, _, err := PlanNativeMemberProfileNickname(legacy.Text{0xD800}, 16, false); err == nil {
		t.Fatal("malformed UTF16 accepted")
	}
}

func TestNativeMemberProfileNicknameCASUsesOriginalCandidateAndContainsSelf(t *testing.T) {
	snapshot := nativeMemberProfileTestSnapshot(t)
	m, _, _, err := PlanNativeMemberProfileNickname(legacy.TextFromString("abcdefgh"), 3, false)
	if err != nil {
		t.Fatal(err)
	}
	m, err = nativeMemberProfileFinalizeNickname(m)
	if err != nil {
		t.Fatal(err)
	}
	query, args, _, expected, err := nativeMemberProfileMutationSQL(snapshot, m)
	if err != nil || !strings.Contains(query, "LEFT JOIN `user` AS n ON n.`siteid`=? AND n.`nickname`=?") || !strings.Contains(query, "AND n.`userid` IS NULL") || strings.Contains(query, "n.`userid`<>") {
		t.Fatal("unique absence excluded self or used non-atomic read", err)
	}
	if args[0] != int64(1000) || args[1] != "abcdefgh" || args[2] != "abc" || expected[nativeMemberProfileColumn(snapshot.columns, "nickname")].String != "abc" {
		t.Fatal("uniqueness was silently moved after configured left")
	}
	if strings.Count(query, " <=> BINARY ?") != len(snapshot.columns) {
		t.Fatal("nickname omitted raw CAS cells")
	}
}

func TestNativeMemberProfileNicknameRepeatPolicyOnlySkipsUniqueness(t *testing.T) {
	m, _, _, err := PlanNativeMemberProfileNickname(legacy.TextFromString("same-name"), 16, true)
	if err != nil || m.checkNickname {
		t.Fatal("repeat policy ignored", err)
	}
	query, _, _, _, err := nativeMemberProfileMutationSQL(nativeMemberProfileTestSnapshot(t), m)
	if err != nil || strings.Contains(query, "JOIN") || !strings.Contains(query, "`LockUser`<>1") || !strings.Contains(query, "`siteid`=?") {
		t.Fatal("repeat flag bypassed owner/lock CAS", err)
	}
}

func TestNativeMemberProfileAvatarUsesAnyNonEmptyCustomBeforeSystem(t *testing.T) {
	for _, test := range []struct{ system, custom, expected string }{{"63", "bbs/upload/a.gif", "bbs/upload/a.gif"}, {"1", "abc", "abc"}, {"63", "", "63.gif"}, {"", "", ".gif"}} {
		mutation, err := PlanNativeMemberProfileAvatar(legacy.TextFromString(test.system), legacy.TextFromString(test.custom))
		if err != nil || mutation.kind != "avatar" || !slices.Equal(mutation.names, []string{"headimg"}) || mutation.values[0].String != test.expected {
			t.Fatal("avatar priority changed based on markup's advisory 7-character note", err)
		}
	}
	if _, err := PlanNativeMemberProfileAvatar(legacy.TextFromString("1"), legacy.Text{0xD800}); err == nil {
		t.Fatal("malformed avatar persisted")
	}
}

func TestNativeMemberProfileAvatarCASOnlyChangesHeadImage(t *testing.T) {
	snapshot := nativeMemberProfileTestSnapshot(t)
	m, err := PlanNativeMemberProfileAvatar(legacy.TextFromString("1"), legacy.TextFromString("bbs/upload/p.gif"))
	if err != nil {
		t.Fatal(err)
	}
	query, _, _, expected, err := nativeMemberProfileMutationSQL(snapshot, m)
	if err != nil || !strings.HasPrefix(query, "UPDATE `user` SET `headimg`=? WHERE ") {
		t.Fatal("avatar field whitelist changed", err)
	}
	for i, name := range snapshot.columns {
		if name != "headimg" && expected[i] != snapshot.cells[i] {
			t.Fatal("avatar changed another field", name)
		}
	}
}

// Detached command-lease fixtures do not qualify a production matched-row
// pool. They exercise the same guarded leaf called after OpenCommand succeeds.
func nativeMemberProfileCommandFixture(t *testing.T) (*NativeMemberProfileRepository, sqlmock.Sqlmock, *sql.Conn, NativeMemberProfileSnapshot) {
	t.Helper()
	accounts, mock := nativeDirectAccountTestRepository(t)
	ddl := nativeDirectAccountUserDDL(t, true)
	columns := nativeDefaultsSchemaColumns(ddl)
	base := nativeMemberProfileTestSnapshot(t)
	cells := nativeDirectAccountFixture(columns)
	for _, name := range []string{"userid", "siteid", "password", "SidTimeOut", "managerlvl", "LockUser"} {
		cells[nativeMemberProfileColumn(columns, name)] = base.cells[nativeMemberProfileColumn(base.columns, name)]
	}
	snapshot := NativeMemberProfileSnapshot{member: base.member, columns: columns, cells: cells}
	r := &NativeMemberProfileRepository{pool: accounts.Pool, schema: NativeAdminUserBulkLockSchema{UserDDL: ddl}, columns: columns}
	return r, mock, nativeDirectAccountLease(t, accounts), snapshot
}

func nativeMemberProfileNicknameExpectation(mock sqlmock.Sqlmock, candidate string, exists bool) {
	rows := sqlmock.NewRows([]string{"userid"})
	if exists {
		rows.AddRow(int64(1001))
	}
	mock.ExpectQuery(regexp.QuoteMeta("SELECT `userid` FROM `user` WHERE `siteid`=? AND `nickname`=? LIMIT 1")).WithArgs(int64(1000), candidate).WillReturnRows(rows)
}

func TestNativeMemberProfileNicknameLeaseSelfExistsBeforeConfiguredLeftNoWrite(t *testing.T) {
	r, mock, conn, snapshot := nativeMemberProfileCommandFixture(t)
	mutation, _, _, err := PlanNativeMemberProfileNickname(legacy.TextFromString("same-name"), -1, false)
	if err != nil {
		t.Fatal(err)
	}
	nativeBulkRepositoryGuard(mock, r.schema.UserDDL)
	nativeBulkRepositorySnapshot(mock, r.columns, 1000, 1001, snapshot.cells)
	nativeMemberProfileNicknameExpectation(mock, "same-name", true)
	receipt, err := r.writeOnLease(context.Background(), conn, snapshot, mutation)
	if !errors.Is(err, ErrNativeMemberProfileNicknameExists) || receipt.Attempted || receipt.Committed || receipt.ReadBackVerified || receipt.State != "nickname_exists" {
		t.Fatal("self uniqueness or original pre-left branch changed", receipt, err)
	}
}

func TestNativeMemberProfileNicknameLeaseSuccessFullReadback(t *testing.T) {
	r, mock, conn, snapshot := nativeMemberProfileCommandFixture(t)
	mutation, _, _, err := PlanNativeMemberProfileNickname(legacy.TextFromString("new-name"), 3, false)
	if err != nil {
		t.Fatal(err)
	}
	final, err := nativeMemberProfileFinalizeNickname(mutation)
	if err != nil {
		t.Fatal(err)
	}
	query, args, _, expected, err := nativeMemberProfileMutationSQL(snapshot, final)
	if err != nil {
		t.Fatal(err)
	}
	nativeBulkRepositoryGuard(mock, r.schema.UserDDL)
	nativeBulkRepositorySnapshot(mock, r.columns, 1000, 1001, snapshot.cells)
	nativeMemberProfileNicknameExpectation(mock, "new-name", false)
	nativeBulkRepositoryGuard(mock, r.schema.UserDDL)
	mock.ExpectExec(regexp.QuoteMeta(query)).WithArgs(nativeDirectAccountArgs(args)...).WillReturnResult(sqlmock.NewResult(0, 1))
	nativeBulkRepositorySnapshot(mock, r.columns, 1000, 1001, expected)
	nativeBulkRepositoryGuard(mock, r.schema.UserDDL)
	receipt, err := r.writeOnLease(context.Background(), conn, snapshot, mutation)
	if err != nil || !receipt.Attempted || !receipt.Committed || !receipt.ReadBackVerified || receipt.Affected != 1 || receipt.Kind != "nickname" || receipt.PasswordSessionsInvalidated {
		t.Fatal("real nickname leaf did not confirm exact readback", receipt, err)
	}
}

func TestNativeMemberProfileNicknameLeaseRaceExecAndReadbackFailuresStayHonest(t *testing.T) {
	for _, failure := range []string{"race_zero", "exec", "readback_error", "changed_unrelated"} {
		t.Run(failure, func(t *testing.T) {
			r, mock, conn, snapshot := nativeMemberProfileCommandFixture(t)
			mutation, _, _, err := PlanNativeMemberProfileNickname(legacy.TextFromString("new-name"), 16, false)
			if err != nil {
				t.Fatal(err)
			}
			query, args, _, expected, err := nativeMemberProfileMutationSQL(snapshot, mutation)
			if err != nil {
				t.Fatal(err)
			}
			nativeBulkRepositoryGuard(mock, r.schema.UserDDL)
			nativeBulkRepositorySnapshot(mock, r.columns, 1000, 1001, snapshot.cells)
			nativeMemberProfileNicknameExpectation(mock, "new-name", false)
			nativeBulkRepositoryGuard(mock, r.schema.UserDDL)
			exec := mock.ExpectExec(regexp.QuoteMeta(query)).WithArgs(nativeDirectAccountArgs(args)...)
			if failure == "exec" {
				exec.WillReturnError(errors.New("command interrupted"))
			} else if failure == "race_zero" {
				exec.WillReturnResult(sqlmock.NewResult(0, 0))
			} else {
				exec.WillReturnResult(sqlmock.NewResult(0, 1))
				if failure == "readback_error" {
					mock.ExpectQuery(regexp.QuoteMeta(nativeAdminDirectUserSnapshotSQL(r.columns))).WithArgs(int64(1001), int64(1000)).WillReturnError(errors.New("readback interrupted"))
				} else {
					after := slices.Clone(expected)
					after[nativeMemberProfileColumn(r.columns, "mobile")] = sql.NullString{String: "unexpected-change", Valid: true}
					nativeBulkRepositorySnapshot(mock, r.columns, 1000, 1001, after)
				}
			}
			receipt, err := r.writeOnLease(context.Background(), conn, snapshot, mutation)
			if err == nil || !receipt.Attempted || receipt.ReadBackVerified {
				t.Fatal("failed leaf manufactured confirmation", receipt, err)
			}
			if failure == "race_zero" {
				if receipt.State != "not_matched" || receipt.Committed {
					t.Fatal("CAS miss called a commit", receipt)
				}
			} else if !errors.Is(err, ErrNativeMemberProfileUnconfirmed) {
				t.Fatal("uncertain attempt lost retry prohibition", err)
			}
			if (failure == "readback_error" || failure == "changed_unrelated") && !receipt.Committed {
				t.Fatal("completed commit was erased", receipt)
			}
		})
	}
}
