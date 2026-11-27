package repository

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/database"
)

// Supplied by the parent from separately admitted current SHOW CREATE TABLE.
// An empty/guessed witness never enables commands. Only final allocator drift
// is ignored; every other DDL byte and the supported layout remain guarded.
type NativeAdminUserBulkLockSchema struct { UserDDL string }

type NativeAdminDirectUserBulkLocksRepository struct {
	pool NativeAdminDirectPool
	schema NativeAdminUserBulkLockSchema
	columns []string
	authorizer auth.NativeAdminUserBulkLockAuthorizer
	batchStarted, batchFailed bool
	batchAdmission auth.NativeAdminUserBulkLockAdmission
	batchNext int
	batchActor, batchOwner []sql.NullString
}

func nativeAdminUserBulkAuthorizerMissing(authorizer auth.NativeAdminUserBulkLockAuthorizer) bool {
	if authorizer == nil { return true }
	value := reflect.ValueOf(authorizer)
	switch value.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return value.IsNil()
	}
	return false
}

func NewNativeAdminDirectUserBulkLocksRepository(pool NativeAdminDirectPool, schema NativeAdminUserBulkLockSchema, authorizer auth.NativeAdminUserBulkLockAuthorizer) (*NativeAdminDirectUserBulkLocksRepository, error) {
	columns := nativeDefaultsSchemaColumns(schema.UserDDL)
	if pool.ReadDB == nil || pool.CommandDB == nil || pool.ReadDB == pool.CommandDB || pool.Timeout <= 0 ||
		!nativeAdminDirectBindingValid(pool.Binding) || !database.LegacyCommandUsesMatchedRows(pool.CommandDB) ||
		nativeAdminUserBulkAuthorizerMissing(authorizer) || schema.UserDDL == "" || len(columns) < 2 || columns[0] != "userid" || columns[1] != "siteid" ||
		slices.Index(columns, "LockUser") < 0 || slices.Index(columns, "managerlvl") < 0 {
		return nil, auth.ErrNativeAdminUserBulkLockDependency
	}
	return &NativeAdminDirectUserBulkLocksRepository{pool: pool, schema: schema, columns: slices.Clone(columns), authorizer: authorizer}, nil
}

func nativeAdminUserBulkDDLMatches(witness, observed string) bool {
	columns := nativeDefaultsSchemaColumns(witness)
	if witness == "" || observed == "" || len(columns) < 2 || !slices.Equal(columns, nativeDefaultsSchemaColumns(observed)) { return false }
	expected, actual := strings.Split(witness, "\n"), strings.Split(observed, "\n")
	if len(expected) != len(actual) { return false }
	last := len(expected)-1
	for i := range expected {
		if i == last {
			// Normalize only the SHOW CREATE table-options allocator, never columns.
			if visitWriteDDLIdentityLine(expected[i]) != visitWriteDDLIdentityLine(actual[i]) { return false }
		} else if expected[i] != actual[i] { return false }
	}
	return true
}

func (r *NativeAdminDirectUserBulkLocksRepository) guard(ctx context.Context, conn *sql.Conn, packet int64) error {
	if err := guardNativeAdminDirectBinding(ctx, conn, r.pool.Binding); err != nil { return err }
	if err := guardWAPUserPersonalWithDDL(ctx, conn, packet, func(ddl string) bool {
		return nativeAdminUserBulkDDLMatches(r.schema.UserDDL, ddl) && slices.Equal(nativeDefaultsSchemaColumns(ddl), r.columns)
	}); err != nil { return err }
	return guardNativeDefaultsForeignKeys(ctx, conn)
}

func nativeAdminUserBulkTargetSQL(columns []string, global bool) string {
	query := "SELECT " + nativeAdminDirectAccountProjection(columns) + " FROM `user` WHERE `userid`=?"
	if !global { query += " AND `siteid`=?" }
	return query + " LIMIT 2"
}

