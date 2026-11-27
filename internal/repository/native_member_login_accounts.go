package repository

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var (
	ErrNativeMemberLoginAccountDependencies = errors.New("native member account dependencies are missing")
	ErrNativeMemberLoginSIDUnconfirmed      = errors.New("native member SID persistence is unconfirmed")
)

// ReadDB retains the original five-field login projection and username
// comparison. CommandDB is the configured autocommit native command pool.
type NativeMemberLoginAccountsRepository struct {
	ReadDB, CommandDB *sql.DB
	Timeout           time.Duration
}

func (r NativeMemberLoginAccountsRepository) FindMemberLoginByID(ctx context.Context, siteID, userID int64) (*auth.Account, error) {
	if r.ReadDB == nil || r.Timeout <= 0 || siteID <= 0 {
		return nil, ErrNativeMemberLoginAccountDependencies
	}
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	return scanWAP(r.ReadDB.QueryRowContext(ctx, wapByID, userID, siteID))
}

func (r NativeMemberLoginAccountsRepository) FindMemberLoginByName(ctx context.Context, siteID int64, name legacy.Text) (*auth.Account, error) {
	if r.ReadDB == nil || r.Timeout <= 0 || siteID <= 0 {
		return nil, ErrNativeMemberLoginAccountDependencies
	}
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	return queryWAPByName(ctx, r.ReadDB, siteID, name)
}

const nativeMemberLoginSIDReadSQL = "SELECT `userid`,`siteid`,CAST(`SidTimeOut` AS BINARY) FROM `user` WHERE `siteid`=? AND `userid`=?"

func nativeMemberLoginDigest(value legacy.Text) bool {
	if len(value) != 16 {
		return false
	}
	for _, unit := range value {
		if !(unit >= '0' && unit <= '9' || unit >= 'A' && unit <= 'F') {
			return false
		}
	}
	return true
}

func guardNativeMemberLoginSID(ctx context.Context, conn *sql.Conn) error {
	var auto int
	var client, connection, results, catalog, roles string
	if err := conn.QueryRowContext(ctx, "SELECT @@session.autocommit,@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE()").Scan(&auto, &client, &connection, &results, &catalog, &roles); err != nil {
		return err
	}
	if auto != 1 || client != "utf8mb4" || connection != "utf8mb4" || results != "utf8mb4" || catalog == "" || roles != "NONE" {
		return ErrAdminLayoutTipStoragePending
	}
	// This guard applies only to SidTimeOut UPDATE, never to registration,
	// rewards or money writes. The additional layout columns stay untouched.
	return guardWAPWriteTableMetadata(ctx, conn, "user", adminSiteSettingsDDLProven, catalog)
}

func (r NativeMemberLoginAccountsRepository) StoreMemberLoginSID(ctx context.Context, siteID, userID int64, digest legacy.Text) (bool, error) {
	if r.CommandDB == nil || r.Timeout <= 0 || siteID <= 0 || userID <= 0 || !nativeMemberLoginDigest(digest) {
		return false, ErrNativeMemberLoginAccountDependencies
	}
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	conn, err := r.CommandDB.Conn(ctx)
	if err != nil {
		return false, err
	}
	defer conn.Close()
	if err := guardNativeMemberLoginSID(ctx, conn); err != nil {
		return false, err
	}
	result, err := conn.ExecContext(ctx, setSID, digest.String(), siteID, userID)
	if err != nil {
		return false, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	if affected < 0 || affected > 1 {
		return false, ErrNativeMemberLoginSIDUnconfirmed
	}
	rows, err := conn.QueryContext(ctx, nativeMemberLoginSIDReadSQL, siteID, userID)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	matched := false
	for rows.Next() {
		var id, site sql.NullInt64
		var stored sql.NullString
		if err := rows.Scan(&id, &site, &stored); err != nil {
			return false, err
		}
		if matched || !id.Valid || id.Int64 != userID || !site.Valid || site.Int64 != siteID || !stored.Valid ||
			!slices.Equal(legacy.TextFromString(stored.String), digest) {
			return false, ErrNativeMemberLoginSIDUnconfirmed
		}
		matched = true
	}
	if err := rows.Err(); err != nil {
		return false, err
	}
	if err := rows.Close(); err != nil {
		return false, err
	}
	return matched, nil
}
