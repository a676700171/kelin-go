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
)

// Controlled lease tests use the existing SQL mock helpers. They do not claim
// matched-row provenance, actual current schema capture, or real DB effects.
type nativeExpiryRepositoryAuthority struct {
	admission     NativeAdminUserAccessExpiryAdmission
	calls, denyAt int
	observe       func(NativeAdminUserAccessExpirySnapshot)
}

func (f *nativeExpiryRepositoryAuthority) AuthorizeNativeAdminUserAccessExpiry(ctx context.Context, snapshot NativeAdminUserAccessExpirySnapshot) (NativeAdminUserAccessExpiryAdmission, error) {
	f.calls++
	if f.observe != nil {
		f.observe(snapshot)
	}
	if f.calls == f.denyAt {
		return NativeAdminUserAccessExpiryAdmission{}, ErrNativeAdminUserAccessExpiryDenied
	}
	return f.admission, ctx.Err()
}

func nativeExpiryRepositoryAdmission(role string, site, user int64) NativeAdminUserAccessExpiryAdmission {
	return NativeAdminUserAccessExpiryAdmission{ScopeSiteID: 1000, ActorSiteID: 1000, ActorID: 1001, OwnerID: 1000, TargetSiteID: site, UserID: user, ActorRole: role}
}

func nativeExpiryRepositoryTarget(t *testing.T, columns []string, site, user int64) ([]sql.NullString, NativeAdminUserAccessExpirySnapshot) {
	t.Helper()
	cells := nativeBulkRepositoryCells(columns, site, user, "02", sql.NullString{String: "0", Valid: true})
	cells[slices.Index(columns, "SessionTimeout")] = sql.NullString{String: "9007199254740993", Valid: true}
	cells[slices.Index(columns, "endTime")] = sql.NullString{String: "2026-11-16 00:00:00.007", Valid: true}
	s, err := nativeAdminUserAccessExpirySnapshot(user, site, cells[slices.Index(columns, "SessionTimeout")], cells[slices.Index(columns, "endTime")])
	if err != nil {
		t.Fatal(err)
	}
	return cells, s
}

func TestNativeAdminUserAccessExpirySQLOnlyTwoFieldsAndFullRawCAS(t *testing.T) {
	columns := []string{"userid", "siteid", "managerlvl", "LockUser", "SessionTimeout", "endTime", "RMB", "SidTimeOut"}
	for _, role := range []string{"00", "01"} {
		admission := nativeExpiryRepositoryAdmission(role, 1000, 1007)
		old, s := nativeExpiryRepositoryTarget(t, columns, 1000, 1007)
		actor := nativeBulkRepositoryCells(columns, 1000, 1001, role, sql.NullString{String: "0", Valid: true})
		owner := nativeBulkRepositoryCells(columns, 1000, 1000, "01", sql.NullString{String: "0", Valid: true})
		before := slices.Clone(old)
		query, args, packet, err := nativeAdminUserAccessExpirySQL(columns, old, actor, owner, admission)
		if err != nil || !strings.Contains(query, "SET t.`SessionTimeout`=0,t.`endTime`=NULL WHERE") || strings.Count(query, " SET ") != 1 || !strings.Contains(query, "t.`userid`=? AND t.`siteid`=?") || strings.Contains(query, "SET t.`SidTimeOut`") || strings.Contains(query, "DATEDIFF") || !slices.Equal(old, before) || packet <= int64(len(query)) {
			t.Fatal(query, args, packet, err)
		}
		for _, alias := range []string{"t", "a", "o"} {
			for _, column := range columns {
				if !strings.Contains(query, "BINARY "+alias+".`"+column+"` <=> BINARY ?") {
					t.Fatal("protected raw cell missing", alias, column)
				}
			}
		}
		foundRaw := false
		for _, arg := range args {
			if arg == s.RawEndTime.String {
				foundRaw = true
			}
		}
		if !foundRaw {
			t.Fatal("raw millisecond CAS was replaced with helper seconds", args)
		}
		old[slices.Index(columns, "endTime")] = sql.NullString{String: "2026-11-16 00:00:00.999", Valid: true}
		if !errors.Is(nativeAdminUserAccessExpiryExpected(columns, old, s), ErrNativeAdminUserAccessExpiryConflict) {
			t.Fatal("same display seconds concealed renewal")
		}
	}
	if nativeExpiryRepositoryAdmission("01", 2000, 1007).Valid() || !nativeExpiryRepositoryAdmission("00", 2000, 1007).Valid() {
		t.Fatal("global/site admission changed")
	}
}

