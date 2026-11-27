package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var ErrNativeMemberIdentityExpiryStoragePending = errors.New("native member identity expiry storage profile unavailable")

const nativeIdentityExpirySessionSQL = "SELECT @@session.autocommit,DATABASE(),CURRENT_ROLE()"
const nativeIdentityExpiryReadSQL = "SELECT `siteid`,`userid`,`SessionTimeout`,CAST(`endTime` AS CHAR) AS `end_time` FROM `user` WHERE `siteid`=? AND `userid`=?"
const nativeIdentityExpiryClearSQL = "UPDATE `user` SET `SessionTimeout`=0,`endTime`=NULL WHERE `siteid`=? AND `userid`=? AND `SessionTimeout`=? AND `endTime` <=> ?"

type NativeMemberIdentityExpiryRepository struct {
	DB      *sql.DB
	Timeout time.Duration
}

var _ auth.NativeMemberIdentityExpiryStore = NativeMemberIdentityExpiryRepository{}

func nativeIdentityExpiryError(stage string, cause error) error {
	if cause == nil {
		return fmt.Errorf("%w: %s", ErrNativeMemberIdentityExpiryStoragePending, stage)
	}
	return fmt.Errorf("%w: %s: %w", ErrNativeMemberIdentityExpiryStoragePending, stage, cause)
}

func guardNativeIdentityExpiry(ctx context.Context, conn *sql.Conn) error {
	// Reuse the actual native identity read witness and logout's complete user
	// DDL/uniqueness witness. This leaf never requires or touches fcount.
	if err := guardNativeMemberIdentity(ctx, conn); err != nil {
		return err
	}
	var auto int
	var catalog, roles string
	if err := conn.QueryRowContext(ctx, nativeIdentityExpirySessionSQL).Scan(&auto, &catalog, &roles); err != nil {
		return err
	}
	if auto != 1 || catalog == "" || roles != "NONE" {
		return nativeIdentityExpiryError("selected clean autocommit actor", nil)
	}
	if err := guardWAPWriteTableMetadata(ctx, conn, "user", func(ddl string) bool {
		return nativeLogoutDDLProven("user", ddl)
	}, catalog); err != nil {
		return err
	}
	var unique int64
	if err := conn.QueryRowContext(ctx, nativeLogoutUniqueUserSQL).Scan(&unique); err != nil {
		return err
	}
	if unique != 1 {
		return nativeIdentityExpiryError("global unique userid", nil)
	}
	return nil
}

func nativeIdentityExpiryClone(snapshot auth.NativeMemberIdentityExpirySnapshot) auth.NativeMemberIdentityExpirySnapshot {
	if snapshot.EndTime != nil {
		copy := *snapshot.EndTime
		snapshot.EndTime = &copy
	}
	return snapshot
}

func nativeIdentityExpiryEqual(a, b auth.NativeMemberIdentityExpirySnapshot) bool {
	return a.SiteID == b.SiteID && a.UserID == b.UserID && a.SessionTimeout == b.SessionTimeout &&
		(a.EndTime == nil && b.EndTime == nil || a.EndTime != nil && b.EndTime != nil && a.EndTime.Ticks == b.EndTime.Ticks)
}

// SQL NULL has a nil pointer; an explicitly stored MinValue has non-nil ticks
// zero. Reject zero dates and sub-millisecond precision rather than rounding.
func nativeIdentityExpiryParseDate(value sql.NullString) (*legacy.CLRDateTimeValue, error) {
	if !value.Valid {
		return nil, nil
	}
	date, err := time.Parse("2006-01-02 15:04:05.999999999", value.String)
	if err != nil || date.Year() < 1 || date.Year() > 9999 || date.Nanosecond()%1000000 != 0 {
		return nil, nativeIdentityExpiryError("stored civil DATETIME(3)", err)
	}
	// The SQL string already contains civil fields. CLRBusinessDateTime would
	// first move a UTC time into Shanghai and incorrectly add an offset here.
	result := legacy.CLRDateTimeValue{Ticks: (date.Unix()+62135596800)*10000000 + int64(date.Nanosecond()/100)}
	if err := result.Validate(); err != nil {
		return nil, nativeIdentityExpiryError("stored civil ticks", err)
	}
	return &result, nil
}

