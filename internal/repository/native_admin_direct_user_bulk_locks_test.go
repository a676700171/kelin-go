package repository

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
)

// These reuse admitted source-only fixture helpers; they do not manufacture
// real matched-row pool provenance or claim a current database schema capture.
type nativeBulkRepositoryAuthorityFixture struct { calls int; deny bool }

func (f *nativeBulkRepositoryAuthorityFixture) AuthorizeNativeAdminUserBulkLock(context.Context, int, int64, int64) (auth.NativeAdminUserBulkLockAdmission, error) { return auth.NativeAdminUserBulkLockAdmission{}, auth.ErrNativeAdminUserBulkLockDenied }
func (f *nativeBulkRepositoryAuthorityFixture) RevalidateNativeAdminUserBulkLock(context.Context, auth.NativeAdminUserBulkLockAdmission) error {
	f.calls++; if f.deny { return auth.ErrNativeAdminUserBulkLockDenied }; return nil
}

func (f *nativeBulkRepositoryAuthorityFixture) FreezeNativeAdminUserBulkLockBatch(context.Context, auth.NativeAdminUserBulkLockAdmission) error { return nil }

func nativeBulkRepositoryAdmission(role string, lock int64) auth.NativeAdminUserBulkLockAdmission {
	return auth.NativeAdminUserBulkLockAdmission{ScopeSiteID: 1000, ActorID: 1001, ActorSiteID: 1000, OwnerID: 1000, ActorRole: role, Index: 0, UserID: 1007, Lock: lock}
}

func nativeBulkRepositoryCells(columns []string, site, user int64, role string, lock sql.NullString) []sql.NullString {
	cells := nativeDirectAccountFixture(columns)
	for column, text := range map[string]string{"userid": strconv.FormatInt(user, 10), "siteid": strconv.FormatInt(site, 10), "managerlvl": role} {
		cells[slices.Index(columns, column)] = sql.NullString{String: text, Valid: true}
	}
	cells[slices.Index(columns, "LockUser")] = lock
	return cells
}

func nativeBulkRepositoryGuard(mock sqlmock.Sqlmock, ddl string) {
	nativeDirectAccountBinding(mock, false)
	nativeDirectAccountUserGuard(mock, ddl)
	nativeDirectAccountFK(mock, nativeDefaultsForeignKeySQL, 0)
}

func nativeBulkRepositorySnapshot(mock sqlmock.Sqlmock, columns []string, site, user int64, cells []sql.NullString) {
	mock.ExpectQuery(regexp.QuoteMeta(nativeAdminDirectUserSnapshotSQL(columns))).WithArgs(user, site).
		WillReturnRows(sqlmock.NewRows(columns).AddRow(nativeDirectAccountValues(cells)...))
}

func nativeBulkRepositoryTarget(mock sqlmock.Sqlmock, columns []string, admission auth.NativeAdminUserBulkLockAdmission, cells []sql.NullString) {
	rows := sqlmock.NewRows(columns)
	if cells != nil { rows.AddRow(nativeDirectAccountValues(cells)...) }
	expect := mock.ExpectQuery(regexp.QuoteMeta(nativeAdminUserBulkTargetSQL(columns, admission.ActorRole == "00")))
	if admission.ActorRole == "00" { expect.WithArgs(admission.UserID) } else { expect.WithArgs(admission.UserID, admission.ScopeSiteID) }
	expect.WillReturnRows(rows)
}

