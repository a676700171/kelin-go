package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
)

func nativeWebScopedSQLFixture(command, role string) ([]string, []sql.NullString, []sql.NullString, []sql.NullString, auth.NativeAdminForumWebScopedCommandAdmission) {
	columns := []string{"userid", "siteid", "managerlvl", "LockUser", "isCheck"}
	actor := []sql.NullString{{String: "1001", Valid: true}, {String: "1000", Valid: true}, {String: role, Valid: true}, {String: "0", Valid: true}, {String: "1", Valid: true}}
	owner := slices.Clone(actor)
	owner[0].String = "1000"
	post := make([]sql.NullString, 37)
	post[0] = sql.NullString{String: "71", Valid: true}
	post[1] = sql.NullString{String: "1000", Valid: true}
	post[2] = sql.NullString{String: "9", Valid: true}
	post[6] = sql.NullString{String: "<raw>&body", Valid: true}
	post[13] = sql.NullString{String: "2026-11-16 21:00:00.123", Valid: true}
	value := int64(1)
	if command == "canceltop" || command == "cancelgood" || command == "mytopic" {
		value = 0
	}
	if command == "myitem" {
		value = 9223372036854775807
	}
	a := auth.NativeAdminForumWebScopedCommandAdmission{SiteID: 1000, ActorID: 1001, ActorSiteID: 1000, OwnerID: 1000, Role: role, Command: command, Value: value, Index: 0, PostID: 71}
	if role == "00" {
		a.ActorSiteID = 1002
		actor[1].String = "1002"
	}
	return columns, post, actor, owner, a
}

func TestNativeAdminForumWebScopedCommandSQLSixActionsAndAllPageRoles(t *testing.T) {
	for _, command := range []string{"top", "canceltop", "good", "cancelgood", "myitem", "mytopic"} {
		for _, role := range []string{"00", "01", "03", "04"} {
			t.Run(command+"/"+role, func(t *testing.T) {
				columns, post, actor, owner, a := nativeWebScopedSQLFixture(command, role)
				query, args, packet, err := nativeAdminForumWebScopedCommandSQL(columns, post, actor, owner, a)
				column, _, _ := nativeAdminForumWebScopedCommandColumn(command)
				if err != nil || len(args) != 8+2*len(columns)+37 || packet <= int64(len(query)) {
					t.Fatal(query, len(args), packet, err)
				}
				if !strings.Contains(query, "SET t.`"+column+"`=? WHERE t.`userid`=? AND t.`id`=?") || args[3] != a.SiteID || args[4] != a.PostID || args[5] != a.ActorSiteID || args[6] != role {
					t.Fatal("not actual scoped update", query, args[:8])
				}
				if strings.Contains(query, "'01'") || strings.Contains(query, "o.`isCheck`<>") || strings.Contains(query, "JOIN `class`") || strings.Contains(query, "START TRANSACTION") {
					t.Fatal("unrelated gate or effect", query)
				}
				for _, alias := range []string{"a", "o"} {
					for _, column := range columns {
						if !strings.Contains(query, "BINARY "+alias+".`"+column+"` <=> BINARY ?") {
							t.Fatal("missing account snapshot", alias, column)
						}
					}
				}
				for _, column := range nativeAdminForumReviewPostColumns {
					if !strings.Contains(query, "BINARY t.`"+column+"` <=> BINARY ?") {
						t.Fatal("missing complete target snapshot", column)
					}
				}
			})
		}
	}
}

func TestNativeAdminForumWebScopedCommandSQLDoesNotImportForcedSiteReviewGate(t *testing.T) {
	columns, post, actor, owner, a := nativeWebScopedSQLFixture("good", "04")
	actor[4].String = "1"
	owner[4].String = "1"
	if _, _, _, err := nativeAdminForumWebScopedCommandSQL(columns, post, actor, owner, a); err != nil {
		t.Fatal("page04 scoped command incorrectly restricted like review", err)
	}
}