// A nonexistent/other-site target is original UPDATE zero-match, not a success
// write and not a reason to stop the remaining selection. No model/COALESCE.
func nativeAdminUserBulkTarget(ctx context.Context, conn *sql.Conn, columns []string, admission auth.NativeAdminUserBulkLockAdmission) (cells []sql.NullString, err error) {
	args := []any{admission.UserID}
	if admission.ActorRole != "00" { args = append(args, admission.ScopeSiteID) }
	rows, err := conn.QueryContext(ctx, nativeAdminUserBulkTargetSQL(columns, admission.ActorRole == "00"), args...)
	if err != nil { return nil, err }
	defer func() { if closeErr := rows.Close(); closeErr != nil { err = errors.Join(err, closeErr); cells = nil } }()
	actual, err := rows.Columns()
	if err != nil || !slices.Equal(actual, columns) { return nil, errors.Join(auth.ErrNativeAdminUserBulkLockDependency, err) }
	for rows.Next() {
		if cells != nil { return nil, auth.ErrNativeAdminUserBulkLockConflict }
		cells = make([]sql.NullString, len(columns))
		dest := make([]any, len(cells))
		for i := range cells { dest[i] = &cells[i] }
		if err := rows.Scan(dest...); err != nil { return nil, err }
		if !cells[0].Valid || cells[0].String != strconv.FormatInt(admission.UserID, 10) || !cells[1].Valid { return nil, auth.ErrNativeAdminUserBulkLockConflict }
		site, err := strconv.ParseInt(cells[1].String, 10, 64)
		if err != nil || site <= 0 || strconv.FormatInt(site, 10) != cells[1].String || admission.ActorRole != "00" && site != admission.ScopeSiteID { return nil, auth.ErrNativeAdminUserBulkLockConflict }
		for _, cell := range cells { if cell.Valid && !utf8.ValidString(cell.String) { return nil, auth.ErrNativeAdminUserBulkLockDependency } }
	}
	if err := rows.Err(); err != nil { return nil, err }
	if err := ctx.Err(); err != nil { return nil, err }
	return cells, nil
}

func nativeAdminUserBulkAuthorityCells(columns []string, cells []sql.NullString, site, user int64, role string) error {
	if len(columns) != len(cells) || len(cells) < 2 || cells[0] != (sql.NullString{String: strconv.FormatInt(user, 10), Valid: true}) ||
		cells[1] != (sql.NullString{String: strconv.FormatInt(site, 10), Valid: true}) { return auth.ErrNativeAdminUserBulkLockDenied }
	lock := slices.Index(columns, "LockUser")
	level := slices.Index(columns, "managerlvl")
	if lock < 0 || level < 0 || cells[lock] != (sql.NullString{String: "0", Valid: true}) ||
		role != "" && cells[level] != (sql.NullString{String: role, Valid: true}) { return auth.ErrNativeAdminUserBulkLockDenied }
	return nil
}


func (r *NativeAdminDirectUserBulkLocksRepository) beginBatchItem(admission auth.NativeAdminUserBulkLockAdmission) error {
	if r.batchFailed || admission.Index != r.batchNext { r.batchFailed = true; return auth.ErrNativeAdminUserBulkLockDenied }
	identity := admission; identity.Index, identity.UserID = 0, 0
	if r.batchStarted {
		if identity != r.batchAdmission { r.batchFailed = true; return auth.ErrNativeAdminUserBulkLockDenied }
	} else {
		r.batchStarted, r.batchAdmission = true, identity
	}
	return nil
}

func (r *NativeAdminDirectUserBulkLocksRepository) readBatchAuthority(ctx context.Context, conn *sql.Conn, admission auth.NativeAdminUserBulkLockAdmission) ([]sql.NullString, []sql.NullString, error) {
	if (r.batchActor == nil) != (r.batchOwner == nil) { return nil, nil, auth.ErrNativeAdminUserBulkLockDependency }
	actor, err := nativeAdminDirectReadUserSnapshot(ctx, conn, r.columns, admission.ActorSiteID, admission.ActorID)
	if err != nil { return nil, nil, err }
	if r.batchActor == nil {
		if err := nativeAdminUserBulkAuthorityCells(r.columns, actor, admission.ActorSiteID, admission.ActorID, admission.ActorRole); err != nil { return nil, nil, err }
	} else if !slices.Equal(actor, r.batchActor) { return nil, nil, auth.ErrNativeAdminUserBulkLockConflict }
	owner, err := nativeAdminDirectReadUserSnapshot(ctx, conn, r.columns, admission.ScopeSiteID, admission.OwnerID)
	if err != nil { return nil, nil, err }
	if r.batchOwner == nil {
		if err := nativeAdminUserBulkAuthorityCells(r.columns, owner, admission.ScopeSiteID, admission.OwnerID, ""); err != nil { return nil, nil, err }
	} else if !slices.Equal(owner, r.batchOwner) { return nil, nil, auth.ErrNativeAdminUserBulkLockConflict }
	if admission.ActorID == admission.OwnerID && !slices.Equal(actor, owner) { return nil, nil, auth.ErrNativeAdminUserBulkLockConflict }
	if r.batchActor == nil && r.batchOwner == nil { r.batchActor, r.batchOwner = slices.Clone(actor), slices.Clone(owner) }
	return actor, owner, nil
}