func TestNativeAdminBulkLockSQLOnlyLockAndFullTargetActorOwnerCAS(t *testing.T) {
	columns := []string{"userid", "siteid", "managerlvl", "LockUser", "RMB", "SidTimeOut"}
	for _, role := range []string{"00", "01"} {
		admission := nativeBulkRepositoryAdmission(role, 1)
		target := []sql.NullString{{String: "1007", Valid: true}, {String: "1000", Valid: true}, {String: "04", Valid: true}, {}, {String: "3.1250", Valid: true}, {}}
		actor := slices.Clone(target); actor[0], actor[2], actor[3] = sql.NullString{String: "1001", Valid: true}, sql.NullString{String: role, Valid: true}, sql.NullString{String: "0", Valid: true}
		owner := slices.Clone(actor); owner[0] = sql.NullString{String: "1000", Valid: true}
		before := slices.Clone(target)
		query, args, packet, err := nativeAdminUserBulkSQL(columns, target, actor, owner, admission)
		if err != nil || strings.Count(query, " SET ") != 1 || !strings.Contains(query, "SET t.`LockUser`=? WHERE") || strings.Contains(query, "SET t.`RMB`") || strings.Contains(query, "NOT EXISTS") || strings.Contains(query, "BINARY '02'") || !slices.Equal(target, before) || packet <= int64(len(query)) { t.Fatal(query, args, packet, err) }
		for _, alias := range []string{"t", "a", "o"} { for _, column := range columns { if !strings.Contains(query, "BINARY "+alias+".`"+column+"` <=> BINARY ?") { t.Fatal("raw snapshot condition missing", alias, column) } } }
		if (role == "01") != strings.Contains(query, "AND t.`siteid`=?") { t.Fatal("00 global / 01 site predicate changed", query) }
		if args[len(args)-1] != nil { t.Fatal("NULL became empty text") }
	}
}

func TestNativeAdminBulkLockConstructorRejectsUnqualifiedPoolAndUnknownSchema(t *testing.T) {
	fixture, _ := nativeDirectAccountTestRepository(t)
	for _, ddl := range []string{"", "CREATE TABLE user (userid bigint)", nativeDirectAccountUserDDL(t, true)} {
		if _, err := NewNativeAdminDirectUserBulkLocksRepository(fixture.Pool, NativeAdminUserBulkLockSchema{UserDDL: ddl}, &nativeBulkRepositoryAuthorityFixture{}); err == nil { t.Fatal("read/command alias or guessed schema qualified", ddl) }
	}
	var authorizer *nativeBulkRepositoryAuthorityFixture
	if !nativeAdminUserBulkAuthorizerMissing(authorizer) { t.Fatal("typed nil authorizer accepted") }
}

func TestNativeAdminBulkLockLeaseAdminTargetsCross00NULLAndBothStates(t *testing.T) {
	for _, scenario := range []struct { name, actorRole, targetRole string; site, user, desired int64; before sql.NullString }{
		{"ordinary-lock", "01", "02", 1000, 1007, 1, sql.NullString{String: "0", Valid: true}},
		{"admin-unlock", "01", "04", 1000, 1007, 0, sql.NullString{String: "1", Valid: true}},
		{"global-other-site", "00", "01", 2000, 1007, 1, sql.NullString{String: "0", Valid: true}},
		{"null-state", "01", "02", 1000, 1007, 1, sql.NullString{}},
		{"owner-target", "01", "01", 1000, 1000, 1, sql.NullString{String: "0", Valid: true}},
		{"self-target", "01", "01", 1000, 1001, 1, sql.NullString{String: "0", Valid: true}},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			fixture, mock := nativeDirectAccountTestRepository(t)
			conn := nativeDirectAccountLease(t, fixture)
			ddl := nativeDirectAccountUserDDL(t, true); columns := nativeDefaultsSchemaColumns(ddl)
			authorizer := &nativeBulkRepositoryAuthorityFixture{}
			repo := &NativeAdminDirectUserBulkLocksRepository{pool: fixture.Pool, schema: NativeAdminUserBulkLockSchema{UserDDL: ddl}, columns: columns, authorizer: authorizer}
			admission := nativeBulkRepositoryAdmission(scenario.actorRole, scenario.desired); admission.UserID = scenario.user
			actor := nativeBulkRepositoryCells(columns, 1000, 1001, scenario.actorRole, sql.NullString{String: "0", Valid: true})
			owner := nativeBulkRepositoryCells(columns, 1000, 1000, "01", sql.NullString{String: "0", Valid: true})
			old := nativeBulkRepositoryCells(columns, scenario.site, scenario.user, scenario.targetRole, scenario.before)
			nativeBulkRepositoryGuard(mock, ddl)
			nativeBulkRepositorySnapshot(mock, columns, 1000, 1001, actor)
			nativeBulkRepositorySnapshot(mock, columns, 1000, 1000, owner)
			nativeBulkRepositoryTarget(mock, columns, admission, old)
			query, args, _, err := nativeAdminUserBulkSQL(columns, old, actor, owner, admission); if err != nil { t.Fatal(err) }
			nativeBulkRepositoryGuard(mock, ddl)
			mock.ExpectExec(regexp.QuoteMeta(query)).WithArgs(nativeDirectAccountArgs(args)...).WillReturnResult(sqlmock.NewResult(0, 1))
			fresh := slices.Clone(old); fresh[slices.Index(columns, "LockUser")] = sql.NullString{String: strconv.FormatInt(scenario.desired, 10), Valid: true}
			nativeBulkRepositoryTarget(mock, columns, admission, fresh)
			nativeBulkRepositoryGuard(mock, ddl)
			item, err := repo.applyOnLease(context.Background(), conn, admission)
			if err != nil || item.Outcome != auth.NativeAdminUserBulkLockConfirmed || !item.Matched || !item.Changed || !item.WriteAttempted || item.SiteID != scenario.site || authorizer.calls != 1 { t.Fatal("original target scope or full readback changed", item, authorizer.calls, err) }
		})
	}
}

