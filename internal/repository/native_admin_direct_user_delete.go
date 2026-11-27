package repository

import (
	"context"
	"database/sql"
	"errors"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/database"
)

// Current complete SHOW CREATE witnesses are supplied by the main-owned
// admission. Empty or partial witnesses do not enable commands.
type NativeAdminUserDeleteSchema struct{ TableDDL map[string]string }

var nativeAdminUserDeleteTables = []struct {
	table, column string
	raw           bool
}{
	{"wap_oauth", "userid", false},
	{"user", "userid", false},
	{"favdetail", "userid", false},
	{"favsubject", "userid", false},
	{"wap_album", "book_author", true},
	{"wap_albumsubject", "userid", false},
	{"wap_bbs", "book_pub", true},
	{"wap_card", "userid", false},
	{"wap_friends", "userid", false},
	{"wap_mailaddress", "userid", false},
	{"wap_mailsubject", "userid", false},
	{"wap_message", "userid", false},
}

type NativeAdminDirectUserDeleteRepository struct {
	pool         NativeAdminDirectPool
	schema       NativeAdminUserDeleteSchema
	columns      []string
	authorizer   auth.NativeAdminUserDeleteAuthorizer
	batch        *auth.NativeAdminUserDeleteAdmission
	next         int
	failed       bool
	actor, owner []sql.NullString
	ownerDeleted bool
}

func NewNativeAdminDirectUserDeleteRepository(pool NativeAdminDirectPool, schema NativeAdminUserDeleteSchema, authorizer auth.NativeAdminUserDeleteAuthorizer) (*NativeAdminDirectUserDeleteRepository, error) {
	if pool.ReadDB == nil || pool.CommandDB == nil || pool.ReadDB == pool.CommandDB || pool.Timeout <= 0 ||
		!nativeAdminDirectBindingValid(pool.Binding) || !database.LegacyCommandUsesMatchedRows(pool.CommandDB) ||
		nativeAdminUserDeleteDependencyMissing(authorizer) || len(schema.TableDDL) != len(nativeAdminUserDeleteTables) {
		return nil, auth.ErrNativeAdminUserDeleteDependency
	}
	for _, step := range nativeAdminUserDeleteTables {
		ddl := schema.TableDDL[step.table]
		columns := nativeAdminUserDeleteDDLColumns(ddl)
		if !strings.HasPrefix(ddl, "CREATE TABLE `"+step.table+"` (") || !slices.ContainsFunc(columns, func(c string) bool { return strings.EqualFold(c, step.column) }) {
			return nil, auth.ErrNativeAdminUserDeleteDependency
		}
	}
	columns := nativeDefaultsSchemaColumns(schema.TableDDL["user"])
	if len(columns) < 2 || columns[0] != "userid" || columns[1] != "siteid" || !slices.Contains(columns, "LockUser") || !slices.Contains(columns, "managerlvl") {
		return nil, auth.ErrNativeAdminUserDeleteDependency
	}
	return &NativeAdminDirectUserDeleteRepository{pool: pool, schema: NativeAdminUserDeleteSchema{TableDDL: maps.Clone(schema.TableDDL)}, columns: slices.Clone(columns), authorizer: authorizer}, nil
}

func nativeAdminUserDeleteDependencyMissing(value any) bool {
	if value == nil {
		return true
	}
	v := reflect.ValueOf(value)
	switch v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return v.IsNil()
	}
	return false
}

