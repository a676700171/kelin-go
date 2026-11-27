package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"kelin-go/internal/legacy"
)

var (
	ErrNativeAdminRegistrationPolicyInvalid     = errors.New("invalid native registration policy")
	ErrNativeAdminRegistrationPolicyConflict    = errors.New("native registration policy changed or has ambiguous records")
	ErrNativeAdminRegistrationPolicyUnconfirmed = errors.New("native registration policy write is not confirmed; do not retry automatically")
)

// NativeAdminRegistrationPolicy excludes SMS provider fields and receiving codes
// from the page model. Revision covers the complete stored row, including NULLs.
type NativeAdminRegistrationPolicy struct {
	SiteID       int64
	Exists       bool
	RecordID     int64
	Mode         int32
	Remark       string
	RemarkIsNull bool
	Revision     string
}

type NativeAdminRegistrationPolicyInput struct {
	Mode     int32
	Remark   string
	Revision string
}

type NativeAdminRegistrationPolicySaveState string

const (
	NativeAdminRegistrationPolicyNotWritten  NativeAdminRegistrationPolicySaveState = "not_written"
	NativeAdminRegistrationPolicySaved       NativeAdminRegistrationPolicySaveState = "saved"
	NativeAdminRegistrationPolicyUnchanged   NativeAdminRegistrationPolicySaveState = "unchanged"
	NativeAdminRegistrationPolicyConflict    NativeAdminRegistrationPolicySaveState = "conflict"
	NativeAdminRegistrationPolicyUnconfirmed NativeAdminRegistrationPolicySaveState = "unconfirmed"
)

type NativeAdminRegistrationPolicySaveResult struct {
	State          NativeAdminRegistrationPolicySaveState
	Policy         NativeAdminRegistrationPolicy
	WriteAttempted bool
}

// Authorization and form-only CSRF belong to the native controller. SiteID must
// come from its authenticated session, never from the submitted form.
type NativeAdminRegistrationPolicyRepository struct {
	Runtime  *WAPBLLRuntime
	Instance legacy.Text
}

type nativeRegistrationPolicyRecord struct {
	ID, SiteID, MyOrderID int64
	MyOrder, CheckCode    string
	IsClose               int32
	Remark, FirstName     sql.NullString
	HangBiaoShi           sql.NullInt64
}

const nativeRegistrationPolicyReadSQL = "SELECT `id`,`siteid`,`myorder`,`myorderid`,`checkCode`,`isClose`,`remark`,`firstName`,`HangBiaoShi` FROM `wap_sms_reg` WHERE `siteid`=?"

// Only two SET fields; the full byte-exact old row is the concurrency predicate.
const nativeRegistrationPolicyUpdateSQL = "UPDATE `wap_sms_reg` SET `isClose`=?,`remark`=? WHERE `id`=? AND `siteid`=? AND BINARY `myorder`=BINARY ? AND `myorderid`=? AND BINARY `checkCode`=BINARY ? AND `isClose`=? AND BINARY `remark` <=> BINARY ? AND BINARY `firstName` <=> BINARY ? AND `HangBiaoShi` <=> ?"

const nativeRegistrationPolicyInsertSQL = "INSERT INTO `wap_sms_reg` (`siteid`,`myorder`,`myorderid`,`checkCode`,`isClose`,`remark`,`firstName`,`HangBiaoShi`) SELECT ?,?,?,?,?,?,?,? WHERE NOT EXISTS (SELECT 1 FROM `wap_sms_reg` WHERE `siteid`=?)"

func nativeRegistrationPolicyInvalid(stage string) error {
	return fmt.Errorf("%w: %s", ErrNativeAdminRegistrationPolicyInvalid, stage)
}

func validateNativeRegistrationPolicyInput(siteID int64, input NativeAdminRegistrationPolicyInput) error {
	if siteID <= 0 {
		return nativeRegistrationPolicyInvalid("authenticated site")
	}
	if input.Mode < 0 || input.Mode > 5 {
		return nativeRegistrationPolicyInvalid("registration mode must be 0 through 5")
	}
	if !utf8.ValidString(input.Remark) || len(legacy.TextFromString(input.Remark)) > 200 {
		return nativeRegistrationPolicyInvalid("remark UTF8/200 UTF16 units")
	}
	if data, err := hex.DecodeString(input.Revision); err != nil || len(data) != sha256.Size {
		return nativeRegistrationPolicyInvalid("complete-row revision is required")
	}
	return nil
}