func TestNativeAdminForumWebScopedCommandSQLRejectsForeignScopeAndChangedAuthority(t *testing.T) {
	columns, post, actor, owner, a := nativeWebScopedSQLFixture("top", "04")
	for _, which := range []string{"postID", "postSite", "actorSite", "actorRole", "actorLock", "ownerLock", "ownerSite", "ownerID"} {
		p, ac, o := slices.Clone(post), slices.Clone(actor), slices.Clone(owner)
		switch which {
		case "postID":
			p[0].String = "72"
		case "postSite":
			p[1].String = "1002"
		case "actorSite":
			ac[1].String = "1002"
		case "actorRole":
			ac[2].String = "01"
		case "actorLock":
			ac[3].String = "1"
		case "ownerLock":
			o[3].String = "1"
		case "ownerSite":
			o[1].String = "1002"
		case "ownerID":
			o[0].String = "1002"
		}
		if _, _, _, err := nativeAdminForumWebScopedCommandSQL(columns, p, ac, o, a); err == nil {
			t.Fatal("changed identity admitted", which)
		}
	}
}

func TestNativeAdminForumWebScopedCommandSQLKeepsNullRawPrecisionAndLockDomain(t *testing.T) {
	columns, post, actor, owner, a := nativeWebScopedSQLFixture("top", "04")
	for _, lock := range []sql.NullString{{}, {String: "0", Valid: true}, {String: "2", Valid: true}} {
		actor[3], owner[3] = lock, lock
		q, args, _, err := nativeAdminForumWebScopedCommandSQL(columns, post, actor, owner, a)
		if err != nil || !strings.Contains(q, "a.`LockUser`<>1 OR a.`LockUser` IS NULL") || args[8+10+6] != "<raw>&body" || args[8+10+13] != "2026-11-16 21:00:00.123" || args[8+10+17] != nil {
			t.Fatal(args, err)
		}
	}
}

func TestNativeAdminForumWebScopedCommandReadbackExactlyOneChangedColumn(t *testing.T) {
	for _, command := range []string{"top", "canceltop", "good", "cancelgood", "myitem", "mytopic"} {
		_, before, _, _, a := nativeWebScopedSQLFixture(command, "04")
		_, index, _ := nativeAdminForumWebScopedCommandColumn(command)
		after := slices.Clone(before)
		after[index] = sql.NullString{String: strconv.FormatInt(a.Value, 10), Valid: true}
		if !nativeAdminForumWebScopedCommandReadback(before, after, command, a.Value) {
			t.Fatal(command)
		}
		for i := range after {
			if i == index {
				continue
			}
			changed := slices.Clone(after)
			changed[i] = sql.NullString{String: "drift", Valid: true}
			if nativeAdminForumWebScopedCommandReadback(before, changed, command, a.Value) {
				t.Fatal("unchecked cell", command, i)
			}
		}
		if nativeAdminForumWebScopedCommandReadback(before, after[:36], command, a.Value) {
			t.Fatal("short snapshot")
		}
	}
}

func TestNativeAdminForumWebScopedCommandReadbackOriginalZeroAndAppearingTarget(t *testing.T) {
	columns, _, actor, owner, a := nativeWebScopedSQLFixture("top", "04")
	q, args, _, err := nativeAdminForumWebScopedCommandSQL(columns, nil, actor, owner, a)
	if err != nil || !strings.Contains(q, "AND 1=0") || len(args) != 18 || !nativeAdminForumWebScopedCommandReadback(nil, nil, "top", 1) || nativeAdminForumWebScopedCommandReadback(nil, make([]sql.NullString, 37), "top", 1) {
		t.Fatal(q, args, err)
	}
}

func TestNativeAdminForumWebScopedCommandCorrectCurrentDDLOffsets(t *testing.T) {
	for _, want := range []struct {
		command, column string
		index           int
	}{{"myitem", "book_classid", 2}, {"good", "book_good", 10}, {"top", "book_top", 11}, {"mytopic", "topic", 17}} {
		column, index, err := nativeAdminForumWebScopedCommandColumn(want.command)
		if err != nil || column != want.column || index != want.index || nativeAdminForumReviewPostColumns[index] != column {
			t.Fatal(want)
		}
	}
	if !nativeAdminForumReviewBBSProven(nativeAdminGlobalForumTestDDL) {
		t.Fatal("current complete DDL drift")
	}
	if _, _, err := nativeAdminForumWebScopedCommandColumn("check"); err == nil {
		t.Fatal("review silently substituted")
	}
}

