package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var (
	ErrNativeMemberIdentityDependencies = errors.New("native member identity storage dependencies unavailable")
	ErrNativeMemberIdentityUnconfirmed  = errors.New("native member identity projection is unconfirmed")
)

// The native read pool is deployment-selected. This adapter never writes SID,
// creates an account, authenticates a token, or calls a historical page chain.
type NativeMemberIdentityRepository struct {
	ReadDB  *sql.DB
	Timeout time.Duration
}

var _ auth.NativeMemberIdentityStore = NativeMemberIdentityRepository{}

var nativeMemberIdentityColumns = []string{"userid", "siteid", "password", "managerlvl", "LockUser", "SidTimeOut"}

const nativeMemberIdentitySQL = "SELECT `userid`,`siteid`,`password`,`managerlvl`,`LockUser`,`SidTimeOut` FROM `user` WHERE `siteid`=? AND `userid`=?"
const nativeMemberIdentityCharsetSQL = "SELECT @@session.character_set_client,@@session.character_set_connection,@@session.character_set_results"

type nativeMemberIdentityText string

func (text *nativeMemberIdentityText) Scan(value any) error {
	var decoded string
	switch value := value.(type) {
	case nil:
		// The latest DataRow.ToString maps DBNull string cells to empty text.
	case string:
		decoded = value
	case []byte:
		decoded = string(value)
	default:
		return fmt.Errorf("%w: stored string type", ErrNativeMemberIdentityUnconfirmed)
	}
	if !utf8.ValidString(decoded) {
		return fmt.Errorf("%w: stored string encoding", ErrNativeMemberIdentityUnconfirmed)
	}
	*text = nativeMemberIdentityText(decoded)
	return nil
}

func guardNativeMemberIdentity(ctx context.Context, conn *sql.Conn) error {
	var client, connection, results string
	if err := conn.QueryRowContext(ctx, nativeMemberIdentityCharsetSQL).Scan(&client, &connection, &results); err != nil {
		return err
	}
	if client != "utf8mb4" || connection != "utf8mb4" || results != "utf8mb4" {
		return fmt.Errorf("%w: UTF-8 read connection", ErrNativeMemberIdentityUnconfirmed)
	}
	var table, ddl string
	if err := conn.QueryRowContext(ctx, "SHOW CREATE TABLE `user`").Scan(&table, &ddl); err != nil {
		return err
	}
	// Reuse only the pure complete DDL witness, not a SQL parser/write guard.
	// Reads require no strict clock, autocommit, matched-row or trigger grant.
	if table != "user" || !adminSiteSettingsDDLProven(ddl) {
		return fmt.Errorf("%w: full witnessed user DDL", ErrNativeMemberIdentityUnconfirmed)
	}
	return nil
}

func (r NativeMemberIdentityRepository) LoadNativeMemberIdentity(ctx context.Context, siteID, userID int64) (*auth.NativeMemberIdentityRecord, error) {
	if ctx == nil || r.ReadDB == nil || r.Timeout <= 0 || siteID <= 0 || userID <= 0 {
		return nil, ErrNativeMemberIdentityDependencies
	}
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	conn, err := r.ReadDB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	if err := guardNativeMemberIdentity(ctx, conn); err != nil {
		return nil, err
	}
	rows, err := conn.QueryContext(ctx, nativeMemberIdentitySQL, siteID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	if !slices.Equal(columns, nativeMemberIdentityColumns) {
		return nil, fmt.Errorf("%w: complete six-column projection", ErrNativeMemberIdentityUnconfirmed)
	}
	var member *auth.NativeMemberIdentityRecord
	for rows.Next() {
		if member != nil {
			return nil, fmt.Errorf("%w: duplicate identity rows", ErrNativeMemberIdentityUnconfirmed)
		}
		var user, site, locked sql.NullInt64
		var password, level, sid nativeMemberIdentityText
		if err := rows.Scan(&user, &site, &password, &level, &locked, &sid); err != nil {
			return nil, err
		}
		if !user.Valid || user.Int64 != userID || !site.Valid || site.Int64 != siteID ||
			!locked.Valid || locked.Int64 < -32768 || locked.Int64 > 32767 {
			return nil, fmt.Errorf("%w: stored identity/smallint domain", ErrNativeMemberIdentityUnconfirmed)
		}
		member = &auth.NativeMemberIdentityRecord{
			SiteID: site.Int64, UserID: user.Int64, LockUser: locked.Int64,
			Password: legacy.TextFromString(string(password)), ManagerLevel: legacy.TextFromString(string(level)),
			SIDTimeOut: legacy.TextFromString(string(sid)),
		}
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	// Only an executed complete, error-free query may report a missing member.
	return member, nil
}