func TestNativeAdminUserAccessExpiryConstructorRequiresRealPoolAndCurrentDDL(t *testing.T) {
	fixture, _ := nativeDirectAccountTestRepository(t)
	authorizer := &nativeExpiryRepositoryAuthority{}
	for _, ddl := range []string{"", "CREATE TABLE user (userid bigint)", nativeDirectAccountUserDDL(t, true)} {
		if _, err := NewNativeAdminDirectUserAccessExpiryRepository(fixture.Pool, NativeAdminUserBulkLockSchema{UserDDL: ddl}, authorizer); !errors.Is(err, ErrNativeAdminUserAccessExpiryDependency) {
			t.Fatal("mock/read alias or guessed DDL qualified", err)
		}
	}
	var typedNil *nativeExpiryRepositoryAuthority
	if !nativeAdminUserAccessExpiryMissing(typedNil) {
		t.Fatal("typed nil authority accepted")
	}
	ddl := nativeDirectAccountUserDDL(t, true)
	if nativeAdminUserBulkDDLMatches(ddl, strings.Replace(ddl, "`endTime` datetime(3)", "`endTime` datetime(6)", 1)) {
		t.Fatal("precision drift admitted by writer witness")
	}
}

func TestNativeAdminUserAccessExpiryLeaseClearReadbackAndScope(t *testing.T) {
	for _, c := range []struct {
		name, role string
		site, user int64
	}{{"ordinary", "01", 1000, 1007}, {"cross-site-global", "00", 2000, 1007}, {"self", "01", 1000, 1001}} {
		t.Run(c.name, func(t *testing.T) {
			fixture, mock := nativeDirectAccountTestRepository(t)
			conn := nativeDirectAccountLease(t, fixture)
			ddl := nativeDirectAccountUserDDL(t, true)
			columns := nativeDefaultsSchemaColumns(ddl)
			admission := nativeExpiryRepositoryAdmission(c.role, c.site, c.user)
			authority := &nativeExpiryRepositoryAuthority{admission: admission}
			repo := &NativeAdminDirectUserAccessExpiryRepository{pool: fixture.Pool, schema: NativeAdminUserBulkLockSchema{UserDDL: ddl}, columns: columns, authorizer: authority}
			old, s := nativeExpiryRepositoryTarget(t, columns, c.site, c.user)
			actor := nativeBulkRepositoryCells(columns, 1000, 1001, c.role, sql.NullString{String: "0", Valid: true})
			if c.user == 1001 {
				actor = slices.Clone(old)
				actor[slices.Index(columns, "managerlvl")] = sql.NullString{String: c.role, Valid: true}
				old = slices.Clone(actor)
			}
			owner := nativeBulkRepositoryCells(columns, 1000, 1000, "01", sql.NullString{String: "0", Valid: true})
			nativeBulkRepositoryGuard(mock, ddl)
			nativeBulkRepositorySnapshot(mock, columns, 1000, 1001, actor)
			nativeBulkRepositorySnapshot(mock, columns, 1000, 1000, owner)
			nativeBulkRepositorySnapshot(mock, columns, c.site, c.user, old)
			query, args, _, err := nativeAdminUserAccessExpirySQL(columns, old, actor, owner, admission)
			if err != nil {
				t.Fatal(err)
			}
			nativeBulkRepositoryGuard(mock, ddl)
			mock.ExpectExec(regexp.QuoteMeta(query)).WithArgs(nativeDirectAccountArgs(args)...).WillReturnResult(sqlmock.NewResult(0, 1))
			after := slices.Clone(old)
			after[slices.Index(columns, "SessionTimeout")] = sql.NullString{String: "0", Valid: true}
			after[slices.Index(columns, "endTime")] = sql.NullString{}
			nativeBulkRepositorySnapshot(mock, columns, c.site, c.user, after)
			nativeBulkRepositoryGuard(mock, ddl)
			receipt, err := repo.clearOnLease(context.Background(), conn, s, admission)
			if err != nil || receipt.State != "clear_confirmed" || !receipt.Attempted || !receipt.Confirmed || receipt.Affected != 1 || authority.calls != 2 {
				t.Fatal(receipt, authority.calls, err)
			}
		})
	}
}