func TestNativeAdminBulkLockLeaseMissingUnchangedConflictsAndUnknownReadback(t *testing.T) {
	for _, scenario := range []string{"missing", "unchanged", "actor-lock", "owner-lock", "revalidate", "cas-zero", "exec", "rows-count", "matched-error", "readback-drift", "readback-missing", "postguard-failure"} {
		t.Run(scenario, func(t *testing.T) {
			fixture, mock := nativeDirectAccountTestRepository(t); conn := nativeDirectAccountLease(t, fixture)
			ddl := nativeDirectAccountUserDDL(t, true); columns := nativeDefaultsSchemaColumns(ddl)
			authorizer := &nativeBulkRepositoryAuthorityFixture{deny: scenario == "revalidate"}
			repo := &NativeAdminDirectUserBulkLocksRepository{pool: fixture.Pool, schema: NativeAdminUserBulkLockSchema{UserDDL: ddl}, columns: columns, authorizer: authorizer}
			admission := nativeBulkRepositoryAdmission("01", 1)
			zero := sql.NullString{String: "0", Valid: true}
			actor, owner := nativeBulkRepositoryCells(columns, 1000, 1001, "01", zero), nativeBulkRepositoryCells(columns, 1000, 1000, "01", zero)
			if scenario == "actor-lock" { actor[slices.Index(columns, "LockUser")] = sql.NullString{String: "1", Valid: true} }
			if scenario == "owner-lock" { owner[slices.Index(columns, "LockUser")] = sql.NullString{String: "1", Valid: true} }
			old := nativeBulkRepositoryCells(columns, 1000, 1007, "04", zero)
			if scenario == "unchanged" { old[slices.Index(columns, "LockUser")] = sql.NullString{String: "1", Valid: true} }
			nativeBulkRepositoryGuard(mock, ddl)
			nativeBulkRepositorySnapshot(mock, columns, 1000, 1001, actor)
			if scenario != "actor-lock" {
				nativeBulkRepositorySnapshot(mock, columns, 1000, 1000, owner)
				if scenario != "owner-lock" {
					if scenario == "missing" {
						nativeBulkRepositoryTarget(mock, columns, admission, nil); nativeBulkRepositoryGuard(mock, ddl)
					} else {
						nativeBulkRepositoryTarget(mock, columns, admission, old)
						if scenario == "unchanged" { nativeBulkRepositoryTarget(mock, columns, admission, old); nativeBulkRepositoryGuard(mock, ddl) } else if scenario != "revalidate" {
							query, args, _, _ := nativeAdminUserBulkSQL(columns, old, actor, owner, admission)
							nativeBulkRepositoryGuard(mock, ddl)
							expect := mock.ExpectExec(regexp.QuoteMeta(query)).WithArgs(nativeDirectAccountArgs(args)...)
							switch scenario { case "exec": expect.WillReturnError(errors.New("transport")); case "cas-zero": expect.WillReturnResult(sqlmock.NewResult(0, 0)); case "rows-count": expect.WillReturnResult(sqlmock.NewResult(0, 2)); case "matched-error": expect.WillReturnResult(sqlmock.NewErrorResult(errors.New("matched row count unavailable"))); default:
								expect.WillReturnResult(sqlmock.NewResult(0, 1))
								fresh := slices.Clone(old); fresh[slices.Index(columns, "LockUser")] = sql.NullString{String: "1", Valid: true}
								if scenario == "readback-drift" { fresh[slices.Index(columns, "RMB")] = sql.NullString{String: "999.0000", Valid: true} } else if scenario == "readback-missing" { fresh = nil }
								nativeBulkRepositoryTarget(mock, columns, admission, fresh)
								if scenario == "postguard-failure" { nativeDirectAccountBinding(mock, true) }
							}
						}
					}
				}
			}
			item, err := repo.applyOnLease(context.Background(), conn, admission)
			switch scenario {
			case "missing": if err != nil || item.Outcome != auth.NativeAdminUserBulkLockNotMatched || item.WriteAttempted || item.Matched { t.Fatal(item, err) }
			case "unchanged": if err != nil || item.Outcome != auth.NativeAdminUserBulkLockConfirmed || item.WriteAttempted || item.Changed { t.Fatal(item, err) }
			case "cas-zero": if !errors.Is(err, auth.ErrNativeAdminUserBulkLockConflict) || item.Outcome != auth.NativeAdminUserBulkLockCASConflict || !item.WriteAttempted { t.Fatal(item, err) }
			case "actor-lock", "owner-lock", "revalidate": if !errors.Is(err, auth.ErrNativeAdminUserBulkLockDenied) || item.WriteAttempted { t.Fatal(item, err) }
			default: if !errors.Is(err, auth.ErrNativeAdminUserBulkLockUnconfirmed) || item.Outcome != auth.NativeAdminUserBulkLockUnknown || !item.WriteAttempted || item.Changed { t.Fatal(item, err) }
			}
		})
	}
}