// Only a full confirmed target readback may advance endogenous batch effects.
// External reads never become a new expected actor/owner baseline.
func (r *NativeAdminDirectUserBulkLocksRepository) confirmBatchAuthority(admission auth.NativeAdminUserBulkLockAdmission, target []sql.NullString) {
	if admission.UserID == admission.ActorID { r.batchActor = slices.Clone(target) }
	if admission.UserID == admission.OwnerID { r.batchOwner = slices.Clone(target) }
}

func nativeAdminUserBulkSQL(columns []string, target, actor, owner []sql.NullString, admission auth.NativeAdminUserBulkLockAdmission) (string, []any, int64, error) {
	if !admission.Valid() || len(columns) < 2 || len(target) != len(columns) || len(actor) != len(columns) || len(owner) != len(columns) ||
		!target[0].Valid || target[0].String != strconv.FormatInt(admission.UserID, 10) || !target[1].Valid { return "", nil, 0, auth.ErrNativeAdminUserBulkLockInput }
	lockIndex := slices.Index(columns, "LockUser")
	if lockIndex < 0 || !actor[lockIndex].Valid || !owner[lockIndex].Valid || actor[lockIndex].String != "0" && actor[lockIndex].String != "1" || owner[lockIndex].String != "0" && owner[lockIndex].String != "1" { return "", nil, 0, auth.ErrNativeAdminUserBulkLockInput }
	query := "UPDATE `user` AS t JOIN `user` AS a ON a.`userid`=? JOIN `user` AS o ON o.`userid`=? SET t.`LockUser`=? WHERE t.`userid`=? AND a.`siteid`=? AND BINARY a.`managerlvl`=BINARY ? AND a.`LockUser`=? AND o.`siteid`=? AND o.`LockUser`=?"
	args := []any{admission.ActorID, admission.OwnerID, admission.Lock, admission.UserID, admission.ActorSiteID, admission.ActorRole, actor[lockIndex].String, admission.ScopeSiteID, owner[lockIndex].String}
	if admission.ActorRole != "00" { query += " AND t.`siteid`=?"; args = append(args, admission.ScopeSiteID) }
	packet := int64(8192)
	for _, snapshot := range []struct { alias string; cells []sql.NullString }{{"t", target}, {"a", actor}, {"o", owner}} {
		for i, column := range columns {
			query += " AND BINARY " + snapshot.alias + ".`" + column + "` <=> BINARY ?"
			cell := snapshot.cells[i]
			if cell.Valid {
				if int64(len(cell.String)) > (math.MaxInt64-packet-64)/2 { return "", nil, 0, auth.ErrNativeAdminUserBulkLockInput }
				packet += int64(len(cell.String))*2 + 64
				args = append(args, cell.String)
			} else {
				if packet > math.MaxInt64-64 { return "", nil, 0, auth.ErrNativeAdminUserBulkLockInput }
				packet += 64
				args = append(args, nil)
			}
		}
	}
	if packet > math.MaxInt64-int64(len(query)) { return "", nil, 0, auth.ErrNativeAdminUserBulkLockInput }
	return query, args, packet + int64(len(query)), nil
}

func (r *NativeAdminDirectUserBulkLocksRepository) ApplyNativeAdminUserBulkLockItem(ctx context.Context, admission auth.NativeAdminUserBulkLockAdmission) (item auth.NativeAdminUserBulkLockItem, err error) {
	item = auth.NativeAdminUserBulkLockItem{Index: admission.Index, UserID: admission.UserID, Lock: admission.Lock}
	if r == nil || nativeAdminUserBulkAuthorizerMissing(r.authorizer) || !admission.Valid() || ctx == nil { return item, auth.ErrNativeAdminUserBulkLockInput }
	if r.batchFailed { return item, auth.ErrNativeAdminUserBulkLockDenied }
	defer func() { if err != nil { r.batchFailed = true } }()
	if err := r.authorizer.RevalidateNativeAdminUserBulkLock(ctx, admission); err != nil { return item, err }
	conn, leaseCtx, cancel, err := r.pool.OpenCommand(ctx)
	defer cancel()
	if err != nil { return item, err }
	defer func() {
		if closeErr := conn.Close(); closeErr != nil {
			err = errors.Join(err, closeErr)
			if item.WriteAttempted { item.Outcome = auth.NativeAdminUserBulkLockUnknown; item.Changed = false; err = errors.Join(auth.ErrNativeAdminUserBulkLockUnconfirmed, err) }
		}
	}()
	return r.applyOnLease(leaseCtx, conn, admission)
}

