package repository

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"reflect"
	"slices"
	"strconv"

	"kelin-go/internal/database"
)

type NativeAdminUserAccessExpiryAdmission struct {
	ScopeSiteID, ActorSiteID, ActorID, OwnerID, UserID, TargetSiteID int64
	ActorRole                                                        string
}

func (a NativeAdminUserAccessExpiryAdmission) Valid() bool {
	return a.ScopeSiteID > 0 && a.ActorSiteID > 0 && a.ActorID > 0 && a.OwnerID == a.ScopeSiteID && a.UserID > 0 && a.TargetSiteID > 0 &&
		(a.ActorRole == "00" || a.ActorRole == "01" && a.ActorSiteID == a.ScopeSiteID && a.TargetSiteID == a.ScopeSiteID)
}

type NativeAdminUserAccessExpiryAuthorizer interface {
	AuthorizeNativeAdminUserAccessExpiry(context.Context, NativeAdminUserAccessExpirySnapshot) (NativeAdminUserAccessExpiryAdmission, error)
}

type NativeAdminUserAccessExpiryReceipt struct {
	UserID, SiteID       int64
	State                string
	Attempted, Confirmed bool
	Affected             int64
}

type NativeAdminUserAccessExpiryWriter interface {
	ClearNativeAdminUserAccessExpiry(context.Context, NativeAdminUserAccessExpirySnapshot) (NativeAdminUserAccessExpiryReceipt, error)
}

type NativeAdminDirectUserAccessExpiryRepository struct {
	pool       NativeAdminDirectPool
	schema     NativeAdminUserBulkLockSchema
	columns    []string
	authorizer NativeAdminUserAccessExpiryAuthorizer
}