func TestNativeAdminBulkLockGuardRejectsDifferentExactWitness(t *testing.T) {
	fixture, mock := nativeDirectAccountTestRepository(t); conn := nativeDirectAccountLease(t, fixture)
	ddl := nativeDirectAccountUserDDL(t, true)
	repo := &NativeAdminDirectUserBulkLocksRepository{pool: fixture.Pool, schema: NativeAdminUserBulkLockSchema{UserDDL: ddl+" "}, columns: nativeDefaultsSchemaColumns(ddl), authorizer: &nativeBulkRepositoryAuthorityFixture{}}
	nativeDirectAccountBinding(mock, false)
	mock.ExpectQuery(regexp.QuoteMeta(bbsUpdateSessionSQL)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "schema", "roles", "packet"}).AddRow("STRICT_TRANS_TABLES", "+08:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE", int64(1<<24)))
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `user`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "DDL"}).AddRow("user", ddl))
	item, err := repo.applyOnLease(context.Background(), conn, nativeBulkRepositoryAdmission("01", 1))
	if err == nil || item.WriteAttempted { t.Fatal("different exact schema admitted", item, err) }
}

func TestNativeAdminBulkLockBatchOwnAuthorityLockContinuesRemainingTargets(t *testing.T) {
	for _, scenario := range []struct { name string; actor, actorSite, first int64; role string }{
		{"self", 1001, 1000, 1001, "01"}, {"owner", 1001, 1000, 1000, "01"},
		{"actor-is-owner", 1000, 1000, 1000, "01"}, {"global-self-other-site", 2001, 2000, 2001, "00"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			fixture, mock := nativeDirectAccountTestRepository(t); conn := nativeDirectAccountLease(t, fixture)
			ddl := nativeDirectAccountUserDDL(t, true); columns := nativeDefaultsSchemaColumns(ddl)
			repo := &NativeAdminDirectUserBulkLocksRepository{pool: fixture.Pool, schema: NativeAdminUserBulkLockSchema{UserDDL: ddl}, columns: columns, authorizer: &nativeBulkRepositoryAuthorityFixture{}}
			actor := nativeBulkRepositoryCells(columns, scenario.actorSite, scenario.actor, scenario.role, sql.NullString{String: "0", Valid: true})
			owner := nativeBulkRepositoryCells(columns, 1000, 1000, "01", sql.NullString{String: "0", Valid: true})
			if scenario.actor == 1000 { owner = slices.Clone(actor) }
			for index, user := range []int64{scenario.first, scenario.first, 1007} {
				admission := nativeBulkRepositoryAdmission(scenario.role, 1); admission.Index, admission.UserID, admission.ActorID, admission.ActorSiteID = index, user, scenario.actor, scenario.actorSite
				old := nativeBulkRepositoryCells(columns, 1000, user, "04", sql.NullString{String: "0", Valid: true})
				if user == admission.ActorID { old = slices.Clone(actor) } else if user == admission.OwnerID { old = slices.Clone(owner) }
				fresh := slices.Clone(old); fresh[slices.Index(columns, "LockUser")] = sql.NullString{String: "1", Valid: true}
				nativeBulkRepositoryGuard(mock, ddl)
				nativeBulkRepositorySnapshot(mock, columns, admission.ActorSiteID, admission.ActorID, actor)
				nativeBulkRepositorySnapshot(mock, columns, 1000, 1000, owner)
				nativeBulkRepositoryTarget(mock, columns, admission, old)
				changed := !slices.Equal(old, fresh)
				if changed {
					query, args, _, err := nativeAdminUserBulkSQL(columns, old, actor, owner, admission); if err != nil { t.Fatal(err) }
					nativeBulkRepositoryGuard(mock, ddl)
					mock.ExpectExec(regexp.QuoteMeta(query)).WithArgs(nativeDirectAccountArgs(args)...).WillReturnResult(sqlmock.NewResult(0, 1))
					nativeBulkRepositoryTarget(mock, columns, admission, fresh)
					nativeBulkRepositoryGuard(mock, ddl)
				} else {
					nativeBulkRepositoryTarget(mock, columns, admission, fresh)
					nativeBulkRepositoryGuard(mock, ddl)
				}
				item, err := repo.applyOnLease(context.Background(), conn, admission)
				if err != nil || item.Outcome != auth.NativeAdminUserBulkLockConfirmed || item.Changed != changed || item.WriteAttempted != changed || repo.batchNext != index+1 || repo.batchFailed { t.Fatal("own confirmed authority lock changed batch boundary", item, err) }
				if user == admission.ActorID { actor = slices.Clone(fresh) }
				if user == admission.OwnerID { owner = slices.Clone(fresh) }
			}
			if err := mock.ExpectationsWereMet(); err != nil { t.Fatal(err) }
		})
	}
}

