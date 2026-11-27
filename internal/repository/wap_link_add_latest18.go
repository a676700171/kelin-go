package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const linkAddLatest18InsertSQL = "INSERT INTO `wap_link` (`userid`,`book_classid`,`book_title`,`book_author`,`book_pub`,`book_content`,`book_re`,`book_click`,`book_date`,`book_good`,`book_top`,`ishidden`,`smalltype`,`makerid`,`HangBiaoShi`,`redirectURL`,`book_img`,`book_file`) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)"

type linkAddLatest18Snapshot [18]any

func snapshotWAPLinkAddLatest18(m *auth.WAPLinkModel) (linkAddLatest18Snapshot, error) {
	if m == nil {
		return linkAddLatest18Snapshot{}, legacy.ErrCLRNullString
	}
	// Box in original DAL property order before opening the saved pool. CLR
	// strings are immutable, so clone the Go UTF16 slices at this boundary.
	return linkAddLatest18Snapshot{
		m.UserID, m.ClassID, slices.Clone(m.Title), slices.Clone(m.Author),
		slices.Clone(m.Pub), slices.Clone(m.Content), m.Re, m.Click, m.BookDate,
		m.Good, m.Top, m.Hidden, m.SmallType, m.MakerID, m.HangBiaoShi,
		slices.Clone(m.RedirectURL), slices.Clone(m.Image), slices.Clone(m.File),
	}, nil
}

func planWAPLinkAddLatest18(values linkAddLatest18Snapshot) (linkAddPlan, error) {
	plan := linkAddPlan{args: make([]any, len(values)), packetBytes: 4096}
	limits := [18]int{2: 255, 3: 50, 4: 1000, 5: 2000, 15: 200, 16: 200}
	var date legacy.CLRDateTimeValue
	hasDate := false
	for i, value := range values {
		textSlot := i == 2 || i == 3 || i == 4 || i == 5 || i == 15 || i == 16 || i == 17
		switch v := value.(type) {
		case legacy.Text:
			if !textSlot {
				return linkAddPlan{}, linkStoragePending("AddLatest18 unexpected text provider slot")
			}
			// DbHelperSQL AttachParameters maps Value=null to DBNull. An empty
			// string stays empty and is never replaced by the column default.
			if v == nil {
				continue
			}
			if !replyAddWellFormed(v) || limits[i] != 0 && len(v) > limits[i] {
				return linkAddPlan{}, linkStoragePending(fmt.Sprintf("AddLatest18 parameter%d NVARCHAR destination/UTF16 domain", i))
			}
			text := v.String()
			plan.args[i] = text
			// book_file is LONGTEXT; do not invent a 200/4000-unit limit. The
			// same saved-session packet envelope as Add15 limits admitted data.
			if int64(len(text)) > (math.MaxInt64-plan.packetBytes-32)/2 {
				return linkAddPlan{}, linkStoragePending("AddLatest18 packet size overflow")
			}
			plan.packetBytes += int64(len(text))*2 + 32
		case int64:
			if textSlot || i == 8 {
				return linkAddPlan{}, linkStoragePending("AddLatest18 unexpected integer provider slot")
			}
			kind := int32(0)
			if i == 9 || i == 10 || i == 14 {
				kind = 8
			} else if i == 11 {
				kind = 16
			}
			integer, err := replyInt64Provider(v, kind)
			if err != nil {
				return linkAddPlan{}, fmt.Errorf("AddLatest18 parameter%d provider: %w", i, err)
			}
			plan.args[i] = integer
		case legacy.CLRDateTimeValue:
			if i != 8 || v.Validate() != nil {
				return linkAddPlan{}, linkStoragePending("AddLatest18 DateTime value domain")
			}
			// The DateTime provider is visited at slot 8, but destination
			// SMALLDATETIME rounding/range conversion follows all 18 providers.
			if _, _, err := replySQLDateTime300(v); err != nil {
				var provider *replyDateSqlTypeError
				if errors.As(err, &provider) {
					return linkAddPlan{}, fmt.Errorf("AddLatest18 parameter8 provider: %w", err)
				}
				return linkAddPlan{}, linkStoragePending("AddLatest18 DATETIME provider domain")
			}
			date, hasDate = v, true
		default:
			return linkAddPlan{}, linkStoragePending(fmt.Sprintf("AddLatest18 typed18 parameters (slot %d)", i))
		}
	}
	if !hasDate {
		return linkAddPlan{}, linkStoragePending("AddLatest18 missing DateTime parameter8")
	}
	civil, err := bbsAddDateTime(date, true)
	if err != nil {
		return linkAddPlan{}, linkStoragePending("AddLatest18 SMALLDATETIME destination/failed-INSERT identity domain")
	}
	plan.args[8] = civil
	return plan, nil
}

// The original ExecuteScalar command is INSERT;SELECT @@IDENTITY without a
// transaction. Reuse one guarded lease and never substitute driver LastInsertId
// or roll back/delete a committed insert after scalar conversion fails.
func executeWAPLinkAddLatest18(ctx context.Context, conn *sql.Conn, plan linkAddPlan) (int32, error) {
	if conn == nil {
		return 0, legacy.ErrCLRNullString
	}
	if len(plan.args) != 18 {
		return 0, linkStoragePending("AddLatest18 exact parameter count")
	}
	if _, err := conn.ExecContext(ctx, linkAddLatest18InsertSQL, plan.args...); err != nil {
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
		return 0, linkStoragePending("AddLatest18 DBNull identity is not a null scalar object")
	}
	if id.Int64 < math.MinInt32 || id.Int64 > math.MaxInt32 {
		return 0, legacy.ErrCLROverflow
	}
	return int32(id.Int64), nil
}

// AddLatest18 is explicit: legacy Add15 remains unchanged. The real saved pool,
// provider conversion, metadata/session/trigger/allocator guard and execution
// are all on this path; it is not an injected storage capability placeholder.
func (b *WAPLinkBLL) AddLatest18(ctx context.Context, model *auth.WAPLinkModel) (int32, error) {
	if b == nil {
		return 0, legacy.ErrCLRNullString
	}
	values, err := snapshotWAPLinkAddLatest18(model)
	if err != nil {
		return 0, err
	}
	if b.connection == nil || b.connection.CommandDB == nil {
		return 0, linkStoragePending("AddLatest18 saved command pool")
	}
	conn, err := b.connection.CommandDB.Conn(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	plan, err := planWAPLinkAddLatest18(values)
	if err != nil {
		return 0, err
	}
	if err := guardWAPLinkAdd(ctx, conn, plan.packetBytes); err != nil {
		return 0, err
	}
	return executeWAPLinkAddLatest18(ctx, conn, plan)
}