type nativeWebScopedRepositoryAuthorizer struct {
	item           auth.NativeAdminForumWebScopedCommandAdmission
	itemError      error
	revalidations  int
	failValidation int
}

func (a *nativeWebScopedRepositoryAuthorizer) AuthorizeNativeAdminForumWebScopedCommandBatch(context.Context, auth.NativeAdminForumWebScopedCommandRequest) (auth.NativeAdminForumWebScopedCommandAdmission, error) {
	b := a.item
	b.Index, b.PostID = -1, 0
	return b, nil
}
func (a *nativeWebScopedRepositoryAuthorizer) AuthorizeNativeAdminForumWebScopedCommandItem(context.Context, int, int64, int64) (auth.NativeAdminForumWebScopedCommandAdmission, error) {
	return a.item, a.itemError
}
func (a *nativeWebScopedRepositoryAuthorizer) RevalidateNativeAdminForumWebScopedCommand(context.Context, auth.NativeAdminForumWebScopedCommandAdmission) error {
	a.revalidations++
	if a.revalidations == a.failValidation {
		return errors.New("fresh request authority drift")
	}
	return nil
}

// This fixture exercises the real lease guards and SQL, not command-pool
// qualification. The separate constructor test forbids sqlmock qualification.
func nativeWebScopedRepositoryLease(t *testing.T, command, role string) (*nativeAdminForumWebScopedCommandLease, sqlmock.Sqlmock, []sql.NullString, []sql.NullString, []sql.NullString, *nativeWebScopedRepositoryAuthorizer) {
	t.Helper()
	base, mock := nativeDirectAccountTestRepository(t)
	ddl := nativeDirectAccountUserDDL(t, true)
	columns := nativeDefaultsSchemaColumns(ddl)
	_, post, _, _, a := nativeWebScopedSQLFixture(command, role)
	actor, owner := nativeDirectAccountFixture(columns), nativeDirectAccountFixture(columns)
	actor[0].String = strconv.FormatInt(a.ActorID, 10)
	actor[1].String = strconv.FormatInt(a.ActorSiteID, 10)
	actor[slices.Index(columns, "managerlvl")].String = role
	owner[slices.Index(columns, "isCheck")] = sql.NullString{String: "1", Valid: true}
	r := &NativeAdminForumWebScopedCommandRepository{pool: base.Pool, schema: NativeAdminForumReviewSchema{UserDDL: ddl}, userColumns: columns}
	conn, err := base.Pool.CommandDB.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	au := &nativeWebScopedRepositoryAuthorizer{item: a}
	batch := a
	batch.Index, batch.PostID = -1, 0
	l := &nativeAdminForumWebScopedCommandLease{repository: r, conn: conn, ctx: ctx, cancel: cancel, batch: batch, authorizer: au}
	t.Cleanup(func() {
		if !l.closed {
			_ = l.Close()
		}
	})
	return l, mock, post, actor, owner, au
}

func nativeWebScopedExpectGuard(mock sqlmock.Sqlmock, r *NativeAdminForumWebScopedCommandRepository, command string) {
	nativeDirectAccountBinding(mock, false)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT @@max_allowed_packet")).WillReturnRows(sqlmock.NewRows([]string{"packet"}).AddRow(int64(1 << 24)))
	nativeDirectAccountMetadata(mock, "wap_bbs", nativeAdminGlobalForumTestDDL)
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `user`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "DDL"}).AddRow("user", r.schema.UserDDL))
	if command == "myitem" {
		mock.ExpectQuery("^SHOW GRANTS$").WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow("GRANT SELECT ON *.* TO 'fixture'@'localhost'"))
		mock.ExpectQuery(regexp.QuoteMeta(nativeAdminForumWebScopedClassFKSQL)).WithArgs(r.pool.Binding.Schema).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	}
}