func TestNativeAdminBulkLockBatchExternalAuthorityDriftNeverBecomesBaseline(t *testing.T) {
	for _, scenario := range []string{"actor-lock", "actor-password", "actor-role", "owner-lock", "owner-other-cell", "batch-identity"} {
		t.Run(scenario, func(t *testing.T) {
			fixture, mock := nativeDirectAccountTestRepository(t); conn := nativeDirectAccountLease(t, fixture)
			ddl := nativeDirectAccountUserDDL(t, true); columns := nativeDefaultsSchemaColumns(ddl)
			admission := nativeBulkRepositoryAdmission("01", 1); admission.Index = 1
			actor := nativeBulkRepositoryCells(columns, 1000, 1001, "01", sql.NullString{String: "1", Valid: true})
			owner := nativeBulkRepositoryCells(columns, 1000, 1000, "01", sql.NullString{String: "0", Valid: true})
			identity := admission; identity.Index, identity.UserID = 0, 0
			repo := &NativeAdminDirectUserBulkLocksRepository{pool: fixture.Pool, schema: NativeAdminUserBulkLockSchema{UserDDL: ddl}, columns: columns, authorizer: &nativeBulkRepositoryAuthorityFixture{}, batchStarted: true, batchNext: 1, batchAdmission: identity, batchActor: slices.Clone(actor), batchOwner: slices.Clone(owner)}
			if scenario == "batch-identity" { admission.ActorRole = "00" } else {
				if scenario == "actor-lock" { actor[slices.Index(columns, "LockUser")] = sql.NullString{String: "0", Valid: true} }
				if scenario == "actor-password" { actor[slices.Index(columns, "password")] = sql.NullString{String: "external-change", Valid: true} }
				if scenario == "actor-role" { actor[slices.Index(columns, "managerlvl")] = sql.NullString{String: "00", Valid: true} }
				if scenario == "owner-lock" { owner[slices.Index(columns, "LockUser")] = sql.NullString{String: "1", Valid: true} }
				if scenario == "owner-other-cell" { owner[slices.Index(columns, "RMB")] = sql.NullString{String: "999.0000", Valid: true} }
				nativeBulkRepositoryGuard(mock, ddl)
				nativeBulkRepositorySnapshot(mock, columns, 1000, 1001, actor)
				if strings.HasPrefix(scenario, "owner-") { nativeBulkRepositorySnapshot(mock, columns, 1000, 1000, owner) }
			}
			item, err := repo.applyOnLease(context.Background(), conn, admission)
			if err == nil || item.WriteAttempted || !repo.batchFailed || repo.batchNext != 1 || repo.batchActor[slices.Index(columns, "LockUser")].String != "1" { t.Fatal("external state learned or further DML allowed", item, err) }
			if err := mock.ExpectationsWereMet(); err != nil { t.Fatal(err) }
		})
	}
}

