package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
)

type nativeDeleteRepositoryAuthorityFixture struct{ calls int }

func (*nativeDeleteRepositoryAuthorityFixture) AuthorizeNativeAdminUserDelete(context.Context, int, string, int64) (auth.NativeAdminUserDeleteAdmission, error) {
	return auth.NativeAdminUserDeleteAdmission{}, auth.ErrNativeAdminUserDeleteDenied
}
func (f *nativeDeleteRepositoryAuthorityFixture) RevalidateNativeAdminUserDelete(context.Context, auth.NativeAdminUserDeleteAdmission) error {
	f.calls++
	return nil
}
func (*nativeDeleteRepositoryAuthorityFixture) FreezeNativeAdminUserDeleteBatch(context.Context, auth.NativeAdminUserDeleteAdmission) error {
	return nil
}

func nativeDeleteRepositorySchema(t *testing.T) NativeAdminUserDeleteSchema {
	t.Helper()
	data, err := os.ReadFile("testdata/native_admin_user_delete_schema_v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Schema string            `json:"schema"`
		DDL    map[string]string `json:"table_ddl"`
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Schema != "native-admin-user-delete-readonly-ddl-v1" || len(fixture.DDL) != 12 {
		t.Fatal("incomplete captured fixture")
	}
	return NativeAdminUserDeleteSchema{TableDDL: fixture.DDL}
}

func nativeDeleteRepositoryAdmission() auth.NativeAdminUserDeleteAdmission {
	return auth.NativeAdminUserDeleteAdmission{ScopeSiteID: 1000, ActorID: 1001, ActorSiteID: 1000, OwnerID: 1000, ActorRole: "00", Index: 0, UserID: 1007, RawUserID: "001007"}
}

func nativeDeleteRepositoryGuard(mock sqlmock.Sqlmock, schema NativeAdminUserDeleteSchema) {
	nativeDirectAccountBinding(mock, false)
	tables := make([]string, len(nativeAdminUserDeleteTables))
	for i, spec := range nativeAdminUserDeleteTables {
		tables[i] = spec.table
	}
	nativeAdminDeleteMetadataTestExpect(mock, "kelin", tables)
	nativeDirectAccountUserGuard(mock, schema.TableDDL["user"])
	for _, spec := range nativeAdminUserDeleteTables {
		if spec.table != "user" {
			mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `" + spec.table + "`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow(spec.table, schema.TableDDL[spec.table]))
			mock.ExpectQuery(regexp.QuoteMeta("SELECT ENGINE FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME=?")).WithArgs(spec.table).WillReturnRows(sqlmock.NewRows([]string{"ENGINE"}).AddRow("InnoDB"))
			mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE=?")).WithArgs(spec.table).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
		}
		mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.REFERENTIAL_CONSTRAINTS WHERE (CONSTRAINT_SCHEMA=DATABASE() AND TABLE_NAME=?) OR (UNIQUE_CONSTRAINT_SCHEMA=DATABASE() AND REFERENCED_TABLE_NAME=?)")).WithArgs(spec.table, spec.table).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	}
}

func nativeDeleteRepositoryAuthority(mock sqlmock.Sqlmock, columns []string, a auth.NativeAdminUserDeleteAdmission, actor, owner []sql.NullString) {
	nativeBulkRepositorySnapshot(mock, columns, a.ActorSiteID, a.ActorID, actor)
	nativeBulkRepositorySnapshot(mock, columns, a.ScopeSiteID, a.OwnerID, owner)
}

func nativeDeleteRepositoryCount(mock sqlmock.Sqlmock, step int, a auth.NativeAdminUserDeleteAdmission, count int64) {
	spec := nativeAdminUserDeleteTables[step]
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM `" + spec.table + "` WHERE `" + spec.column + "`=?")).WithArgs(nativeAdminUserDeleteValue(a, spec.raw)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(count))
}

func TestNativeAdminUserDeleteSQLOrderRawAuthorAndNoTransactionOrFiles(t *testing.T) {
	schema := nativeDeleteRepositorySchema(t)
	columns := nativeDefaultsSchemaColumns(schema.TableDDL["user"])
	a := nativeDeleteRepositoryAdmission()
	actor := nativeBulkRepositoryCells(columns, 1000, 1001, "00", sql.NullString{String: "0", Valid: true})
	owner := nativeBulkRepositoryCells(columns, 1000, 1000, "01", sql.NullString{String: "0", Valid: true})
	target := nativeBulkRepositoryCells(columns, 2000, 1007, "02", sql.NullString{String: "0", Valid: true})
	r := &NativeAdminDirectUserDeleteRepository{columns: columns, actor: actor, owner: owner}
	want := []string{"wap_oauth", "user", "favdetail", "favsubject", "wap_album", "wap_albumsubject", "wap_bbs", "wap_card", "wap_friends", "wap_mailaddress", "wap_mailsubject", "wap_message"}
	for i, spec := range nativeAdminUserDeleteTables {
		if spec.table != want[i] {
			t.Fatal("original order changed", i, spec)
		}
		query, args := r.stepSQL(i, a, target)
		if !strings.HasPrefix(query, "DELETE d FROM `"+want[i]+"` AS d JOIN `user` AS a") || strings.Contains(query, ";") || strings.Contains(query, "CALL ") || strings.Contains(query, "siteid`=?") || strings.Contains(query, "BINARY d.`"+spec.column+"`=?") {
			t.Fatal(query)
		}
		predicateIndex := 2
		if i == 0 {
			predicateIndex = 3
		}
		if spec.raw && args[predicateIndex] != "001007" || !spec.raw && args[predicateIndex] != int64(1007) {
			t.Fatal("raw varchar / bigint semantics changed", i, args[predicateIndex])
		}
	}
}

func TestNativeAdminUserDeleteLeaseAllTwelveStepsAndEveryPartialPrefix(t *testing.T) {
	// sqlmock executes no real SQL; its strict order also rejects Begin/Commit,
	// retry, an extra deletion table or proceeding after a failed statement.
	for failAt := -1; failAt < 12; failAt++ {
		t.Run("step_"+strconv.Itoa(failAt), func(t *testing.T) {
			fixture, mock := nativeDirectAccountTestRepository(t)
			conn := nativeDirectAccountLease(t, fixture)
			schema := nativeDeleteRepositorySchema(t)
			columns := nativeDefaultsSchemaColumns(schema.TableDDL["user"])
			a := nativeDeleteRepositoryAdmission()
			actor := nativeBulkRepositoryCells(columns, 1000, 1001, "00", sql.NullString{String: "0", Valid: true})
			owner := nativeBulkRepositoryCells(columns, 1000, 1000, "01", sql.NullString{String: "0", Valid: true})
			target := nativeBulkRepositoryCells(columns, 2000, 1007, "02", sql.NullString{String: "0", Valid: true})
			authorizer := &nativeDeleteRepositoryAuthorityFixture{}
			r := &NativeAdminDirectUserDeleteRepository{pool: fixture.Pool, schema: schema, columns: columns, authorizer: authorizer}
			nativeDeleteRepositoryGuard(mock, schema)
			nativeDeleteRepositoryAuthority(mock, columns, a, actor, owner)
			nativeBulkRepositoryTarget(mock, columns, nativeAdminUserDeleteLockAdmission(a), target)
			// Seed only the expected authority snapshots used to construct the
			// exact SQL expectation; production captures them on the first read.
			r.actor, r.owner = slices.Clone(actor), slices.Clone(owner)
			for step := range nativeAdminUserDeleteTables {
				nativeDeleteRepositoryGuard(mock, schema)
				nativeDeleteRepositoryAuthority(mock, columns, a, actor, owner)
				fresh := target
				if step > 1 {
					fresh = nil
				}
				nativeBulkRepositoryTarget(mock, columns, nativeAdminUserDeleteLockAdmission(a), fresh)
				query, args := r.stepSQL(step, a, target)
				expect := mock.ExpectExec(regexp.QuoteMeta(query)).WithArgs(nativeDirectAccountArgs(args)...)
				if step == failAt {
					expect.WillReturnError(errors.New("DELETE transport failed"))
					break
				}
				affected := int64(0)
				if step == 1 {
					affected = 1
				}
				expect.WillReturnResult(sqlmock.NewResult(0, affected))
				nativeDeleteRepositoryCount(mock, step, a, 0)
				nativeDeleteRepositoryAuthority(mock, columns, a, actor, owner)
			}
			if failAt < 0 {
				for step := range nativeAdminUserDeleteTables {
					nativeDeleteRepositoryCount(mock, step, a, 0)
				}
				nativeDeleteRepositoryGuard(mock, schema)
				nativeDeleteRepositoryAuthority(mock, columns, a, actor, owner)
			}
			item, err := r.applyOnLease(context.Background(), conn, a)
			if failAt < 0 {
				if err != nil || !item.Deleted || item.Outcome != auth.NativeAdminUserDeleteConfirmed || len(item.Steps) != 12 || item.FailedStep != -1 || r.next != 1 {
					t.Fatal(item, err)
				}
			} else {
				if !errors.Is(err, auth.ErrNativeAdminUserDeleteUnconfirmed) || item.Deleted || item.Outcome != auth.NativeAdminUserDeleteUnknown || item.FailedStep != failAt || len(item.Steps) != failAt+1 || !r.failed {
					t.Fatal(item, err)
				}
				for _, step := range item.Steps[:failAt] {
					if !step.Confirmed {
						t.Fatal("confirmed prefix lost", item)
					}
				}
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestNativeAdminUserDeleteLeaseMissingProtectedAndNon02AreNoops(t *testing.T) {
	for _, scenario := range []string{"missing", "1000", "00", "01", "03", "04"} {
		t.Run(scenario, func(t *testing.T) {
			fixture, mock := nativeDirectAccountTestRepository(t)
			conn := nativeDirectAccountLease(t, fixture)
			schema := nativeDeleteRepositorySchema(t)
			columns := nativeDefaultsSchemaColumns(schema.TableDDL["user"])
			a := nativeDeleteRepositoryAdmission()
			role := scenario
			if scenario == "1000" {
				a.UserID, a.RawUserID, role = 1000, "01000", "02"
			}
			actor := nativeBulkRepositoryCells(columns, 1000, 1001, "00", sql.NullString{String: "0", Valid: true})
			owner := nativeBulkRepositoryCells(columns, 1000, 1000, "01", sql.NullString{String: "0", Valid: true})
			target := nativeBulkRepositoryCells(columns, 2000, a.UserID, role, sql.NullString{String: "0", Valid: true})
			if scenario == "missing" {
				target = nil
			}
			r := &NativeAdminDirectUserDeleteRepository{pool: fixture.Pool, schema: schema, columns: columns, authorizer: &nativeDeleteRepositoryAuthorityFixture{}}
			nativeDeleteRepositoryGuard(mock, schema)
			nativeDeleteRepositoryAuthority(mock, columns, a, actor, owner)
			nativeBulkRepositoryTarget(mock, columns, nativeAdminUserDeleteLockAdmission(a), target)
			item, err := r.applyOnLease(context.Background(), conn, a)
			want := auth.NativeAdminUserDeleteSkipped
			if scenario == "missing" {
				want = auth.NativeAdminUserDeleteMissing
			}
			if err != nil || item.Outcome != want || item.WriteAttempted || item.Deleted || len(item.Steps) != 0 {
				t.Fatal(item, err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestNativeAdminUserDeleteSchemaGuardIsExactExceptAllocator(t *testing.T) {
	schema := nativeDeleteRepositorySchema(t)
	for _, spec := range nativeAdminUserDeleteTables {
		ddl := schema.TableDDL[spec.table]
		if !nativeAdminUserDeleteDDLMatches(ddl, ddl) || !slices.ContainsFunc(nativeAdminUserDeleteDDLColumns(ddl), func(c string) bool { return strings.EqualFold(c, spec.column) }) {
			t.Fatal(spec.table)
		}
		for _, changed := range []string{strings.Replace(ddl, "bigint", "int", 1), strings.Replace(ddl, "utf8mb4_bin", "utf8mb4_general_ci", 1), strings.Replace(ddl, "ROW_FORMAT=DYNAMIC", "ROW_FORMAT=COMPACT", 1)} {
			if changed != ddl && nativeAdminUserDeleteDDLMatches(ddl, changed) {
				t.Fatal("DDL drift admitted", spec.table)
			}
		}
	}
	var nilAuthority *nativeDeleteRepositoryAuthorityFixture
	if !nativeAdminUserDeleteDependencyMissing(nilAuthority) {
		t.Fatal("typed nil accepted")
	}
}