func (r NativeAdminRegistrationPolicyRepository) open(ctx context.Context, packet int64) (*sql.Conn, context.Context, context.CancelFunc, error) {
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	if r.Runtime == nil || r.Runtime.Resolve == nil {
		return nil, ctx, cancel, smsRegPending("native registration policy provider")
	}
	connection, err := r.Runtime.Resolve(r.Instance)
	if err != nil {
		return nil, ctx, cancel, err
	}
	if connection == nil || connection.CommandDB == nil {
		return nil, ctx, cancel, smsRegPending("native registration policy CommandDB")
	}
	conn, err := connection.CommandDB.Conn(ctx)
	if err != nil {
		return nil, ctx, cancel, err
	}
	if err := guardSMSRegMutationWithDDL(ctx, conn, packet, nativeRegistrationPolicyDDLProven); err != nil {
		_ = conn.Close()
		return nil, ctx, cancel, err
	}
	return conn, ctx, cancel, nil
}

func nativeRegistrationPolicyDDLProven(ddl string) bool {
	if smsRegDDLProven(ddl) {
		return true
	}
	lines := strings.Split(ddl, "\n")
	last := len(lines) - 1
	if lines[last] == ") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC" {
		lines[last] = ") ENGINE=InnoDB AUTO_INCREMENT=0 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC"
	} else {
		lines[last] = visitWriteDDLIdentityLine(lines[last])
	}
	// The fixed runtime capture omits four redundant per-column charsets and
	// includes DYNAMIC. Accept its full bytes, not a generic option-stripping rule.
	digest := sha256.Sum256([]byte(strings.Join(lines, "\n")))
	return fmt.Sprintf("%X", digest) == "6E34C80DBD803EFC0AC97339CC99ABA526BA7236BD88F5044749FFA4EB135C97"
}

func nativeRegistrationPolicyNumber(cell sql.NullString, name string) (int64, error) {
	if !cell.Valid {
		return 0, smsRegPending("native registration policy required numeric " + name)
	}
	n, err := strconv.ParseInt(cell.String, 10, 64)
	if err != nil || strconv.FormatInt(n, 10) != cell.String {
		return 0, smsRegPending("native registration policy signed integer " + name)
	}
	return n, nil
}

func nativeRegistrationPolicyString(cell sql.NullString, width int, required bool) error {
	if !cell.Valid {
		if required {
			return smsRegPending("native registration policy required text")
		}
		return nil
	}
	if !utf8.ValidString(cell.String) || len(legacy.TextFromString(cell.String)) > width {
		return smsRegPending("native registration policy stored UTF8/UTF16 width")
	}
	return nil
}