func TestNativeAdminBulkLockBatchUnconfirmedSelfLockCannotAdvanceOrRetry(t *testing.T) {
	fixture, mock := nativeDirectAccountTestRepository(t); conn := nativeDirectAccountLease(t, fixture)
	ddl := nativeDirectAccountUserDDL(t, true); columns := nativeDefaultsSchemaColumns(ddl)
	admission := nativeBulkRepositoryAdmission("01", 1); admission.UserID = admission.ActorID
	actor := nativeBulkRepositoryCells(columns, 1000, 1001, "01", sql.NullString{String: "0", Valid: true})
	owner := nativeBulkRepositoryCells(columns, 1000, 1000, "01", sql.NullString{String: "0", Valid: true})
	repo := &NativeAdminDirectUserBulkLocksRepository{pool: fixture.Pool, schema: NativeAdminUserBulkLockSchema{UserDDL: ddl}, columns: columns, authorizer: &nativeBulkRepositoryAuthorityFixture{}}
	nativeBulkRepositoryGuard(mock, ddl)
	nativeBulkRepositorySnapshot(mock, columns, 1000, 1001, actor)
	nativeBulkRepositorySnapshot(mock, columns, 1000, 1000, owner)
	nativeBulkRepositoryTarget(mock, columns, admission, actor)
	query, args, _, err := nativeAdminUserBulkSQL(columns, actor, actor, owner, admission); if err != nil { t.Fatal(err) }
	nativeBulkRepositoryGuard(mock, ddl)
	mock.ExpectExec(regexp.QuoteMeta(query)).WithArgs(nativeDirectAccountArgs(args)...).WillReturnError(errors.New("transport after possible write"))
	item, err := repo.applyOnLease(context.Background(), conn, admission)
	if !errors.Is(err, auth.ErrNativeAdminUserBulkLockUnconfirmed) || !item.WriteAttempted || !repo.batchFailed || repo.batchNext != 0 || !slices.Equal(repo.batchActor, actor) { t.Fatal("uncertain self write advanced expected authority", item, err) }
	admission.Index, admission.UserID = 1, 1007
	item, err = repo.applyOnLease(context.Background(), conn, admission)
	if !errors.Is(err, auth.ErrNativeAdminUserBulkLockDenied) || item.WriteAttempted { t.Fatal("failed batch continued/retried", item, err) }
	if err := mock.ExpectationsWereMet(); err != nil { t.Fatal(err) }
}

