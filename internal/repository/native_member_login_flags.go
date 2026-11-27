package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

var (
	ErrNativeMemberLoginFlagsInput       = errors.New("invalid native member login flag input")
	ErrNativeMemberLoginFlagsPending     = errors.New("native member login flag storage is unavailable")
	ErrNativeMemberLoginFlagsConflict    = errors.New("native member login flag row changed or is ambiguous")
	ErrNativeMemberLoginFlagsUnconfirmed = errors.New("native member login flag write is unconfirmed")
)

// The parent adapter unpacks its login key here; repository must not import
// httpapp. UserID zero is the original pre-login anonymous identity.
type NativeMemberLoginFlagsRepository struct {
	DB       *sql.DB
	Timeout  time.Duration
	Runtime  *WAPBLLRuntime
	Instance legacy.Text
}

// Connector registration proves CLIENT_FOUND_ROWS provenance, not successful
// authentication or SQL. Each operation still leases and guards the same DB.
func NewNativeMemberLoginFlagsRepository(db *sql.DB, timeout time.Duration) (NativeMemberLoginFlagsRepository, error) {
	if db == nil || timeout <= 0 || !database.LegacyCommandUsesMatchedRows(db) {
		return NativeMemberLoginFlagsRepository{}, nativeMemberLoginFlagsError(ErrNativeMemberLoginFlagsPending, "direct command pool capability/timeout")
	}
	return NativeMemberLoginFlagsRepository{DB: db, Timeout: timeout}, nil
}

var nativeMemberLoginFlagColumns = []string{
	"fid", "fyear", "fmonth", "fweek", "fday", "fhour", "fip", "fwindows", "fsystem", "furl",
	"ftime", "fweeknum", "fuserid", "fuser", "userid", "nickname", "classid", "classname", "SubMoneyFlag", "HangBiaoShi",
}

const nativeMemberLoginFlagIPColumn = 6
const nativeMemberLoginFlagValueColumn = 18

type nativeMemberLoginFlagRow struct {
	cells [20]sql.NullString
}

// The witnessed table has second-precision DATETIME. Use a stable SQL textual
// projection for CAS; driver parseTime settings must not alter the comparison.
var nativeMemberLoginFlagReadSQL = func() string {
	columns := make([]string, len(nativeMemberLoginFlagColumns))
	for i, name := range nativeMemberLoginFlagColumns {
		columns[i] = "`" + name + "`"
		if name == "ftime" {
			columns[i] = "DATE_FORMAT(`ftime`,'%Y-%m-%d %H:%i:%s') AS `ftime`"
		}
	}
	return "SELECT " + strings.Join(columns, ",") + " FROM `fcount` WHERE `fuserid`=? AND `userid`=?"
}()

var nativeMemberLoginFlagCASSQL = func() string {
	conditions := []string{"(" + nativeAdminOperationScopeSQL + ")"}
	for _, name := range nativeMemberLoginFlagColumns {
		column := "`" + name + "`"
		if name == "ftime" {
			column = "DATE_FORMAT(`ftime`,'%Y-%m-%d %H:%i:%s')"
		}
		conditions = append(conditions, "BINARY "+column+" <=> BINARY ?")
	}
	return "UPDATE `fcount` SET `SubMoneyFlag`=? WHERE " + strings.Join(conditions, " AND ")
}()

func nativeMemberLoginFlagsError(kind error, stage string) error {
	return fmt.Errorf("%w: %s", kind, stage)
}

func nativeMemberLoginFlagKey(siteID, userID int64, ip string) (string, error) {
	if siteID <= 0 || userID < 0 || !utf8.ValidString(ip) || len(legacy.TextFromString(ip)) > 200 {
		return "", nativeMemberLoginFlagsError(ErrNativeMemberLoginFlagsInput, "site/user/IP domain")
	}
	key, err := fcountFlagComparisonKey(legacy.TextFromString(ip))
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrNativeMemberLoginFlagsInput, err)
	}
	return key, nil
}