func TestNativeAdminUserAccessExpiryLeaseRenewalDeniedFailuresAndNoRetry(t *testing.T) {
	for _, scenario := range []string{"renewal", "identity-drift", "actor-locked", "owner-locked", "actor-role", "actor-site", "owner-site", "permission-before", "exec", "rows-error", "zero", "multiple", "negative", "readback-drift", "readback-identity", "readback-endtime", "readback-missing", "permission-after", "postguard"} {
		t.Run(scenario, func(t *testing.T) {
			fixture, mock := nativeDirectAccountTestRepository(t)
			conn := nativeDirectAccountLease(t, fixture)
			ddl := nativeDirectAccountUserDDL(t, true)
			columns := nativeDefaultsSchemaColumns(ddl)
			admission := nativeExpiryRepositoryAdmission("01", 1000, 1007)
			authority := &nativeExpiryRepositoryAuthority{admission: admission}
			if scenario == "permission-before" {
				authority.denyAt = 1
			}
			if scenario == "permission-after" {
				authority.denyAt = 2
			}
			repo := &NativeAdminDirectUserAccessExpiryRepository{pool: fixture.Pool, schema: NativeAdminUserBulkLockSchema{UserDDL: ddl}, columns: columns, authorizer: authority}
			old, s := nativeExpiryRepositoryTarget(t, columns, 1000, 1007)
			actor := nativeBulkRepositoryCells(columns, 1000, 1001, "01", sql.NullString{String: "0", Valid: true})
			owner := nativeBulkRepositoryCells(columns, 1000, 1000, "01", sql.NullString{String: "0", Valid: true})
			if scenario == "actor-locked" {
				actor[slices.Index(columns, "LockUser")] = sql.NullString{String: "1", Valid: true}
			}
			if scenario == "owner-locked" {
				owner[slices.Index(columns, "LockUser")] = sql.NullString{String: "1", Valid: true}
			}
			if scenario == "actor-role" {
				actor[slices.Index(columns, "managerlvl")] = sql.NullString{String: "00", Valid: true}
			}
			if scenario == "actor-site" {
				actor[1] = sql.NullString{String: "2000", Valid: true}
			}
			if scenario == "owner-site" {
				owner[1] = sql.NullString{String: "2000", Valid: true}
			}
			if scenario == "renewal" {
				old[slices.Index(columns, "endTime")] = sql.NullString{String: "2026-11-16 00:00:00.999", Valid: true}
			}
			if scenario == "identity-drift" {
				old[slices.Index(columns, "SessionTimeout")] = sql.NullString{String: "4", Valid: true}
			}
			nativeBulkRepositoryGuard(mock, ddl)
			nativeBulkRepositorySnapshot(mock, columns, 1000, 1001, actor)
			// Complete raw reads reject a mismatched site before the next SELECT.
			if scenario != "actor-site" {
				nativeBulkRepositorySnapshot(mock, columns, 1000, 1000, owner)
				if scenario != "owner-site" {
					nativeBulkRepositorySnapshot(mock, columns, 1000, 1007, old)
				}
			}
			attempt := scenario != "renewal" && scenario != "identity-drift" && scenario != "actor-locked" && scenario != "owner-locked" && scenario != "actor-role" && scenario != "actor-site" && scenario != "owner-site" && scenario != "permission-before"
			if attempt {
				query, args, _, err := nativeAdminUserAccessExpirySQL(columns, old, actor, owner, admission)
				if err != nil {
					t.Fatal(err)
				}
				nativeBulkRepositoryGuard(mock, ddl)
				exec := mock.ExpectExec(regexp.QuoteMeta(query)).WithArgs(nativeDirectAccountArgs(args)...)
				if scenario == "exec" {
					exec.WillReturnError(errors.New("actual command error"))
				} else if scenario == "rows-error" {
					exec.WillReturnResult(sqlmock.NewErrorResult(errors.New("rows unavailable")))
				} else if scenario == "zero" {
					exec.WillReturnResult(sqlmock.NewResult(0, 0))
				} else if scenario == "multiple" {
					exec.WillReturnResult(sqlmock.NewResult(0, 2))
				} else if scenario == "negative" {
					exec.WillReturnResult(sqlmock.NewResult(0, -1))
				} else {
					exec.WillReturnResult(sqlmock.NewResult(0, 1))
					after := slices.Clone(old)
					after[slices.Index(columns, "SessionTimeout")] = sql.NullString{String: "0", Valid: true}
					after[slices.Index(columns, "endTime")] = sql.NullString{}
					if scenario == "readback-drift" {
						after[slices.Index(columns, "RMB")] = sql.NullString{String: "7.0000", Valid: true}
					}
					if scenario == "readback-identity" {
						after[slices.Index(columns, "SessionTimeout")] = sql.NullString{String: "00", Valid: true}
					}
					if scenario == "readback-endtime" {
						after[slices.Index(columns, "endTime")] = sql.NullString{String: "2026-11-16 00:00:00.999", Valid: true}
					}
					if scenario == "readback-missing" {
						mock.ExpectQuery(regexp.QuoteMeta(nativeAdminDirectUserSnapshotSQL(columns))).WithArgs(int64(1007), int64(1000)).WillReturnRows(sqlmock.NewRows(columns))
					} else {
						nativeBulkRepositorySnapshot(mock, columns, 1000, 1007, after)
					}
					if scenario == "postguard" {
						nativeDirectAccountBinding(mock, true)
					}
				}
			}
			receipt, err := repo.clearOnLease(context.Background(), conn, s, admission)
			confirmed := scenario == "permission-after" || scenario == "postguard"
			if err == nil || receipt.Attempted != attempt || receipt.Confirmed != confirmed {
				t.Fatal("effect/error fact lost", scenario, receipt, err)
			}
			if scenario == "actor-site" || scenario == "owner-site" {
				if !errors.Is(err, ErrNativeAdminDirectAccountConflict) || authority.calls != 0 || receipt.State != "failed" || receipt.Affected != 0 {
					t.Fatal("complete raw site guard did not reject before authorization/command", scenario, receipt, authority.calls, err)
				}
			}
			if attempt && !confirmed && scenario != "zero" && !errors.Is(err, ErrNativeAdminUserAccessExpiryUnconfirmed) {
				t.Fatal("unknown attempted effect reported safe", receipt, err)
			}
			if scenario == "zero" && (receipt.State != "not_matched" || errors.Is(err, ErrNativeAdminUserAccessExpiryUnconfirmed)) {
				t.Fatal("known zero match changed to unknown", receipt, err)
			}
			if scenario == "multiple" && receipt.Affected != 2 || scenario == "negative" && receipt.Affected != -1 {
				t.Fatal("unexpected affected count was hidden", receipt, err)
			}
		})
	}
}

