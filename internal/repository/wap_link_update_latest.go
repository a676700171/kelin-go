package repository

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const linkLatestUpdateSQL = "UPDATE `wap_link` SET `userid`=?,`book_classid`=?,`book_title`=?,`book_author`=?,`book_pub`=?,`book_content`=?,`book_re`=?,`book_click`=?,`book_date`=?,`book_good`=?,`book_top`=?,`ishidden`=?,`smalltype`=?,`makerid`=?,`HangBiaoShi`=?,`redirectURL`=?,`book_img`=?,`book_file`=? WHERE `id`=?"

type linkLatestUpdateSnapshot [19]any

func snapshotWAPLinkLatestUpdate(m *auth.WAPLinkModel) (linkLatestUpdateSnapshot, error) {
	if m == nil {
		return linkLatestUpdateSnapshot{}, legacy.ErrCLRNullString
	}
	// Preserve the DAL's provider order: id, the original 15 fields, then its
	// three new string parameters. No destination conversion happens here.
	return linkLatestUpdateSnapshot{
		m.ID, m.UserID, m.ClassID, m.Title, m.Author, m.Pub, m.Content,
		m.Re, m.Click, m.BookDate, m.Good, m.Top, m.Hidden, m.SmallType,
		m.MakerID, m.HangBiaoShi, m.RedirectURL, m.Image, m.File,
	}, nil
}

func planWAPLinkLatestUpdate(values linkLatestUpdateSnapshot) (userVisitWritePlan, error) {
	converted := make([]any, len(values))
	limits := [19]int{3: 255, 4: 50, 5: 1000, 6: 2000, 16: 200, 17: 200}
	var date legacy.CLRDateTimeValue
	hasDate := false
	for i, value := range values {
		textSlot := i == 3 || i == 4 || i == 5 || i == 6 || i == 16 || i == 17 || i == 18
		switch v := value.(type) {
		case legacy.Text:
			if !textSlot {
				return userVisitWritePlan{}, linkStoragePending("UpdateLatest unexpected text provider slot")
			}
			if v == nil {
				converted[i] = nil
				continue
			}
			if !replyAddWellFormed(v) || limits[i] != 0 && len(v) > limits[i] {
				return userVisitWritePlan{}, linkStoragePending(fmt.Sprintf("UpdateLatest parameter%d NVARCHAR destination/UTF16 domain", i))
			}
			converted[i] = v.String()
		case int64:
			if textSlot || i == 9 {
				return userVisitWritePlan{}, linkStoragePending("UpdateLatest unexpected integer provider slot")
			}
			kind := int32(0)
			if i == 10 || i == 11 || i == 15 {
				kind = 8
			} else if i == 12 {
				kind = 16
			}
			integer, err := replyInt64Provider(v, kind)
			if err != nil {
				return userVisitWritePlan{}, fmt.Errorf("UpdateLatest parameter%d provider: %w", i, err)
			}
			converted[i] = integer
		case legacy.CLRDateTimeValue:
			if i != 9 || v.Validate() != nil {
				return userVisitWritePlan{}, linkStoragePending("UpdateLatest DateTime value domain")
			}
			// Provider validation is at slot 9. SMALLDATETIME destination
			// conversion is deferred until all 19 providers have been visited.
			if _, _, err := replySQLDateTime300(v); err != nil {
				var provider *replyDateSqlTypeError
				if errors.As(err, &provider) {
					return userVisitWritePlan{}, fmt.Errorf("UpdateLatest parameter9 provider: %w", err)
				}
				return userVisitWritePlan{}, linkStoragePending("UpdateLatest DATETIME provider domain")
			}
			date, hasDate = v, true
		default:
			return userVisitWritePlan{}, linkStoragePending(fmt.Sprintf("UpdateLatest typed19 parameters (slot %d)", i))
		}
	}
	if !hasDate {
		return userVisitWritePlan{}, linkStoragePending("UpdateLatest missing DateTime parameter9")
	}
	// Destination conversion follows every ordered SqlParameter.Value getter,
	// including the three newly added text providers.
	civil, err := bbsAddDateTime(date, true)
	if err != nil {
		return userVisitWritePlan{}, linkStoragePending("UpdateLatest SMALLDATETIME destination error/zero-row domain")
	}
	converted[9] = civil
	// SQL assignment order is userid..book_file, then the original id-only WHERE.
	args := append(converted[1:], converted[0])
	return userVisitWritePlan{table: "wap_link", query: linkLatestUpdateSQL, args: args}, nil
}

// UpdateLatest mirrors the 19-parameter latest DAL overload. It intentionally
// keeps the saved connection, full table/session/packet guard and void affected
// row behavior. No transaction, image clearing, last_time write or readback is added.
func (b *WAPLinkBLL) UpdateLatest(ctx context.Context, model *auth.WAPLinkModel) error {
	if b == nil {
		return legacy.ErrCLRNullString
	}
	values, err := snapshotWAPLinkLatestUpdate(model)
	if err != nil {
		return err
	}
	if b.connection == nil || b.connection.CommandDB == nil {
		return linkStoragePending("UpdateLatest saved command pool")
	}
	conn, err := b.connection.CommandDB.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	plan, err := planWAPLinkLatestUpdate(values)
	if err != nil {
		return err
	}
	if err := guardLinkViewWrite(ctx, conn, plan); err != nil {
		return err
	}
	result, err := conn.ExecContext(ctx, plan.query, plan.args...)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n < 0 || n > math.MaxInt32 {
		return linkStoragePending("UpdateLatest ExecuteNonQuery Int32 domain")
	}
	return nil
}
