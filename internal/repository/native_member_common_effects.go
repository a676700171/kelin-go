package repository

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/legacy"
)

var ErrNativeMemberCommonEffects = errors.New("native member common effects unavailable or unconfirmed")

type NativeMemberCommonEffectsBinding struct{ ServerUUID, Schema, Actor string }
type NativeMemberCommonEffectsReceipt struct {
	Stage                string
	Attempted, Confirmed bool
	Affected             int64
}
type NativeMemberCommonEffectsRepository struct {
	DB      *sql.DB
	Timeout time.Duration
	Binding NativeMemberCommonEffectsBinding
}

func (r NativeMemberCommonEffectsRepository) open(ctx context.Context, binding NativeMemberCommonEffectsBinding, table string) (*sql.Conn, context.Context, func(), error) {
	if ctx == nil || r.DB == nil || r.Timeout <= 0 || binding != r.Binding || binding.ServerUUID == "" || binding.Schema == "" || binding.Actor == "" {
		return nil, ctx, func() {}, ErrNativeMemberCommonEffects
	}
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	conn, err := r.DB.Conn(ctx)
	if err != nil {
		cancel()
		return nil, ctx, func() {}, err
	}
	close := func() { _ = conn.Close(); cancel() }
	var server, catalog, actor, client, connection, results, zone, roles, mode string
	var auto int
	err = conn.QueryRowContext(ctx, nativeMemberOnlineBindingSQL).Scan(&server, &catalog, &actor, &auto, &client, &connection, &results, &zone, &roles, &mode)
	strict := slices.Contains(strings.Split(mode, ","), "STRICT_TRANS_TABLES") || slices.Contains(strings.Split(mode, ","), "STRICT_ALL_TABLES")
	if err == nil && (server != binding.ServerUUID || catalog != binding.Schema || actor != binding.Actor || auto != 1 || client != "utf8mb4" || connection != "utf8mb4" || results != "utf8mb4" || zone != "+08:00" || roles != "NONE" || !strict) {
		err = ErrNativeMemberCommonEffects
	}
	if err == nil {
		proven := func(ddl string) bool { return onlineVisitDDLProven(table, ddl) }
		if table == "class" {
			proven = wapIndexEditClassDDLProven
		}
		err = guardWAPWriteTableMetadata(ctx, conn, table, proven, catalog)
	}
	if err == nil {
		var foreign int64
		err = conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.REFERENTIAL_CONSTRAINTS WHERE (CONSTRAINT_SCHEMA=DATABASE() AND TABLE_NAME=?) OR (UNIQUE_CONSTRAINT_SCHEMA=DATABASE() AND REFERENCED_TABLE_NAME=?)", table, table).Scan(&foreign)
		if err == nil && foreign != 0 {
			err = ErrNativeMemberCommonEffects
		}
	}
	if err != nil {
		close()
		return nil, ctx, func() {}, err
	}
	return conn, ctx, close, nil
}

type nativeCommonRow struct {
	columns []string
	values  []sql.NullString
}

