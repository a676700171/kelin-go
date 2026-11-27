package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const linkAddInsertSQL = "INSERT INTO `wap_link` (`userid`,`book_classid`,`book_title`,`book_author`,`book_pub`,`book_content`,`book_re`,`book_click`,`book_date`,`book_good`,`book_top`,`ishidden`,`smalltype`,`makerid`,`HangBiaoShi`) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)"

type linkAddPlan struct {
	args        []any
	packetBytes int64
}

func linkStoragePending(stage string) error {
	return fmt.Errorf("%w: storage %s", auth.ErrWAPLinkPending, stage)
}

// Original Add has 15 SqlParameters. Column metadata is the pinned online
// export object 1317579732, not the earlier 2012 recovered table. Excluded
// failed-INSERT domains must not be silently rewritten or truncated.
func planWAPLinkAdd(m *auth.WAPLinkModel) (linkAddPlan, error) {
	if m == nil {
		return linkAddPlan{}, legacy.ErrCLRNullString
	}
	values := []any{m.UserID, m.ClassID, m.Title, m.Author, m.Pub, m.Content, m.Re, m.Click,
		m.BookDate, m.Good, m.Top, m.Hidden, m.SmallType, m.MakerID, m.HangBiaoShi}
	plan := linkAddPlan{args: make([]any, len(values)), packetBytes: 4096}
	limits := [15]int{2: 255, 3: 50, 4: 1000, 5: 2000}
	for i, value := range values {
		switch v := value.(type) {
		case legacy.Text:
			// DbHelperSQL's AttachParameters converts Value=null to DBNull.
			if v == nil {
				continue
			}
			limit := limits[i]
			if limit == 0 || !replyAddWellFormed(v) || len(v) > limit {
				return linkAddPlan{}, linkStoragePending(fmt.Sprintf("Add parameter %d NVARCHAR UTF16/failed-INSERT domain", i))
			}
			plan.args[i] = v.String()
			plan.packetBytes += int64(len(v.String()))*2 + 32
		case int64:
			kind := int32(0)
			if i == 9 || i == 10 || i == 14 {
				kind = 8
			} else if i == 11 {
				kind = 16
			}
			if _, err := replyInt64Provider(v, kind); err != nil {
				return linkAddPlan{}, fmt.Errorf("Add parameter %d integer provider: %w", i, err)
			}
			plan.args[i] = v
		case legacy.CLRDateTimeValue:
			// Parameter DATETIME 300 Hz quantization precedes the destination's
			// SMALLDATETIME minute conversion. Use civil text, not driver UTC.
			text, err := bbsAddDateTime(v, true)
			if err != nil {
				var dateError *replyDateSqlTypeError
				if errors.As(err, &dateError) {
					return linkAddPlan{}, fmt.Errorf("Add parameter %d DateTime provider: %w", i, err)
				}
				return linkAddPlan{}, linkStoragePending("Add DateTime destination/failed-INSERT identity domain")
			}
			plan.args[i] = text
		default:
			return linkAddPlan{}, linkStoragePending("Add original typed parameter")
		}
	}
	return plan, nil
}

// A future BLL caller must validate the saved pool's metadata/trigger/allocator
// profile before reaching this private execution seam. No production route is
// bound to it yet. Both commands stay on one lease and are not a transaction.
func executeWAPLinkAdd(ctx context.Context, conn *sql.Conn, plan linkAddPlan) (int32, error) {
	if conn == nil {
		return 0, legacy.ErrCLRNullString
	}
	if len(plan.args) != 15 {
		return 0, linkStoragePending("Add exact parameter count")
	}
	if _, err := conn.ExecContext(ctx, linkAddInsertSQL, plan.args...); err != nil {
		return 0, err
	}
	var id sql.NullInt64
	if err := conn.QueryRowContext(ctx, "SELECT LAST_INSERT_ID()").Scan(&id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 1, nil
		}
		return 0, err
	}
	if !id.Valid {
		return 0, linkStoragePending("Add DBNull identity is not a null scalar object")
	}
	if id.Int64 < math.MinInt32 || id.Int64 > math.MaxInt32 {
		return 0, legacy.ErrCLROverflow
	}
	return int32(id.Int64), nil
}
