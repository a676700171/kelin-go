package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// ftime is the original nullable smalldatetime. DATEDIFF counts minute
// boundaries, including negative differences, rather than elapsed minutes.
func wapDelOnlineSQL(filtered bool) string {
	query := "DELETE FROM `fcount` WHERE TIMESTAMPDIFF(MINUTE,DATE_FORMAT(`ftime`,'%Y-%m-%d %H:%i:00')," +
		visitMinuteClockSQL("CURRENT_TIMESTAMP(6)") + ")>?"
	if filtered {
		query += " AND `fuserid`=?"
	}
	return query
}

func (b *WAPUserBLL) openCommand(ctx context.Context) (*sql.Conn, error) {
	if b.dal.connection == nil || b.dal.connection.CommandDB == nil {
		return nil, fmt.Errorf("%w: saved user_DAL command connection", auth.ErrWAPLoadTailPending)
	}
	// Connection acquisition uses the saved pool's connect timeout. Only after
	// Open succeeds does DbHelperSQL's separate command deadline begin.
	return b.dal.connection.CommandDB.Conn(ctx)
}

func (b *WAPUserBLL) DelOnline(ctx context.Context, site, interval legacy.Text) error {
	// The BLL must dereference its saved DAL even for the exact-zero shortcut.
	if b == nil || b.dal == nil {
		return legacy.ErrCLRNullString
	}
	return auth.ExecuteWAPDelOnline(site, interval, func(command *auth.WAPDelOnlineCommand) (int64, error) {
		conn, err := b.openCommand(ctx)
		if err != nil {
			return 0, err
		}
		defer conn.Close()
		commandCtx, cancel := context.WithTimeout(ctx, time.Duration(command.Timeout)*time.Second)
		defer cancel()
		parameters, err := legacy.PrepareWAPDelOnlineParameters(site, interval, legacy.WAPDelOnlineSQLZeroEqual)
		if err != nil {
			if errors.Is(err, legacy.ErrWAPDelOnlineParameterPending) {
				return 0, fmt.Errorf("%w: %w", auth.ErrWAPLoadTailPending, err)
			}
			return 0, err
		}
		args := []any{parameters.IntervalMinutes}
		if parameters.Filtered {
			args = append(args, parameters.SiteID)
		}
		_, err = conn.ExecContext(commandCtx, wapDelOnlineSQL(parameters.Filtered), args...)
		// Original DelOnline returns void; ExecuteNonQuery's count is discarded.
		return 0, err
	})
}

func DelOnlineWAPSavedBLL(ctx context.Context, receiver any, site, interval legacy.Text) error {
	if receiver == nil {
		return legacy.ErrCLRNullString
	}
	b, ok := receiver.(*WAPUserBLL)
	if !ok {
		return fmt.Errorf("%w: DelOnline saved user_BLL receiver", auth.ErrWAPLoadTailPending)
	}
	return b.DelOnline(ctx, site, interval)
}