func TestNativeAdminUserAccessExpiryCanceledAndUnlimitedNeverLease(t *testing.T) {
	repo := &NativeAdminDirectUserAccessExpiryRepository{authorizer: &nativeExpiryRepositoryAuthority{}}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	finite := nativeExpiryTestSnapshot(t, 71, 7, sql.NullString{String: "2026-11-16 00:00:00.007", Valid: true})
	if receipt, err := repo.ClearNativeAdminUserAccessExpiry(ctx, finite); receipt.Attempted || !errors.Is(err, context.Canceled) {
		t.Fatal(receipt, err)
	}
	for _, snapshot := range []NativeAdminUserAccessExpirySnapshot{nativeExpiryTestSnapshot(t, 7, 7, sql.NullString{String: "2026-11-16 00:00:00", Valid: true}), nativeExpiryTestSnapshot(t, 71, 7, sql.NullString{})} {
		if receipt, err := repo.ClearNativeAdminUserAccessExpiry(context.Background(), snapshot); receipt.Attempted || !errors.Is(err, ErrNativeAdminUserAccessExpiryDependency) {
			t.Fatal("unlimited created writer effect", receipt, err)
		}
	}
}

func TestNativeAdminUserAccessExpiryRevalidatePinsEveryAdmissionFieldAndClonesSnapshot(t *testing.T) {
	before := nativeExpiryRepositoryAdmission("00", 2000, 1007)
	for _, field := range []string{"scope", "actor-site", "actor", "owner", "user", "target-site", "role", "unchanged"} {
		t.Run(field, func(t *testing.T) {
			after := before
			switch field {
			case "scope":
				after.ScopeSiteID = 3000
				after.OwnerID = 3000
			case "actor-site":
				after.ActorSiteID = 3000
			case "actor":
				after.ActorID = 1002
			case "owner":
				after.OwnerID = 1002
			case "user":
				after.UserID = 1008
			case "target-site":
				after.TargetSiteID = 3000
			case "role":
				after.ActorRole = "01"
			}
			snapshot := nativeExpiryTestSnapshot(t, 1007, 2000, sql.NullString{String: "2026-11-16 00:00:00.007", Valid: true})
			saved := snapshot.Clone()
			authority := &nativeExpiryRepositoryAuthority{admission: after, observe: func(received NativeAdminUserAccessExpirySnapshot) {
				if received.RawEndTime != snapshot.RawEndTime || received.Identity != snapshot.Identity || received.HelperEndTime == nil {
					t.Fatal("raw reauthorization input changed", received)
				}
				received.HelperEndTime.Ticks++
			}}
			repo := &NativeAdminDirectUserAccessExpiryRepository{authorizer: authority}
			err := repo.revalidate(context.Background(), before, snapshot)
			if field == "unchanged" {
				if err != nil {
					t.Fatal(err)
				}
			} else if !errors.Is(err, ErrNativeAdminUserAccessExpiryDenied) {
				t.Fatal("changed admission accepted", field, after, err)
			}
			if authority.calls != 1 || *snapshot.HelperEndTime != *saved.HelperEndTime || snapshot.RawEndTime != saved.RawEndTime {
				t.Fatal("authorizer mutated frozen raw snapshot", authority.calls, snapshot, saved)
			}
		})
	}
}