func (r *NativeAdminDirectUserDeleteRepository) guard(ctx context.Context, conn *sql.Conn) error {
	if err := guardNativeAdminDirectBinding(ctx, conn, r.pool.Binding); err != nil {
		return err
	}
	tables := make([]string, len(nativeAdminUserDeleteTables))
	for i, spec := range nativeAdminUserDeleteTables {
		tables[i] = spec.table
	}
	if err := nativeAdminDeleteMetadataVisibility(ctx, conn, r.pool.Binding.Schema, tables); err != nil {
		return errors.Join(auth.ErrNativeAdminUserDeleteDependency, err)
	}
	if err := guardWAPUserPersonalWithDDL(ctx, conn, 1<<20, func(ddl string) bool { return nativeAdminUserBulkDDLMatches(r.schema.TableDDL["user"], ddl) }); err != nil {
		return err
	}
	for _, step := range nativeAdminUserDeleteTables {
		if step.table != "user" {
			var name, ddl, engine string
			if err := conn.QueryRowContext(ctx, "SHOW CREATE TABLE `"+step.table+"`").Scan(&name, &ddl); err != nil {
				return err
			}
			if name != step.table || !nativeAdminUserDeleteDDLMatches(r.schema.TableDDL[step.table], ddl) {
				return auth.ErrNativeAdminUserDeleteDependency
			}
			if err := conn.QueryRowContext(ctx, "SELECT ENGINE FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME=?", step.table).Scan(&engine); err != nil {
				return err
			}
			if engine != "InnoDB" && engine != "MyISAM" {
				return auth.ErrNativeAdminUserDeleteDependency
			}
			var triggers int64
			if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE=?", step.table).Scan(&triggers); err != nil {
				return err
			}
			if triggers != 0 {
				return auth.ErrNativeAdminUserDeleteDependency
			}
		}
		var foreignKeys int64
		if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.REFERENTIAL_CONSTRAINTS WHERE (CONSTRAINT_SCHEMA=DATABASE() AND TABLE_NAME=?) OR (UNIQUE_CONSTRAINT_SCHEMA=DATABASE() AND REFERENCED_TABLE_NAME=?)", step.table, step.table).Scan(&foreignKeys); err != nil {
			return err
		}
		if foreignKeys != 0 {
			return auth.ErrNativeAdminUserDeleteDependency
		}
	}
	return ctx.Err()
}

func nativeAdminUserDeleteLockAdmission(a auth.NativeAdminUserDeleteAdmission) auth.NativeAdminUserBulkLockAdmission {
	return auth.NativeAdminUserBulkLockAdmission{ScopeSiteID: a.ScopeSiteID, ActorID: a.ActorID, ActorSiteID: a.ActorSiteID, OwnerID: a.OwnerID, ActorRole: a.ActorRole, Index: a.Index, UserID: a.UserID, Lock: 0}
}

func (r *NativeAdminDirectUserDeleteRepository) authority(ctx context.Context, conn *sql.Conn, a auth.NativeAdminUserDeleteAdmission) error {
	actor, err := nativeAdminDirectReadUserSnapshot(ctx, conn, r.columns, a.ActorSiteID, a.ActorID)
	if err != nil {
		return err
	}
	if r.actor == nil {
		if err := nativeAdminUserBulkAuthorityCells(r.columns, actor, a.ActorSiteID, a.ActorID, "00"); err != nil {
			return errors.Join(auth.ErrNativeAdminUserDeleteDenied, err)
		}
	} else if !slices.Equal(actor, r.actor) {
		return auth.ErrNativeAdminUserDeleteConflict
	}
	if r.ownerDeleted {
		owner, err := nativeAdminUserBulkTarget(ctx, conn, r.columns, auth.NativeAdminUserBulkLockAdmission{ActorRole: "00", UserID: a.OwnerID})
		if err != nil {
			return err
		}
		if owner != nil {
			return auth.ErrNativeAdminUserDeleteConflict
		}
	} else {
		owner, err := nativeAdminDirectReadUserSnapshot(ctx, conn, r.columns, a.ScopeSiteID, a.OwnerID)
		if err != nil {
			return err
		}
		if r.owner == nil {
			if err := nativeAdminUserBulkAuthorityCells(r.columns, owner, a.ScopeSiteID, a.OwnerID, ""); err != nil {
				return errors.Join(auth.ErrNativeAdminUserDeleteDenied, err)
			}
			r.owner = slices.Clone(owner)
		} else if !slices.Equal(owner, r.owner) {
			return auth.ErrNativeAdminUserDeleteConflict
		}
	}
	if r.actor == nil {
		r.actor = slices.Clone(actor)
	}
	return nil
}

func nativeAdminUserDeleteSnapshotPredicate(columns []string, alias string, cells []sql.NullString) (string, []any) {
	query := ""
	args := []any{}
	for i, column := range columns {
		query += " AND BINARY " + alias + ".`" + column + "` <=> BINARY ?"
		if cells[i].Valid {
			args = append(args, cells[i].String)
		} else {
			args = append(args, nil)
		}
	}
	return query, args
}

// Raw CSV spelling matters only for the original varchar author predicates.
// Bigint userid comparisons retain Convert.ToInt64 / original numeric semantics.
func nativeAdminUserDeleteValue(a auth.NativeAdminUserDeleteAdmission, raw bool) any {
	if raw {
		return a.RawUserID
	}
	return a.UserID
}

