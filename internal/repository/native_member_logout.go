package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"kelin-go/internal/auth"
)

var (
	ErrNativeMemberLogoutStoragePending = errors.New("native member logout storage profile unavailable")
	ErrNativeMemberLogoutConflict       = errors.New("native member logout principal or online scope changed")
)

// DB is the deployment-selected, clean autocommit command pool. No raw-SQL
// dispatcher, old page lifecycle, transaction, compensation or retry is used.
type NativeMemberLogoutRepository struct {
	DB      *sql.DB
	Timeout time.Duration
}

var _ auth.NativeMemberLogoutStore = NativeMemberLogoutRepository{}

const nativeLogoutSessionSQL = "SELECT @@session.autocommit,@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE(),@@global.partial_revokes"
const nativeLogoutUniqueUserSQL = "SELECT COUNT(*) FROM (SELECT INDEX_NAME FROM information_schema.STATISTICS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='user' GROUP BY INDEX_NAME HAVING MIN(NON_UNIQUE)=0 AND COUNT(*)=1 AND MAX(COLUMN_NAME)='userid' AND MAX(SUB_PART) IS NULL) AS `userid_unique`"
const nativeLogoutTriggerSQL = "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE IN ('user','fcount')"
const nativeLogoutForeignKeySQL = "SELECT COUNT(*) FROM information_schema.REFERENTIAL_CONSTRAINTS WHERE (CONSTRAINT_SCHEMA=DATABASE() AND TABLE_NAME IN ('user','fcount')) OR (UNIQUE_CONSTRAINT_SCHEMA=DATABASE() AND REFERENCED_TABLE_NAME IN ('user','fcount'))"
const nativeLogoutMemberSQL = "SELECT `userid`,`siteid`,CAST(`SidTimeOut` AS BINARY) AS `sid_timeout`,`LockUser` FROM `user` WHERE `userid`=?"
const nativeLogoutOnlineSQL = "SELECT `fid`,`userid`,`fuserid` FROM `fcount` WHERE `userid`=? ORDER BY `fid`"
const nativeLogoutOnlineCountSQL = "SELECT COUNT(*) FROM `fcount` WHERE `userid`=?"
const nativeLogoutDeleteSQL = "DELETE FROM `fcount` WHERE `userid`=?"
const nativeLogoutClearSQL = "UPDATE `user` SET `SidTimeOut`=NULL WHERE `userid`=?"

var nativeLogoutIdentityCounter = regexp.MustCompile(` AUTO_INCREMENT=[0-9]+ `)

func nativeLogoutDDLProven(table, ddl string) bool {
	// Complete independently captured current working-copy schemas. Only the
	// allocator is variable; this does not invent a minimal replacement table.
	var expected string
	switch table {
	case "user":
		expected = "F341A7D6FDA66110AC7BD054CD3FDC02686AAD24934A624CCEDD8C5801EDFF6D"
	case "fcount":
		expected = "54F3446BDB7E587F8340AB6A772D4E9F4AE6CBB0E6D1B122DBACB307A4CA3A69"
	default:
		return false
	}
	lines := strings.Split(ddl, "\n")
	last := len(lines) - 1
	if lines[last] == ") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC" {
		lines[last] = ") ENGINE=InnoDB AUTO_INCREMENT=0 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC"
	} else {
		lines[last] = nativeLogoutIdentityCounter.ReplaceAllString(lines[last], " AUTO_INCREMENT=0 ")
	}
	return fmt.Sprintf("%X", sha256.Sum256([]byte(strings.Join(lines, "\n")))) == expected
}