func TestNativeAdminUserAccessExpirySQLFullCellArgumentsPreserveNULLAndLargeIntegers(t *testing.T) {
	columns := []string{"userid", "siteid", "managerlvl", "LockUser", "SessionTimeout", "endTime", "RMB", "SidTimeOut", "extra"}
	admission := nativeExpiryRepositoryAdmission("01", 1000, 1007)
	target, _ := nativeExpiryRepositoryTarget(t, columns, 1000, 1007)
	actor := nativeBulkRepositoryCells(columns, 1000, 1001, "01", sql.NullString{String: "0", Valid: true})
	owner := nativeBulkRepositoryCells(columns, 1000, 1000, "01", sql.NullString{String: "0", Valid: true})
	target[6] = sql.NullString{String: "9007199254740993.0000", Valid: true}
	target[8] = sql.NullString{}
	actor[8] = sql.NullString{String: "", Valid: true}
	owner[8] = sql.NullString{String: "  raw  ", Valid: true}
	_, args, _, err := nativeAdminUserAccessExpirySQL(columns, target, actor, owner, admission)
	if err != nil || len(args) != 7+3*len(columns) {
		t.Fatal(args, err)
	}
	for rowIndex, cells := range [][]sql.NullString{target, actor, owner} {
		for columnIndex, cell := range cells {
			actual := args[7+rowIndex*len(columns)+columnIndex]
			if cell.Valid {
				if actual != cell.String {
					t.Fatal("protected CAS cell converted/trimmed", rowIndex, columnIndex, actual, cell)
				}
			} else if actual != nil {
				t.Fatal("NULL CAS became empty string", rowIndex, columnIndex, actual)
			}
		}
	}
}