func nativeWebScopedExpectUser(mock sqlmock.Sqlmock, columns []string, cells []sql.NullString) {
	userID, _ := strconv.ParseInt(cells[0].String, 10, 64)
	siteID, _ := strconv.ParseInt(cells[1].String, 10, 64)
	mock.ExpectQuery(regexp.QuoteMeta(nativeAdminDirectUserSnapshotSQL(columns))).WithArgs(userID, siteID).WillReturnRows(sqlmock.NewRows(columns).AddRow(nativeDirectAccountValues(cells)...)).RowsWillBeClosed()
}
func nativeWebScopedExpectTarget(mock sqlmock.Sqlmock, a auth.NativeAdminForumWebScopedCommandAdmission, cells []sql.NullString) {
	rows := sqlmock.NewRows(nativeAdminForumReviewPostColumns)
	if cells != nil {
		rows.AddRow(nativeDirectAccountValues(cells)...)
	}
	mock.ExpectQuery(regexp.QuoteMeta("SELECT "+nativeAdminDirectAccountProjection(nativeAdminForumReviewPostColumns)+" FROM `wap_bbs` WHERE `userid`=? AND `id`=? LIMIT 2")).WithArgs(a.SiteID, a.PostID).WillReturnRows(rows).RowsWillBeClosed()
}

func nativeWebScopedExpectBefore(mock sqlmock.Sqlmock, l *nativeAdminForumWebScopedCommandLease, post, actor, owner []sql.NullString) (string, []any) {
	r := l.repository
	a := l.batch
	a.Index, a.PostID = 0, 71
	nativeWebScopedExpectGuard(mock, r, a.Command)
	nativeWebScopedExpectUser(mock, r.userColumns, actor)
	nativeWebScopedExpectUser(mock, r.userColumns, owner)
	nativeWebScopedExpectTarget(mock, a, post)
	q, args, _, _ := nativeAdminForumWebScopedCommandSQL(r.userColumns, post, actor, owner, a)
	nativeWebScopedExpectGuard(mock, r, a.Command)
	return q, args
}
func nativeWebScopedExpectAfter(mock sqlmock.Sqlmock, l *nativeAdminForumWebScopedCommandLease, post, actor, owner []sql.NullString) {
	a := l.batch
	a.Index, a.PostID = 0, 71
	nativeWebScopedExpectTarget(mock, a, post)
	nativeWebScopedExpectUser(mock, l.repository.userColumns, actor)
	nativeWebScopedExpectUser(mock, l.repository.userColumns, owner)
	nativeWebScopedExpectGuard(mock, l.repository, a.Command)
}