func readNativeRegistrationPolicyRecord(ctx context.Context, conn *sql.Conn, siteID int64) (*nativeRegistrationPolicyRecord, error) {
	rows, err := conn.QueryContext(ctx, nativeRegistrationPolicyReadSQL, siteID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	if !slices.Equal(columns, smsRegColumns) {
		return nil, smsRegPending("native registration policy complete projection")
	}
	var record *nativeRegistrationPolicyRecord
	for rows.Next() {
		if record != nil {
			return nil, ErrNativeAdminRegistrationPolicyConflict
		}
		var cells [9]sql.NullString
		dest := make([]any, len(cells))
		for i := range cells {
			dest[i] = &cells[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		var numbers [5]int64
		for i, column := range []int{0, 1, 3, 5, 8} {
			if column == 8 && !cells[column].Valid {
				continue
			}
			n, err := nativeRegistrationPolicyNumber(cells[column], columns[column])
			if err != nil {
				return nil, err
			}
			if (column == 5 || column == 8) && (n < math.MinInt32 || n > math.MaxInt32) {
				return nil, smsRegPending("native registration policy stored Int32 range")
			}
			numbers[i] = n
		}
		if numbers[1] != siteID {
			return nil, smsRegPending("native registration policy returned another site")
		}
		for _, field := range []struct {
			column, width int
			required      bool
		}{{2, 50, true}, {4, 20, true}, {6, 200, false}, {7, 10, false}} {
			if err := nativeRegistrationPolicyString(cells[field.column], field.width, field.required); err != nil {
				return nil, err
			}
		}
		record = &nativeRegistrationPolicyRecord{
			ID: numbers[0], SiteID: numbers[1], MyOrderID: numbers[2], IsClose: int32(numbers[3]),
			MyOrder: cells[2].String, CheckCode: cells[4].String, Remark: cells[6], FirstName: cells[7],
			HangBiaoShi: sql.NullInt64{Int64: numbers[4], Valid: cells[8].Valid},
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	return record, nil
}

func nativeRegistrationPolicyView(siteID int64, record *nativeRegistrationPolicyRecord) NativeAdminRegistrationPolicy {
	// This fixed scalar-only struct has no JSON failure domain.
	data, _ := json.Marshal(struct {
		SiteID int64
		Record *nativeRegistrationPolicyRecord
	}{siteID, record})
	digest := sha256.Sum256(data)
	view := NativeAdminRegistrationPolicy{SiteID: siteID, Revision: hex.EncodeToString(digest[:])}
	if record != nil {
		view.Exists, view.RecordID, view.Mode = true, record.ID, record.IsClose
		view.Remark, view.RemarkIsNull = record.Remark.String, !record.Remark.Valid
	}
	return view
}

func (r NativeAdminRegistrationPolicyRepository) Read(ctx context.Context, siteID int64) (NativeAdminRegistrationPolicy, error) {
	return readNativeAdminRegistrationPolicy(ctx, siteID, r.open, nil)
}

type nativeRegistrationPolicyOpen func(context.Context, int64) (*sql.Conn, context.Context, context.CancelFunc, error)
type nativeRegistrationPolicyGuard func(context.Context, *sql.Conn, int64) error

func readNativeAdminRegistrationPolicy(ctx context.Context, siteID int64, open nativeRegistrationPolicyOpen, guard nativeRegistrationPolicyGuard) (view NativeAdminRegistrationPolicy, err error) {
	if siteID <= 0 {
		return NativeAdminRegistrationPolicy{}, nativeRegistrationPolicyInvalid("authenticated site")
	}
	conn, ctx, cancel, err := open(ctx, 4096)
	defer cancel()
	if err != nil {
		return NativeAdminRegistrationPolicy{}, err
	}
	defer func() {
		closeErr := conn.Close()
		if guard != nil {
			err = errors.Join(err, closeErr, ctx.Err())
			if err != nil {
				view = NativeAdminRegistrationPolicy{}
			}
		}
	}()
	record, err := readNativeRegistrationPolicyRecord(ctx, conn, siteID)
	if err != nil {
		return NativeAdminRegistrationPolicy{}, err
	}
	if guard != nil {
		if err := guard(ctx, conn, 4096); err != nil {
			return NativeAdminRegistrationPolicy{}, err
		}
	}
	return nativeRegistrationPolicyView(siteID, record), nil
}

func nativeRegistrationPolicyUnconfirmed(cause error) error {
	return fmt.Errorf("%w: %w", ErrNativeAdminRegistrationPolicyUnconfirmed, cause)
}

func (r NativeAdminRegistrationPolicyRepository) Save(ctx context.Context, siteID int64, input NativeAdminRegistrationPolicyInput) (result NativeAdminRegistrationPolicySaveResult, err error) {
	return saveNativeAdminRegistrationPolicy(ctx, siteID, input, r.open, nil)
}

func saveNativeAdminRegistrationPolicy(ctx context.Context, siteID int64, input NativeAdminRegistrationPolicyInput, open nativeRegistrationPolicyOpen, guard nativeRegistrationPolicyGuard) (result NativeAdminRegistrationPolicySaveResult, err error) {
	result.State = NativeAdminRegistrationPolicyNotWritten
	if err := validateNativeRegistrationPolicyInput(siteID, input); err != nil {
		return result, err
	}
	packet := 4096 + int64(len(input.Remark))*4
	conn, ctx, cancel, err := open(ctx, packet)
	defer cancel()
	if err != nil {
		return result, err
	}
	defer func() {
		closeErr := conn.Close()
		if guard != nil {
			failure := errors.Join(closeErr, ctx.Err())
			if failure != nil {
				if result.WriteAttempted {
					result.State = NativeAdminRegistrationPolicyUnconfirmed
					err = nativeRegistrationPolicyUnconfirmed(errors.Join(err, failure))
				} else {
					err = errors.Join(err, failure)
				}
			}
		}
	}()
	// Native writers serialize absent-row creation without adding a unique key.
	// Historical writers do not take this lock; complete readback still detects
	// conflicting inserts/changes and never reports them as a successful save.
	lockName := "kelin-go:smsreg:" + strconv.FormatInt(siteID, 10)
	var acquired sql.NullInt64
	if err := conn.QueryRowContext(ctx, "SELECT GET_LOCK(?,0)", lockName).Scan(&acquired); err != nil {
		// A canceled lock acquisition might have reached the server.
		_ = conn.Raw(func(any) error { return driver.ErrBadConn })
		return result, err
	}
	if !acquired.Valid || acquired.Int64 != 1 {
		if acquired.Valid && acquired.Int64 == 0 {
			result.State = NativeAdminRegistrationPolicyConflict
			return result, ErrNativeAdminRegistrationPolicyConflict
		}
		return result, smsRegPending("native registration policy advisory lock unavailable")
	}
	defer func() {
		releaseCtx, releaseCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer releaseCancel()
		var released sql.NullInt64
		releaseErr := conn.QueryRowContext(releaseCtx, "SELECT RELEASE_LOCK(?)", lockName).Scan(&released)
		if releaseErr == nil && released.Valid && released.Int64 == 1 {
			return
		}
		if releaseErr == nil {
			releaseErr = smsRegPending("native registration policy lock release not confirmed")
		}
		// sql.Conn.Close alone returns a session to the pool with its named lock.
		_ = conn.Raw(func(any) error { return driver.ErrBadConn })
		if result.WriteAttempted {
			result.State = NativeAdminRegistrationPolicyUnconfirmed
			err = nativeRegistrationPolicyUnconfirmed(errors.Join(err, releaseErr))
		} else {
			err = errors.Join(err, releaseErr)
		}
	}()
	old, err := readNativeRegistrationPolicyRecord(ctx, conn, siteID)
	if err != nil {
		if errors.Is(err, ErrNativeAdminRegistrationPolicyConflict) {
			result.State = NativeAdminRegistrationPolicyConflict
		}
		return result, err
	}
	result.Policy = nativeRegistrationPolicyView(siteID, old)
	if input.Revision != result.Policy.Revision {
		result.State = NativeAdminRegistrationPolicyConflict
		return result, ErrNativeAdminRegistrationPolicyConflict
	}
	if old != nil && old.IsClose == input.Mode && old.Remark.Valid && old.Remark.String == input.Remark {
		if guard != nil {
			if err := guard(ctx, conn, packet); err != nil {
				return result, err
			}
		}
		result.State = NativeAdminRegistrationPolicyUnchanged
		return result, nil
	}
	var expected nativeRegistrationPolicyRecord
	query := nativeRegistrationPolicyInsertSQL
	args := []any{siteID, "", int64(0), "", input.Mode, input.Remark, "", int64(0), siteID}
	if old != nil {
		expected = *old
		query = nativeRegistrationPolicyUpdateSQL
		args = []any{input.Mode, input.Remark, old.ID, siteID, old.MyOrder, old.MyOrderID, old.CheckCode, old.IsClose, old.Remark, old.FirstName, old.HangBiaoShi}
	} else {
		expected = nativeRegistrationPolicyRecord{SiteID: siteID, FirstName: sql.NullString{Valid: true}, HangBiaoShi: sql.NullInt64{Valid: true}}
	}
	expected.IsClose, expected.Remark = input.Mode, sql.NullString{String: input.Remark, Valid: true}
	if guard != nil {
		if err := guard(ctx, conn, packet); err != nil {
			return result, err
		}
	}
	result.WriteAttempted = true
	write, err := conn.ExecContext(ctx, query, args...)
	if err != nil {
		result.State = NativeAdminRegistrationPolicyUnconfirmed
		return result, nativeRegistrationPolicyUnconfirmed(err)
	}
	count, err := write.RowsAffected()
	if err != nil {
		result.State = NativeAdminRegistrationPolicyUnconfirmed
		return result, nativeRegistrationPolicyUnconfirmed(err)
	}
	if count == 0 {
		result.State = NativeAdminRegistrationPolicyConflict
		return result, ErrNativeAdminRegistrationPolicyConflict
	}
	if count != 1 {
		result.State = NativeAdminRegistrationPolicyUnconfirmed
		return result, nativeRegistrationPolicyUnconfirmed(smsRegPending("native registration policy expected one matched record"))
	}
	if old == nil {
		expected.ID, err = write.LastInsertId()
		if err != nil || expected.ID <= 0 {
			if err == nil {
				err = smsRegPending("native registration policy inserted identity unavailable")
			}
			result.State = NativeAdminRegistrationPolicyUnconfirmed
			return result, nativeRegistrationPolicyUnconfirmed(err)
		}
	}
	fresh, err := readNativeRegistrationPolicyRecord(ctx, conn, siteID)
	if err != nil {
		result.State = NativeAdminRegistrationPolicyUnconfirmed
		return result, nativeRegistrationPolicyUnconfirmed(err)
	}
	if fresh == nil || *fresh != expected {
		result.State = NativeAdminRegistrationPolicyUnconfirmed
		return result, nativeRegistrationPolicyUnconfirmed(ErrNativeAdminRegistrationPolicyConflict)
	}
	if guard != nil {
		if err := guard(ctx, conn, packet); err != nil {
			result.State = NativeAdminRegistrationPolicyUnconfirmed
			return result, nativeRegistrationPolicyUnconfirmed(err)
		}
	}
	result.Policy, result.State = nativeRegistrationPolicyView(siteID, fresh), NativeAdminRegistrationPolicySaved
	return result, nil
}