func nativeLogoutPrivileges(ctx context.Context, conn *sql.Conn, catalog string, partialRevokes int) error {
	rows, err := conn.QueryContext(ctx, "SHOW GRANTS")
	if err != nil {
		return err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil || len(columns) != 1 {
		return errors.Join(ErrNativeMemberLogoutStoragePending, err)
	}
	quoted := "`" + strings.ReplaceAll(catalog, "`", "``") + "`"
	escaped := strings.NewReplacer("\\", "\\\\", "_", "\\_", "%", "\\%").Replace(catalog)
	escaped = "`" + strings.ReplaceAll(escaped, "`", "``") + "`.*"
	required := map[string]map[string]bool{
		"user":   {"SELECT": false, "UPDATE": false, "TRIGGER": false},
		"fcount": {"SELECT": false, "DELETE": false, "TRIGGER": false},
	}
	for rows.Next() {
		var grant string
		if err := rows.Scan(&grant); err != nil {
			return err
		}
		if strings.HasPrefix(grant, "REVOKE ") {
			return ErrNativeMemberLogoutStoragePending
		}
		parts := strings.SplitN(grant, " ON ", 2)
		if len(parts) != 2 || !strings.HasPrefix(parts[0], "GRANT ") {
			continue
		}
		scope := strings.SplitN(parts[1], " TO ", 2)
		if len(scope) != 2 {
			continue
		}
		for table, privileges := range required {
			if scope[0] != "*.*" && scope[0] != quoted+".*" && scope[0] != quoted+".`"+table+"`" &&
				!(partialRevokes == 0 && scope[0] == escaped) {
				continue
			}
			for _, privilege := range strings.Split(strings.TrimPrefix(parts[0], "GRANT "), ",") {
				privilege = strings.TrimSpace(privilege)
				for wanted := range privileges {
					privileges[wanted] = privileges[wanted] || privilege == wanted || privilege == "ALL PRIVILEGES"
				}
			}
		}
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	for _, privileges := range required {
		for _, present := range privileges {
			if !present {
				return ErrNativeMemberLogoutStoragePending
			}
		}
	}
	return nil
}

func guardNativeLogout(ctx context.Context, conn *sql.Conn) error {
	var auto, partial int
	var client, connection, results, catalog, roles string
	if err := conn.QueryRowContext(ctx, nativeLogoutSessionSQL).Scan(&auto, &client, &connection, &results, &catalog, &roles, &partial); err != nil {
		return err
	}
	if auto != 1 || client != "utf8mb4" || connection != "utf8mb4" || results != "utf8mb4" || catalog == "" || roles != "NONE" || partial < 0 || partial > 1 {
		return ErrNativeMemberLogoutStoragePending
	}
	for _, table := range []string{"user", "fcount"} {
		var observed, ddl string
		if err := conn.QueryRowContext(ctx, "SHOW CREATE TABLE `"+table+"`").Scan(&observed, &ddl); err != nil {
			return err
		}
		if observed != table || !nativeLogoutDDLProven(table, ddl) {
			return ErrNativeMemberLogoutStoragePending
		}
	}
	if err := nativeLogoutPrivileges(ctx, conn, catalog, partial); err != nil {
		return err
	}
	var unique, triggers, foreign int64
	if err := conn.QueryRowContext(ctx, nativeLogoutUniqueUserSQL).Scan(&unique); err != nil {
		return err
	}
	if unique != 1 {
		return ErrNativeMemberLogoutStoragePending
	}
	if err := conn.QueryRowContext(ctx, nativeLogoutTriggerSQL).Scan(&triggers); err != nil {
		return err
	}
	if triggers != 0 {
		return ErrNativeMemberLogoutStoragePending
	}
	if err := conn.QueryRowContext(ctx, nativeLogoutForeignKeySQL).Scan(&foreign); err != nil {
		return err
	}
	if foreign != 0 {
		return ErrNativeMemberLogoutStoragePending
	}
	return nil
}

type nativeLogoutSIDValue struct {
	text  string
	valid bool
}

func (v *nativeLogoutSIDValue) Scan(value any) error {
	*v = nativeLogoutSIDValue{}
	switch value := value.(type) {
	case nil:
		return nil
	case string:
		v.text = value
	case []byte:
		v.text = string(value)
	default:
		return ErrNativeMemberLogoutConflict
	}
	v.valid = true
	return nil
}

// Exact stored SID bytes must match the hydrated principal. Case-insensitive
// SID admission remains owned by the separate identity verifier, not SQL.
func nativeLogoutReadMember(ctx context.Context, conn *sql.Conn, input auth.NativeMemberLogoutInput, cleared bool) error {
	rows, err := conn.QueryContext(ctx, nativeLogoutMemberSQL, input.UserID)
	if err != nil {
		return err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil || !slices.Equal(columns, []string{"userid", "siteid", "sid_timeout", "LockUser"}) {
		return errors.Join(ErrNativeMemberLogoutConflict, err)
	}
	count := 0
	for rows.Next() {
		count++
		var user, site, locked sql.NullInt64
		var sid nativeLogoutSIDValue
		if err := rows.Scan(&user, &site, &sid, &locked); err != nil {
			return err
		}
		if count != 1 || !user.Valid || user.Int64 != input.UserID || !site.Valid || site.Int64 != input.SiteID ||
			!locked.Valid || locked.Int64 < -32768 || locked.Int64 > 32767 || locked.Int64 == 1 ||
			(cleared && sid.valid) || (!cleared && (!sid.valid || sid.text != input.SIDTimeOut.String())) {
			return ErrNativeMemberLogoutConflict
		}
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	if count != 1 {
		return ErrNativeMemberLogoutConflict
	}
	return nil
}

func nativeLogoutReadOnline(ctx context.Context, conn *sql.Conn, input auth.NativeMemberLogoutInput) (int64, error) {
	rows, err := conn.QueryContext(ctx, nativeLogoutOnlineSQL, input.UserID)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil || !slices.Equal(columns, []string{"fid", "userid", "fuserid"}) {
		return 0, errors.Join(ErrNativeMemberLogoutConflict, err)
	}
	var count, previous int64
	for rows.Next() {
		var id, user, site sql.NullInt64
		if err := rows.Scan(&id, &user, &site); err != nil {
			return 0, err
		}
		if !id.Valid || id.Int64 <= previous || !user.Valid || user.Int64 != input.UserID || !site.Valid || site.Int64 != input.SiteID {
			return 0, ErrNativeMemberLogoutConflict
		}
		previous = id.Int64
		count++
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return 0, err
	}
	return count, nil
}

type nativeMemberLogoutOperation struct {
	mu     sync.Mutex
	conn   *sql.Conn
	ctx    context.Context
	cancel context.CancelFunc
	input  auth.NativeMemberLogoutInput
	phase  int
}

func (r NativeMemberLogoutRepository) OpenLogout(ctx context.Context, input auth.NativeMemberLogoutInput) (auth.NativeMemberLogoutOperation, error) {
	if ctx == nil || r.DB == nil || r.Timeout < 0 || auth.ValidateNativeMemberLogoutInput(input) != nil {
		return nil, auth.ErrNativeMemberLogoutDependencies
	}
	timeout := r.Timeout
	if timeout == 0 {
		timeout = 30 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	conn, err := r.DB.Conn(ctx)
	if err != nil {
		cancel()
		return nil, err
	}
	input.SIDTimeOut = slices.Clone(input.SIDTimeOut)
	op := &nativeMemberLogoutOperation{conn: conn, ctx: ctx, cancel: cancel, input: input}
	fail := func(err error) (auth.NativeMemberLogoutOperation, error) { return nil, errors.Join(err, op.Close()) }
	if err := guardNativeLogout(ctx, conn); err != nil {
		return fail(err)
	}
	if err := nativeLogoutReadMember(ctx, conn, input, false); err != nil {
		return fail(err)
	}
	if _, err := nativeLogoutReadOnline(ctx, conn, input); err != nil {
		return fail(err)
	}
	return op, nil
}

func (o *nativeMemberLogoutOperation) take(ctx context.Context, phase int) (context.Context, context.CancelFunc, error) {
	if o.conn == nil || o.phase != phase || ctx == nil {
		return nil, nil, auth.ErrNativeMemberLogoutUnconfirmed
	}
	// Consume the leaf before even its preflight; uncertain attempts are not
	// replayable. This is operation ownership, not a database transaction.
	o.phase = -1
	if err := errors.Join(ctx.Err(), o.ctx.Err()); err != nil {
		return nil, nil, err
	}
	command, cancel := context.WithCancel(o.ctx)
	stop := context.AfterFunc(ctx, cancel)
	return command, func() { stop(); cancel() }, nil
}

func (o *nativeMemberLogoutOperation) DeleteOnline(ctx context.Context) (receipt auth.NativeMemberLogoutReceipt, err error) {
	receipt.Stage = auth.NativeMemberLogoutDeleteOnline
	if o == nil {
		return receipt, auth.ErrNativeMemberLogoutDependencies
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	command, cancel, err := o.take(ctx, 0)
	if err != nil {
		return receipt, err
	}
	defer cancel()
	if err := nativeLogoutReadMember(command, o.conn, o.input, false); err != nil {
		return receipt, err
	}
	expected, err := nativeLogoutReadOnline(command, o.conn, o.input)
	if err != nil {
		return receipt, err
	}
	receipt.Attempted = true
	result, err := o.conn.ExecContext(command, nativeLogoutDeleteSQL, o.input.UserID)
	if err != nil {
		return receipt, err
	}
	if result == nil {
		return receipt, auth.ErrNativeMemberLogoutUnconfirmed
	}
	receipt.Affected, err = result.RowsAffected()
	if err != nil || receipt.Affected != expected {
		return receipt, errors.Join(ErrNativeMemberLogoutConflict, err)
	}
	if err := o.conn.QueryRowContext(command, nativeLogoutOnlineCountSQL, o.input.UserID).Scan(&receipt.OnlineRemaining); err != nil {
		return receipt, err
	}
	if receipt.OnlineRemaining != 0 {
		return receipt, ErrNativeMemberLogoutConflict
	}
	receipt.Confirmed = true
	o.phase = 1
	return receipt, nil
}

func (o *nativeMemberLogoutOperation) ClearSID(ctx context.Context) (receipt auth.NativeMemberLogoutReceipt, err error) {
	receipt.Stage = auth.NativeMemberLogoutClearSID
	if o == nil {
		return receipt, auth.ErrNativeMemberLogoutDependencies
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	command, cancel, err := o.take(ctx, 1)
	if err != nil {
		return receipt, err
	}
	defer cancel()
	if err := nativeLogoutReadMember(command, o.conn, o.input, false); err != nil {
		return receipt, err
	}
	receipt.Attempted = true
	result, err := o.conn.ExecContext(command, nativeLogoutClearSQL, o.input.UserID)
	if err != nil {
		return receipt, err
	}
	if result == nil {
		return receipt, auth.ErrNativeMemberLogoutUnconfirmed
	}
	receipt.Affected, err = result.RowsAffected()
	if err != nil || receipt.Affected != 1 {
		return receipt, errors.Join(ErrNativeMemberLogoutConflict, err)
	}
	if err := nativeLogoutReadMember(command, o.conn, o.input, true); err != nil {
		return receipt, err
	}
	receipt.SIDCleared = true
	if err := o.conn.QueryRowContext(command, nativeLogoutOnlineCountSQL, o.input.UserID).Scan(&receipt.OnlineRemaining); err != nil {
		return receipt, err
	}
	if receipt.OnlineRemaining != 0 {
		return receipt, ErrNativeMemberLogoutConflict
	}
	receipt.Confirmed = true
	o.phase = 2
	return receipt, nil
}

func (o *nativeMemberLogoutOperation) Close() error {
	if o == nil {
		return nil
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.cancel != nil {
		o.cancel()
	}
	if o.conn == nil {
		return nil
	}
	conn := o.conn
	o.conn, o.phase = nil, -2
	return conn.Close()
}