func (r *NativeAdminDirectUserBulkLocksRepository) applyOnLease(ctx context.Context, conn *sql.Conn, admission auth.NativeAdminUserBulkLockAdmission) (item auth.NativeAdminUserBulkLockItem, err error) {
	item = auth.NativeAdminUserBulkLockItem{Index: admission.Index, UserID: admission.UserID, Lock: admission.Lock}
	if r == nil || nativeAdminUserBulkAuthorizerMissing(r.authorizer) || ctx == nil || conn == nil || !admission.Valid() { return item, auth.ErrNativeAdminUserBulkLockInput }
	if err := r.beginBatchItem(admission); err != nil { return item, err }
	defer func() {
		if err != nil || item.Outcome != auth.NativeAdminUserBulkLockConfirmed && item.Outcome != auth.NativeAdminUserBulkLockNotMatched { r.batchFailed = true } else { r.batchNext++ }
	}()
	if err := r.guard(ctx, conn, 8192); err != nil { return item, err }
	actor, owner, err := r.readBatchAuthority(ctx, conn, admission)
	if err != nil { return item, err }
	old, err := nativeAdminUserBulkTarget(ctx, conn, r.columns, admission)
	if err != nil { return item, err }
	if old == nil {
		if err := r.authorizer.RevalidateNativeAdminUserBulkLock(ctx, admission); err != nil { return item, err }
		if err := r.guard(ctx, conn, 8192); err != nil { return item, err }
		if r.batchNext == 0 { if err := r.authorizer.FreezeNativeAdminUserBulkLockBatch(ctx, admission); err != nil { return item, err } }
		item.Outcome = auth.NativeAdminUserBulkLockNotMatched
		return item, nil
	}
	lockIndex := slices.Index(r.columns, "LockUser")
	if lockIndex < 0 { return item, auth.ErrNativeAdminUserBulkLockDependency }
	item.SiteID, _ = strconv.ParseInt(old[1].String, 10, 64)
	item.Matched, item.BeforeLock, item.BeforeLockValid = true, old[lockIndex].String, old[lockIndex].Valid
	expected := slices.Clone(old)
	expected[lockIndex] = sql.NullString{String: strconv.FormatInt(admission.Lock, 10), Valid: true}
	if slices.Equal(expected, old) {
		fresh, err := nativeAdminUserBulkTarget(ctx, conn, r.columns, admission)
		if err != nil || !slices.Equal(fresh, old) { item.Outcome = auth.NativeAdminUserBulkLockCASConflict; return item, errors.Join(auth.ErrNativeAdminUserBulkLockConflict, err) }
		if err := r.authorizer.RevalidateNativeAdminUserBulkLock(ctx, admission); err != nil { return item, err }
		if err := r.guard(ctx, conn, 8192); err != nil { return item, err }
		if r.batchNext == 0 { if err := r.authorizer.FreezeNativeAdminUserBulkLockBatch(ctx, admission); err != nil { return item, err } }
		item.Outcome = auth.NativeAdminUserBulkLockConfirmed
		r.confirmBatchAuthority(admission, fresh)
		return item, nil
	}
	query, args, packet, err := nativeAdminUserBulkSQL(r.columns, old, actor, owner, admission)
	if err != nil { return item, err }
	if err := r.authorizer.RevalidateNativeAdminUserBulkLock(ctx, admission); err != nil { return item, err }
	if err := r.guard(ctx, conn, packet); err != nil { return item, err }
	if r.batchNext == 0 { if err := r.authorizer.FreezeNativeAdminUserBulkLockBatch(ctx, admission); err != nil { return item, err } }
	item.WriteAttempted = true
	write, err := conn.ExecContext(ctx, query, args...)
	unknown := func(cause error) (auth.NativeAdminUserBulkLockItem, error) { item.Outcome = auth.NativeAdminUserBulkLockUnknown; return item, errors.Join(auth.ErrNativeAdminUserBulkLockUnconfirmed, cause) }
	if err != nil || write == nil { return unknown(err) }
	matched, err := write.RowsAffected()
	if err == nil && matched == 0 { item.Outcome = auth.NativeAdminUserBulkLockCASConflict; return item, auth.ErrNativeAdminUserBulkLockConflict }
	if err != nil || matched != 1 { return unknown(err) }
	fresh, err := nativeAdminUserBulkTarget(ctx, conn, r.columns, admission)
	if err != nil || !slices.Equal(fresh, expected) { return unknown(err) }
	if err := r.guard(ctx, conn, packet); err != nil { return unknown(err) }
	// The batch grant is unchanged by its own confirmed LockUser effects.
	// Later leases still require exact expected authority rows and full raw CAS.
	r.confirmBatchAuthority(admission, fresh)
	item.Outcome, item.Changed = auth.NativeAdminUserBulkLockConfirmed, true
	return item, nil
}

var _ auth.NativeAdminUserBulkLockWriter = (*NativeAdminDirectUserBulkLocksRepository)(nil)