func (r *NativeAdminDirectUserDeleteRepository) stepSQL(step int, a auth.NativeAdminUserDeleteAdmission, target []sql.NullString) (string, []any) {
	spec := nativeAdminUserDeleteTables[step]
	query := "DELETE d FROM `" + spec.table + "` AS d JOIN `user` AS a ON a.`userid`=?"
	args := []any{a.ActorID}
	if !r.ownerDeleted {
		query += " JOIN `user` AS o ON o.`userid`=?"
		args = append(args, a.OwnerID)
	}
	if step == 0 {
		query += " JOIN `user` AS t ON t.`userid`=?"
		args = append(args, a.UserID)
	}
	query += " WHERE d.`" + spec.column + "`=?"
	args = append(args, nativeAdminUserDeleteValue(a, spec.raw))
	predicate, values := nativeAdminUserDeleteSnapshotPredicate(r.columns, "a", r.actor)
	query += predicate
	args = append(args, values...)
	if r.ownerDeleted {
		query += " AND NOT EXISTS (SELECT 1 FROM `user` AS absent_owner WHERE absent_owner.`userid`=?)"
		args = append(args, a.OwnerID)
	} else {
		predicate, values = nativeAdminUserDeleteSnapshotPredicate(r.columns, "o", r.owner)
		query += predicate
		args = append(args, values...)
	}
	if step <= 1 {
		alias := "t"
		if step == 1 {
			alias = "d"
		}
		predicate, values = nativeAdminUserDeleteSnapshotPredicate(r.columns, alias, target)
		query += predicate
		args = append(args, values...)
	} else {
		query += " AND NOT EXISTS (SELECT 1 FROM `user` AS absent_target WHERE absent_target.`userid`=?)"
		args = append(args, a.UserID)
	}
	return query, args
}

func (r *NativeAdminDirectUserDeleteRepository) ApplyNativeAdminUserDeleteItem(ctx context.Context, a auth.NativeAdminUserDeleteAdmission) (item auth.NativeAdminUserDeleteItem, err error) {
	item = auth.NativeAdminUserDeleteItem{Index: a.Index, UserID: a.UserID, Steps: []auth.NativeAdminUserDeleteStep{}, FailedStep: -1}
	if r == nil || nativeAdminUserDeleteDependencyMissing(r.authorizer) || ctx == nil || !a.Valid() {
		return item, auth.ErrNativeAdminUserDeleteInput
	}
	defer func() {
		if err != nil {
			r.failed = true
		}
	}()
	if err := r.authorizer.RevalidateNativeAdminUserDelete(ctx, a); err != nil {
		return item, err
	}
	conn, leaseCtx, cancel, err := r.pool.OpenCommand(ctx)
	defer cancel()
	if err != nil {
		return item, err
	}
	defer func() {
		if closeErr := conn.Close(); closeErr != nil {
			err = errors.Join(err, closeErr)
			if item.WriteAttempted {
				item.Outcome, item.Deleted = auth.NativeAdminUserDeleteUnknown, false
				err = errors.Join(auth.ErrNativeAdminUserDeleteUnconfirmed, err)
			}
		}
	}()
	return r.applyOnLease(leaseCtx, conn, a)
}