func TestNativeAdminBulkLockDDLAllowsOnlyFinalAllocatorCounters(t *testing.T) {
	for _, layout := range []bool{false, true} {
		witness := nativeDirectAccountUserDDL(t, layout)
		last := strings.LastIndex(witness, "\n")+1
		options := visitWriteDDLIdentityLine(witness[last:])
		// These numbers are unit fixtures, not the current database allocator.
		for _, counter := range []string{"2001", "2002"} {
			observed := witness[:last]+strings.Replace(options, "AUTO_INCREMENT=0", "AUTO_INCREMENT="+counter, 1)
			if observed == witness || !nativeAdminUserBulkDDLMatches(witness, observed) || !nativeAdminUserBulkDDLMatches(observed, witness) { t.Fatal("counter-only change rejected", layout, counter) }
		}
	}
	witness := nativeDirectAccountUserDDL(t, false)
	last := strings.LastIndex(witness, "\n")+1
	omitted := witness[:last]+strings.Replace(visitWriteDDLIdentityLine(witness[last:]), " AUTO_INCREMENT=0", "", 1)
	if !nativeAdminUserBulkDDLMatches(witness, omitted) || !nativeAdminUserBulkDDLMatches(omitted, witness) { t.Fatal("recognized next-id=1 omission rejected") }
}