func nativeIdentityExpiryDateArgument(value *legacy.CLRDateTimeValue) (any, error) {
	if value == nil {
		return nil, nil
	}
	if err := value.Validate(); err != nil {
		return nil, err
	}
	if value.Ticks%10000 != 0 {
		return nil, nativeIdentityExpiryError("expected DATETIME(3) precision", nil)
	}
	// Ticks represent civil fields, not an instant to convert through host TZ.
	date := time.Unix(value.Ticks/10000000-62135596800, value.Ticks%10000000*100).UTC()
	return date.Format("2006-01-02 15:04:05.000"), nil
}

type nativeMemberIdentityExpiryOperation struct {
	mu       sync.Mutex
	conn     *sql.Conn
	ctx      context.Context
	cancel   context.CancelFunc
	expected auth.NativeMemberIdentityExpirySnapshot
	dateArg  any
	phase    int
	closed   bool
	closeErr error
}

func (r NativeMemberIdentityExpiryRepository) OpenIdentityExpiry(ctx context.Context, plan auth.NativeMemberIdentityExpiryPlan) (auth.NativeMemberIdentityExpiryOperation, error) {
	if ctx == nil || r.DB == nil || r.Timeout < 0 || plan.Input.Member == nil || !plan.RequiresClear ||
		plan.Unlimited || !plan.DaysEvaluated || plan.RoundedDays >= 1 || plan.Input.Expected.EndTime == nil ||
		plan.Input.Expected.EndTime.Ticks == 0 || plan.Input.Expected.SiteID == plan.Input.Expected.UserID {
		return nil, auth.ErrNativeMemberIdentityExpiryDependencies
	}
	principal := plan.Input.Member.Record()
	expected := nativeIdentityExpiryClone(plan.Input.Expected)
	if expected.SiteID <= 0 || expected.UserID <= 0 || principal.SiteID != expected.SiteID ||
		principal.UserID != expected.UserID || principal.LockUser == 1 || len(plan.Input.Member.SID1()) == 0 {
		return nil, auth.ErrNativeMemberIdentityExpiryDependencies
	}
	dateArg, err := nativeIdentityExpiryDateArgument(expected.EndTime)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	timeout := r.Timeout
	if timeout == 0 {
		timeout = 120 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	conn, err := r.DB.Conn(ctx)
	if err != nil {
		cancel()
		return nil, err
	}
	op := &nativeMemberIdentityExpiryOperation{conn: conn, ctx: ctx, cancel: cancel, expected: expected, dateArg: dateArg}
	if err := guardNativeIdentityExpiry(ctx, conn); err != nil {
		return nil, errors.Join(err, op.Close())
	}
	return op, nil
}

// Caller cancellation and the open operation's deadline both reach the same
// leased connection. Each phase is consumed before IO and cannot be retried.
func (o *nativeMemberIdentityExpiryOperation) take(ctx context.Context, phase int) (context.Context, context.CancelFunc, error) {
	if o.closed || o.phase != phase || ctx == nil {
		return nil, nil, auth.ErrNativeMemberIdentityExpiryUnconfirmed
	}
	o.phase = -1
	if err := errors.Join(ctx.Err(), o.ctx.Err()); err != nil {
		return nil, nil, err
	}
	child, cancel := context.WithCancel(o.ctx)
	stop := context.AfterFunc(ctx, cancel)
	return child, func() { stop(); cancel() }, nil
}

func nativeIdentityExpiryRead(ctx context.Context, conn *sql.Conn, expected auth.NativeMemberIdentityExpirySnapshot) (snapshot auth.NativeMemberIdentityExpirySnapshot, err error) {
	rows, err := conn.QueryContext(ctx, nativeIdentityExpiryReadSQL, expected.SiteID, expected.UserID)
	if err != nil {
		return snapshot, err
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil {
			snapshot = auth.NativeMemberIdentityExpirySnapshot{}
			err = errors.Join(err, closeErr)
		}
	}()
	columns, err := rows.Columns()
	if err != nil {
		return snapshot, err
	}
	if !slices.Equal(columns, []string{"siteid", "userid", "SessionTimeout", "end_time"}) {
		return snapshot, nativeIdentityExpiryError("complete four-field projection", nil)
	}
	if !rows.Next() {
		return snapshot, errors.Join(auth.ErrNativeMemberIdentityExpiryConflict, rows.Err())
	}
	var site, user, timeout sql.NullInt64
	var end sql.NullString
	if err := rows.Scan(&site, &user, &timeout, &end); err != nil {
		return snapshot, err
	}
	if !site.Valid || !user.Valid || !timeout.Valid || site.Int64 != expected.SiteID || user.Int64 != expected.UserID {
		return snapshot, auth.ErrNativeMemberIdentityExpiryConflict
	}
	snapshot = auth.NativeMemberIdentityExpirySnapshot{SiteID: site.Int64, UserID: user.Int64, SessionTimeout: timeout.Int64}
	snapshot.EndTime, err = nativeIdentityExpiryParseDate(end)
	if err != nil {
		return auth.NativeMemberIdentityExpirySnapshot{}, err
	}
	if rows.Next() {
		return auth.NativeMemberIdentityExpirySnapshot{}, auth.ErrNativeMemberIdentityExpiryConflict
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return auth.NativeMemberIdentityExpirySnapshot{}, err
	}
	if !nativeIdentityExpiryEqual(snapshot, expected) {
		return snapshot, auth.ErrNativeMemberIdentityExpiryConflict
	}
	return snapshot, nil
}

func (o *nativeMemberIdentityExpiryOperation) ReadBefore(ctx context.Context) (auth.NativeMemberIdentityExpirySnapshot, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	ctx, cancel, err := o.take(ctx, 0)
	if err != nil {
		return auth.NativeMemberIdentityExpirySnapshot{}, err
	}
	defer cancel()
	snapshot, err := nativeIdentityExpiryRead(ctx, o.conn, o.expected)
	if err == nil {
		o.phase = 1
	}
	return snapshot, err
}

func (o *nativeMemberIdentityExpiryOperation) ClearIdentity(ctx context.Context) (auth.NativeMemberIdentityExpiryReceipt, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	receipt := auth.NativeMemberIdentityExpiryReceipt{Stage: auth.NativeMemberIdentityExpiryClear, Write: true}
	ctx, cancel, err := o.take(ctx, 1)
	if err != nil {
		return receipt, err
	}
	defer cancel()
	receipt.Attempted = true
	result, err := o.conn.ExecContext(ctx, nativeIdentityExpiryClearSQL, o.expected.SiteID, o.expected.UserID, o.expected.SessionTimeout, o.dateArg)
	if err != nil {
		return receipt, err
	}
	receipt.Affected, err = result.RowsAffected()
	if err != nil {
		return receipt, err
	}
	if receipt.Affected != 1 {
		return receipt, auth.ErrNativeMemberIdentityExpiryConflict
	}
	receipt.Confirmed, o.phase = true, 2
	return receipt, nil
}

func (o *nativeMemberIdentityExpiryOperation) ReadAfter(ctx context.Context) (auth.NativeMemberIdentityExpirySnapshot, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	ctx, cancel, err := o.take(ctx, 2)
	if err != nil {
		return auth.NativeMemberIdentityExpirySnapshot{}, err
	}
	defer cancel()
	target := auth.NativeMemberIdentityExpirySnapshot{SiteID: o.expected.SiteID, UserID: o.expected.UserID}
	snapshot, err := nativeIdentityExpiryRead(ctx, o.conn, target)
	if err == nil {
		o.phase = 3
	}
	return snapshot, err
}

func (o *nativeMemberIdentityExpiryOperation) Close() error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if !o.closed {
		o.closed = true
		o.cancel()
		o.closeErr = o.conn.Close()
	}
	return o.closeErr
}
