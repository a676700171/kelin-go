package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

var ErrWapIndexEditOrderWritePending = errors.New("original order storage adapter pending")

// Only the admitted rank/position UPDATEs of existing class rows use this
// predicate. Neither evaluates insert date defaults or changes physical format.
func wapIndexEditExistingClassUpdateDDLProven(ddl string) bool {
	return toGroupViewClassReadDDLProven(ddl)
}

func wapIndexEditOrderRowsAffected(result sql.Result) (int64, error) {
	count, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	if count < math.MinInt32 || count > math.MaxInt32 {
		return 0, ErrWapIndexEditOrderWritePending
	}
	return count, nil
}

// One original DbHelperSQL call opens its saved pool before preparing the
// command. The caller owns the two-call sequence; no transaction/batch here.
func (c *WAPBLLConnection) ExecuteWapIndexEditOrder(ctx context.Context, connection legacy.Text, commandType int64, source legacy.Text) (int64, error) {
	if c == nil || c.CommandDB == nil {
		return 0, ErrWapIndexEditOrderWritePending
	}
	pool, identity := c.CommandDB, slices.Clone(c.Identity)
	conn, err := pool.Conn(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	// This is mapping admission, not a replacement SqlConnection constructor.
	// Do not preempt Open failures or silently resolve a different owner.
	if len(identity) == 0 || !slices.Equal(connection, identity) {
		return 0, fmt.Errorf("%w: saved connection owner", ErrWapIndexEditOrderWritePending)
	}
	plan, err := ParseWapIndexEditOrderPlan(connection, commandType, source)
	if err != nil {
		return 0, err
	}
	if !database.LegacyCommandUsesMatchedRows(pool) {
		return 0, fmt.Errorf("%w: matched rows connector", ErrWapIndexEditOrderWritePending)
	}
	if err := guardWapIndexEditWrite(ctx, conn, "class", wapIndexEditExistingClassUpdateDDLProven); err != nil {
		return 0, err
	}
	result, err := conn.ExecContext(ctx, plan.Query, plan.Rank, plan.SiteID, plan.ClassID)
	if err != nil {
		return 0, err
	}
	return wapIndexEditOrderRowsAffected(result)
}