func nativeCommonRead(ctx context.Context, conn *sql.Conn, query string, args ...any) ([]nativeCommonRow, error) {
	rows, err := conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	var out []nativeCommonRow
	for rows.Next() {
		row := nativeCommonRow{columns: slices.Clone(columns), values: make([]sql.NullString, len(columns))}
		dest := make([]any, len(columns))
		for n := range dest {
			dest[n] = &row.values[n]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, errors.Join(rows.Err(), rows.Close())
}
func nativeCommonColumn(row nativeCommonRow, name string) (int, error) {
	index := -1
	for n, column := range row.columns {
		if strings.EqualFold(column, name) {
			if index != -1 {
				return -1, ErrNativeMemberCommonEffects
			}
			index = n
		}
	}
	if index < 0 {
		return -1, ErrNativeMemberCommonEffects
	}
	return index, nil
}
func nativeCommonSame(a, b nativeCommonRow) bool {
	return slices.Equal(a.columns, b.columns) && slices.Equal(a.values, b.values)
}

// The two medal stages deliberately use independent autocommit commands.
func (r NativeMemberCommonEffectsRepository) ApplyMedal(ctx context.Context, binding NativeMemberCommonEffectsBinding, site, user int64, before, after legacy.Text, stage string) (receipt NativeMemberCommonEffectsReceipt, err error) {
	receipt.Stage = stage
	if site <= 0 || user <= 0 || (stage != "money-medal" && stage != "experience-medal") {
		return receipt, ErrNativeMemberCommonEffects
	}
	old, e1 := nativeMemberOnlineText(before, 0)
	next, e2 := nativeMemberOnlineText(after, 0)
	if e1 != nil || e2 != nil {
		return receipt, errors.Join(e1, e2)
	}
	conn, ctx, close, err := r.open(ctx, binding, "user")
	if err != nil {
		return receipt, err
	}
	defer close()
	query := "SELECT * FROM `user` WHERE `siteid`=? AND `userid`=? LIMIT 2"
	rows, err := nativeCommonRead(ctx, conn, query, site, user)
	if err != nil || len(rows) != 1 {
		return receipt, errors.Join(ErrNativeMemberCommonEffects, err)
	}
	column, err := nativeCommonColumn(rows[0], "moneyname")
	if err != nil {
		return receipt, err
	}
	stored := rows[0].values[column]
	// DBNull projects to empty at the original DataRow boundary; the CAS still
	// retains that underlying NULL instead of silently changing its predicate.
	if stored.String != old {
		return receipt, ErrNativeMemberCommonEffects
	}
	var oldArg any
	if stored.Valid {
		oldArg = stored.String
	}
	receipt.Attempted = true
	result, err := conn.ExecContext(ctx, "UPDATE `user` SET `moneyname`=? WHERE `siteid`=? AND `userid`=? AND BINARY `moneyname` <=> BINARY ?", next, site, user, oldArg)
	if err != nil {
		return receipt, err
	}
	receipt.Affected, err = result.RowsAffected()
	if err != nil || receipt.Affected != 1 {
		return receipt, errors.Join(ErrNativeMemberCommonEffects, err)
	}
	expected := rows[0]
	expected.values = slices.Clone(expected.values)
	expected.values[column] = sql.NullString{String: next, Valid: true}
	readback, err := nativeCommonRead(ctx, conn, query, site, user)
	if err != nil || len(readback) != 1 || !nativeCommonSame(expected, readback[0]) {
		return receipt, errors.Join(ErrNativeMemberCommonEffects, err)
	}
	receipt.Confirmed = true
	return receipt, nil
}

func (r NativeMemberCommonEffectsRepository) IncrementClass(ctx context.Context, binding NativeMemberCommonEffectsBinding, site, class int64) (receipt NativeMemberCommonEffectsReceipt, err error) {
	receipt.Stage = "class-hits"
	if site <= 0 || class <= 0 {
		return receipt, ErrNativeMemberCommonEffects
	}
	conn, ctx, close, err := r.open(ctx, binding, "class")
	if err != nil {
		return receipt, err
	}
	defer close()
	query := "SELECT * FROM `class` WHERE `userid`=? AND `classid`=? LIMIT 2"
	rows, err := nativeCommonRead(ctx, conn, query, site, class)
	if err != nil || len(rows) != 1 {
		return receipt, errors.Join(ErrNativeMemberCommonEffects, err)
	}
	column, err := nativeCommonColumn(rows[0], "hits")
	if err != nil {
		return receipt, err
	}
	expected := rows[0]
	expected.values = slices.Clone(expected.values)
	if expected.values[column].Valid {
		n, err := strconv.ParseInt(expected.values[column].String, 10, 64)
		if err != nil || n == math.MaxInt64 {
			return receipt, ErrNativeMemberCommonEffects
		}
		expected.values[column].String = strconv.FormatInt(n+1, 10)
	}
	receipt.Attempted = true
	result, err := conn.ExecContext(ctx, "UPDATE `class` SET `hits`=`hits`+1 WHERE `userid`=? AND `classid`=?", site, class)
	if err != nil {
		return receipt, err
	}
	receipt.Affected, err = result.RowsAffected()
	if err != nil || receipt.Affected < 0 || receipt.Affected > 1 {
		return receipt, errors.Join(ErrNativeMemberCommonEffects, err)
	}
	readback, err := nativeCommonRead(ctx, conn, query, site, class)
	if err != nil || len(readback) != 1 || !nativeCommonSame(expected, readback[0]) {
		return receipt, errors.Join(ErrNativeMemberCommonEffects, err)
	}
	receipt.Confirmed = true
	return receipt, nil
}

func (r NativeMemberCommonEffectsRepository) DeleteOnline(ctx context.Context, binding NativeMemberCommonEffectsBinding, parameters *legacy.WAPDelOnlineParameters) (receipt NativeMemberCommonEffectsReceipt, err error) {
	receipt.Stage = "del-online"
	if parameters == nil {
		return receipt, ErrNativeMemberCommonEffects
	}
	if parameters.Skip {
		receipt.Confirmed = true
		return receipt, nil
	}
	conn, ctx, close, err := r.open(ctx, binding, "fcount")
	if err != nil {
		return receipt, err
	}
	defer close()
	query := wapDelOnlineSQL(parameters.Filtered)
	var interval any
	if parameters.IntervalMinutes != nil {
		interval = int64(*parameters.IntervalMinutes)
	}
	args := []any{interval}
	if parameters.Filtered {
		var site any
		if parameters.SiteID != nil {
			site = *parameters.SiteID
		}
		args = append(args, site)
	}
	// Freeze one real server clock for predicate/readback consistency. Keep the
	// witnessed smalldatetime rounding and minute-boundary calculation.
	var clock string
	if err := conn.QueryRowContext(ctx, "SELECT DATE_FORMAT(CURRENT_TIMESTAMP(6),'%Y-%m-%d %H:%i:%s.%f')").Scan(&clock); err != nil {
		return receipt, err
	}
	if _, err := time.Parse("2006-01-02 15:04:05.000000", clock); err != nil {
		return receipt, ErrNativeMemberCommonEffects
	}
	clockArgs := make([]any, strings.Count(query, "CURRENT_TIMESTAMP(6)"))
	for n := range clockArgs {
		clockArgs[n] = clock
	}
	query = strings.ReplaceAll(query, "CURRENT_TIMESTAMP(6)", "CAST(? AS DATETIME(6))")
	args = append(clockArgs, args...)
	predicate := strings.TrimPrefix(query, "DELETE FROM `fcount` WHERE ")
	before, err := nativeCommonRead(ctx, conn, "SELECT * FROM `fcount` WHERE "+predicate+" ORDER BY `fid`", args...)
	if err != nil {
		return receipt, err
	}
	receipt.Attempted = true
	result, err := conn.ExecContext(ctx, query, args...)
	if err != nil {
		return receipt, err
	}
	receipt.Affected, err = result.RowsAffected()
	if err != nil || receipt.Affected != int64(len(before)) {
		return receipt, errors.Join(ErrNativeMemberCommonEffects, err)
	}
	after, err := nativeCommonRead(ctx, conn, "SELECT * FROM `fcount` WHERE "+predicate+" ORDER BY `fid`", args...)
	if err != nil || len(after) != 0 {
		return receipt, errors.Join(ErrNativeMemberCommonEffects, err)
	}
	receipt.Confirmed = true
	return receipt, nil
}
