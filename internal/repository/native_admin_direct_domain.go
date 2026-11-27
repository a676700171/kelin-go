package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

// This adapter uses qualified native pools directly. No BLL/runtime resolver
// or caller-supplied matched-row flag participates in domain operations.
type NativeAdminDirectDomainRepository struct{ pool NativeAdminDirectPool }

// Explicit aliases keep the original 22 model names stable even when the
// actual 23-column table declares ID/isClose with different identifier case.
var nativeDirectDomainProjection = func() string {
	columns := make([]string, len(domainColumns))
	for i, name := range domainColumns {
		columns[i] = "`" + name + "` AS `" + name + "`"
	}
	return strings.Join(columns, ",")
}()

var nativeDirectDomainModelIDQuery = "SELECT " + nativeDirectDomainProjection + " FROM `domainname` WHERE `ID`=? LIMIT 1"
var nativeDirectDomainModelSiteQuery = "SELECT " + nativeDirectDomainProjection + " FROM `domainname` WHERE `ID`<>1 AND `siteid`=? LIMIT 1"

const nativeDirectDomainConflictQuery = "SELECT `ID` AS `id`,`domain` AS `domain` FROM `domainname` WHERE `siteid`<>?"

func NewNativeAdminDirectDomainRepository(pool NativeAdminDirectPool) (*NativeAdminDirectDomainRepository, error) {
	if pool.ReadDB == nil || pool.CommandDB == nil || pool.ReadDB == pool.CommandDB || pool.Timeout <= 0 ||
		!nativeAdminDirectBindingValid(pool.Binding) || !database.LegacyCommandUsesMatchedRows(pool.CommandDB) {
		return nil, ErrNativeAdminDirectPool
	}
	return &NativeAdminDirectDomainRepository{pool: pool}, nil
}

func (r *NativeAdminDirectDomainRepository) Validate() error {
	if r == nil {
		return ErrNativeAdminDirectPool
	}
	_, err := NewNativeAdminDirectDomainRepository(r.pool)
	return err
}

const nativeDomainForeignKeySQL = "SELECT COUNT(*) FROM information_schema.REFERENTIAL_CONSTRAINTS WHERE (CONSTRAINT_SCHEMA=DATABASE() AND TABLE_NAME='domainname') OR (UNIQUE_CONSTRAINT_SCHEMA=DATABASE() AND REFERENCED_TABLE_NAME='domainname')"

func nativeDirectDomainDDLProven(ddl string) bool {
	return nativeAdminDomainDDLProven(strings.ReplaceAll(ddl, "\r\n", "\n"))
}

func (r *NativeAdminDirectDomainRepository) guard(ctx context.Context, conn *sql.Conn, packet int64) error {
	if err := guardNativeAdminDirectBinding(ctx, conn, r.pool.Binding); err != nil {
		return err
	}
	if err := guardWAPDomainWriteWithDDL(ctx, conn, packet, nativeDirectDomainDDLProven); err != nil {
		return err
	}
	var foreign int64
	if err := conn.QueryRowContext(ctx, nativeDomainForeignKeySQL).Scan(&foreign); err != nil {
		return err
	}
	if foreign != 0 {
		return domainStoragePending("native domain foreign-key dependencies")
	}
	return nil
}

func (r *NativeAdminDirectDomainRepository) open(ctx context.Context, packet int64, command bool) (*sql.Conn, context.Context, context.CancelFunc, error) {
	if err := r.Validate(); err != nil {
		return nil, ctx, func() {}, err
	}
	var conn *sql.Conn
	var leased context.Context
	var cancel context.CancelFunc
	var err error
	if command {
		conn, leased, cancel, err = r.pool.OpenCommand(ctx)
	} else {
		conn, leased, cancel, err = r.pool.OpenRead(ctx)
	}
	if err != nil {
		return nil, leased, cancel, err
	}
	if err := r.guard(leased, conn, packet); err != nil {
		err = errors.Join(err, conn.Close())
		cancel()
		return nil, leased, cancel, err
	}
	return conn, leased, cancel, nil
}