func TestNativeAdminBulkLockDDLRejectsOtherExactDrift(t *testing.T) {
	witness := nativeDirectAccountUserDDL(t, true)
	for _, mutation := range []struct { name, old, replacement string }{
		{"type", "`LockUser` smallint", "`LockUser` int"},
		{"default", "`LockUser` smallint NOT NULL DEFAULT '0'", "`LockUser` smallint NOT NULL DEFAULT '1'"},
		{"nullability", "`LockUser` smallint NOT NULL", "`LockUser` smallint"},
		{"index", "KEY `PK_lvl` (`managerlvl`)", "KEY `PK_lvl` (`siteid`)"},
		{"engine", ") ENGINE=InnoDB ", ") ENGINE=MyISAM "},
		{"table-collation", "COLLATE=utf8mb4_bin", "COLLATE=utf8mb4_general_ci"},
		{"column-collation", "`username` varchar(50) COLLATE utf8mb4_bin", "`username` varchar(50) COLLATE utf8mb4_general_ci"},
		{"row-format", "ROW_FORMAT=DYNAMIC", "ROW_FORMAT=COMPACT"},
		{"unknown-layout", "`TJCount` int", "`UnknownColumn` int"},
		{"column-counter-text", "`remark` varchar(50) COLLATE utf8mb4_bin DEFAULT NULL", "`remark` varchar(50) COLLATE utf8mb4_bin DEFAULT 'AUTO_INCREMENT=2001'"},
		{"column-whitespace", "  `userid` bigint", "   `userid` bigint"},
		{"line-endings", "\n", "\r\n"},
	} {
		t.Run(mutation.name, func(t *testing.T) {
			observed := strings.Replace(witness, mutation.old, mutation.replacement, 1)
			if observed == witness { t.Fatal("fixture mutation did not match") }
			if nativeAdminUserBulkDDLMatches(witness, observed) || nativeAdminUserBulkDDLMatches(observed, witness) { t.Fatal("non-allocator DDL drift admitted") }
		})
	}
	lastOptions := strings.LastIndex(witness, "\n")+1
	counterWithTrailing := witness[:lastOptions]+strings.Replace(visitWriteDDLIdentityLine(witness[lastOptions:]), "AUTO_INCREMENT=0", "AUTO_INCREMENT=2002", 1)+" "
	for _, observed := range []string{"", witness+" ", witness+"\n", witness+" UNKNOWN_OPTION=1", counterWithTrailing} {
		if nativeAdminUserBulkDDLMatches(witness, observed) || nativeAdminUserBulkDDLMatches(observed, witness) { t.Fatal("empty/unknown/trailing bytes admitted") }
	}
	unknown := "CREATE TABLE `user` (\n  `userid` bigint\n) ENGINE=InnoDB AUTO_INCREMENT=2001 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin"
	if nativeAdminUserBulkDDLMatches(unknown, unknown) { t.Fatal("identical unknown schema admitted") }
	original := nativeDirectAccountUserDDL(t, false)
	variant := strings.Replace(original, "`username` varchar(20) COLLATE utf8mb4_bin", "`username` varchar(20) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin", 1)
	if variant == original || !slices.Equal(nativeDefaultsSchemaColumns(original), nativeDefaultsSchemaColumns(variant)) || len(nativeDefaultsSchemaColumns(variant)) < 2 { t.Fatal("supported exact-byte-drift fixture missing") }
	if nativeAdminUserBulkDDLMatches(original, variant) || nativeAdminUserBulkDDLMatches(variant, original) { t.Fatal("supported column normalization leaked into witness comparison") }
	temporary := strings.Replace(original, "CREATE TABLE `user` (", "CREATE TEMPORARY TABLE `user` (", 1)
	if !slices.Equal(nativeDefaultsSchemaColumns(original), nativeDefaultsSchemaColumns(temporary)) || len(nativeDefaultsSchemaColumns(temporary)) < 2 { t.Fatal("supported temporary-prefix fixture missing") }
	if nativeAdminUserBulkDDLMatches(original, temporary) || nativeAdminUserBulkDDLMatches(temporary, original) { t.Fatal("supported temporary-prefix normalization leaked into witness comparison") }
	changed := strings.Replace(witness, "`LockUser` smallint", "`LockUser` int", 1)
	last := strings.LastIndex(changed, "\n")+1
	changed = changed[:last]+strings.Replace(visitWriteDDLIdentityLine(changed[last:]), "AUTO_INCREMENT=0", "AUTO_INCREMENT=2002", 1)
	if nativeAdminUserBulkDDLMatches(witness, changed) { t.Fatal("counter normalization hid type drift") }
}

func TestNativeAdminBulkLockGuardAllowsFinalAllocatorChange(t *testing.T) {
	fixture, mock := nativeDirectAccountTestRepository(t); conn := nativeDirectAccountLease(t, fixture)
	witness := nativeDirectAccountUserDDL(t, true)
	last := strings.LastIndex(witness, "\n")+1
	observed := witness[:last]+strings.Replace(visitWriteDDLIdentityLine(witness[last:]), "AUTO_INCREMENT=0", "AUTO_INCREMENT=2002", 1)
	repo := &NativeAdminDirectUserBulkLocksRepository{pool: fixture.Pool, schema: NativeAdminUserBulkLockSchema{UserDDL: witness}, columns: nativeDefaultsSchemaColumns(witness), authorizer: &nativeBulkRepositoryAuthorityFixture{}}
	nativeBulkRepositoryGuard(mock, observed)
	if err := repo.guard(context.Background(), conn, 8192); err != nil { t.Fatal("same-lease guard rejected allocator-only change", err) }
	if err := mock.ExpectationsWereMet(); err != nil { t.Fatal(err) }
}