func TestNativeAdminForumWebScopedCommandActualLeaseSixCommandsFourRoles(t *testing.T) {
	for _, command := range []string{"top", "canceltop", "good", "cancelgood", "myitem", "mytopic"} {
		for _, role := range []string{"00", "01", "03", "04"} {
			t.Run(command+"/"+role, func(t *testing.T) {
				l, m, post, actor, owner, au := nativeWebScopedRepositoryLease(t, command, role)
				q, args := nativeWebScopedExpectBefore(m, l, post, actor, owner)
				m.ExpectExec(regexp.QuoteMeta(q)).WithArgs(nativeDirectAccountArgs(args)...).WillReturnResult(sqlmock.NewResult(0, 1))
				after := slices.Clone(post)
				_, index, _ := nativeAdminForumWebScopedCommandColumn(command)
				after[index] = sql.NullString{String: strconv.FormatInt(l.batch.Value, 10), Valid: true}
				nativeWebScopedExpectAfter(m, l, after, actor, owner)
				entry, err := l.Apply(context.Background(), 0, 71, l.batch.Value)
				if err != nil || !entry.Attempted || !entry.Confirmed || entry.Matched != 1 || au.revalidations != 2 {
					t.Fatal(entry, au.revalidations, err)
				}
				if err := l.Close(); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

func TestNativeAdminForumWebScopedCommandActualLeaseGenuineAbsentTargetMatchesZero(t *testing.T) {
	l, m, _, actor, owner, au := nativeWebScopedRepositoryLease(t, "top", "04")
	q, args := nativeWebScopedExpectBefore(m, l, nil, actor, owner)
	m.ExpectExec(regexp.QuoteMeta(q)).WithArgs(nativeDirectAccountArgs(args)...).WillReturnResult(sqlmock.NewResult(0, 0))
	nativeWebScopedExpectAfter(m, l, nil, actor, owner)
	e, err := l.Apply(context.Background(), 0, 71, 1)
	if err != nil || !e.Attempted || !e.Confirmed || e.Matched != 0 || au.revalidations != 2 {
		t.Fatal(e, err)
	}
}

func TestNativeAdminForumWebScopedCommandActualLeaseExistingCASZeroIsNotAbsence(t *testing.T) {
	for _, count := range []int64{0, 2} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			l, m, post, actor, owner, _ := nativeWebScopedRepositoryLease(t, "top", "04")
			q, args := nativeWebScopedExpectBefore(m, l, post, actor, owner)
			m.ExpectExec(regexp.QuoteMeta(q)).WithArgs(nativeDirectAccountArgs(args)...).WillReturnResult(sqlmock.NewResult(0, count))
			e, err := l.Apply(context.Background(), 0, 71, 1)
			if err == nil || !e.Attempted || e.Confirmed {
				t.Fatal(e, err)
			}
		})
	}
}

func TestNativeAdminForumWebScopedCommandActualLeaseExecAndRowsAffectedFailureUnconfirmed(t *testing.T) {
	for _, stage := range []string{"exec", "rows"} {
		t.Run(stage, func(t *testing.T) {
			l, m, post, actor, owner, _ := nativeWebScopedRepositoryLease(t, "good", "04")
			q, args := nativeWebScopedExpectBefore(m, l, post, actor, owner)
			expect := m.ExpectExec(regexp.QuoteMeta(q)).WithArgs(nativeDirectAccountArgs(args)...)
			if stage == "exec" {
				expect.WillReturnError(errors.New("DML failure"))
			} else {
				expect.WillReturnResult(sqlmock.NewErrorResult(errors.New("RowsAffected failure")))
			}
			e, err := l.Apply(context.Background(), 0, 71, 1)
			if err == nil || !e.Attempted || e.Confirmed {
				t.Fatal(e, err)
			}
		})
	}
}

func TestNativeAdminForumWebScopedCommandActualLeaseFreshPreDMLDenialNoWrite(t *testing.T) {
	l, m, post, actor, owner, au := nativeWebScopedRepositoryLease(t, "top", "04")
	nativeWebScopedExpectBefore(m, l, post, actor, owner)
	au.failValidation = 1
	e, err := l.Apply(context.Background(), 0, 71, 1)
	if err == nil || e.Attempted || e.Confirmed || au.revalidations != 1 {
		t.Fatal(e, err)
	}
}

func TestNativeAdminForumWebScopedCommandActualLeaseFreshAfterDMLDenialRetainsAttempt(t *testing.T) {
	l, m, post, actor, owner, au := nativeWebScopedRepositoryLease(t, "top", "04")
	q, args := nativeWebScopedExpectBefore(m, l, post, actor, owner)
	m.ExpectExec(regexp.QuoteMeta(q)).WithArgs(nativeDirectAccountArgs(args)...).WillReturnResult(sqlmock.NewResult(0, 1))
	after := slices.Clone(post)
	after[11] = sql.NullString{String: "1", Valid: true}
	nativeWebScopedExpectAfter(m, l, after, actor, owner)
	au.failValidation = 2
	e, err := l.Apply(context.Background(), 0, 71, 1)
	if err == nil || !e.Attempted || e.Confirmed || e.Matched != 1 {
		t.Fatal(e, err)
	}
}

func TestNativeAdminForumWebScopedCommandActualLeaseFullRowReadbackDriftDenied(t *testing.T) {
	l, m, post, actor, owner, _ := nativeWebScopedRepositoryLease(t, "top", "04")
	q, args := nativeWebScopedExpectBefore(m, l, post, actor, owner)
	m.ExpectExec(regexp.QuoteMeta(q)).WithArgs(nativeDirectAccountArgs(args)...).WillReturnResult(sqlmock.NewResult(0, 1))
	after := slices.Clone(post)
	after[11] = sql.NullString{String: "1", Valid: true}
	after[24] = sql.NullString{String: "2", Valid: true}
	nativeWebScopedExpectTarget(m, auth.NativeAdminForumWebScopedCommandAdmission{SiteID: 1000, PostID: 71}, after)
	e, err := l.Apply(context.Background(), 0, 71, 1)
	if err == nil || !e.Attempted || e.Confirmed {
		t.Fatal(e, err)
	}
}

func TestNativeAdminForumWebScopedCommandActualLeaseAccountReadbackDriftDenied(t *testing.T) {
	l, m, post, actor, owner, _ := nativeWebScopedRepositoryLease(t, "top", "04")
	q, args := nativeWebScopedExpectBefore(m, l, post, actor, owner)
	m.ExpectExec(regexp.QuoteMeta(q)).WithArgs(nativeDirectAccountArgs(args)...).WillReturnResult(sqlmock.NewResult(0, 1))
	after := slices.Clone(post)
	after[11] = sql.NullString{String: "1", Valid: true}
	nativeWebScopedExpectTarget(m, auth.NativeAdminForumWebScopedCommandAdmission{SiteID: 1000, PostID: 71}, after)
	drift := slices.Clone(actor)
	drift[slices.Index(l.repository.userColumns, "managerlvl")].String = "01"
	nativeWebScopedExpectUser(m, l.repository.userColumns, drift)
	nativeWebScopedExpectUser(m, l.repository.userColumns, owner)
	e, err := l.Apply(context.Background(), 0, 71, 1)
	if err == nil || !e.Attempted || e.Confirmed {
		t.Fatal(e, err)
	}
}

func TestNativeAdminForumWebScopedCommandActualLeaseWrongAdmissionFailsBeforeSQL(t *testing.T) {
	for _, which := range []string{"role", "site", "value", "index", "id", "command"} {
		t.Run(which, func(t *testing.T) {
			l, _, _, _, _, au := nativeWebScopedRepositoryLease(t, "top", "04")
			switch which {
			case "role":
				au.item.Role = "01"
			case "site":
				au.item.SiteID = 1002
			case "value":
				au.item.Value = 0
			case "index":
				au.item.Index = 1
			case "id":
				au.item.PostID = 72
			case "command":
				au.item.Command = "good"
			}
			e, err := l.Apply(context.Background(), 0, 71, 1)
			if err == nil || e.Attempted || e.Confirmed {
				t.Fatal(e, err)
			}
		})
	}
}

func TestNativeAdminForumWebScopedCommandConstructorRejectsSyntheticMatchedPool(t *testing.T) {
	read, _, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer read.Close()
	command, _, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer command.Close()
	pool := NativeAdminDirectPool{ReadDB: read, CommandDB: command, Timeout: time.Second, Binding: NativeMemberCommonEffectsBinding{ServerUUID: "account-server", Schema: "kelin", Actor: "fixture@localhost"}}
	if r, err := NewNativeAdminForumWebScopedCommandRepository(pool, NativeAdminForumReviewSchema{UserDDL: nativeDirectAccountUserDDL(t, true)}); err == nil || r != nil {
		t.Fatal("sqlmock is not actual CLIENT_FOUND_ROWS capability")
	}
	if r, err := NewNativeAdminForumWebScopedCommandRepository(NativeAdminDirectPool{}, NativeAdminForumReviewSchema{}); err == nil || r != nil {
		t.Fatal("nil pool admitted")
	}
	var r *NativeAdminForumWebScopedCommandRepository
	if r.NativeAdminForumWebScopedCommandPool() != (NativeAdminDirectPool{}) {
		t.Fatal("nil pool disclosure")
	}
}

func TestNativeAdminForumWebScopedClassFKRequiresGenuineGlobalVisibilityWithoutExpandingGrants(t *testing.T) {
	for _, grant := range []string{"GRANT ALL PRIVILEGES ON `kelin`.* TO 'fixture'@'localhost'", "GRANT SELECT ON `kelin`.* TO 'fixture'@'localhost'", "GRANT TRIGGER ON *.* TO 'fixture'@'localhost'", "REVOKE SELECT ON `other`.* FROM 'fixture'@'localhost'"} {
		t.Run(grant, func(t *testing.T) {
			db, m, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			conn, err := db.Conn(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			m.ExpectQuery("^SHOW GRANTS$").WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow(grant))
			if err := nativeAdminForumWebScopedClassFKGuard(context.Background(), conn, "kelin"); err == nil {
				t.Fatal("actor-visible zero could hide cross-schema FK")
			}
			if err := m.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestNativeAdminForumWebScopedClassFKRejectsObservedIncomingCascade(t *testing.T) {
	for _, count := range []int64{0, 1} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			db, m, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			conn, err := db.Conn(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			m.ExpectQuery("^SHOW GRANTS$").WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow("GRANT SELECT ON *.* TO 'fixture'@'localhost'"))
			m.ExpectQuery(regexp.QuoteMeta(nativeAdminForumWebScopedClassFKSQL)).WithArgs("kelin").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(count))
			err = nativeAdminForumWebScopedClassFKGuard(context.Background(), conn, "kelin")
			if (err != nil) != (count != 0) {
				t.Fatal(count, err)
			}
			if err := m.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestNativeAdminForumWebScopedCommandActualLeaseRepeatedNoopStillMatchesOneAndRevalidates(t *testing.T) {
	l, m, post, actor, owner, au := nativeWebScopedRepositoryLease(t, "top", "04")
	post[11] = sql.NullString{String: "1", Valid: true}
	for index := 0; index < 2; index++ {
		au.item.Index = index
		q, args := nativeWebScopedExpectBefore(m, l, post, actor, owner)
		m.ExpectExec(regexp.QuoteMeta(q)).WithArgs(nativeDirectAccountArgs(args)...).WillReturnResult(sqlmock.NewResult(0, 1))
		nativeWebScopedExpectAfter(m, l, post, actor, owner)
		e, err := l.Apply(context.Background(), index, 71, 1)
		if err != nil || e.Index != index || e.Matched != 1 || !e.Confirmed {
			t.Fatal(e, err)
		}
	}
	if au.revalidations != 4 {
		t.Fatal("duplicate item skipped its fresh authority", au.revalidations)
	}
}

func TestNativeAdminForumWebScopedCommandActualLeaseBindingDriftBeforeWriteFailsClosed(t *testing.T) {
	l, m, _, _, _, _ := nativeWebScopedRepositoryLease(t, "top", "04")
	nativeDirectAccountBinding(m, true)
	e, err := l.Apply(context.Background(), 0, 71, 1)
	if err == nil || e.Attempted || e.Confirmed {
		t.Fatal(e, err)
	}
}

func TestNativeAdminForumWebScopedCommandActualLeaseBindingDriftAfterWriteRemainsUnconfirmed(t *testing.T) {
	l, m, post, actor, owner, _ := nativeWebScopedRepositoryLease(t, "top", "04")
	q, args := nativeWebScopedExpectBefore(m, l, post, actor, owner)
	m.ExpectExec(regexp.QuoteMeta(q)).WithArgs(nativeDirectAccountArgs(args)...).WillReturnResult(sqlmock.NewResult(0, 1))
	after := slices.Clone(post)
	after[11] = sql.NullString{String: "1", Valid: true}
	nativeWebScopedExpectTarget(m, auth.NativeAdminForumWebScopedCommandAdmission{SiteID: 1000, PostID: 71}, after)
	nativeWebScopedExpectUser(m, l.repository.userColumns, actor)
	nativeWebScopedExpectUser(m, l.repository.userColumns, owner)
	nativeDirectAccountBinding(m, true)
	e, err := l.Apply(context.Background(), 0, 71, 1)
	if err == nil || !e.Attempted || e.Confirmed || e.Matched != 1 {
		t.Fatal(e, err)
	}
}

func TestNativeAdminForumWebScopedCommandActualLeaseClosedAndCancelledCannotWrite(t *testing.T) {
	l, _, _, _, _, _ := nativeWebScopedRepositoryLease(t, "top", "04")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if e, err := l.Apply(ctx, 0, 71, 1); err == nil || e.Attempted {
		t.Fatal(e, err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	if e, err := l.Apply(context.Background(), 0, 71, 1); err == nil || e.Attempted {
		t.Fatal(e, err)
	}
	if err := l.Close(); err == nil {
		t.Fatal("double close accepted")
	}
}