func nativeDirectDomainModel(ctx context.Context, conn *sql.Conn, query string, id int64) (*auth.WAPAdminDomainModel, error) {
	rows, err := conn.QueryContext(ctx, query, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	if !slices.Equal(names, domainColumns) {
		return nil, domainStoragePending("native full22-column DomainName projection")
	}
	if !rows.Next() {
		return nil, errors.Join(rows.Err(), rows.Close())
	}
	var cells [22]sql.NullString
	dest := make([]any, len(cells))
	for i := range cells {
		dest[i] = &cells[i]
	}
	if err := rows.Scan(dest...); err != nil {
		return nil, err
	}
	var values [22]legacy.Text
	for i, cell := range cells {
		if !utf8.ValidString(cell.String) {
			return nil, domainStoragePending("native domain UTF16 mapping")
		}
		// Preserve DBNull.ToString()==empty before the original numeric mapper.
		values[i] = legacy.TextFromString(cell.String)
	}
	if rows.Next() {
		return nil, domainStoragePending("native domain LIMIT1 result")
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	return auth.MapWAPAdminDomain(values)
}

func (r *NativeAdminDirectDomainRepository) model(ctx context.Context, query string, id int64) (*auth.WAPAdminDomainModel, error) {
	if id <= 0 {
		return nil, ErrNativeAdminDomainValidation
	}
	conn, leased, cancel, err := r.open(ctx, 4096, false)
	defer cancel()
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	return nativeDirectDomainModel(leased, conn, query, id)
}

func (r *NativeAdminDirectDomainRepository) Root(ctx context.Context) (*auth.WAPAdminDomainModel, error) {
	return r.model(ctx, nativeDirectDomainModelIDQuery, 1)
}

func (r *NativeAdminDirectDomainRepository) Site(ctx context.Context, siteID int64) (*auth.WAPAdminDomainModel, error) {
	return r.model(ctx, nativeDirectDomainModelSiteQuery, siteID)
}

func (r *NativeAdminDirectDomainRepository) Count(ctx context.Context, siteID int64) (int32, error) {
	if siteID <= 0 {
		return 0, ErrNativeAdminDomainValidation
	}
	conn, leased, cancel, err := r.open(ctx, 4096, false)
	defer cancel()
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	var count int64
	if err := conn.QueryRowContext(leased, domainCountSiteQuery, siteID).Scan(&count); err != nil {
		return 0, err
	}
	if count < 0 || count > math.MaxInt32 {
		return 0, domainStoragePending("native domain COUNT Int32 overflow")
	}
	return int32(count), nil
}

func nativeDirectDomainConflictKey(domain legacy.Text) (string, error) {
	if domain == nil {
		return "", ErrNativeAdminDomainValidation
	}
	value, err := legacy.SQLVarCharCP936(domain)
	if err != nil {
		return "", err
	}
	key, err := wapVuserComparisonKey(value.String())
	if err != nil {
		return "", domainStoragePending("native domain outside witnessed CI_AS alphabet")
	}
	return key, nil
}

func (r *NativeAdminDirectDomainRepository) Conflict(ctx context.Context, siteID int64, domain legacy.Text) (bool, error) {
	if siteID <= 0 {
		return false, ErrNativeAdminDomainValidation
	}
	key, err := nativeDirectDomainConflictKey(domain)
	if err != nil {
		return false, err
	}
	conn, leased, cancel, err := r.open(ctx, 4096, false)
	defer cancel()
	if err != nil {
		return false, err
	}
	defer conn.Close()
	rows, err := conn.QueryContext(leased, nativeDirectDomainConflictQuery, siteID)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return false, err
	}
	if !slices.Equal(names, []string{"id", "domain"}) {
		return false, domainStoragePending("native domain conflict candidate projection")
	}
	var found bool
	var unresolved error
	for rows.Next() {
		var id, candidate sql.NullString
		if err := rows.Scan(&id, &candidate); err != nil {
			return false, err
		}
		if !candidate.Valid {
			continue
		}
		candidateKey, err := wapVuserComparisonKey(candidate.String)
		if err != nil {
			unresolved = domainStoragePending("stored domain outside witnessed CI_AS alphabet")
			continue
		}
		found = found || key == candidateKey
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return false, err
	}
	if found {
		return true, nil
	}
	return false, unresolved
}

func nativeDirectDomainAffected(query string, count int64) error {
	if count < 0 || count > math.MaxInt32 {
		return errors.New("native domain write may have committed; affected rows outside original range")
	}
	if query != domainDeleteQuery && count < 1 {
		return errors.New("native domain write not confirmed: no matched row")
	}
	if query == nativeAdminDomainInsertSQL && count != 1 {
		return errors.New("native domain insert not confirmed: unexpected affected row count")
	}
	return nil
}

func (r *NativeAdminDirectDomainRepository) Save(ctx context.Context, change NativeAdminDomainChange) error {
	query, args, packet, err := planNativeAdminDomain(change)
	if err != nil {
		return err
	}
	conn, leased, cancel, err := r.open(ctx, packet, true)
	defer cancel()
	if err != nil {
		return err
	}
	defer conn.Close()
	return executeNativeDirectDomain(leased, conn, query, args)
}

func executeNativeDirectDomain(ctx context.Context, conn *sql.Conn, query string, args []any) error {
	if ctx == nil || conn == nil {
		return ErrNativeAdminDirectPool
	}
	result, err := conn.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("native domain write may have committed; affected rows unavailable: %w", err)
	}
	return nativeDirectDomainAffected(query, count)
}

func nativeDirectDomainConfirmed(change NativeAdminDomainChange, total, matched int64) bool {
	if len(change.Domain) == 0 {
		return total == 0
	}
	if change.Existing == 0 {
		return total == 1 && matched == total
	}
	return total == int64(change.Existing) && matched == total
}

func (r *NativeAdminDirectDomainRepository) Confirm(ctx context.Context, change NativeAdminDomainChange) (bool, error) {
	_, args, packet, err := planNativeAdminDomain(change)
	if err != nil {
		return false, err
	}
	conn, leased, cancel, err := r.open(ctx, packet, false)
	defer cancel()
	if err != nil {
		return false, err
	}
	defer conn.Close()
	var total, matched int64
	if len(change.Domain) == 0 {
		err = conn.QueryRowContext(leased, domainCountSiteQuery, change.SiteID).Scan(&total)
	} else {
		err = conn.QueryRowContext(leased, nativeAdminDomainConfirmSQL, args...).Scan(&total, &matched)
	}
	return nativeDirectDomainConfirmed(change, total, matched), err
}
