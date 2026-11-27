package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"

	"kelin-go/internal/auth"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

var ErrWapIndexEditPositionWritePending = errors.New("original position storage adapter pending")

type WapIndexEditPositionTruncation struct{ Cause error }

func (e *WapIndexEditPositionTruncation) Error() string {
	return "original NVarChar assignment exceeds position column width"
}
func (e *WapIndexEditPositionTruncation) Unwrap() error        { return e.Cause }
func (e *WapIndexEditPositionTruncation) SQLServerNumber() int { return 8152 }

// SQL Server measures nvarchar in UTF-16 units, not MySQL code points. Excess
// U+0020 alone is truncated. A non-space overflow must fail only if a row is
// reached: force MySQL's strict assignment error rather than prechecking rows.
func wapIndexEditPositionAssignment(value legacy.Text, width int) (any, bool, error) {
	if value == nil {
		return nil, false, nil
	}
	for i := 0; i < len(value); i++ {
		if value[i] >= 0xd800 && value[i] <= 0xdbff {
			if i+1 >= len(value) || value[i+1] < 0xdc00 || value[i+1] > 0xdfff {
				return nil, false, ErrWapIndexEditPositionWritePending
			}
			i++
		} else if value[i] >= 0xdc00 && value[i] <= 0xdfff {
			return nil, false, ErrWapIndexEditPositionWritePending
		}
	}
	if len(value) > width {
		for _, unit := range value[width:] {
			if unit != ' ' {
				return strings.Repeat("x", width+1), true, nil
			}
		}
		value = value[:width]
	}
	return value.String(), false, nil
}

func (c *WAPBLLConnection) ExecuteWapIndexEditPosition(ctx context.Context, command auth.WapIndexEditPositionCommand) (int, error) {
	if c == nil || c.CommandDB == nil {
		return 0, ErrWapIndexEditPositionWritePending
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	if !database.LegacyCommandUsesMatchedRows(c.CommandDB) {
		return 0, ErrWapIndexEditPositionWritePending
	}
	plan, err := ParseWapIndexEditPositionPlan(command)
	if err != nil {
		return 0, err
	}
	width := 10
	var admission error
	switch plan.Table {
	case "user":
		admission = guardWapIndexEditPositionUser(ctx, conn)
	case "class":
		width = 50
		admission = guardWapIndexEditWrite(ctx, conn, "class", wapIndexEditExistingClassUpdateDDLProven)
	default:
		return 0, fmt.Errorf("%w: position table", ErrWapIndexEditPositionWritePending)
	}
	if admission != nil {
		return 0, admission
	}
	value, overflow, err := wapIndexEditPositionAssignment(plan.Position, width)
	if err != nil {
		return 0, err
	}
	args := []any{value, plan.SiteID}
	if plan.HasClassID {
		args = append(args, plan.ClassID)
	}
	result, err := conn.ExecContext(ctx, plan.Query, args...)
	if err != nil {
		var native *mysql.MySQLError
		if overflow && errors.As(err, &native) && native.Number == 1406 {
			return 0, &WapIndexEditPositionTruncation{Cause: err}
		}
		return 0, err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	if count < 0 || count > 2147483647 {
		return 0, ErrWapIndexEditPositionWritePending
	}
	return int(count), nil
}

func guardWapIndexEditPositionUser(ctx context.Context, conn *sql.Conn) error {
	var mode, client, connection, results, catalog, roles string
	var auto int
	if err := conn.QueryRowContext(ctx, "SELECT @@session.sql_mode,@@session.autocommit,@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE()").Scan(&mode, &auto, &client, &connection, &results, &catalog, &roles); err != nil {
		return err
	}
	strict := false
	for _, item := range strings.Split(mode, ",") {
		strict = strict || item == "STRICT_ALL_TABLES" || item == "STRICT_TRANS_TABLES"
	}
	if !strict || auto != 1 || client != "utf8mb4" || connection != "utf8mb4" || results != "utf8mb4" || roles != "NONE" {
		return ErrWapIndexEditPositionWritePending
	}
	return guardWAPWriteTableMetadata(ctx, conn, "user", userVisitWriteDDLProven, catalog)
}

func (r *WAPBLLRuntime) UpdateWapIndexEditPosition(ctx context.Context, instance func() (legacy.Text, error), site, column int64, position legacy.Text) error {
	if instance == nil {
		return ErrWapIndexEditPositionWritePending
	}
	name, err := instance()
	if err != nil {
		return err
	}
	dal, err := r.NewNavigationDAL(name)
	if err != nil {
		return err
	}
	if !dal.resolved {
		return ErrWapIndexEditPositionWritePending
	}
	return auth.RunWapIndexEditPosition(dal.connection.Identity, site, column, position, auth.WapIndexEditPositionSteps{
		Execute: func(command auth.WapIndexEditPositionCommand) (int, error) {
			return dal.connection.ExecuteWapIndexEditPosition(ctx, command)
		},
	})
}