func (r NativeMemberLoginFlagsRepository) open(ctx context.Context, matchedRows bool) (*sql.Conn, context.Context, context.CancelFunc, error) {
	if ctx == nil {
		return nil, nil, func() {}, nativeMemberLoginFlagsError(ErrNativeMemberLoginFlagsInput, "request context")
	}
	if r.DB != nil {
		if r.Runtime != nil || len(r.Instance) != 0 || r.Timeout <= 0 || matchedRows && !database.LegacyCommandUsesMatchedRows(r.DB) {
			return nil, ctx, func() {}, nativeMemberLoginFlagsError(ErrNativeMemberLoginFlagsPending, "unambiguous direct pool/timeout/capability")
		}
		ctx, cancel := context.WithTimeout(ctx, r.Timeout)
		conn, err := r.DB.Conn(ctx)
		return conn, ctx, cancel, err
	}
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	if r.Runtime == nil || r.Runtime.Resolve == nil {
		return nil, ctx, cancel, nativeMemberLoginFlagsError(ErrNativeMemberLoginFlagsPending, "provider")
	}
	connection, err := r.Runtime.Resolve(r.Instance)
	if err != nil {
		return nil, ctx, cancel, err
	}
	if connection == nil || connection.CommandDB == nil || matchedRows && !connection.userVisitWriteFoundRows {
		return nil, ctx, cancel, nativeMemberLoginFlagsError(ErrNativeMemberLoginFlagsPending, "CommandDB/matched-row capability")
	}
	conn, err := connection.CommandDB.Conn(ctx)
	return conn, ctx, cancel, err
}

func guardNativeMemberLoginFlags(ctx context.Context, conn *sql.Conn) error {
	if err := guardNativeAdminOperation(ctx, conn, "fcount"); err != nil {
		return fmt.Errorf("%w: %w", ErrNativeMemberLoginFlagsPending, err)
	}
	return nil
}

func readNativeMemberLoginFlag(ctx context.Context, conn *sql.Conn, siteID, userID int64, key string) (*nativeMemberLoginFlagRow, error) {
	rows, err := conn.QueryContext(ctx, nativeMemberLoginFlagReadSQL, siteID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	if !slices.Equal(columns, nativeMemberLoginFlagColumns) {
		return nil, nativeMemberLoginFlagsError(ErrNativeMemberLoginFlagsPending, "complete fcount projection")
	}
	var selected *nativeMemberLoginFlagRow
	for rows.Next() {
		row := &nativeMemberLoginFlagRow{}
		values := make([]any, len(row.cells))
		for i := range row.cells {
			values[i] = &row.cells[i]
		}
		if err := rows.Scan(values...); err != nil {
			return nil, err
		}
		address := row.cells[nativeMemberLoginFlagIPColumn]
		if !address.Valid {
			continue
		}
		if !utf8.ValidString(address.String) || len(legacy.TextFromString(address.String)) > 200 {
			return nil, nativeMemberLoginFlagsError(ErrNativeMemberLoginFlagsPending, "stored IP domain")
		}
		comparison, err := fcountFlagComparisonKey(legacy.TextFromString(address.String))
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrNativeMemberLoginFlagsPending, err)
		}
		if comparison != key {
			continue
		}
		if selected != nil {
			return nil, ErrNativeMemberLoginFlagsConflict
		}
		for _, cell := range row.cells {
			if cell.Valid && !utf8.ValidString(cell.String) {
				return nil, nativeMemberLoginFlagsError(ErrNativeMemberLoginFlagsPending, "stored fcount Unicode")
			}
		}
		for _, i := range []int{0, 12, 14, 16, 19} {
			cell := row.cells[i]
			if !cell.Valid {
				if i == 0 || i == 12 || i == 14 {
					return nil, nativeMemberLoginFlagsError(ErrNativeMemberLoginFlagsPending, "required fcount identity")
				}
				continue
			}
			n, err := strconv.ParseInt(cell.String, 10, 64)
			if err != nil || strconv.FormatInt(n, 10) != cell.String || i == 12 && n != siteID || i == 14 && n != userID {
				return nil, nativeMemberLoginFlagsError(ErrNativeMemberLoginFlagsPending, "stored fcount identity domain")
			}
		}
		selected = row
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	return selected, nil
}

func (r NativeMemberLoginFlagsRepository) ReadMemberLoginFlag(ctx context.Context, siteID, userID int64, ip string) (legacy.Text, error) {
	key, err := nativeMemberLoginFlagKey(siteID, userID, ip)
	if err != nil {
		return nil, err
	}
	conn, ctx, cancel, err := r.open(ctx, false)
	defer cancel()
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	if err := guardNativeMemberLoginFlags(ctx, conn); err != nil {
		return nil, err
	}
	row, err := readNativeMemberLoginFlag(ctx, conn, siteID, userID, key)
	if err != nil {
		return nil, err
	}
	if row == nil || !row.cells[nativeMemberLoginFlagValueColumn].Valid {
		return legacy.Text{}, nil
	}
	return legacy.TextFromString(row.cells[nativeMemberLoginFlagValueColumn].String), nil
}