func (r *NativeAdminDirectUserDeleteRepository) applyOnLease(leaseCtx context.Context, conn *sql.Conn, a auth.NativeAdminUserDeleteAdmission) (item auth.NativeAdminUserDeleteItem, err error) {
	item = auth.NativeAdminUserDeleteItem{Index: a.Index, UserID: a.UserID, Steps: []auth.NativeAdminUserDeleteStep{}, FailedStep: -1}
	if r == nil || nativeAdminUserDeleteDependencyMissing(r.authorizer) || leaseCtx == nil || conn == nil || !a.Valid() {
		return item, auth.ErrNativeAdminUserDeleteInput
	}
	if r.failed || a.Index != r.next {
		return item, auth.ErrNativeAdminUserDeleteDenied
	}
	identity := a
	identity.Index, identity.UserID, identity.RawUserID = 0, 0, ""
	if r.batch != nil && *r.batch != identity {
		return item, auth.ErrNativeAdminUserDeleteDenied
	}
	defer func() {
		if err != nil {
			r.failed = true
		} else {
			r.next++
		}
	}()
	if err := r.guard(leaseCtx, conn); err != nil {
		return item, err
	}
	if err := r.authority(leaseCtx, conn, a); err != nil {
		return item, err
	}
	target, err := nativeAdminUserBulkTarget(leaseCtx, conn, r.columns, nativeAdminUserDeleteLockAdmission(a))
	if err != nil {
		return item, err
	}
	if r.next == 0 {
		if err := r.authorizer.FreezeNativeAdminUserDeleteBatch(leaseCtx, a); err != nil {
			return item, err
		}
		r.batch = &identity
	}
	if target == nil {
		item.Outcome = auth.NativeAdminUserDeleteMissing
		return item, nil
	}
	item.SiteID, _ = strconv.ParseInt(target[1].String, 10, 64)
	role := slices.Index(r.columns, "managerlvl")
	if a.UserID == 1000 || !target[role].Valid || target[role].String != "02" {
		item.Outcome = auth.NativeAdminUserDeleteSkipped
		return item, nil
	}
	unknown := func(cause error) (auth.NativeAdminUserDeleteItem, error) {
		if item.WriteAttempted {
			item.Outcome = auth.NativeAdminUserDeleteUnknown
			return item, errors.Join(auth.ErrNativeAdminUserDeleteUnconfirmed, cause)
		}
		return item, cause
	}
	for step, spec := range nativeAdminUserDeleteTables {
		item.FailedStep = step
		if err := r.authorizer.RevalidateNativeAdminUserDelete(leaseCtx, a); err != nil {
			return unknown(err)
		}
		if err := r.guard(leaseCtx, conn); err != nil {
			return unknown(err)
		}
		if err := r.authority(leaseCtx, conn, a); err != nil {
			return unknown(err)
		}
		fresh, err := nativeAdminUserBulkTarget(leaseCtx, conn, r.columns, nativeAdminUserDeleteLockAdmission(a))
		if err != nil || step <= 1 && !slices.Equal(fresh, target) || step > 1 && fresh != nil {
			return unknown(errors.Join(auth.ErrNativeAdminUserDeleteConflict, err))
		}
		query, args := r.stepSQL(step, a, target)
		packet := int64(len(query))
		for _, arg := range args {
			if text, ok := arg.(string); ok {
				packet += int64(len(text))*2 + 64
			} else {
				packet += 64
			}
		}
		if packet > 1<<20 {
			return unknown(auth.ErrNativeAdminUserDeleteInput)
		}
		item.WriteAttempted = true
		item.Steps = append(item.Steps, auth.NativeAdminUserDeleteStep{Table: spec.table, WriteAttempted: true})
		write, writeErr := conn.ExecContext(leaseCtx, query, args...)
		if writeErr != nil || write == nil {
			return unknown(errors.Join(auth.ErrNativeAdminUserDeleteUnconfirmed, writeErr))
		}
		affected, err := write.RowsAffected()
		if err != nil || affected < 0 || step == 1 && affected != 1 {
			return unknown(errors.Join(auth.ErrNativeAdminUserDeleteConflict, err))
		}
		item.Steps[step].RowsAffected = affected
		var remaining int64
		if err := conn.QueryRowContext(leaseCtx, "SELECT COUNT(*) FROM `"+spec.table+"` WHERE `"+spec.column+"`=?", nativeAdminUserDeleteValue(a, spec.raw)).Scan(&remaining); err != nil || remaining != 0 {
			return unknown(errors.Join(auth.ErrNativeAdminUserDeleteConflict, err))
		}
		if step == 1 && a.UserID == a.OwnerID {
			r.ownerDeleted = true
		}
		if err := r.authority(leaseCtx, conn, a); err != nil {
			return unknown(err)
		}
		item.Steps[step].Confirmed = true
	}
	// Recheck every original predicate; a late insert is not a clean deletion.
	for _, spec := range nativeAdminUserDeleteTables {
		var remaining int64
		if err := conn.QueryRowContext(leaseCtx, "SELECT COUNT(*) FROM `"+spec.table+"` WHERE `"+spec.column+"`=?", nativeAdminUserDeleteValue(a, spec.raw)).Scan(&remaining); err != nil || remaining != 0 {
			return unknown(errors.Join(auth.ErrNativeAdminUserDeleteConflict, err))
		}
	}
	if err := r.guard(leaseCtx, conn); err != nil {
		return unknown(err)
	}
	if err := r.authorizer.RevalidateNativeAdminUserDelete(leaseCtx, a); err != nil {
		return unknown(err)
	}
	if err := r.authority(leaseCtx, conn, a); err != nil {
		return unknown(err)
	}
	item.Outcome, item.Deleted, item.FailedStep = auth.NativeAdminUserDeleteConfirmed, true, -1
	return item, nil
}

var _ auth.NativeAdminUserDeleteWriter = (*NativeAdminDirectUserDeleteRepository)(nil)
