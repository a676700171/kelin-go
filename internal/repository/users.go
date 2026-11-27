package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Only dialect changes: [user] -> `user`, @parameters -> ?, TOP 1 -> LIMIT 1.
const wapByID = "SELECT password, lockuser, userid, username, MailServerUserName FROM `user` WHERE userid = ? AND siteid = ? LIMIT 1"
const setSID = "UPDATE `user` SET SidTimeOut = ? WHERE siteid = ? AND userid = ?"
const readFlag = "SELECT SubMoneyFlag FROM fcount WHERE fip = ? AND fuserid = ? AND userid = ?"
const writeFlag = "UPDATE fcount SET SubMoneyFlag = ? WHERE fip = ? AND fuserid = ? AND userid = ?"

type Users struct {
	DB      *sql.DB
	Timeout time.Duration
	// Local migration preview may retain MySQL's native order for equal numeric
	// title sort keys. It never adds an ID sort or changes the stored layout.
	NativeTitleTieOrder bool
	TitleOrderPolicy    TitleOrderPolicy
}

func (r Users) FindWAPByID(ctx context.Context, siteID, userID int64) (*auth.Account, error) {
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	return scanWAP(r.DB.QueryRowContext(ctx, wapByID, userID, siteID))
}

func (r Users) FindWAPByName(ctx context.Context, siteID int64, username string) (*auth.Account, error) {
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	return queryWAPByName(ctx, r.DB, siteID, legacy.TextFromString(username))
}

// WAPAccountColumnError identifies the original parse boundary without leaking
// a password, username or other database cell into logs.
type WAPAccountColumnError struct {
	Column string
	Cause  error
}

func (e *WAPAccountColumnError) Error() string {
	return "legacy WAP account conversion failed at " + e.Column
}
func (e *WAPAccountColumnError) Unwrap() error { return e.Cause }

func scanWAP(row *sql.Row) (*auth.Account, error) {
	// As with the original DataSet, complete the query before mapping fields.
	var cells [5]sql.NullString
	err := row.Scan(&cells[0], &cells[1], &cells[2], &cells[3], &cells[4])
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return mapWAPAccount(cells)
}

func mapWAPAccount(cells [5]sql.NullString) (*auth.Account, error) {
	a := &auth.Account{Password: cells[0].String}
	// Both parses are unconditional: DBNull.ToString() becomes empty and must
	// throw FormatException. The model's siteid stays its original default 0;
	// the WHERE parameter is not a selected or assigned model field.
	var err error
	a.LockUser, err = legacy.ParseInt64(cells[1].String)
	if err != nil {
		return nil, &WAPAccountColumnError{Column: "LockUser", Cause: err}
	}
	a.UserID, err = legacy.ParseInt64(cells[2].String)
	if err != nil {
		return nil, &WAPAccountColumnError{Column: "userid", Cause: err}
	}
	a.Username, a.MailServerUserName = cells[3].String, cells[4].String
	return a, nil
}

func (r Users) SetUserSID(ctx context.Context, siteID, userID int64, sid string) error {
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	_, err := r.DB.ExecContext(ctx, setSID, sid, siteID, userID)
	return err
}

func (r Users) ReadFlag(ctx context.Context, siteID, userID int64, ip string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	var flag sql.NullString
	err := r.DB.QueryRowContext(ctx, readFlag, ip, siteID, userID).Scan(&flag)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return flag.String, err
}

func (r Users) WriteFlag(ctx context.Context, siteID, userID int64, ip, flag string) error {
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	_, err := r.DB.ExecContext(ctx, writeFlag, flag, ip, siteID, userID)
	return err
}