func nativeMemberLoginFlagAppend(old, next legacy.Text) (string, error) {
	if old == nil || next == nil || !slices.Equal(old, legacy.TextFromString(old.String())) || !slices.Equal(next, legacy.TextFromString(next.String())) {
		return "", nativeMemberLoginFlagsError(ErrNativeMemberLoginFlagsInput, "complete well-formed UTF16 flags")
	}
	expected := append(slices.Clone(old), '~', ',')
	if !slices.Equal(next, expected) {
		return "", nativeMemberLoginFlagsError(ErrNativeMemberLoginFlagsInput, "only the original login attempt marker may be appended")
	}
	wire, err := legacy.EncodeSQLVarCharCP936(next)
	// This assignment targets the witnessed NTEXT flag, not the 8000-byte
	// default literal domain. The complete CAS packet is budgeted below.
	if err != nil || len(next) > 1073741823 {
		return "", nativeMemberLoginFlagsError(ErrNativeMemberLoginFlagsInput, "original flag CP936 byte domain")
	}
	effective, err := legacy.DecodeBytes(wire, "cp936")
	if err != nil || !slices.Equal(effective, next) {
		return "", nativeMemberLoginFlagsError(ErrNativeMemberLoginFlagsInput, "flag encoding would change existing data")
	}
	return effective.String(), nil
}

func (r NativeMemberLoginFlagsRepository) CompareAndWriteMemberLoginFlag(ctx context.Context, siteID, userID int64, ip string, old, next legacy.Text) (bool, error) {
	key, err := nativeMemberLoginFlagKey(siteID, userID, ip)
	if err != nil {
		return false, err
	}
	value, err := nativeMemberLoginFlagAppend(old, next)
	if err != nil {
		return false, err
	}
	conn, ctx, cancel, err := r.open(ctx, true)
	defer cancel()
	if err != nil {
		return false, err
	}
	defer conn.Close()
	if err := guardNativeMemberLoginFlags(ctx, conn); err != nil {
		return false, err
	}
	row, err := readNativeMemberLoginFlag(ctx, conn, siteID, userID, key)
	if err != nil {
		return false, err
	}
	if row == nil || !slices.Equal(legacy.TextFromString(row.cells[nativeMemberLoginFlagValueColumn].String), old) {
		return false, ErrNativeMemberLoginFlagsConflict
	}
	args := []any{value, siteID, userID, key}
	// Budget both binary parameters and the worst-case interpolated escaping;
	// connection configuration must not silently shrink the supported packet.
	packetBytes := 2*int64(len(value)+len(key)) + int64(len(nativeMemberLoginFlagCASSQL)+4096+128*len(row.cells))
	for _, cell := range row.cells {
		args = append(args, cell)
		if cell.Valid {
			packetBytes += 2 * int64(len(cell.String))
		}
	}
	var packet int64
	if err := conn.QueryRowContext(ctx, "SELECT @@session.max_allowed_packet").Scan(&packet); err != nil {
		return false, err
	}
	if packet <= packetBytes {
		return false, nativeMemberLoginFlagsError(ErrNativeMemberLoginFlagsPending, "complete CAS packet budget")
	}
	written, err := conn.ExecContext(ctx, nativeMemberLoginFlagCASSQL, args...)
	if err != nil {
		return false, fmt.Errorf("%w: %w", ErrNativeMemberLoginFlagsUnconfirmed, err)
	}
	count, err := written.RowsAffected()
	if err != nil || count != 1 {
		if err == nil {
			err = ErrNativeMemberLoginFlagsConflict
		}
		return false, fmt.Errorf("%w: %w", ErrNativeMemberLoginFlagsUnconfirmed, err)
	}
	fresh, err := readNativeMemberLoginFlag(ctx, conn, siteID, userID, key)
	expected := *row
	expected.cells[nativeMemberLoginFlagValueColumn] = sql.NullString{String: value, Valid: true}
	if err != nil || fresh == nil || fresh.cells != expected.cells {
		if err == nil {
			err = ErrNativeMemberLoginFlagsConflict
		}
		return false, fmt.Errorf("%w: %w", ErrNativeMemberLoginFlagsUnconfirmed, err)
	}
	return true, nil
}