func nativeAdminUserAccessExpiryMissing(value any) bool {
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

func NewNativeAdminDirectUserAccessExpiryRepository(pool NativeAdminDirectPool, schema NativeAdminUserBulkLockSchema, authorizer NativeAdminUserAccessExpiryAuthorizer) (*NativeAdminDirectUserAccessExpiryRepository, error) {
	columns := nativeDefaultsSchemaColumns(schema.UserDDL)
	if pool.ReadDB == nil || pool.CommandDB == nil || pool.ReadDB == pool.CommandDB || pool.Timeout <= 0 || !nativeAdminDirectBindingValid(pool.Binding) ||
		!database.LegacyCommandUsesMatchedRows(pool.CommandDB) || nativeAdminUserAccessExpiryMissing(authorizer) || len(columns) < 2 || columns[0] != "userid" || columns[1] != "siteid" {
		return nil, ErrNativeAdminUserAccessExpiryDependency
	}
	for _, name := range []string{"SessionTimeout", "endTime", "LockUser", "managerlvl"} {
		if slices.Index(columns, name) < 0 {
			return nil, ErrNativeAdminUserAccessExpiryDependency
		}
	}
	return &NativeAdminDirectUserAccessExpiryRepository{pool: pool, schema: schema, columns: slices.Clone(columns), authorizer: authorizer}, nil
}

func (r *NativeAdminDirectUserAccessExpiryRepository) guard(ctx context.Context, conn *sql.Conn, packet int64) error {
	if err := guardNativeAdminDirectBinding(ctx, conn, r.pool.Binding); err != nil {
		return err
	}
	if err := guardWAPUserPersonalWithDDL(ctx, conn, packet, func(ddl string) bool {
		return nativeAdminUserBulkDDLMatches(r.schema.UserDDL, ddl) && slices.Equal(nativeDefaultsSchemaColumns(ddl), r.columns)
	}); err != nil {
		return err
	}
	return guardNativeDefaultsForeignKeys(ctx, conn)
}

func (r *NativeAdminDirectUserAccessExpiryRepository) revalidate(ctx context.Context, before NativeAdminUserAccessExpiryAdmission, snapshot NativeAdminUserAccessExpirySnapshot) error {
	after, err := r.authorizer.AuthorizeNativeAdminUserAccessExpiry(ctx, snapshot.Clone())
	if err != nil {
		return err
	}
	if !after.Valid() || after != before {
		return ErrNativeAdminUserAccessExpiryDenied
	}
	return nil
}

func nativeAdminUserAccessExpirySQL(columns []string, target, actor, owner []sql.NullString, a NativeAdminUserAccessExpiryAdmission) (string, []any, int64, error) {
	if !a.Valid() || len(columns) < 2 || len(target) != len(columns) || len(actor) != len(columns) || len(owner) != len(columns) {
		return "", nil, 0, ErrNativeAdminUserAccessExpiryDependency
	}
	if err := nativeAdminUserBulkAuthorityCells(columns, actor, a.ActorSiteID, a.ActorID, a.ActorRole); err != nil {
		return "", nil, 0, ErrNativeAdminUserAccessExpiryDenied
	}
	if err := nativeAdminUserBulkAuthorityCells(columns, owner, a.ScopeSiteID, a.OwnerID, ""); err != nil {
		return "", nil, 0, ErrNativeAdminUserAccessExpiryDenied
	}
	if target[0] != (sql.NullString{String: strconv.FormatInt(a.UserID, 10), Valid: true}) || target[1] != (sql.NullString{String: strconv.FormatInt(a.TargetSiteID, 10), Valid: true}) {
		return "", nil, 0, ErrNativeAdminUserAccessExpiryConflict
	}
	for _, name := range []string{"SessionTimeout", "endTime", "LockUser", "managerlvl"} {
		if slices.Index(columns, name) < 0 {
			return "", nil, 0, ErrNativeAdminUserAccessExpiryDependency
		}
	}
	query := "UPDATE `user` AS t JOIN `user` AS a ON a.`userid`=? JOIN `user` AS o ON o.`userid`=? SET t.`SessionTimeout`=0,t.`endTime`=NULL WHERE t.`userid`=? AND t.`siteid`=? AND a.`siteid`=? AND BINARY a.`managerlvl`=BINARY ? AND a.`LockUser`=0 AND o.`siteid`=? AND o.`LockUser`=0"
	args := []any{a.ActorID, a.OwnerID, a.UserID, a.TargetSiteID, a.ActorSiteID, a.ActorRole, a.ScopeSiteID}
	packet := int64(8192)
	for _, snapshot := range []struct {
		alias string
		cells []sql.NullString
	}{{"t", target}, {"a", actor}, {"o", owner}} {
		for i, column := range columns {
			query += " AND BINARY " + snapshot.alias + ".`" + column + "` <=> BINARY ?"
			cell := snapshot.cells[i]
			if cell.Valid {
				if int64(len(cell.String)) > (math.MaxInt64-packet-64)/2 {
					return "", nil, 0, ErrNativeAdminUserAccessExpiryDependency
				}
				packet += int64(len(cell.String))*2 + 64
				args = append(args, cell.String)
			} else {
				if packet > math.MaxInt64-64 {
					return "", nil, 0, ErrNativeAdminUserAccessExpiryDependency
				}
				packet += 64
				args = append(args, nil)
			}
		}
	}
	if packet > math.MaxInt64-int64(len(query)) {
		return "", nil, 0, ErrNativeAdminUserAccessExpiryDependency
	}
	return query, args, packet + int64(len(query)), nil
}

func nativeAdminUserAccessExpiryExpected(columns []string, target []sql.NullString, s NativeAdminUserAccessExpirySnapshot) error {
	identity, end := slices.Index(columns, "SessionTimeout"), slices.Index(columns, "endTime")
	if len(target) != len(columns) || len(columns) < 2 || identity < 0 || end < 0 ||
		target[0] != (sql.NullString{String: strconv.FormatInt(s.UserID, 10), Valid: true}) || target[1] != (sql.NullString{String: strconv.FormatInt(s.SiteID, 10), Valid: true}) ||
		target[identity] != s.Identity || target[end] != s.RawEndTime {
		return ErrNativeAdminUserAccessExpiryConflict
	}
	return nil
}

func (r *NativeAdminDirectUserAccessExpiryRepository) ClearNativeAdminUserAccessExpiry(ctx context.Context, snapshot NativeAdminUserAccessExpirySnapshot) (receipt NativeAdminUserAccessExpiryReceipt, err error) {
	receipt = NativeAdminUserAccessExpiryReceipt{UserID: snapshot.UserID, SiteID: snapshot.SiteID, State: "failed"}
	if r == nil || ctx == nil || nativeAdminUserAccessExpiryMissing(r.authorizer) {
		return receipt, ErrNativeAdminUserAccessExpiryDependency
	}
	if err := ctx.Err(); err != nil {
		return receipt, err
	}
	if err := snapshot.Validate(); err != nil {
		return receipt, err
	}
	if snapshot.UserID == snapshot.SiteID || snapshot.HelperEndTime == nil || snapshot.HelperEndTime.Ticks == 0 {
		return receipt, ErrNativeAdminUserAccessExpiryDependency
	}
	admission, err := r.authorizer.AuthorizeNativeAdminUserAccessExpiry(ctx, snapshot.Clone())
	if err != nil {
		return receipt, err
	}
	if !admission.Valid() || admission.UserID != snapshot.UserID || admission.TargetSiteID != snapshot.SiteID {
		return receipt, ErrNativeAdminUserAccessExpiryDenied
	}
	conn, leased, cancel, err := r.pool.OpenCommand(ctx)
	defer cancel()
	if err != nil {
		return receipt, err
	}
	defer func() {
		err = errors.Join(err, conn.Close(), leased.Err())
		if err != nil && receipt.Attempted && !receipt.Confirmed && receipt.State != "not_matched" {
			receipt.State = "unconfirmed"
			err = errors.Join(ErrNativeAdminUserAccessExpiryUnconfirmed, err)
		}
	}()
	return r.clearOnLease(leased, conn, snapshot.Clone(), admission)
}

func (r *NativeAdminDirectUserAccessExpiryRepository) clearOnLease(ctx context.Context, conn *sql.Conn, snapshot NativeAdminUserAccessExpirySnapshot, admission NativeAdminUserAccessExpiryAdmission) (receipt NativeAdminUserAccessExpiryReceipt, err error) {
	receipt = NativeAdminUserAccessExpiryReceipt{UserID: snapshot.UserID, SiteID: snapshot.SiteID, State: "failed"}
	if r == nil || ctx == nil || conn == nil || !admission.Valid() || admission.UserID != snapshot.UserID || admission.TargetSiteID != snapshot.SiteID || nativeAdminUserAccessExpiryMissing(r.authorizer) {
		return receipt, ErrNativeAdminUserAccessExpiryDependency
	}
	if err := ctx.Err(); err != nil {
		return receipt, err
	}
	if err := snapshot.Validate(); err != nil {
		return receipt, err
	}
	if snapshot.UserID == snapshot.SiteID || snapshot.HelperEndTime == nil || snapshot.HelperEndTime.Ticks == 0 {
		return receipt, ErrNativeAdminUserAccessExpiryDependency
	}
	defer func() {
		if err != nil && receipt.Attempted && !receipt.Confirmed && receipt.State != "not_matched" {
			receipt.State = "unconfirmed"
			err = errors.Join(ErrNativeAdminUserAccessExpiryUnconfirmed, err)
		}
	}()
	if err := r.guard(ctx, conn, 8192); err != nil {
		return receipt, err
	}
	actor, err := nativeAdminDirectReadUserSnapshot(ctx, conn, r.columns, admission.ActorSiteID, admission.ActorID)
	if err != nil {
		return receipt, err
	}
	owner, err := nativeAdminDirectReadUserSnapshot(ctx, conn, r.columns, admission.ScopeSiteID, admission.OwnerID)
	if err != nil {
		return receipt, err
	}
	target, err := nativeAdminDirectReadUserSnapshot(ctx, conn, r.columns, snapshot.SiteID, snapshot.UserID)
	if err != nil {
		return receipt, err
	}
	if err := nativeAdminUserAccessExpiryExpected(r.columns, target, snapshot); err != nil {
		return receipt, err
	}
	query, args, packet, err := nativeAdminUserAccessExpirySQL(r.columns, target, actor, owner, admission)
	if err != nil {
		return receipt, err
	}
	if err := r.revalidate(ctx, admission, snapshot); err != nil {
		return receipt, err
	}
	if err := r.guard(ctx, conn, packet); err != nil {
		return receipt, err
	}
	if err := ctx.Err(); err != nil {
		return receipt, err
	}
	receipt.Attempted = true
	result, err := conn.ExecContext(ctx, query, args...)
	if err != nil {
		return receipt, err
	}
	receipt.Affected, err = result.RowsAffected()
	if err != nil {
		return receipt, err
	}
	if receipt.Affected != 1 {
		if receipt.Affected == 0 {
			receipt.State = "not_matched"
		}
		return receipt, ErrNativeAdminUserAccessExpiryConflict
	}
	expected := slices.Clone(target)
	expected[slices.Index(r.columns, "SessionTimeout")] = sql.NullString{String: "0", Valid: true}
	expected[slices.Index(r.columns, "endTime")] = sql.NullString{}
	after, err := nativeAdminDirectReadUserSnapshot(ctx, conn, r.columns, snapshot.SiteID, snapshot.UserID)
	if err != nil || !slices.Equal(after, expected) {
		return receipt, errors.Join(ErrNativeAdminUserAccessExpiryConflict, err)
	}
	// Confirmation records the actual two-field readback even if a later
	// authority/schema/close check fails. Never erase a committed earlier row.
	receipt.Confirmed, receipt.State = true, "clear_confirmed"
	if err := r.revalidate(ctx, admission, snapshot); err != nil {
		return receipt, err
	}
	if err := r.guard(ctx, conn, 8192); err != nil {
		return receipt, err
	}
	return receipt, nil
}

var _ NativeAdminUserAccessExpiryWriter = (*NativeAdminDirectUserAccessExpiryRepository)(nil)
