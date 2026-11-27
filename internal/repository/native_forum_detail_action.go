package repository

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"kelin-go/internal/legacy"
)

var ErrNativeForumDetailActionPending = errors.New("native forum detail action state is unavailable or unconfirmed")

type NativeForumDetailActionRepository struct {
	DB      *sql.DB
	Timeout time.Duration
	Binding NativeMemberCommonEffectsBinding
}

type NativeForumDetailActionState struct {
	SiteID, UserID int64
	ActionTime     time.Time
	ActionState    string
}

var nativeForumDetailActionColumns = []string{"userid", "siteid", "actionTime", "actionState"}

const nativeForumDetailActionReadSQL = "SELECT `userid`,`siteid`,DATE_FORMAT(`actionTime`,'%Y-%m-%d %H:%i:%s.%f') AS `actionTime`,`actionState` FROM `user` WHERE `siteid`=? AND `userid`=? LIMIT 2"

func nativeForumDetailActionGuard(ctx context.Context, conn *sql.Conn, binding NativeMemberCommonEffectsBinding) error {
	var server, catalog, actor, client, connection, results, zone, roles, mode string
	var auto int
	if err := conn.QueryRowContext(ctx, nativeMemberOnlineBindingSQL).Scan(&server, &catalog, &actor, &auto, &client, &connection, &results, &zone, &roles, &mode); err != nil {
		return errors.Join(ErrNativeForumDetailActionPending, err)
	}
	strict := slices.Contains(strings.Split(mode, ","), "STRICT_TRANS_TABLES") || slices.Contains(strings.Split(mode, ","), "STRICT_ALL_TABLES")
	if server != binding.ServerUUID || catalog != binding.Schema || actor != binding.Actor || auto != 1 || client != "utf8mb4" || connection != "utf8mb4" || results != "utf8mb4" || zone != "+08:00" || roles != "NONE" || !strict {
		return ErrNativeForumDetailActionPending
	}
	var table, ddl string
	if err := conn.QueryRowContext(ctx, "SHOW CREATE TABLE `user`").Scan(&table, &ddl); err != nil {
		return errors.Join(ErrNativeForumDetailActionPending, err)
	}
	// Use the same complete witnessed user DDL as the native identity reader.
	// This read neither requires write grants nor broadens any command guard.
	if table != "user" || !adminSiteSettingsDDLProven(ddl) {
		return ErrNativeForumDetailActionPending
	}
	return nil
}

// ReadActionState reads persisted cells before applying the latest user_DAL
// L1478-1488 projection: NULL/empty actionTime keeps user_Model's uninitialized
// DateTime (year 1), and NULL/empty actionState is explicitly assigned "0".
// It never runs Action_user_doit or writes progress/bonuses.
func (r NativeForumDetailActionRepository) ReadActionState(ctx context.Context, siteID, userID int64) (out NativeForumDetailActionState, err error) {
	if ctx == nil || r.DB == nil || r.Timeout <= 0 || r.Binding.ServerUUID == "" || r.Binding.Schema == "" || r.Binding.Actor == "" || siteID <= 0 || userID <= 0 {
		return out, ErrNativeForumDetailActionPending
	}
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	conn, err := r.DB.Conn(ctx)
	if err != nil {
		return out, errors.Join(ErrNativeForumDetailActionPending, err)
	}
	defer func() {
		if closeErr := conn.Close(); closeErr != nil {
			err = errors.Join(ErrNativeForumDetailActionPending, err, closeErr)
		}
		if err != nil {
			out = NativeForumDetailActionState{}
		}
	}()
	if err := nativeForumDetailActionGuard(ctx, conn, r.Binding); err != nil {
		return out, err
	}
	rows, err := nativeCommonRead(ctx, conn, nativeForumDetailActionReadSQL, siteID, userID)
	if err != nil || len(rows) != 1 {
		return out, errors.Join(ErrNativeForumDetailActionPending, err)
	}
	row := rows[0]
	if !slices.Equal(row.columns, nativeForumDetailActionColumns) || len(row.values) != len(nativeForumDetailActionColumns) {
		return out, ErrNativeForumDetailActionPending
	}
	user, userErr := nativeForumDetailNumber(row.values[0])
	site, siteErr := nativeForumDetailNumber(row.values[1])
	if userErr != nil || siteErr != nil || !user.Valid || !site.Valid || user.Int64 != userID || site.Int64 != siteID {
		return out, errors.Join(ErrNativeForumDetailActionPending, userErr, siteErr)
	}
	actionTime := time.Date(1, 1, 1, 0, 0, 0, 0, legacy.Shanghai())
	if row.values[2].Valid && row.values[2].String != "" {
		var dateErr error
		actionTime, dateErr = time.ParseInLocation("2006-01-02 15:04:05.000000", row.values[2].String, legacy.Shanghai())
		if dateErr != nil || actionTime.IsZero() || actionTime.Year() < 1000 {
			return out, errors.Join(ErrNativeForumDetailActionPending, dateErr)
		}
	}
	actionState := row.values[3].String
	if !row.values[3].Valid || actionState == "" {
		actionState = "0"
	}
	if !utf8.ValidString(actionState) || utf8.RuneCountInString(actionState) > 1 {
		return out, ErrNativeForumDetailActionPending
	}
	return NativeForumDetailActionState{SiteID: siteID, UserID: userID, ActionTime: actionTime, ActionState: actionState}, nil
}
